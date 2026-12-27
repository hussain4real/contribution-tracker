package jobs

import (
	"context"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/features"
	"app/models"
	"app/paystack"
	"app/plans"
	"app/services"
)

const MaxAutopayAttemptsPerPeriod = 3

type ProcessAutopayCharge struct {
	FamilyID         int64
	AutopayMandateID int64
}

func (j ProcessAutopayCharge) Handle(ctx context.Context) error {
	svc := services.From(ctx)
	client := svc.Paystack
	if client == nil {
		client = paystack.NewClient()
	}
	if !client.IsConfigured() {
		return nil
	}

	family, err := model.Find[models.Family](ctx, j.FamilyID)
	if err != nil || family.IsArchived() || family.IsSuspended() || !family.HasBankDetails() {
		return nil
	}

	ent, err := plans.ForFamily(ctx, &family)
	if err != nil || !plans.AllowsFrom(ent, plans.Autopay) {
		return nil
	}

	mandate, err := model.Query[models.AutopayMandate]().
		WhereEq("family_id", family.ID).
		WhereEq("id", j.AutopayMandateID).
		First(ctx)
	if err != nil || mandate.Status != enums.AutopayStatusActive {
		return nil
	}

	user, err := model.Find[models.User](ctx, mandate.UserID)
	if err != nil {
		return nil
	}
	isMember, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		Exists(ctx)
	if err != nil || !isMember {
		return nil
	}

	active, err := features.IsActiveForUser(ctx, &user, features.PaystackAutopay)
	if err != nil || !active {
		return nil
	}

	authorization, err := model.Query[models.PaystackAuthorization]().
		WhereEq("family_id", family.ID).
		WhereEq("family_membership_id", mandate.FamilyMembershipID).
		WhereEq("id", mandate.PaystackAuthorizationID).
		First(ctx)
	if err != nil || authorization.RevokedAt != nil || !authorization.Reusable {
		return nil
	}

	now := date.Now(ctx).UTC()
	billingPeriod := now.Format("2006-01")
	feeCalc := paystack.NewFeeCalculator(paystack.FeeConfig{
		Policy:              svc.Config.PaystackFeePolicy,
		BasisPoints:         svc.Config.PaystackFeeBps,
		FixedKobo:           svc.Config.PaystackFeeFixedKobo,
		WaiverThresholdKobo: svc.Config.PaystackFeeWaiverKobo,
		CapKobo:             svc.Config.PaystackFeeCapKobo,
	})
	chargeCalc := paystack.NewAutopayChargeCalculator()

	var (
		attempt       models.AutopayAttempt
		txModel       models.PaystackTransaction
		feeEstimate   paystack.FeeEstimate
		attemptNumber int
		shouldCharge  bool
	)

	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.AutopayMandate]().WhereEq("id", mandate.ID).LockForUpdate().First(ctx)
		if err != nil {
			return nil
		}
		if locked.Status != enums.AutopayStatusActive {
			return nil
		}

		existingAttempts, err := model.Query[models.AutopayAttempt]().
			WhereEq("autopay_mandate_id", locked.ID).
			WhereEq("billing_period", billingPeriod).
			Get(ctx)
		if err != nil {
			return err
		}

		failedCount := 0
		for _, a := range existingAttempts {
			if a.Status == enums.AutopayAttemptStatusProcessing ||
				a.Status == enums.AutopayAttemptStatusChallengeRequired ||
				a.Status == enums.AutopayAttemptStatusSucceeded {
				return nil
			}
			if a.Status == enums.AutopayAttemptStatusFailed {
				failedCount++
			}
		}

		if failedCount >= MaxAutopayAttemptsPerPeriod {
			nextAttempt := chargeCalc.NextMonthlyAttemptAt(locked.ChargeDayOfMonth, now)
			_, err = db.Table("autopay_mandates").WhereEq("id", locked.ID).Update(ctx, db.Values{
				"next_attempt_at": nextAttempt,
				"updated_at":      now,
			})
			return err
		}

		openContribs, err := model.Query[models.Contribution]().
			WhereEq("family_id", family.ID).
			WhereEq("user_id", user.ID).
			With("payments").
			Get(ctx)
		if err != nil {
			return err
		}

		var totalOutstanding, monthlyDue int64
		for _, c := range openContribs {
			rem := c.RemainingAmount()
			if rem <= 0 {
				continue
			}
			totalOutstanding += rem
			if int(c.Year) == now.Year() && int(c.Month) == int(now.Month()) {
				monthlyDue += rem
			}
		}

		chargeAmount := chargeCalc.ComputeAmount(locked, monthlyDue, totalOutstanding)
		if chargeAmount <= 0 {
			nextAttempt := chargeCalc.NextMonthlyAttemptAt(locked.ChargeDayOfMonth, now)
			_, err = db.Table("autopay_mandates").WhereEq("id", locked.ID).Update(ctx, db.Values{
				"next_attempt_at": nextAttempt,
				"updated_at":      now,
			})
			return err
		}

		feeEstimate = feeCalc.EstimateForContributionAmount(chargeAmount)
		attemptNumber = len(existingAttempts) + 1
		id := uuid.NewV4()
		reference := fmt.Sprintf("AP-%d-%s-%s", locked.ID, billingPeriod, id.String()[:8])

		gross := feeEstimate.GrossAmountKobo
		estFee := feeEstimate.EstimatedFeeKobo
		txModel = models.PaystackTransaction{
			Reference:        reference,
			UserID:           user.ID,
			FamilyID:         family.ID,
			Type:             enums.TransactionTypeAutopay,
			Amount:           chargeAmount,
			Status:           enums.TransactionStatusInitiated,
			GrossAmountKobo:  &gross,
			EstimatedFeeKobo: &estFee,
			FeePolicy:        feeEstimate.FeePolicy,
			Metadata: &db.JSON[map[string]any]{V: map[string]any{
				"autopay_mandate_id": locked.ID,
				"billing_period":     billingPeriod,
			}},
		}
		if err := model.Create(ctx, &txModel); err != nil {
			return err
		}

		txID := txModel.ID
		attempt = models.AutopayAttempt{
			AutopayMandateID:      locked.ID,
			FamilyID:              family.ID,
			BillingPeriod:         billingPeriod,
			AttemptNumber:         attemptNumber,
			Reference:             reference,
			Amount:                chargeAmount,
			GrossAmountKobo:       feeEstimate.GrossAmountKobo,
			Status:                enums.AutopayAttemptStatusProcessing,
			PaystackTransactionID: &txID,
			AttemptedAt:           &now,
		}
		if err := model.Create(ctx, &attempt); err != nil {
			return err
		}

		shouldCharge = true
		return nil
	})
	if err != nil || !shouldCharge {
		return err
	}

	payload := map[string]any{
		"authorization_code": authorization.AuthorizationCodeEncrypted.Value,
		"email":              authorization.AuthorizationEmail,
		"amount":             feeEstimate.GrossAmountKobo,
		"reference":          attempt.Reference,
		"metadata": map[string]any{
			"member_id":          user.ID,
			"family_id":          family.ID,
			"autopay_mandate_id": mandate.ID,
		},
	}
	if family.PaystackSubaccountCode != nil && *family.PaystackSubaccountCode != "" {
		payload["subaccount"] = *family.PaystackSubaccountCode
		payload["bearer"] = "subaccount"
	}

	resp, err := client.ChargeAuthorization(ctx, payload)
	if err != nil {
		return recordAutopayFailure(ctx, attempt.ID, txModel.ID, mandate, chargeCalc, attemptNumber, truncate(err.Error(), 450))
	}

	data, _ := resp["data"].(map[string]any)
	providerStatus, _ := data["status"].(string)

	switch providerStatus {
	case "send_otp", "send_pin", "send_phone", "send_birthday", "send_address", "open_url", "paused", "pending":
		challengeURL, _ := data["url"].(string)
		if challengeURL == "" {
			challengeURL, _ = data["authorization_url"].(string)
		}
		updates := db.Values{
			"status":          enums.AutopayAttemptStatusChallengeRequired,
			"provider_status": providerStatus,
			"updated_at":      date.Now(ctx).UTC(),
		}
		if challengeURL != "" {
			updates["challenge_url"] = challengeURL
		}
		_, err = db.Table("autopay_attempts").WhereEq("id", attempt.ID).Update(ctx, updates)
		return err
	case "success":
		// Settlement happens exclusively upon verified charge.success webhook delivery.
		_, err = db.Table("autopay_attempts").WhereEq("id", attempt.ID).Update(ctx, db.Values{
			"provider_status": "success",
			"updated_at":      date.Now(ctx).UTC(),
		})
		return err
	default:
		reason := "Unexpected Paystack charge status."
		if providerStatus != "" {
			reason = "Paystack returned status: " + providerStatus
		}
		return recordAutopayFailure(ctx, attempt.ID, txModel.ID, mandate, chargeCalc, attemptNumber, reason)
	}
}

