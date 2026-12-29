package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWhatsappAssistantDisconnectsTable(ctx context.Context) error {
	return schema.Create(ctx, "whatsapp_assistant_disconnects", func(table *schema.Blueprint) {
		table.Char("phone_hash").Length(64).Primary()
		table.BigInteger("private_through")
	})
}
