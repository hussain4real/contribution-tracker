package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createContributionsTable(ctx context.Context) error {
	return schema.Create(ctx, "contributions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.ForeignID("family_category_id").Nullable().References("family_categories").NullOnDelete()
		table.String("category_name").Nullable()
		table.String("category_slug").Nullable()
		table.Integer("category_amount").Nullable()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.SmallInteger("year")
		table.TinyInteger("month")
		table.Integer("expected_amount")
		table.Date("due_date").Nullable()
		table.Timestamp("reminder_sent_at").Nullable()
		table.Timestamp("follow_up_sent_at").Nullable()
		table.Timestamps()

		table.Unique("family_id", "user_id", "year", "month").Name("contributions_family_user_period_unique")
		table.Index("year", "month")
		table.Index("family_id", "year", "month")
		table.Index("family_id", "branch_id")
		table.Index("year", "month", "reminder_sent_at").Name("contributions_month_reminder_sent_at_index")
		table.Index("year", "month", "follow_up_sent_at").Name("contributions_month_follow_up_sent_at_index")
		table.Index("family_id", "family_category_id", "year", "month").Name("contributions_category_period_index")
	})
}

func createPaymentBatchesTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_batches", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().RestrictOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.ForeignID("family_membership_id").Nullable().References("family_members").NullOnDelete()
		table.String("member_name")
		table.Integer("total_amount")
		table.Date("paid_at")
		table.String("method")
		table.String("source")
		table.String("reference").Nullable()
		table.ForeignID("recorded_by").Nullable().References("users").NullOnDelete()
		table.Text("notes").Nullable()
		table.BigInteger("receipt_number").Unsigned()
		table.String("idempotency_key").Length(128)
		table.Timestamps()

		table.Unique("family_id", "receipt_number")
		table.Unique("family_id", "idempotency_key")
		table.Index("family_id", "branch_id")
		table.Index("family_id", "paid_at")
		table.Index("family_id", "family_membership_id", "paid_at").Name("payment_batches_member_date_index")
		table.Index("family_id", "source", "reference")
	})
}

func createPaymentsTable(ctx context.Context) error {
	return schema.Create(ctx, "payments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("contribution_id").Constrained().CascadeOnDelete()
		table.ForeignID("payment_batch_id").Nullable().References("payment_batches").RestrictOnDelete()
		table.Integer("amount")
		table.Date("paid_at")
		table.ForeignID("recorded_by").Nullable().References("users").NullOnDelete()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("contribution_id")
		table.Index("paid_at")
	})
}

func createPaymentReceiptDeliveriesTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_receipt_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("payment_batch_id").Constrained().CascadeOnDelete()
		table.String("channel").Length(20)
		table.String("status").Length(20)
		table.String("provider_message_id").Nullable().Index()
		table.Timestamp("attempted_at").Nullable()
		table.Timestamp("accepted_at").Nullable()
		table.Timestamp("failed_at").Nullable()
		table.Timestamps()

		table.Unique("payment_batch_id", "channel")
	})
}

func createContributionReminderDeliveriesTable(ctx context.Context) error {
	return schema.Create(ctx, "contribution_reminder_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("contribution_id").Constrained().CascadeOnDelete()
		table.String("reminder_type").Length(20)
		table.String("channel").Length(20)
		table.String("status").Length(20)
		table.String("provider_message_id").Nullable().Index()
		table.Timestamp("attempted_at").Nullable()
		table.Timestamp("accepted_at").Nullable()
		table.Timestamp("failed_at").Nullable()
		table.Timestamps()

		table.Index("contribution_id", "created_at").Name("reminder_deliveries_contribution_created_idx")
	})
}

func createFundAdjustmentsTable(ctx context.Context) error {
	return schema.Create(ctx, "fund_adjustments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.Integer("amount")
		table.Text("description")
		table.Date("recorded_at")
		table.ForeignID("recorded_by").Nullable().References("users").NullOnDelete()
		table.UUID("idempotency_key").Nullable()
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
		table.Index("recorded_at")
		table.Index("family_id", "recorded_at")
		table.Index("family_id", "branch_id")
	})
}

func createFinancialReversalsTable(ctx context.Context) error {
	return schema.Create(ctx, "financial_reversals", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().RestrictOnDelete()
		table.String("reversible_type")
		table.BigInteger("reversible_id").Unsigned()
		table.String("replacement_type").Nullable()
		table.BigInteger("replacement_id").Unsigned().Nullable()
		table.Text("reason")
		table.ForeignID("reversed_by").Nullable().References("users").NullOnDelete()
		table.UUID("request_id")
		table.Timestamp("created_at").UseCurrent()

		table.Unique("reversible_type", "reversible_id")
		table.Index("family_id", "request_id")
		table.Index("family_id", "created_at")
		table.Index("replacement_type", "replacement_id")
	})
}

func createAuditEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "audit_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
		table.String("action")
		table.String("auditable_type")
		table.BigInteger("auditable_id").Unsigned()
		table.UUID("request_id")
		table.JSON("before").Nullable()
		table.JSON("after").Nullable()
		table.JSON("metadata").Nullable()
		table.Timestamp("created_at").UseCurrent()

		table.Index("family_id", "action", "created_at")
		table.Index("auditable_type", "auditable_id")
		table.Index("request_id")
	})
}
