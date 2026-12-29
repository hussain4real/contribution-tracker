package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPendingAssistantReplyToWhatsappMessagesTable(ctx context.Context) error {
	return schema.Alter(ctx, "whatsapp_messages", func(table *schema.Blueprint) {
		table.Text("pending_assistant_reply").Nullable()
	})
}
