package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPaystackTransactionsTable(ctx context.Context) error {
	return schema.Create(ctx, "paystack_transactions", func(table *schema.Blueprint) {
		table.ID()
		table.String("reference").Unique()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("type")
		table.BigInteger("amount").Unsigned()
		table.String("status").Default("pending")
		table.ForeignID("payment_batch_id").Nullable().Unique().References("payment_batches").NullOnDelete()
		table.ForeignID("fee_expense_id").Nullable().Unique().References("expenses").NullOnDelete()
		table.Timestamp("verified_at").Nullable()
		table.Timestamp("allocated_at").Nullable()
		table.Timestamp("failed_at").Nullable()
		table.String("failure_reason").Nullable()
		table.JSON("paystack_response").Nullable()
		table.JSON("metadata").Nullable()
		table.BigInteger("gross_amount_kobo").Unsigned().Nullable()
		table.BigInteger("estimated_fee_kobo").Unsigned().Nullable()
		table.BigInteger("actual_fee_kobo").Unsigned().Nullable()
		table.BigInteger("settled_amount_kobo").Unsigned().Nullable()
		table.String("fee_policy").Default("payer_pays")
		table.Timestamps()

		table.Index("type", "status")
		table.Index("family_id", "status", "created_at")
	})
}

func createPaystackAuthorizationsTable(ctx context.Context) error {
	return schema.Create(ctx, "paystack_authorizations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.ForeignID("user_id").References("users").CascadeOnDelete()
		table.Text("authorization_code_encrypted")
		table.String("authorization_email")
		table.String("signature").Nullable()
		table.String("card_type").Nullable()
		table.String("last4").Length(4).Nullable()
		table.String("exp_month").Length(2).Nullable()
		table.String("exp_year").Length(4).Nullable()
		table.String("bank").Nullable()
		table.String("channel").Default("card")
		table.Boolean("reusable").Default(true)
		table.Timestamp("revoked_at").Nullable()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Index("family_membership_id", "revoked_at")
		table.Index("family_membership_id", "signature")
	})
}

func createAutopayMandatesTable(ctx context.Context) error {
	return schema.Create(ctx, "autopay_mandates", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.ForeignID("user_id").References("users").CascadeOnDelete()
		table.ForeignID("paystack_authorization_id").References("paystack_authorizations").CascadeOnDelete()
		table.String("status").Default("active")
		table.String("amount_policy").Default("monthly_due")
		table.BigInteger("fixed_amount").Unsigned().Nullable()
		table.BigInteger("max_charge_amount").Unsigned()
		table.TinyInteger("charge_day_of_month").Unsigned().Default(1)
		table.Timestamp("next_attempt_at").Nullable()
		table.SmallInteger("consecutive_failures").Unsigned().Default(0)
		table.String("consent_version").Default("v1")
		table.Timestamp("consented_at")
		table.String("consent_ip").Length(45).Nullable()
		table.String("consent_user_agent").Length(512).Nullable()
		table.Timestamp("paused_at").Nullable()
		table.Timestamp("cancelled_at").Nullable()
		table.Timestamps()

		table.Index("status", "next_attempt_at")
		table.Index("family_membership_id", "status")
	})
}

func createAutopayConsentEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "autopay_consent_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("autopay_mandate_id").References("autopay_mandates").CascadeOnDelete()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
		table.String("event_type")
		table.JSON("metadata").Nullable()
		table.String("ip_address").Length(45).Nullable()
		table.String("user_agent").Length(512).Nullable()
		table.Timestamps()

		table.Index("autopay_mandate_id", "created_at")
	})
}

func createAutopayAttemptsTable(ctx context.Context) error {
	return schema.Create(ctx, "autopay_attempts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("autopay_mandate_id").References("autopay_mandates").CascadeOnDelete()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.String("billing_period").Length(7)
		table.TinyInteger("attempt_number").Unsigned()
		table.String("reference").Unique()
		table.BigInteger("amount").Unsigned()
		table.BigInteger("gross_amount_kobo").Unsigned()
		table.String("status").Default("queued")
		table.ForeignID("paystack_transaction_id").Nullable().References("paystack_transactions").NullOnDelete()
		table.String("provider_status").Nullable()
		table.String("challenge_url").Length(1024).Nullable()
		table.String("failure_reason").Length(500).Nullable()
		table.Timestamp("attempted_at").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.Timestamps()

		table.Index("autopay_mandate_id", "billing_period")
	})
}
