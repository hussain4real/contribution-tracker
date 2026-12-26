package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createExpenseCategoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_categories", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().RestrictOnDelete()
		table.String("name").Length(80)
		table.Timestamps()

		table.Unique("family_id", "name")
	})
}

func createExpenseBudgetsTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_budgets", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().RestrictOnDelete()
		table.ForeignID("expense_category_id").Constrained().RestrictOnDelete()
		table.Date("month")
		table.BigInteger("amount").Unsigned()
		table.Timestamps()

		table.Unique("family_id", "expense_category_id", "month")
	})
}

func createExpenseTemplatesTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_templates", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().RestrictOnDelete()
		table.ForeignID("expense_category_id").Nullable().Constrained().RestrictOnDelete()
		table.BigInteger("amount").Unsigned()
		table.Text("description")
		table.TinyInteger("day_of_month").Unsigned()
		table.Date("next_run_on").Nullable()
		table.UUID("idempotency_key")
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
		table.Index("next_run_on", "family_id")
		table.Index("expense_category_id")
	})
}

func createExpenseRequestsTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_requests", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("requested_by").Nullable().References("users").NullOnDelete()
		table.ForeignID("expense_category_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("expense_template_id").Nullable().Constrained().RestrictOnDelete()
		table.Date("template_month").Nullable()
		table.BigInteger("amount").Unsigned()
		table.Text("description")
		table.Date("spent_at")
		table.String("status").Default("submitted")
		table.SmallInteger("required_approvals").Unsigned()
		table.UUID("idempotency_key")
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
		table.Unique("expense_template_id", "template_month")
		table.Index("family_id", "status", "id")
		table.Index("family_id", "spent_at", "expense_category_id")
	})
}

func createExpensesTable(ctx context.Context) error {
	return schema.Create(ctx, "expenses", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.ForeignID("expense_request_id").Nullable().Unique().Constrained().RestrictOnDelete()
		table.ForeignID("expense_category_id").Nullable().Constrained().RestrictOnDelete()
		table.Integer("amount")
		table.Text("description")
		table.Date("spent_at")
		table.ForeignID("recorded_by").Nullable().References("users").NullOnDelete()
		table.UUID("idempotency_key").Nullable()
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
		table.Index("spent_at")
		table.Index("family_id", "spent_at")
		table.Index("family_id", "spent_at", "expense_category_id")
		table.Index("family_id", "branch_id")
	})
}

func createExpenseApprovalsTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_approvals", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("expense_request_id").Constrained().CascadeOnDelete()
		// Preserve the distinct historical approver identity after account deletion.
		table.BigInteger("user_id").Unsigned()
		table.String("decision")
		table.Text("reason").Nullable()
		table.Timestamps()

		table.Unique("expense_request_id", "user_id")
	})
}

func createExpenseDocumentsTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_documents", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("expense_request_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("expense_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("uploaded_by").Nullable().References("users").NullOnDelete()
		table.UUID("idempotency_key")
		table.String("disk")
		table.String("path").Unique()
		table.String("filename")
		table.String("mime_type")
		table.BigInteger("size").Unsigned()
		table.String("sha256").Length(64)
		table.Boolean("ready").Default(false)
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
	})
}
