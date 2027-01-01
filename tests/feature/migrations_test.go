package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"app/tests"
)

func TestMigrationsCreateExpectedTablesAndColumns(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	tables, err := schema.Tables(ctx)
	if err != nil {
		t.Fatalf("schema.Tables failed: %v", err)
	}

	names := make([]string, 0, len(tables))
	for _, tbl := range tables {
		names = append(names, tbl.Name)
	}

	expected := []string{
		"users",
		"password_reset_tokens",
		"passkeys",
		"notifications",
		"push_subscriptions",
		"sessions",
		"cache",
		"cache_locks",
		"jobs",
		"failed_jobs",
		"job_batches",
		"job_batch_jobs",
		"features",
		"agent_conversations",
		"agent_conversation_messages",
		"platform_plans",
		"families",
		"family_categories",
		"family_branches",
		"family_roles",
		"family_members",
		"branch_memberships",
		"family_membership_category_assignments",
		"family_invitations",
		"households",
		"household_memberships",
		"family_goals",
		"contributions",
		"payment_batches",
		"payments",
		"payment_receipt_deliveries",
		"contribution_reminder_deliveries",
		"fund_adjustments",
		"financial_reversals",
		"audit_events",
		"expense_categories",
		"expense_budgets",
		"expense_templates",
		"expense_requests",
		"expenses",
		"expense_approvals",
		"expense_documents",
		"campaigns",
		"campaign_obligations",
		"campaign_obligation_waivers",
		"campaign_payment_allocations",
		"payment_proofs",
		"payment_disputes",
		"payment_dispute_messages",
		"paystack_transactions",
		"paystack_authorizations",
		"autopay_mandates",
		"autopay_consent_events",
		"autopay_attempts",
		"reconciliation_imports",
		"bank_transactions",
		"reconciliation_links",
		"reconciliation_periods",
		"provider_settlement_groups",
		"provider_settlement_items",
		"report_artifacts",
		"report_schedules",
		"report_deliveries",
		"payment_risk_model_versions",
		"payment_risk_predictions",
		"whatsapp_messages",
		"whatsapp_assistant_links",
		"whatsapp_assistant_disconnects",
		"ai_usage_events",
	}

	for _, name := range expected {
		if !slices.Contains(names, name) {
			t.Errorf("missing expected table %q (got %d tables)", name, len(names))
		}
	}

	for _, omitted := range []string{
		"personal_access_tokens",
		"oauth_auth_codes",
		"oauth_access_tokens",
		"oauth_refresh_tokens",
		"oauth_clients",
		"oauth_device_codes",
	} {
		if slices.Contains(names, omitted) {
			t.Errorf("unexpected omitted table %q was created", omitted)
		}
	}

	// Verify final evolved columns on users and families.
	userCols := []string{
		"password", "remember_token", "email_verified_at",
		"two_factor_secret", "two_factor_recovery_codes", "two_factor_confirmed_at",
		"is_super_admin", "family_id", "current_family_id", "family_category_id",
		"role", "category", "whatsapp_phone", "whatsapp_verified_at", "archived_at",
		"paystack_customer_code", "last_seen_changelog_release_id", "must_change_password_at",
	}
	ok, err := schema.HasColumns(ctx, "users", userCols...)
	if err != nil {
		t.Fatalf("HasColumns(users) failed: %v", err)
	}
	if !ok {
		t.Errorf("users table is missing one or more expected columns")
	}

	hasPlan, err := schema.HasColumn(ctx, "families", "plan")
	if err != nil {
		t.Fatalf("HasColumn(families, plan) failed: %v", err)
	}
	if hasPlan {
		t.Errorf("families table should not contain dropped legacy column 'plan'")
	}

	ok, err = schema.HasColumns(ctx, "families",
		"platform_plan_id", "platform_plan_override_id", "branches_enabled",
		"trial_started_at", "details_reviewed_at", "contribution_rules_reviewed_at",
		"member_financial_visibility", "expense_approval_settings", "reminder_settings",
		"archived_at", "archived_by", "purge_after", "legal_hold_at", "legal_hold_by",
	)
	if err != nil {
		t.Fatalf("HasColumns(families) failed: %v", err)
	}
	if !ok {
		t.Errorf("families table is missing one or more expected columns")
	}
}

func TestMigratedClientsHaveIndependentDatabases(t *testing.T) {
	first := tests.New(t)
	one := createFamily(t, first, familyOpts{name: "First", slug: "same-slug"})
	second, _ := tests.NewWithFakePDF(t)
	second.AssertDatabaseEmpty("families")
	two := createFamily(t, second, familyOpts{name: "Second", slug: "same-slug"})
	if one.ID != two.ID {
		t.Fatal("a fresh client inherited another client's sequence")
	}
	first.AssertDatabaseHas("families", db.Values{"id": one.ID, "name": "First"})
	second.AssertDatabaseHas("families", db.Values{"id": two.ID, "name": "Second"})

	ctx := second.Context()
	conn := db.From(ctx)
	var foreignKeys int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if !conn.InTransaction() || foreignKeys != 1 {
		t.Fatal("a cloned database must retain rollback isolation and foreign key enforcement")
	}
}
