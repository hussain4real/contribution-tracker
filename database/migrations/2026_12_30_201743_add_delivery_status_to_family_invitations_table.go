package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDeliveryStatusToFamilyInvitationsTable(ctx context.Context) error {
	return schema.Alter(ctx, "family_invitations", func(table *schema.Blueprint) {
		table.String("delivery_status").Nullable()
	})
}
