package reconciliation

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
)

// CreatePeriod creates a new open reconciliation period if it does not overlap existing periods.
func CreatePeriod(ctx context.Context, familyID int64, startsAt, endsAt string, branchID *int64) (*models.ReconciliationPeriod, error) {
	startDate, err := date.Parse(startsAt)
	if err != nil {
		return nil, err
	}
	endDate, err := date.Parse(endsAt)
	if err != nil {
		return nil, err
	}
	if endDate.Before(startDate) {
		return nil, errors.New("period end date must be on or after the start date")
	}

	var created *models.ReconciliationPeriod
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", familyID).LockForUpdate().First(ctx); err != nil {
			return err
		}

		q := model.Query[models.ReconciliationPeriod]().
			WhereEq("family_id", familyID).
			Where("starts_at", "<=", endDate.String()).
			Where("ends_at", ">=", startDate.String())
		if branchID != nil {
			q = q.WhereEq("branch_id", *branchID)
		}
		overlaps, err := q.Exists(ctx)
		if err != nil {
			return err
		}
		if overlaps {
			return errors.New("a reconciliation period already overlaps these dates")
		}

		p := models.ReconciliationPeriod{
			FamilyID: familyID,
			BranchID: branchID,
			StartsAt: startDate,
			EndsAt:   endDate,
			Status:   enums.ReconciliationPeriodStatusOpen,
		}
		if err := model.Create(ctx, &p); err != nil {
			return err
		}
		created = &p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// ClosePeriod snapshots ledger and bank balances and marks an open or reopened period closed.
func ClosePeriod(ctx context.Context, period *models.ReconciliationPeriod, actor *models.User) (*models.ReconciliationPeriod, error) {
	var closed *models.ReconciliationPeriod
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", period.FamilyID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		locked, err := model.Query[models.ReconciliationPeriod]().WhereEq("id", period.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status != enums.ReconciliationPeriodStatusOpen && locked.Status != enums.ReconciliationPeriodStatusReopened {
			return errors.New("only an open or reopened reconciliation period can be closed")
		}

		familyID := locked.FamilyID
		startsAt := locked.StartsAt.String()
		endsAt := locked.EndsAt.String()

		paymentsBefore, err := sumEffectivePaymentsBefore(ctx, familyID, startsAt)
		if err != nil {
			return err
		}
		adjustmentsBefore, err := sumEffectiveAdjustmentsBefore(ctx, familyID, startsAt)
		if err != nil {
			return err
		}
		expensesBefore, err := sumEffectiveExpensesBefore(ctx, familyID, startsAt)
		if err != nil {
			return err
		}
		opening := paymentsBefore + adjustmentsBefore - expensesBefore

		payments, err := sumEffectivePaymentsBetween(ctx, familyID, startsAt, endsAt)
		if err != nil {
			return err
		}
		adjustments, err := sumEffectiveAdjustmentsBetween(ctx, familyID, startsAt, endsAt)
		if err != nil {
			return err
		}
		expenses, err := sumEffectiveExpensesBetween(ctx, familyID, startsAt, endsAt)
		if err != nil {
			return err
		}
		ledgerNet := payments + adjustments - expenses

		bankCredits, err := sumBankTransactionsBetween(ctx, familyID, enums.BankTransactionDirectionCredit, startsAt, endsAt)
		if err != nil {
			return err
		}
		bankDebits, err := sumBankTransactionsBetween(ctx, familyID, enums.BankTransactionDirectionDebit, startsAt, endsAt)
		if err != nil {
			return err
		}
		bankNet := bankCredits - bankDebits
		closing := opening + ledgerNet
		variance := bankNet - ledgerNet
		now := date.Now(ctx).UTC()
		actorID := actor.ID

		locked.Status = enums.ReconciliationPeriodStatusClosed
		locked.OpeningBalance = &opening
		locked.ClosingBalance = &closing
		locked.BankNet = &bankNet
		locked.LedgerNet = &ledgerNet
		locked.Variance = &variance
		locked.ClosedAt = &now
		locked.ClosedBy = &actorID

		if _, err := model.Query[models.ReconciliationPeriod]().WhereEq("id", locked.ID).Update(ctx, db.Values{
			"status":          locked.Status,
			"opening_balance": opening,
			"closing_balance": closing,
			"bank_net":        bankNet,
			"ledger_net":      ledgerNet,
			"variance":        variance,
			"closed_at":       now,
			"closed_by":       actorID,
			"updated_at":      now,
		}); err != nil {
			return err
		}

		fid := familyID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.period.closed",
			AuditableType: "reconciliation_period",
			AuditableID:   locked.ID,
			After: map[string]any{
				"starts_at":       startsAt,
				"ends_at":         endsAt,
				"opening_balance": opening,
				"closing_balance": closing,
				"bank_net":        bankNet,
				"ledger_net":      ledgerNet,
				"variance":        variance,
			},
		}); err != nil {
			return err
		}

		closed = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return closed, nil
}

