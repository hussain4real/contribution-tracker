package reconciliation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"math"

	"app/audit"
	"app/enums"
	"app/models"
)

// Target represents a ledger record that can be reconciled against a bank transaction.
type Target struct {
	Type     string
	ID       int64
	Amount   int64
	Expected enums.BankTransactionDirection
	Label    string
}

// Link creates an immutable reconciliation link between a bank transaction and a ledger target.
func Link(ctx context.Context, bankTransaction *models.BankTransaction, targetType string, targetID, amount int64, actor *models.User, notes *string) (*models.ReconciliationLink, error) {
	if amount < 1 {
		return nil, errors.New("the linked amount must be greater than zero")
	}

	var created *models.ReconciliationLink
	err := db.Transaction(ctx, func(ctx context.Context) error {
		tx, err := model.Query[models.BankTransaction]().WhereEq("id", bankTransaction.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if err := EnsureDateIsWritable(ctx, tx.FamilyID, tx.TransactedAt); err != nil {
			return err
		}

		target, err := FindTarget(ctx, targetType, targetID, tx.FamilyID, true)
		if err != nil {
			return err
		}
		if tx.Direction != target.Expected {
			return errors.New("money-in transactions can only link to credits and money-out transactions to debits")
		}

		txRemaining, err := RemainingTransactionAmount(ctx, &tx)
		if err != nil {
			return err
		}
		if amount > txRemaining {
			return errors.New("the linked amount exceeds the unmatched bank transaction amount")
		}

		linkedTarget, err := db.Table("reconciliation_links").
			WhereEq("reconcilable_type", target.Type).
			WhereEq("reconcilable_id", target.ID).
			Sum[int64](ctx, "amount")
		if err != nil {
			return err
		}
		if amount > target.Amount-linkedTarget {
			return errors.New("the linked amount exceeds the remaining ledger amount")
		}

		actorID := actor.ID
		link := models.ReconciliationLink{
			FamilyID:          tx.FamilyID,
			BankTransactionID: tx.ID,
			ReconcilableType:  target.Type,
			ReconcilableID:    target.ID,
			Amount:            amount,
			CreatedBy:         &actorID,
			Notes:             notes,
		}
		if err := model.Create(ctx, &link); err != nil {
			return err
		}

		if err := refreshTransactionStatus(ctx, &tx); err != nil {
			return err
		}

		fid := tx.FamilyID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.link.created",
			AuditableType: "reconciliation_link",
			AuditableID:   link.ID,
			After: map[string]any{
				"bank_transaction_id": tx.ID,
				"target_type":         target.Type,
				"target_id":           target.ID,
				"amount":              amount,
			},
		}); err != nil {
			return err
		}

		created = &link
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// Unlink removes a reconciliation link, audits it, and refreshes the bank transaction status.
func Unlink(ctx context.Context, link *models.ReconciliationLink, actor *models.User) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		lockedLink, err := model.Query[models.ReconciliationLink]().WhereEq("id", link.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		tx, err := model.Query[models.BankTransaction]().WhereEq("id", lockedLink.BankTransactionID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if err := EnsureDateIsWritable(ctx, tx.FamilyID, tx.TransactedAt); err != nil {
			return err
		}

		fid := tx.FamilyID
		actorID := actor.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.link.removed",
			AuditableType: "reconciliation_link",
			AuditableID:   lockedLink.ID,
			Before: map[string]any{
				"bank_transaction_id": lockedLink.BankTransactionID,
				"reconcilable_type":   lockedLink.ReconcilableType,
				"reconcilable_id":     lockedLink.ReconcilableID,
				"amount":              lockedLink.Amount,
			},
		}); err != nil {
			return err
		}

		if err := model.Delete(ctx, &lockedLink); err != nil {
			return err
		}

		return refreshTransactionStatus(ctx, &tx)
	})
}

// RemainingTransactionAmount returns tx.Amount minus all linked amounts.
func RemainingTransactionAmount(ctx context.Context, tx *models.BankTransaction) (int64, error) {
	linked, err := db.Table("reconciliation_links").
		WhereEq("bank_transaction_id", tx.ID).
		Sum[int64](ctx, "amount")
	if err != nil {
		return 0, err
	}
	rem := tx.Amount - linked
	if rem < 0 {
		return 0, nil
	}
	return rem, nil
}

