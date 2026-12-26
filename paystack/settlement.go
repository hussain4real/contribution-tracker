package paystack

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/expenses"
	"app/models"
)

type ContributionSettlementService struct {
	autopayCalc *AutopayChargeCalculator
}

func NewContributionSettlementService(autopayCalc *AutopayChargeCalculator) *ContributionSettlementService {
	if autopayCalc == nil {
		autopayCalc = NewAutopayChargeCalculator()
	}

	return &ContributionSettlementService{autopayCalc: autopayCalc}
}

func (s *ContributionSettlementService) RecordProviderFailure(ctx context.Context, reference string) (models.PaystackTransaction, error) {
	var txModel models.PaystackTransaction

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var txErr error
		txModel, txErr = model.Query[models.PaystackTransaction]().
			WhereEq("reference", reference).
			WhereIn("type", []any{
				enums.TransactionTypeContribution,
				enums.TransactionTypeCampaign,
				enums.TransactionTypeAutopay,
			}).
			LockForUpdate().
			First(ctx)
		if txErr != nil {
			return txErr
		}

		isMutable := txModel.Status == enums.TransactionStatusInitiated ||
			txModel.Status == enums.TransactionStatusPending ||
			txModel.Status == enums.TransactionStatusAbandoned
		if !isMutable || txModel.PaymentBatchID != nil || txModel.AllocatedAt != nil {
			return nil
		}

		now := date.Now(ctx).UTC()
		reason := "Paystack reported the transaction as failed."
		if _, err := db.Table("paystack_transactions").WhereEq("id", txModel.ID).Update(ctx, db.Values{
			"status":         enums.TransactionStatusFailed,
			"failed_at":      now,
			"failure_reason": reason,
			"updated_at":     now,
		}); err != nil {
			return err
		}
		txModel.Status = enums.TransactionStatusFailed
		txModel.FailedAt = &now
		txModel.FailureReason = &reason

		attempt, err := model.Query[models.AutopayAttempt]().
			WhereEq("paystack_transaction_id", txModel.ID).
			WhereNe("status", enums.AutopayAttemptStatusSucceeded).
			LockForUpdate().
			First(ctx)
		if err == nil && attempt.ID != 0 {
			if _, err := db.Table("autopay_attempts").WhereEq("id", attempt.ID).Update(ctx, db.Values{
				"status":         enums.AutopayAttemptStatusFailed,
				"failure_reason": "Paystack reported charge failure via webhook.",
				"completed_at":   now,
				"updated_at":     now,
			}); err != nil {
				return err
			}

			if mandate, err := model.Find[models.AutopayMandate](ctx, attempt.AutopayMandateID); err == nil {
				_, _ = db.Table("autopay_mandates").WhereEq("id", mandate.ID).Update(ctx, db.Values{
					"consecutive_failures": mandate.ConsecutiveFailures + 1,
					"updated_at":           now,
				})
			}
		}

		return nil
	})

	return txModel, err
}

