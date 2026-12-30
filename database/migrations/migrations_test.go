package migrations_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"app/database/migrations"
)

func TestMigrationsCreateAllExpectedTables(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
	}, laraveltest.Env(map[string]string{
		"APP_ENV":      "testing",
		"DATABASE_URL": "sqlite::memory:",
	}), laraveltest.RefreshDatabase)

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
		"family_trial_welcomes",
		"ai_usage_events",
	}

	for _, name := range expected {
		if !slices.Contains(names, name) {
			t.Errorf("missing expected table %q (got %d tables)", name, len(names))
		}
	}

	ok, err := schema.HasColumns(ctx, "users",
		"family_id", "current_family_id", "family_category_id",
		"role", "category", "archived_at", "last_seen_changelog_release_id",
	)
	if err != nil {
		t.Fatalf("HasColumns(users) failed: %v", err)
	}
	if !ok {
		t.Errorf("users table is missing one or more expected columns")
	}

	// Each migration name must be unique.
	seen := map[string]bool{}
	for _, m := range migrations.All {
		if seen[m.Name] {
			t.Errorf("duplicate migration name %q", m.Name)
		}
		seen[m.Name] = true
	}
}

func TestWhatsAppMigrationKeepsOnlyActiveLinksConnected(t *testing.T) {
	i := slices.IndexFunc(migrations.All, func(m db.Migration) bool {
		return m.Name == "2026_12_29_130243_make_whatsapp_assistant_links_permanent"
	})
	if i < 0 {
		t.Fatal("missing WhatsApp link migration")
	}
	c := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver}, Migrations: migrations.All[:i],
	}, laraveltest.Env(map[string]string{"APP_ENV": "testing", "DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
	ctx := c.Context()
	now := c.Now().UTC().Truncate(time.Second)
	linked := now.Add(-24 * time.Hour)
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	if err := db.Table("families").Insert(ctx, db.Values{"id": 1, "name": "Demo", "slug": "demo"}); err != nil {
		t.Fatal(err)
	}
	for id, row := range []db.Values{
		{"linked_at": linked, "expires_at": future},
		{"linked_at": linked, "expires_at": past},
		{"code_hash": "pending", "expires_at": future},
		{"code_hash": "expired", "expires_at": past},
	} {
		if err := db.Table("users").Insert(ctx, db.Values{
			"id": id + 1, "name": "Member", "email": fmt.Sprintf("member%d@example.test", id), "password": "unused",
		}); err != nil {
			t.Fatal(err)
		}
		row["user_id"], row["family_id"], row["verified_at"], row["phone"] = id+1, 1, linked, fmt.Sprintf("1555010012%d", id)
		if err := db.Table("whatsapp_assistant_links").Insert(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrations.All[i].Run(ctx); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": 1, "linked_at": linked, "expires_at": nil, "code_hash": nil})
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": 2, "linked_at": nil, "expires_at": past, "code_hash": nil})
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": 3, "linked_at": nil, "expires_at": future, "code_hash": "pending"})
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": 4, "linked_at": nil, "expires_at": past, "code_hash": "expired"})
}
