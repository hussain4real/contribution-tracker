package jobs

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/models"
)

type PurgeArchivedFamily struct {
	FamilyID int64
}

func (j PurgeArchivedFamily) JobOptions() queue.Options {
	return queue.Options{
		Tries:     3,
		UniqueFor: time.Hour,
	}
}

func (j PurgeArchivedFamily) UniqueID() string {
	return itoa(j.FamilyID)
}

func (j PurgeArchivedFamily) Handle(ctx context.Context) error {
	family, err := model.Find[models.Family](ctx, j.FamilyID)
	if err != nil || !family.IsArchived() || family.IsOnLegalHold() {
		return nil
	}
	now := date.Now(ctx).UTC()
	if family.PurgeAfter != nil && family.PurgeAfter.After(now) {
		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().WhereEq("id", j.FamilyID).LockForUpdate().First(ctx)
		if err != nil || !locked.IsArchived() || locked.IsOnLegalHold() {
			return nil
		}
		if locked.PurgeAfter != nil && locked.PurgeAfter.After(date.Now(ctx).UTC()) {
			return nil
		}

		disk := storage.Use("local")
		_ = disk.DeleteDirectory(ctx, "expense-documents/"+itoa(locked.ID))
		_ = disk.DeleteDirectory(ctx, "reports/"+itoa(locked.ID))
		_ = disk.DeleteDirectory(ctx, "reconciliation/"+itoa(locked.ID))

		contribIDs, _ := db.Table("contributions").WhereEq("family_id", locked.ID).Pluck[any](ctx, "id")
		if len(contribIDs) > 0 {
			_, _ = db.Table("payments").WhereIn("contribution_id", contribIDs).Delete(ctx)
		}
		for _, table := range []string{
			"financial_reversals",
			"provider_settlement_groups",
			"payment_batches",
			"expenses",
			"expense_requests",
			"expense_templates",
			"expense_budgets",
			"expense_categories",
		} {
			_, _ = db.Table(table).WhereEq("family_id", locked.ID).Delete(ctx)
		}

		membershipIDs, err := db.Table("family_members").WhereEq("family_id", locked.ID).Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}
		if len(membershipIDs) > 0 {
			owners := make([]any, 0, len(membershipIDs))
			for _, mid := range membershipIDs {
				owners = append(owners, "family_membership:"+itoa(mid))
			}
			convIDs, err := db.Table("agent_conversations").WhereIn("user_id", owners).Pluck[any](ctx, "id")
			if err != nil {
				return err
			}
			if len(convIDs) > 0 {
				if _, err := db.Table("agent_conversation_messages").WhereIn("conversation_id", convIDs).Delete(ctx); err != nil {
					return err
				}
				if _, err := db.Table("agent_conversations").WhereIn("id", convIDs).Delete(ctx); err != nil {
					return err
				}
			}
		}

		_, _ = db.Table("users").WhereEq("family_id", locked.ID).Update(ctx, db.Values{"family_id": nil})
		_, _ = db.Table("users").WhereEq("current_family_id", locked.ID).Update(ctx, db.Values{"current_family_id": nil})
		_, err = db.Table("families").WhereEq("id", locked.ID).Delete(ctx)
		return err
	})
}
