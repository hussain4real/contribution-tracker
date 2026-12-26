package reconciliation

import (
	"context"
	"errors"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"strings"

	"app/audit"
	"app/enums"
	"app/models"
)

// UpdateTransactionStatus transitions a bank transaction's reconciliation status with period and link checks.
func UpdateTransactionStatus(ctx context.Context, tx *models.BankTransaction, status enums.ReconciliationStatus, actor *models.User, reason *string) (*models.BankTransaction, error) {
	var updated *models.BankTransaction
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.BankTransaction]().WhereEq("id", tx.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if err := EnsureDateIsWritable(ctx, locked.FamilyID, locked.TransactedAt); err != nil {
			return err
		}

		if status != enums.ReconciliationStatusMatched {
			hasLinks, err := model.Query[models.ReconciliationLink]().WhereEq("bank_transaction_id", locked.ID).Exists(ctx)
			if err != nil {
				return err
			}
			if hasLinks {
				return errors.New("remove existing links before changing this transaction status")
			}
		}

		before := map[string]any{
			"status":          string(locked.Status),
			"ignored_reason":  locked.IgnoredReason,
			"disputed_reason": locked.DisputedReason,
		}

		var ignoredReason, disputedReason *string
		if reason != nil {
			trimmed := strings.TrimSpace(*reason)
			if status == enums.ReconciliationStatusIgnored {
				ignoredReason = &trimmed
			} else if status == enums.ReconciliationStatusDisputed {
				disputedReason = &trimmed
			}
		}

		if err := model.Update(ctx, &locked, db.Values{
			"status":          status,
			"ignored_reason":  ignoredReason,
			"disputed_reason": disputedReason,
			"updated_at":      date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}

		fid := locked.FamilyID
		actorID := actor.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "reconciliation.transaction.status_changed",
			AuditableType: "bank_transaction",
			AuditableID:   locked.ID,
			Before:        before,
			After: map[string]any{
				"status": string(status),
				"reason": reason,
			},
		}); err != nil {
			return err
		}

		updated = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
