package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPaymentRiskModelVersionsTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_risk_model_versions", func(table *schema.Blueprint) {
		table.ID()
		table.String("version").Length(100).Unique()
		table.String("schema_version").Length(100)
		table.String("artifact_disk").Length(40).Default("local")
		table.String("artifact_path")
		table.Char("artifact_sha256").Length(64).Unique()
		table.JSON("feature_schema")
		table.Double("threshold")
		table.Date("training_window_start")
		table.Date("training_window_end")
		table.JSON("dataset_summary")
		table.JSON("metrics")
		table.Boolean("activation_eligible").Default(false)
		table.Boolean("is_active").Default(false)
		table.Timestamp("trained_at")
		table.Timestamp("activated_at").Nullable()
		table.Timestamp("deactivated_at").Nullable()
		table.Timestamps()

		table.Index("is_active", "activation_eligible")
		table.Index("training_window_end")
	})
}

func createPaymentRiskPredictionsTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_risk_predictions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.ForeignID("contribution_id").Constrained().CascadeOnDelete()
		table.ForeignID("payment_risk_model_version_id").References("payment_risk_model_versions").RestrictOnDelete()
		table.Timestamp("cutoff_at")
		table.Double("probability").Nullable()
		table.String("advisory_band").Length(30).Nullable()
		table.String("history_tier").Length(30)
		table.SmallInteger("history_periods").Unsigned()
		table.Char("feature_snapshot_hash").Length(64)
		table.JSON("factors")
		table.Timestamp("generated_at")
		table.Timestamps()

		table.Unique("contribution_id", "payment_risk_model_version_id", "cutoff_at").Name("payment_risk_prediction_identity_unique")
		table.Index("family_id", "history_tier", "generated_at").Name("payment_risk_family_tier_index")
		table.Index("family_membership_id", "generated_at").Name("payment_risk_membership_index")
	})
}

func createWhatsAppMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "whatsapp_messages", func(table *schema.Blueprint) {
		table.ID()
		table.String("wa_message_id").Nullable().Unique()
		table.Enum("direction", "inbound", "outbound")
		table.String("from").Nullable()
		table.String("to").Nullable()
		table.String("type").Default("text")
		table.Text("body").Nullable()
		table.String("template_name").Nullable()
		table.JSON("payload").Nullable()
		table.String("status").Default("pending")
		table.String("error_code").Nullable()
		table.Text("error_message").Nullable()
		table.ForeignID("family_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("wa_timestamp").Nullable()
		table.Timestamp("read_at").Nullable()
		table.Timestamps()

		table.Index("direction", "created_at")
		table.Index("from", "to")
		table.Index("family_id", "created_at")
	})
}

func createAIUsageEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "ai_usage_events", func(table *schema.Blueprint) {
		table.Char("id").Length(64).Primary()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("family_id").Nullable().Constrained().CascadeOnDelete()
		table.Timestamp("occurred_at").Index()
		table.String("kind").Length(24)
		table.Boolean("failed").Default(false)
		table.String("provider").Nullable()
		table.String("model").Nullable()
		table.String("tool").Nullable()
		table.BigInteger("input_tokens").Unsigned().Default(0)
		table.BigInteger("output_tokens").Unsigned().Default(0)
		table.BigInteger("cache_read_input_tokens").Unsigned().Nullable()
		table.BigInteger("cache_write_input_tokens").Unsigned().Nullable()
		table.BigInteger("reasoning_tokens").Unsigned().Nullable()
		table.BigInteger("audio_milliseconds").Unsigned().Nullable()
		table.BigInteger("latency_milliseconds").Unsigned().Nullable()
		table.BigInteger("estimated_nano_usd").Unsigned().Nullable()

		table.Index("family_id", "occurred_at")
		table.Index("user_id", "occurred_at")
	})
}
