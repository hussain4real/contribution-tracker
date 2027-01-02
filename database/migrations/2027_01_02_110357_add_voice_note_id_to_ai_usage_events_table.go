package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addVoiceNoteIDToAiUsageEventsTable(ctx context.Context) error {
	return schema.Alter(ctx, "ai_usage_events", func(table *schema.Blueprint) {
		table.String("voice_note_id").Length(64).Nullable().Index()
	})
}
