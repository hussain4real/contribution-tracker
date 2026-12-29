package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWhatsappTransactionGrantsTable(ctx context.Context) error {
	return schema.Create(ctx, "whatsapp_transaction_grants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("link_id").References("whatsapp_assistant_links").CascadeOnDelete()
		table.ForeignID("membership_id").References("family_members").CascadeOnDelete()
		table.Timestamp("enabled_at")
		table.Unique("link_id", "membership_id")
	})
}
