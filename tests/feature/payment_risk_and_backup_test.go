package feature_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/feature"

	"app/commands"
	"app/enums"
	"app/features"
	"app/plans"
)

func TestPaymentRiskStrictGate(t *testing.T) {
	t.Run("officer with NO plan resolved is blocked by strict gate", func(t *testing.T) {
		client := newDefaultClient(t)
		// Deliberately do NOT create any free plan or assign a plan to the family.
		fam := createFamily(t, client, familyOpts{name: "NoPlan Family"})
		admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

		if err := feature.For(feature.Global{}).Activate(client.Context(), features.PredictiveAnalytics); err != nil {
			t.Fatalf("activate flag: %v", err)
		}

		res := client.ActingAs(&admin).WithoutRedirects().Get("/f/" + fam.Slug + "/payment-risk")
		if res.Status != 302 && res.Status != 403 {
			t.Errorf("expected strict block (302 to subscription or 403), got %d", res.Status)
		}
		if res.Status == 302 {
			res.AssertRedirect("/f/" + fam.Slug + "/subscription")
		}

		// JSON requests must receive 403 Forbidden.
		client.ActingAs(&admin).GetJSON("/f/" + fam.Slug + "/payment-risk").AssertForbidden()
	})

	t.Run("non-officer member gets 403 even with plan and flag enabled", func(t *testing.T) {
		client := newDefaultClient(t)
		plan := createFamilyPlan(t, client)
		fam := createFamily(t, client, familyOpts{planID: &plan.ID})
		member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

		if err := feature.For(feature.Global{}).Activate(client.Context(), features.PredictiveAnalytics); err != nil {
			t.Fatalf("activate flag: %v", err)
		}

		client.ActingAs(&member).Get("/f/" + fam.Slug + "/payment-risk").AssertForbidden()
	})

	t.Run("officer with plan lacking reports entitlement is blocked", func(t *testing.T) {
		client := newDefaultClient(t)
		freePlan := createFreePlan(t, client)
		fam := createFamily(t, client, familyOpts{planID: &freePlan.ID})
		admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

		if err := feature.For(feature.Global{}).Activate(client.Context(), features.PredictiveAnalytics); err != nil {
			t.Fatalf("activate flag: %v", err)
		}

		client.ActingAs(&admin).GetJSON("/f/" + fam.Slug + "/payment-risk").AssertForbidden()
	})

	t.Run("officer with plan and reports entitlement but PredictiveAnalytics flag OFF gets 404", func(t *testing.T) {
		client := newDefaultClient(t)
		plan := createPlan(t, client, "reports-only", "Reports Only", 100000, int64Ptr(25), []string{plans.Reports})
		fam := createFamily(t, client, familyOpts{planID: &plan.ID})
		admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

		if err := feature.For(feature.Global{}).Deactivate(client.Context(), features.PredictiveAnalytics); err != nil {
			t.Fatalf("deactivate flag: %v", err)
		}

		client.ActingAs(&admin).Get("/f/" + fam.Slug + "/payment-risk").AssertNotFound()
	})

	t.Run("officer with plan, reports entitlement, and PredictiveAnalytics flag ON gets 200 PaymentRisk/Index", func(t *testing.T) {
		client := newDefaultClient(t)
		plan := createFamilyPlan(t, client)
		fam := createFamily(t, client, familyOpts{planID: &plan.ID})
		admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

		if err := feature.For(feature.Global{}).Activate(client.Context(), features.PredictiveAnalytics); err != nil {
			t.Fatalf("activate flag: %v", err)
		}

		client.ActingAs(&admin).
			Get("/f/"+fam.Slug+"/payment-risk").
			AssertOK().
			AssertInertia("PaymentRisk/Index").
			AssertProp("predictions", []any{})

		// Refresh endpoint rejects invalid period format cleanly.
		client.ActingAs(&admin).
			From("/f/"+fam.Slug+"/payment-risk").
			Post("/f/"+fam.Slug+"/payment-risk/refresh", url.Values{"period": {"bad-period"}}).
			AssertRedirectBackWithErrors("period")
	})
}

func TestBackupListCommandRegistered(t *testing.T) {
	client := newDefaultClient(t)

	res := client.Command("backup:list")
	res.AssertSuccessful()
	if !strings.Contains(res.Stdout, "familyfund") && len(strings.TrimSpace(res.Stdout)) == 0 {
		t.Logf("backup:list stdout: %q stderr: %q", res.Stdout, res.Stderr)
	}
}

func TestRequireEncryptedProductionBackups(t *testing.T) {
	if err := commands.RequireEncryptedProductionBackups("production", ""); !errors.Is(err, commands.ErrUnencryptedProductionBackups) {
		t.Fatalf("production with empty password: got %v, want %v", err, commands.ErrUnencryptedProductionBackups)
	}
	if err := commands.RequireEncryptedProductionBackups(" PRODUCTION ", "   "); !errors.Is(err, commands.ErrUnencryptedProductionBackups) {
		t.Fatalf("production with whitespace password: got %v, want %v", err, commands.ErrUnencryptedProductionBackups)
	}
	if err := commands.RequireEncryptedProductionBackups("production", "strong-secret-pw"); err != nil {
		t.Fatalf("production with password: unexpected error %v", err)
	}
	if err := commands.RequireEncryptedProductionBackups("testing", ""); err != nil {
		t.Fatalf("testing without password: unexpected error %v", err)
	}
}
