package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/jobs"
	"app/models"
)

type PurgeArchivedFamilies struct{}

func (*PurgeArchivedFamilies) Name() string { return "families:purge-archived" }
func (*PurgeArchivedFamilies) Description() string {
	return "Dispatch idempotent purge jobs for expired archived families not on legal hold"
}

func (*PurgeArchivedFamilies) Run(ctx context.Context, c *console.Console) error {
	families, err := model.Query[models.Family]().
		WhereNotNull("archived_at").
		WhereNull("legal_hold_at").
		Where("purge_after", "<=", date.Now(ctx).UTC()).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}

	count := 0
	for _, f := range families {
		if _, err := queue.Dispatch(ctx, jobs.PurgeArchivedFamily{FamilyID: f.ID}); err != nil {
			return err
		}
		count++
	}
	c.Infof("Dispatched %d family purge job(s).", count)
	return nil
}
