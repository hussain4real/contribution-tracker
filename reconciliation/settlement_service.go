package reconciliation

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
)

// RoundedNairaAmount converts kobo to whole Naira using half-up integer rounding.
func RoundedNairaAmount(kobo int64) int64 {
	return (kobo + 50) / 100
}

// CreateSettlementGroup bundles allocated Paystack transactions into a settlement group and optionally links it to a bank credit.
func CreateSettlementGroup(
	ctx context.Context,
	familyID int64,
	transactionIDs []int64,
	reference string,
	settledAt date.Date,
	actor *models.User,
	bankTransaction *models.BankTransaction,
	notes *string,
) (*models.ProviderSettlementGroup, error) {
	if len(transactionIDs) == 0 {
		return nil, errors.New("select at least one allocated Paystack transaction")
	}
	if strings.TrimSpace(reference) == "" {
		return nil, errors.New("a settlement reference is required")
	}

	uniqueIDs := slices.Clone(transactionIDs)
	slices.Sort(uniqueIDs)
	uniqueIDs = slices.Compact(uniqueIDs)

	var created *models.ProviderSettlementGroup
	err := db.Transaction(ctx, func(ctx context.Context) error {
		txs, err := model.Query[models.PaystackTransaction]().
			WhereEq("family_id", familyID).
			WhereIn("id", uniqueIDs).
			WhereNotNull("payment_batch_id").
			WhereIn("status", []enums.TransactionStatus{enums.TransactionStatusAllocated, enums.TransactionStatusSuccess}).
			LockForUpdate().
			Get(ctx)
		if err != nil {
			return err
		}
		if len(txs) != len(uniqueIDs) {
			return errors.New("every Paystack transaction must be allocated in this family")
		}

		alreadyGrouped, err := model.Query[models.ProviderSettlementItem]().
			WhereIn("paystack_transaction_id", uniqueIDs).
			Exists(ctx)
		if err != nil {
			return err
		}
		if alreadyGrouped {
			return errors.New("a selected Paystack transaction already belongs to a settlement group")
		}

		batchIDs := make([]int64, 0, len(txs))
		for _, t := range txs {
			if t.PaymentBatchID != nil {
				batchIDs = append(batchIDs, *t.PaymentBatchID)
			}
		}
		directlyReconciled, err := model.Query[models.ReconciliationLink]().
			WhereEq("reconcilable_type", audit.MorphPaymentBatch).
			WhereIn("reconcilable_id", batchIDs).
			Exists(ctx)
		if err != nil {
			return err
		}
		if directlyReconciled {
			return errors.New("remove direct receipt reconciliation links before creating a settlement group")
		}

		var bankTxID *int64
		var bankAmount *int64
		var lockedBankTx *models.BankTransaction
		if bankTransaction != nil {
			bt, err := model.Query[models.BankTransaction]().
				WhereEq("family_id", familyID).
				WhereEq("id", bankTransaction.ID).
				LockForUpdate().
				First(ctx)
			if err != nil {
				return errors.New("the settlement bank transaction must be a credit for this family")
			}
			if bt.Direction != enums.BankTransactionDirectionCredit {
				return errors.New("the settlement bank transaction must be a credit for this family")
			}
			rem, err := RemainingTransactionAmount(ctx, &bt)
			if err != nil {
				return err
			}
			if rem < 1 {
				return errors.New("the settlement bank transaction is already fully reconciled")
			}
			bankTxID = &bt.ID
			bankAmount = &rem
			lockedBankTx = &bt
		}

		var grossTotal, feeTotal, netTotal int64
		items := make([]models.ProviderSettlementItem, 0, len(txs))
		for _, t := range txs {
			grossKobo := t.Amount * 100
			if t.GrossAmountKobo != nil {
				grossKobo = *t.GrossAmountKobo
			}
			var feeKobo int64
			if t.ActualFeeKobo != nil {
				feeKobo = *t.ActualFeeKobo
			} else if t.EstimatedFeeKobo != nil {
				feeKobo = *t.EstimatedFeeKobo
			}
			netKobo := grossKobo - feeKobo
			if netKobo < 0 {
				netKobo = 0
			}
			if t.SettledAmountKobo != nil {
				netKobo = *t.SettledAmountKobo
			}

			g := RoundedNairaAmount(grossKobo)
			f := RoundedNairaAmount(feeKobo)
			n := RoundedNairaAmount(netKobo)
			grossTotal += g
			feeTotal += f
			netTotal += n

			items = append(items, models.ProviderSettlementItem{
				PaystackTransactionID: t.ID,
				PaymentBatchID:        *t.PaymentBatchID,
				GrossAmount:           g,
				FeeAmount:             f,
				NetAmount:             n,
			})
		}

		var diff int64
		if bankAmount != nil {
			diff = *bankAmount - netTotal
		}
		actorID := actor.ID
		group := models.ProviderSettlementGroup{
			FamilyID:          familyID,
			BankTransactionID: bankTxID,
			Provider:          "paystack",
			Reference:         strings.TrimSpace(reference),
			SettledAt:         settledAt,
			GrossAmount:       grossTotal,
			FeeAmount:         feeTotal,
			NetAmount:         netTotal,
			BankAmount:        bankAmount,
			Difference:        diff,
			CreatedBy:         &actorID,
			Notes:             notes,
		}
		if err := model.Create(ctx, &group); err != nil {
			return err
		}

		for i := range items {
			items[i].ProviderSettlementGroupID = group.ID
			if err := model.Create(ctx, &items[i]); err != nil {
				return err
			}
		}
		group.Items = items

		if lockedBankTx != nil {
			linkAmt := *bankAmount
			if netTotal < linkAmt {
				linkAmt = netTotal
			}
			note := "Paystack aggregate settlement."
			if _, err := Link(ctx, lockedBankTx, audit.MorphProviderSettlementGroup, group.ID, linkAmt, actor, &note); err != nil {
				return err
			}
		}

		fid := familyID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.settlement.created",
			AuditableType: audit.MorphProviderSettlementGroup,
			AuditableID:   group.ID,
			After: map[string]any{
				"reference":    group.Reference,
				"transactions": len(items),
				"gross_amount": grossTotal,
				"fee_amount":   feeTotal,
				"net_amount":   netTotal,
				"bank_amount":  bankAmount,
				"difference":   diff,
			},
		}); err != nil {
			return err
		}

		created = &group
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}
