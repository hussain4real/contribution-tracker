package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPendingTransactionToWhatsappAssistantLinksTable(ctx context.Context) error {
	return schema.Alter(ctx, "whatsapp_assistant_links", func(table *schema.Blueprint) {
		table.Text("pending_transaction").Nullable()
		table.Timestamp("transaction_expires_at").Nullable().Index()
	})
}