func (s *ContributionSettlementService) Settle(ctx context.Context, reference string, providerData map[string]any) (models.PaystackTransaction, error) {
	var result models.PaystackTransaction

	err := db.Transaction(ctx, func(ctx context.Context) error {
		txModel, err := model.Query[models.PaystackTransaction]().
			WhereEq("reference", reference).
			LockForUpdate().
			First(ctx)
		if err != nil {
			return err
		}

		if txModel.Type != enums.TransactionTypeContribution &&
			txModel.Type != enums.TransactionTypeCampaign &&
			txModel.Type != enums.TransactionTypeAutopay {
			return errors.New("The Paystack transaction is not a contribution payment.")
		}

		if txModel.PaymentBatchID != nil && txModel.AllocatedAt != nil {
			result = txModel
			return nil
		}
		if txModel.Status == enums.TransactionStatusSuccess {
			result = txModel
			return nil
		}
		if status, _ := providerData["status"].(string); status != "success" {
			return errors.New("Paystack did not verify the charge as successful.")
		}

		receivedAmountKobo, err := requiredInt64(providerData["amount"])
		if err != nil {
			return err
		}
		if receivedAmountKobo != txModel.ExpectedGrossAmountKobo() {
			return errors.New("The verified Paystack amount does not match the initiated charge.")
		}

		actualFeeKobo := optionalInt64(providerData["fees"])
		effectiveFeeKobo := max(int64(0), receivedAmountKobo-txModel.ContributionAmountKobo())
		if actualFeeKobo != nil {
			effectiveFeeKobo = *actualFeeKobo
		} else if txModel.EstimatedFeeKobo != nil {
			effectiveFeeKobo = *txModel.EstimatedFeeKobo
		}
		settledAmountKobo := max(int64(0), receivedAmountKobo-effectiveFeeKobo)
		now := date.Now(ctx).UTC()

		if _, err := db.Table("paystack_transactions").WhereEq("id", txModel.ID).Update(ctx, db.Values{
			"status":              enums.TransactionStatusVerified,
			"verified_at":         now,
			"failed_at":           nil,
			"failure_reason":      nil,
			"paystack_response":   db.JSON[map[string]any]{V: providerData},
			"gross_amount_kobo":   receivedAmountKobo,
			"actual_fee_kobo":     actualFeeKobo,
			"settled_amount_kobo": settledAmountKobo,
			"updated_at":          now,
		}); err != nil {
			return err
		}
		txModel.GrossAmountKobo = &receivedAmountKobo
		txModel.ActualFeeKobo = actualFeeKobo
		txModel.SettledAmountKobo = &settledAmountKobo

		member, err := model.Find[models.User](ctx, txModel.UserID)
		if err != nil {
			return err
		}
		family, err := model.Find[models.Family](ctx, txModel.FamilyID)
		if err != nil {
			return err
		}

		var metadata map[string]any
		if txModel.Metadata != nil {
			metadata = txModel.Metadata.V
		}
		paidDate := parsePaidDate(providerData["paid_at"], now)

		var batchID int64
		if txModel.Type == enums.TransactionTypeCampaign {
			obligationID, err := requiredInt64(metadata["campaign_obligation_id"])
			if err != nil {
				return err
			}
			batchID, err = recordCampaignBatch(ctx, &family, &member, obligationID, &txModel, paidDate)
			if err != nil {
				return err
			}
		} else {
			batchID, err = recordContributionBatch(ctx, &family, &member, &txModel, paidDate, optionalInt64(metadata["target_year"]), optionalInt64(metadata["target_month"]))
			if err != nil {
				return err
			}
		}

		feeExpenseID, err := recordFeeShortfall(ctx, &txModel, paidDate)
		if err != nil {
			return err
		}

		updates := db.Values{
			"status":           enums.TransactionStatusAllocated,
			"payment_batch_id": batchID,
			"allocated_at":     now,
			"updated_at":       now,
		}
		if feeExpenseID != nil {
			updates["fee_expense_id"] = *feeExpenseID
		}
		if _, err := db.Table("paystack_transactions").WhereEq("id", txModel.ID).Update(ctx, updates); err != nil {
			return err
		}

		if saveAuth, _ := metadata["save_authorization"].(bool); saveAuth {
			if err := captureReusableAuthorization(ctx, &family, &member, providerData, now); err != nil {
				return err
			}
		}

		if txModel.Type == enums.TransactionTypeAutopay {
			if err := s.markAutopayAttemptSucceeded(ctx, txModel.ID, providerData, now); err != nil {
				return err
			}
		}

		txModel.Status = enums.TransactionStatusAllocated
		txModel.PaymentBatchID = &batchID
		txModel.FeeExpenseID = feeExpenseID
		txModel.AllocatedAt = &now
		result = txModel
		return nil
	})
	if err != nil {
		// Record failure status outside rolled-back settlement transaction.
		now := date.Now(ctx).UTC()
		reason := err.Error()
		if len(reason) > 255 {
			reason = reason[:255]
		}
		_, _ = db.Table("paystack_transactions").
			WhereEq("reference", reference).
			WhereNull("allocated_at").
			Update(ctx, db.Values{
				"status":         enums.TransactionStatusFailed,
				"failed_at":      now,
				"failure_reason": reason,
				"updated_at":     now,
			})
		return models.PaystackTransaction{}, err
	}

	return result, nil
}