func recordAutopayFailure(ctx context.Context, attemptID, txID int64, mandate models.AutopayMandate, calc *paystack.AutopayChargeCalculator, attemptNumber int, reason string) error {
	now := date.Now(ctx).UTC()
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("autopay_attempts").WhereEq("id", attemptID).Update(ctx, db.Values{
			"status":         enums.AutopayAttemptStatusFailed,
			"failure_reason": reason,
			"completed_at":   now,
			"updated_at":     now,
		}); err != nil {
			return err
		}
		if _, err := db.Table("paystack_transactions").WhereEq("id", txID).Update(ctx, db.Values{
			"status":         enums.TransactionStatusFailed,
			"failed_at":      now,
			"failure_reason": truncate(reason, 250),
			"updated_at":     now,
		}); err != nil {
			return err
		}

		nextAttempt := now.Add(24 * time.Hour)
		if attemptNumber >= MaxAutopayAttemptsPerPeriod {
			nextAttempt = calc.NextMonthlyAttemptAt(mandate.ChargeDayOfMonth, now)
		}
		_, err := db.Table("autopay_mandates").WhereEq("id", mandate.ID).Update(ctx, db.Values{
			"consecutive_failures": mandate.ConsecutiveFailures + 1,
			"next_attempt_at":      nextAttempt,
			"updated_at":           now,
		})
		return err
	})
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