// FindTarget resolves and validates a reconcilable ledger record for familyID.
func FindTarget(ctx context.Context, targetType string, targetID, familyID int64, lock bool) (Target, error) {
	switch targetType {
	case audit.MorphPaymentBatch:
		q := model.Query[models.PaymentBatch]().
			WhereEq("family_id", familyID).
			WhereEq("id", targetID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payment_batches.id)", audit.MorphPaymentBatch)
		if lock {
			q = q.LockForUpdate()
		}
		batch, err := q.First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return Target{}, errors.New("the reconciliation target is unavailable for this family")
		}
		if err != nil {
			return Target{}, err
		}

		pq := model.Query[models.PaystackTransaction]().WhereEq("payment_batch_id", batch.ID)
		if lock {
			pq = pq.LockForUpdate()
		}
		ptx, err := pq.First(ctx)
		if err == nil {
			settled, err := model.Query[models.ProviderSettlementItem]().WhereEq("paystack_transaction_id", ptx.ID).Exists(ctx)
			if err != nil {
				return Target{}, err
			}
			if settled {
				return Target{}, errors.New("a settled Paystack receipt must be reconciled through its settlement group")
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return Target{}, err
		}

		return Target{
			Type:     audit.MorphPaymentBatch,
			ID:       batch.ID,
			Amount:   batch.TotalAmount,
			Expected: enums.BankTransactionDirectionCredit,
			Label:    fmt.Sprintf("Receipt #%d", batch.ReceiptNumber),
		}, nil

	case audit.MorphExpense:
		q := model.Query[models.Expense]().
			WhereEq("family_id", familyID).
			WhereEq("id", targetID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense)
		if lock {
			q = q.LockForUpdate()
		}
		exp, err := q.First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return Target{}, errors.New("the reconciliation target is unavailable for this family")
		}
		if err != nil {
			return Target{}, err
		}
		return Target{
			Type:     audit.MorphExpense,
			ID:       exp.ID,
			Amount:   exp.Amount,
			Expected: enums.BankTransactionDirectionDebit,
			Label:    exp.Description,
		}, nil

	case audit.MorphFundAdjustment:
		q := model.Query[models.FundAdjustment]().
			WhereEq("family_id", familyID).
			WhereEq("id", targetID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment)
		if lock {
			q = q.LockForUpdate()
		}
		adj, err := q.First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return Target{}, errors.New("the reconciliation target is unavailable for this family")
		}
		if err != nil {
			return Target{}, err
		}
		dir := enums.BankTransactionDirectionCredit
		if adj.Amount < 0 {
			dir = enums.BankTransactionDirectionDebit
		}
		absAmt := int64(math.Abs(float64(adj.Amount)))
		if adj.Amount < 0 {
			absAmt = -adj.Amount
		}
		return Target{
			Type:     audit.MorphFundAdjustment,
			ID:       adj.ID,
			Amount:   absAmt,
			Expected: dir,
			Label:    adj.Description,
		}, nil

	case audit.MorphProviderSettlementGroup:
		q := model.Query[models.ProviderSettlementGroup]().
			WhereEq("family_id", familyID).
			WhereEq("id", targetID)
		if lock {
			q = q.LockForUpdate()
		}
		grp, err := q.First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return Target{}, errors.New("the reconciliation target is unavailable for this family")
		}
		if err != nil {
			return Target{}, err
		}
		return Target{
			Type:     audit.MorphProviderSettlementGroup,
			ID:       grp.ID,
			Amount:   grp.NetAmount,
			Expected: enums.BankTransactionDirectionCredit,
			Label:    "Settlement " + grp.Reference,
		}, nil

	default:
		return Target{}, errors.New("unsupported reconciliation target")
	}
}

func refreshTransactionStatus(ctx context.Context, tx *models.BankTransaction) error {
	linkedAmount, err := db.Table("reconciliation_links").
		WhereEq("bank_transaction_id", tx.ID).
		Sum[int64](ctx, "amount")
	if err != nil {
		return err
	}

	status := enums.ReconciliationStatusUnmatched
	if linkedAmount >= tx.Amount {
		status = enums.ReconciliationStatusMatched
	} else if linkedAmount > 0 {
		status = enums.ReconciliationStatusSuggested
	}

	return model.Update(ctx, tx, db.Values{
		"status":          status,
		"ignored_reason":  nil,
		"disputed_reason": nil,
		"updated_at":      date.Now(ctx).UTC(),
	})
}