func recordContributionBatch(ctx context.Context, family *models.Family, member *models.User, txModel *models.PaystackTransaction, paidDate date.Date, targetYear, targetMonth *int64) (int64, error) {
	idempotencyKey := "paystack:" + txModel.Reference
	existing, err := model.Query[models.PaymentBatch]().WhereEq("idempotency_key", idempotencyKey).First(ctx)
	if err == nil && existing.ID != 0 {
		return existing.ID, nil
	}

	receiptNum, err := nextReceiptNumber(ctx, family.ID)
	if err != nil {
		return 0, err
	}
	membership, _ := findMembership(ctx, family.ID, member.ID)
	var membershipID, branchID *int64
	memberName := member.Name
	if membership != nil {
		id := membership.ID
		membershipID = &id
		branchID = membership.PrimaryBranchID
		if n := membership.DisplayName(); n != "" {
			memberName = n
		}
	}

	notes := fmt.Sprintf("Online payment via Paystack (Ref: %s)", txModel.Reference)
	if txModel.Type == enums.TransactionTypeAutopay {
		notes = fmt.Sprintf("Autopay via Paystack (Ref: %s)", txModel.Reference)
	}
	ref := txModel.Reference
	recorderID := member.ID
	batch := models.PaymentBatch{
		FamilyID:           family.ID,
		BranchID:           branchID,
		FamilyMembershipID: membershipID,
		MemberName:         memberName,
		TotalAmount:        txModel.Amount,
		PaidAt:             paidDate,
		Method:             enums.PaymentMethodPaystack,
		Source:             enums.PaymentSourcePaystack,
		Reference:          &ref,
		RecordedBy:         &recorderID,
		Notes:              &notes,
		ReceiptNumber:      receiptNum,
		IdempotencyKey:     idempotencyKey,
	}
	if err := model.Create(ctx, &batch); err != nil {
		return 0, err
	}

	q := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", member.ID).
		With("payments").
		OrderBy("year").
		OrderBy("month").
		OrderBy("id")
	if targetYear != nil && targetMonth != nil {
		q = q.WhereEq("year", *targetYear).WhereEq("month", *targetMonth)
	}
	contribs, err := q.Get(ctx)
	if err != nil {
		return 0, err
	}

	remaining := txModel.Amount
	for _, c := range contribs {
		if remaining <= 0 {
			break
		}
		owed := c.RemainingAmount()
		if owed <= 0 {
			continue
		}
		alloc := min(owed, remaining)
		batchID := batch.ID
		payment := models.Payment{
			ContributionID: c.ID,
			PaymentBatchID: &batchID,
			Amount:         alloc,
			PaidAt:         paidDate,
			RecordedBy:     &recorderID,
			Notes:          &notes,
		}
		if err := model.Create(ctx, &payment); err != nil {
			return 0, err
		}
		remaining -= alloc
	}

	return batch.ID, nil
}

func recordCampaignBatch(ctx context.Context, family *models.Family, member *models.User, obligationID int64, txModel *models.PaystackTransaction, paidDate date.Date) (int64, error) {
	idempotencyKey := "paystack:" + txModel.Reference
	existing, err := model.Query[models.PaymentBatch]().WhereEq("idempotency_key", idempotencyKey).First(ctx)
	if err == nil && existing.ID != 0 {
		return existing.ID, nil
	}

	obligation, err := model.Query[models.CampaignObligation]().
		WhereEq("family_id", family.ID).
		WhereEq("id", obligationID).
		First(ctx)
	if err != nil {
		return 0, err
	}

	receiptNum, err := nextReceiptNumber(ctx, family.ID)
	if err != nil {
		return 0, err
	}
	membership, _ := findMembership(ctx, family.ID, member.ID)
	var membershipID, branchID *int64
	memberName := member.Name
	if membership != nil {
		id := membership.ID
		membershipID = &id
		branchID = membership.PrimaryBranchID
		if n := membership.DisplayName(); n != "" {
			memberName = n
		}
	}

	notes := fmt.Sprintf("Online campaign payment via Paystack (Ref: %s)", txModel.Reference)
	ref := txModel.Reference
	recorderID := member.ID
	batch := models.PaymentBatch{
		FamilyID:           family.ID,
		BranchID:           branchID,
		FamilyMembershipID: membershipID,
		MemberName:         memberName,
		TotalAmount:        txModel.Amount,
		PaidAt:             paidDate,
		Method:             enums.PaymentMethodPaystack,
		Source:             enums.PaymentSourcePaystack,
		Reference:          &ref,
		RecordedBy:         &recorderID,
		Notes:              &notes,
		ReceiptNumber:      receiptNum,
		IdempotencyKey:     idempotencyKey,
	}
	if err := model.Create(ctx, &batch); err != nil {
		return 0, err
	}

	alloc := models.CampaignPaymentAllocation{
		FamilyID:             family.ID,
		CampaignID:           obligation.CampaignID,
		CampaignObligationID: obligation.ID,
		PaymentBatchID:       batch.ID,
		Amount:               txModel.Amount,
		PaidAt:               paidDate,
		RecordedBy:           &recorderID,
		Notes:                &notes,
	}
	if err := model.Create(ctx, &alloc); err != nil {
		return 0, err
	}

	return batch.ID, nil
}

