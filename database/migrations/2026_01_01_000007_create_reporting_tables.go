package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createReportArtifactsTable(ctx context.Context) error {
	return schema.Create(ctx, "report_artifacts", func(table *schema.Blueprint) {
		table.ID()
		table.UUID("uuid").Unique()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.ForeignID("requested_by").Nullable().References("users").NullOnDelete()
		table.String("type").Length(40)
		table.String("format").Length(10)
		table.JSON("filters")
		table.String("filter_hash").Length(64)
		table.String("disk").Length(40).Default("local")
		table.String("path")
		table.String("filename")
		table.String("mime_type").Length(100)
		table.BigInteger("size").Unsigned()
		table.Timestamp("expires_at").Nullable()
		table.Timestamps()

		table.Index("family_id", "type", "created_at")
		table.Index("family_id", "filter_hash")
		table.Index("family_id", "branch_id")
		table.Index("expires_at")
	})
}

func createReportSchedulesTable(ctx context.Context) error {
	return schema.Create(ctx, "report_schedules", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.String("name")
		table.String("report_type").Length(40)
		table.String("format").Length(10).Default("pdf")
		table.JSON("filters")
		table.JSON("channels")
		table.JSON("recipients")
		table.String("frequency").Length(20)
		table.String("timezone").Length(60).Default("UTC")
		table.Timestamp("next_run_at")
		table.Timestamp("last_run_at").Nullable()
		table.Boolean("is_active").Default(true)
		table.Timestamps()

		table.Index("is_active", "next_run_at")
		table.Index("family_id", "is_active")
		table.Index("family_id", "branch_id")
	})
}

func createReportDeliveriesTable(ctx context.Context) error {
	return schema.Create(ctx, "report_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.UUID("uuid").Unique()
		table.ForeignID("report_schedule_id").Constrained().CascadeOnDelete()
		table.ForeignID("report_artifact_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("branch_id").Nullable().References("family_branches").NullOnDelete()
		table.Date("period_start")
		table.Date("period_end")
		table.String("channel").Length(20)
		table.String("recipient")
		table.String("status").Length(20)
		table.String("idempotency_key").Length(64).Unique()
		table.Timestamp("attempted_at").Nullable()
		table.Timestamp("sent_at").Nullable()
		table.Timestamp("failed_at").Nullable()
		table.Text("error").Nullable()
		table.Timestamps()

		table.Index("report_schedule_id", "period_start", "period_end")
		table.Index("status", "created_at")
		table.Index("branch_id")
	})
}