// ReopenPeriod reopens a closed period with a mandatory reason and audit snapshot.
func ReopenPeriod(ctx context.Context, period *models.ReconciliationPeriod, actor *models.User, reason string) (*models.ReconciliationPeriod, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("a reopening reason is required")
	}

	var reopened *models.ReconciliationPeriod
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.ReconciliationPeriod]().WhereEq("id", period.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status != enums.ReconciliationPeriodStatusClosed {
			return errors.New("only a closed reconciliation period can be reopened")
		}

		snapshot := map[string]any{
			"opening_balance": locked.OpeningBalance,
			"closing_balance": locked.ClosingBalance,
			"bank_net":        locked.BankNet,
			"ledger_net":      locked.LedgerNet,
			"variance":        locked.Variance,
			"closed_at":       locked.ClosedAt,
		}
		now := date.Now(ctx).UTC()
		actorID := actor.ID

		if err := model.Update(ctx, &locked, db.Values{
			"status":        enums.ReconciliationPeriodStatusReopened,
			"reopened_at":   now,
			"reopened_by":   actorID,
			"reopen_reason": reason,
			"updated_at":    now,
		}); err != nil {
			return err
		}

		after := map[string]any{
			"opening_balance": locked.OpeningBalance,
			"closing_balance": locked.ClosingBalance,
			"bank_net":        locked.BankNet,
			"ledger_net":      locked.LedgerNet,
			"variance":        locked.Variance,
			"closed_at":       locked.ClosedAt,
			"reopened_at":     now.Format(time.RFC3339),
			"reopen_reason":   reason,
		}
		fid := locked.FamilyID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.period.reopened",
			AuditableType: "reconciliation_period",
			AuditableID:   locked.ID,
			Before:        snapshot,
			After:         after,
		}); err != nil {
			return err
		}

		reopened = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reopened, nil
}

func sumEffectivePaymentsBefore(ctx context.Context, familyID int64, beforeDate string) (int64, error) {
	return db.Table("payments").
		WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ?)", familyID).
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		Where("paid_at", "<", beforeDate).
		Sum[int64](ctx, "amount")
}

func sumEffectivePaymentsBetween(ctx context.Context, familyID int64, startsAt, endsAt string) (int64, error) {
	return db.Table("payments").
		WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ?)", familyID).
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		Where("paid_at", ">=", startsAt).
		Where("paid_at", "<=", endsAt).
		Sum[int64](ctx, "amount")
}

func sumEffectiveAdjustmentsBefore(ctx context.Context, familyID int64, beforeDate string) (int64, error) {
	return db.Table("fund_adjustments").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment).
		Where("recorded_at", "<", beforeDate).
		Sum[int64](ctx, "amount")
}

func sumEffectiveAdjustmentsBetween(ctx context.Context, familyID int64, startsAt, endsAt string) (int64, error) {
	return db.Table("fund_adjustments").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment).
		Where("recorded_at", ">=", startsAt).
		Where("recorded_at", "<=", endsAt).
		Sum[int64](ctx, "amount")
}

func sumEffectiveExpensesBefore(ctx context.Context, familyID int64, beforeDate string) (int64, error) {
	return db.Table("expenses").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
		Where("spent_at", "<", beforeDate).
		Sum[int64](ctx, "amount")
}

func sumEffectiveExpensesBetween(ctx context.Context, familyID int64, startsAt, endsAt string) (int64, error) {
	return db.Table("expenses").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
		Where("spent_at", ">=", startsAt).
		Where("spent_at", "<=", endsAt).
		Sum[int64](ctx, "amount")
}

func sumBankTransactionsBetween(ctx context.Context, familyID int64, direction enums.BankTransactionDirection, startsAt, endsAt string) (int64, error) {
	return db.Table("bank_transactions").
		WhereEq("family_id", familyID).
		WhereEq("direction", direction).
		Where("status", "!=", enums.ReconciliationStatusIgnored).
		Where("transacted_at", ">=", startsAt).
		Where("transacted_at", "<=", endsAt).
		Sum[int64](ctx, "amount")
}