func recordFeeShortfall(ctx context.Context, txModel *models.PaystackTransaction, paidDate date.Date) (*int64, error) {
	if txModel.FeeExpenseID != nil {
		return txModel.FeeExpenseID, nil
	}

	settledAmountKobo := txModel.ExpectedGrossAmountKobo()
	if txModel.SettledAmountKobo != nil {
		settledAmountKobo = *txModel.SettledAmountKobo
	}
	shortfallKobo := txModel.ContributionAmountKobo() - settledAmountKobo
	if shortfallKobo <= 0 {
		return nil, nil
	}

	category, _, err := model.FirstOrCreate[models.ExpenseCategory](ctx,
		db.Values{"family_id": txModel.FamilyID, "name": "Payment processing fees"},
		db.Values{},
	)
	if err != nil {
		return nil, err
	}

	famID := txModel.FamilyID
	catID := category.ID
	feeAmount := (shortfallKobo + 99) / 100
	feeKey := expenses.PaystackFeeIdempotencyKey(txModel.ID)
	expense := models.Expense{
		FamilyID:          &famID,
		ExpenseCategoryID: &catID,
		Amount:            feeAmount,
		Description:       fmt.Sprintf("Paystack processing fee (Ref: %s)", txModel.Reference),
		SpentAt:           paidDate,
		IdempotencyKey:    &feeKey,
	}
	if err := model.Create(ctx, &expense); err != nil {
		return nil, err
	}

	id := expense.ID
	return &id, nil
}

func captureReusableAuthorization(ctx context.Context, family *models.Family, member *models.User, providerData map[string]any, now time.Time) error {
	membership, err := findMembership(ctx, family.ID, member.ID)
	if err != nil || membership == nil {
		return nil
	}

	authMap, ok := providerData["authorization"].(map[string]any)
	if !ok {
		return nil
	}
	if reusable, _ := authMap["reusable"].(bool); !reusable {
		return nil
	}
	code, _ := authMap["authorization_code"].(string)
	if code == "" {
		return nil
	}

	email := member.Email
	if customer, ok := providerData["customer"].(map[string]any); ok {
		if ce, ok := customer["email"].(string); ok && ce != "" {
			email = ce
		}
	}

	var signature *string
	if s, ok := authMap["signature"].(string); ok && s != "" {
		signature = &s
	}

	channel := "card"
	if ch, ok := authMap["channel"].(string); ok && ch != "" {
		channel = ch
	}

	var existing models.PaystackAuthorization
	found := false
	if signature != nil {
		if ex, err := model.Query[models.PaystackAuthorization]().
			WhereEq("family_membership_id", membership.ID).
			WhereEq("signature", *signature).
			First(ctx); err == nil {
			existing = ex
			found = true
		}
	}

	attrs := models.PaystackAuthorization{
		FamilyID:                   family.ID,
		FamilyMembershipID:         membership.ID,
		UserID:                     member.ID,
		AuthorizationCodeEncrypted: crypt.NewEncrypted(code),
		AuthorizationEmail:         email,
		Signature:                  signature,
		CardType:                   optString(authMap["card_type"]),
		Last4:                      optString(authMap["last4"]),
		ExpMonth:                   optString(authMap["exp_month"]),
		ExpYear:                    optString(authMap["exp_year"]),
		Bank:                       optString(authMap["bank"]),
		Channel:                    channel,
		Reusable:                   true,
		RevokedAt:                  nil,
		LastUsedAt:                 &now,
	}

	if found {
		return model.Update(ctx, &existing, db.Values{
			"family_id":                    family.ID,
			"family_membership_id":         membership.ID,
			"user_id":                      member.ID,
			"authorization_code_encrypted": crypt.NewEncrypted(code),
			"authorization_email":          email,
			"signature":                    signature,
			"card_type":                    optString(authMap["card_type"]),
			"last4":                        optString(authMap["last4"]),
			"exp_month":                    optString(authMap["exp_month"]),
			"exp_year":                     optString(authMap["exp_year"]),
			"bank":                         optString(authMap["bank"]),
			"channel":                      channel,
			"reusable":                     true,
			"revoked_at":                   nil,
			"last_used_at":                 now,
		})
	}

	return model.Create(ctx, &attrs)
}

