package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createUsersTable(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.String("whatsapp_phone").Nullable().Index()
		table.Timestamp("whatsapp_verified_at").Nullable()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.Timestamp("must_change_password_at").Nullable()
		table.Text("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
		table.String("role").Default("member").Index()
		table.Boolean("is_super_admin").Default(false)
		table.String("category").Nullable().Index()
		table.RememberToken()
		table.Timestamp("archived_at").Nullable().Index()
		table.String("paystack_customer_code").Nullable().Index()
		table.BigInteger("last_seen_changelog_release_id").Unsigned().Nullable().Comment("GitHub release ID from the external GitHub Releases API; intentionally no local foreign key.")
		table.Timestamps()
	})
}

func createPasswordResetTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "password_reset_tokens", func(table *schema.Blueprint) {
		table.String("email").Primary()
		table.String("token")
		table.Timestamp("created_at").Nullable()
	})
}

func createPasskeysTable(ctx context.Context) error {
	return schema.Create(ctx, "passkeys", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("credential_id").Unique()
		table.JSON("credential")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
	})
}

func createNotificationsTable(ctx context.Context) error {
	return schema.Create(ctx, "notifications", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("type")
		table.Morphs("notifiable")
		table.Text("data")
		table.Timestamp("read_at").Nullable()
		table.Timestamps()
	})
}

func createPushSubscriptionsTable(ctx context.Context) error {
	return schema.Create(ctx, "push_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.Morphs("subscribable")
		table.String("endpoint").Length(500).Unique()
		table.String("public_key").Nullable()
		table.String("auth_token").Nullable()
		table.String("content_encoding").Nullable()
		table.Timestamps()
	})
}
