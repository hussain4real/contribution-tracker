package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWhatsappAssistantLinksTable(ctx context.Context) error {
	return schema.Create(ctx, "whatsapp_assistant_links", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Unique("user_id")
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("phone").Length(15).Index()
		table.Timestamp("verified_at")
		table.String("code_hash").Nullable()
		table.Integer("attempts").Default(0)
		table.Timestamp("linked_at").Nullable()
		table.Timestamp("expires_at")
		table.Timestamps()
	})
}