func (s *ContributionSettlementService) markAutopayAttemptSucceeded(ctx context.Context, txID int64, providerData map[string]any, now time.Time) error {
	attempt, err := model.Query[models.AutopayAttempt]().
		WhereEq("paystack_transaction_id", txID).
		LockForUpdate().
		First(ctx)
	if err != nil || attempt.ID == 0 {
		return nil
	}

	providerStatus := "success"
	if ps, ok := providerData["status"].(string); ok && ps != "" {
		providerStatus = ps
	}
	if _, err := db.Table("autopay_attempts").WhereEq("id", attempt.ID).Update(ctx, db.Values{
		"status":          enums.AutopayAttemptStatusSucceeded,
		"provider_status": providerStatus,
		"completed_at":    now,
		"updated_at":      now,
	}); err != nil {
		return err
	}

	mandate, err := model.Find[models.AutopayMandate](ctx, attempt.AutopayMandateID)
	if err != nil {
		return nil
	}
	nextAttempt := s.autopayCalc.NextMonthlyAttemptAt(mandate.ChargeDayOfMonth, now)
	if _, err := db.Table("autopay_mandates").WhereEq("id", mandate.ID).Update(ctx, db.Values{
		"consecutive_failures": 0,
		"next_attempt_at":      nextAttempt,
		"updated_at":           now,
	}); err != nil {
		return err
	}
	_, _ = db.Table("paystack_authorizations").WhereEq("id", mandate.PaystackAuthorizationID).Update(ctx, db.Values{
		"last_used_at": now,
		"updated_at":   now,
	})

	return nil
}

func nextReceiptNumber(ctx context.Context, familyID int64) (int64, error) {
	maxVal, err := db.Table("payment_batches").WhereEq("family_id", familyID).Max[int64](ctx, "receipt_number")
	if err != nil {
		return 1, nil
	}
	return maxVal + 1, nil
}

func findMembership(ctx context.Context, familyID, userID int64) (*models.FamilyMembership, error) {
	m, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", familyID).
		WhereEq("user_id", userID).
		First(ctx)
	if err != nil {
		return nil, err
	}

	return &m, nil
}

func parsePaidDate(raw any, fallback time.Time) date.Date {
	if s, ok := raw.(string); ok && s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return date.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
		}
		if d, err := date.Parse(s); err == nil {
			return d
		}
	}
	return date.Date{Year: fallback.Year(), Month: fallback.Month(), Day: fallback.Day()}
}

func requiredInt64(v any) (int64, error) {
	n, ok := optionalInt64Ptr(v)
	if !ok {
		return 0, errors.New("Paystack did not return a valid charge amount.")
	}
	return n, nil
}

func optionalInt64(v any) *int64 {
	n, ok := optionalInt64Ptr(v)
	if !ok {
		return nil
	}
	return &n
}

func optionalInt64Ptr(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	case string:
		p, err := strconv.ParseInt(n, 10, 64)
		if err != nil {
			return 0, false
		}
		return p, true
	default:
		return 0, false
	}
}

func optString(v any) *string {
	if s, ok := v.(string); ok && s != "" {
		return &s
	}
	return nil
}
