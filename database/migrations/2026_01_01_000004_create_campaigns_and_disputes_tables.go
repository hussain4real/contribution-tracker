package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCampaignsTable(ctx context.Context) error {
	return schema.Create(ctx, "campaigns", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.String("name")
		table.Text("description").Nullable()
		table.String("status").Default("draft")
		table.String("schedule_type").Default("one_time")
		table.BigInteger("target_amount").Unsigned().Nullable()
		table.BigInteger("amount_per_obligation").Unsigned()
		table.SmallInteger("installment_count").Unsigned().Default(1)
		table.String("installment_interval").Nullable()
		table.Date("starts_on")
		table.Date("due_date")
		table.String("assignment_scope").Default("all_members")
		table.JSON("assignment_config").Nullable()
		table.Timestamp("activated_at").Nullable()
		table.Timestamp("closed_at").Nullable()
		table.Timestamp("cancelled_at").Nullable()
		table.Text("cancellation_reason").Nullable()
		table.String("idempotency_key").Length(64)
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
		table.Index("family_id", "status")
		table.Index("family_id", "branch_id")
	})
}

func createCampaignObligationsTable(ctx context.Context) error {
	return schema.Create(ctx, "campaign_obligations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("campaign_id").References("campaigns").CascadeOnDelete()
		table.SmallInteger("installment_number").Unsigned().Default(1)
		table.ForeignID("family_membership_id").Nullable().References("family_members").NullOnDelete()
		table.ForeignID("household_id").Nullable().References("households").NullOnDelete()
		table.String("subject_type")
		table.String("subject_name")
		table.BigInteger("expected_amount").Unsigned()
		table.Date("due_date")
		table.String("materialization_key")
		table.Timestamps()

		table.Unique("campaign_id", "materialization_key")
		table.Index("family_id", "campaign_id", "due_date")
		table.Index("family_id", "family_membership_id")
		table.Index("family_id", "household_id")
	})
}

func createCampaignObligationWaiversTable(ctx context.Context) error {
	return schema.Create(ctx, "campaign_obligation_waivers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("campaign_obligation_id").References("campaign_obligations").CascadeOnDelete()
		table.BigInteger("amount").Unsigned()
		table.Text("reason")
		table.ForeignID("waived_by").Nullable().References("users").NullOnDelete()
		table.UUID("request_id")
		table.Timestamps()

		table.Index("family_id", "campaign_obligation_id")
	})
}

func createCampaignPaymentAllocationsTable(ctx context.Context) error {
	return schema.Create(ctx, "campaign_payment_allocations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("campaign_id").References("campaigns").CascadeOnDelete()
		table.ForeignID("campaign_obligation_id").References("campaign_obligations").CascadeOnDelete()
		table.ForeignID("payment_batch_id").References("payment_batches").CascadeOnDelete()
		table.BigInteger("amount").Unsigned()
		table.Date("paid_at")
		table.ForeignID("recorded_by").Nullable().References("users").NullOnDelete()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("family_id", "campaign_id", "paid_at")
		table.Index("payment_batch_id")
	})
}

func createPaymentProofsTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_proofs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.ForeignID("submitted_by").References("users").CascadeOnDelete()
		table.String("target_type").Default("contribution")
		table.ForeignID("campaign_obligation_id").Nullable().References("campaign_obligations").NullOnDelete()
		table.BigInteger("amount").Unsigned()
		table.Date("paid_at")
		table.String("method")
		table.String("reference").Nullable()
		table.Text("notes").Nullable()
		table.String("disk").Default("local")
		table.String("path")
		table.String("filename")
		table.String("mime_type")
		table.BigInteger("size").Unsigned()
		table.String("sha256").Length(64)
		table.String("idempotency_key").Length(64)
		table.Boolean("ready").Default(false)
		table.String("status").Default("pending")
		table.ForeignID("reviewed_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("reviewed_at").Nullable()
		table.Text("rejection_reason").Nullable()
		table.ForeignID("payment_batch_id").Nullable().References("payment_batches").NullOnDelete()
		table.Timestamps()

		table.Index("family_id", "status", "created_at")
		table.Unique("family_id", "idempotency_key")
	})
}

func createPaymentDisputesTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_disputes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.ForeignID("opened_by").References("users").CascadeOnDelete()
		table.String("disputable_type")
		table.BigInteger("disputable_id").Unsigned()
		table.String("subject").Length(160)
		table.Text("description")
		table.String("status").Default("open")
		table.Text("resolution_note").Nullable()
		table.ForeignID("resolved_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("resolved_at").Nullable()
		table.Timestamps()

		table.Index("family_id", "status", "created_at")
		table.Index("family_id", "opened_by")
	})
}

func createPaymentDisputeMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_dispute_messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("payment_dispute_id").References("payment_disputes").CascadeOnDelete()
		table.ForeignID("family_id").References("families").CascadeOnDelete()
		table.ForeignID("author_id").References("users").CascadeOnDelete()
		table.Text("body")
		table.Timestamps()

		table.Index("payment_dispute_id", "created_at")
	})
}
