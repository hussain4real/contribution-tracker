package migrations

import (
	"go.laravel.com/ai"
	"go.laravel.com/db"
	"go.laravel.com/feature"
)

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "0001_01_01_000004_create_features_table", Run: feature.CreateTable},
	{Name: "0001_01_01_000005_create_ai_tables", Run: ai.CreateTables},
	{Name: "2026_01_01_000001_create_families_tables", Run: createFamiliesTables},
	{Name: "2026_01_01_000002_create_contributions_and_payments_tables", Run: createContributionsAndPaymentsTables},
	{Name: "2026_01_01_000003_create_expenses_tables", Run: createExpensesTables},
	{Name: "2026_01_01_000004_create_campaigns_and_disputes_tables", Run: createCampaignsAndDisputesTables},
	{Name: "2026_01_01_000005_create_paystack_and_autopay_tables", Run: createPaystackAndAutopayTables},
	{Name: "2026_01_01_000006_create_reconciliation_tables", Run: createReconciliationTables},
	{Name: "2026_01_01_000007_create_reporting_tables", Run: createReportingTables},
	{Name: "2026_01_01_000008_create_risk_whatsapp_and_ai_usage_tables", Run: createRiskWhatsAppAndAIUsageTables},
}
