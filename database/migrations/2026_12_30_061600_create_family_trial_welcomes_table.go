package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createFamilyTrialWelcomesTable(ctx context.Context) error {
	return schema.Create(ctx, "family_trial_welcomes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("user_id").References("users").CascadeOnDelete()
		table.Timestamp("trial_started_at")
		table.String("status")
		table.Timestamp("accepted_at").Nullable()
		table.Timestamps()
		table.Unique("family_id", "user_id")
	})
}
