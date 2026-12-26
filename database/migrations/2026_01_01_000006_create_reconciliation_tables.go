package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createReconciliationImportsTable(ctx context.Context) error {
	return schema.Create(ctx, "reconciliation_imports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("uploaded_by").Nullable().References("users").NullOnDelete()
		table.String("disk").Default("local")
		table.String("path")
		table.String("original_name")
		table.String("mime_type").Length(100)
		table.BigInteger("size").Unsigned()
		table.Char("file_fingerprint").Length(64)
		table.String("delimiter").Length(1).Default(",")
		table.JSON("headers")
		table.JSON("preview_rows")
		table.JSON("mapping").Nullable()
		table.String("status").Default("previewed")
		table.Integer("row_count").Unsigned().Default(0)
		table.Integer("imported_count").Unsigned().Default(0)
		table.Integer("duplicate_count").Unsigned().Default(0)
		table.Timestamp("imported_at").Nullable()
		table.Timestamp("failed_at").Nullable()
		table.Text("error").Nullable()
		table.Timestamps()

		table.Unique("family_id", "file_fingerprint")
		table.Index("family_id", "status", "created_at")
	})
}

func createBankTransactionsTable(ctx context.Context) error {
	return schema.Create(ctx, "bank_transactions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("reconciliation_import_id").Constrained().CascadeOnDelete()
		table.Integer("row_number").Unsigned()
		table.String("direction")
		table.Date("transacted_at")
		table.BigInteger("amount").Unsigned()
		table.String("reference").Nullable()
		table.Text("description").Nullable()
		table.String("source_account").Nullable()
		table.JSON("raw_data")
		table.Char("row_fingerprint").Length(64)
		table.String("status").Default("unmatched")
		table.Text("ignored_reason").Nullable()
		table.Text("disputed_reason").Nullable()
		table.Timestamps()

		table.Unique("family_id", "row_fingerprint")
		table.Index("family_id", "status", "transacted_at")
		table.Index("family_id", "direction", "amount")
		table.Index("family_id", "reference")
	})
}

func createReconciliationLinksTable(ctx context.Context) error {
	return schema.Create(ctx, "reconciliation_links", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("bank_transaction_id").Constrained().CascadeOnDelete()
		table.String("reconcilable_type")
		table.BigInteger("reconcilable_id").Unsigned()
		table.BigInteger("amount").Unsigned()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Unique("bank_transaction_id", "reconcilable_type", "reconcilable_id").Name("reconciliation_links_target_unique")
		table.Index("family_id", "reconcilable_type", "reconcilable_id").Name("reconciliation_links_family_target_index")
	})
}

func createReconciliationPeriodsTable(ctx context.Context) error {
	return schema.Create(ctx, "reconciliation_periods", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.Date("starts_at")
		table.Date("ends_at")
		table.String("status").Default("open")
		table.BigInteger("opening_balance").Nullable()
		table.BigInteger("closing_balance").Nullable()
		table.BigInteger("bank_net").Nullable()
		table.BigInteger("ledger_net").Nullable()
		table.BigInteger("variance").Nullable()
		table.Timestamp("closed_at").Nullable()
		table.ForeignID("closed_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("reopened_at").Nullable()
		table.ForeignID("reopened_by").Nullable().References("users").NullOnDelete()
		table.Text("reopen_reason").Nullable()
		table.Timestamps()

		table.Index("family_id", "status", "starts_at", "ends_at")
		table.Index("family_id", "branch_id")
	})
}

func createProviderSettlementGroupsTable(ctx context.Context) error {
	return schema.Create(ctx, "provider_settlement_groups", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("bank_transaction_id").Nullable().Constrained().NullOnDelete()
		table.String("provider").Default("paystack")
		table.String("reference")
		table.Date("settled_at")
		table.BigInteger("gross_amount").Unsigned()
		table.BigInteger("fee_amount").Unsigned()
		table.BigInteger("net_amount").Unsigned()
		table.BigInteger("bank_amount").Unsigned().Nullable()
		table.BigInteger("difference").Default(0)
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Unique("family_id", "provider", "reference")
		table.Index("family_id", "settled_at")
	})
}

func createProviderSettlementItemsTable(ctx context.Context) error {
	return schema.Create(ctx, "provider_settlement_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("provider_settlement_group_id").Constrained().CascadeOnDelete()
		table.ForeignID("paystack_transaction_id").Unique().Constrained().RestrictOnDelete()
		table.ForeignID("payment_batch_id").Constrained().RestrictOnDelete()
		table.BigInteger("gross_amount").Unsigned()
		table.BigInteger("fee_amount").Unsigned()
		table.BigInteger("net_amount").Unsigned()
		table.Timestamps()

		table.Index("provider_settlement_group_id", "payment_batch_id").Name("settlement_items_group_batch_index")
	})
}
