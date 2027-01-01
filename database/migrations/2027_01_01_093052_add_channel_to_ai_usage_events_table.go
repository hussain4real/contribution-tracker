package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addChannelToAiUsageEventsTable(ctx context.Context) error {
	return schema.Alter(ctx, "ai_usage_events", func(table *schema.Blueprint) {
		// Old events did not record an origin. A user can use both channels.
		table.String("channel").Length(20).Default("unknown")
		table.Index("channel", "occurred_at")
	})
}
