package migrations

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func makeWhatsappAssistantLinksPermanent(ctx context.Context) error {
	if err := schema.Alter(ctx, "whatsapp_assistant_links", func(table *schema.Blueprint) {
		table.Timestamp("expires_at").Nullable().Change()
	}); err != nil {
		return err
	}

	// Keep expired chats private without restoring their access. Pending codes retain their deadlines.
	if _, err := db.Table("whatsapp_assistant_links").WhereNotNull("linked_at").
		WhereLe("expires_at", date.Now(ctx).UTC()).Update(ctx, db.Values{"linked_at": nil, "code_hash": nil}); err != nil {
		return err
	}
	_, err := db.Table("whatsapp_assistant_links").WhereNotNull("linked_at").
		Update(ctx, db.Values{"expires_at": nil, "code_hash": nil})
	return err
}
