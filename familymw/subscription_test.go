package familymw

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"

	"app/models"
	"app/plans"
)

func TestEnsureFamilySubscriptionMissingPlanModes(t *testing.T) {
	family := &models.Family{ID: 1, Slug: "acme"}
	unconfigured := plans.Entitlements{Configured: false}

	okNext := func(*web.Request) *web.Response {
		return web.Text("ok")
	}

	// Legacy pass-through when Strict == false.
	req := web.NewRequest(httptest.NewRequest(http.MethodGet, "/acme/reports", nil))
	res := evaluateSubscriptionMiddleware(req, okNext, EnsureFamilySubscription{Feature: "reports", Strict: false}, family, unconfigured)
	if res.Cause() != nil {
		t.Fatalf("expected pass-through when Strict=false, got error: %v", res.Cause())
	}

	// Fail closed when Strict == true and Feature != "".
	jsonReq := httptest.NewRequest(http.MethodGet, "/acme/reports/payment-risk", nil)
	jsonReq.Header.Set("Accept", "application/json")
	reqStrict := web.NewRequest(jsonReq)
	resStrict := evaluateSubscriptionMiddleware(reqStrict, okNext, EnsureFamilySubscription{Feature: "reports", Strict: true}, family, unconfigured)
	if resStrict == nil {
		t.Fatal("expected blocked response when Strict=true")
	}
	if resStrict.Status != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for strict missing plan, got %d", resStrict.Status)
	}
}

func TestEnsureFamilySubscriptionResolvedPlanEnforcesFeatures(t *testing.T) {
	family := &models.Family{ID: 1, Slug: "acme"}
	freePlan := plans.Entitlements{
		Configured: true,
		Features:   []string{"basic_contributions", "manual_payments"},
		Inactive:   false,
	}
	okNext := func(*web.Request) *web.Response {
		return web.Text("ok")
	}

	// Allowed feature passes.
	reqAllowed := web.NewRequest(httptest.NewRequest(http.MethodGet, "/acme/payments", nil))
	resAllowed := evaluateSubscriptionMiddleware(reqAllowed, okNext, EnsureFamilySubscription{Feature: "manual_payments", Strict: false}, family, freePlan)
	if resAllowed.Status != http.StatusOK {
		t.Fatalf("expected allowed feature to return 200, got %d", resAllowed.Status)
	}

	// Missing feature is blocked even when Strict == false.
	jsonReq := httptest.NewRequest(http.MethodGet, "/acme/reports", nil)
	jsonReq.Header.Set("Accept", "application/json")
	resBlocked := evaluateSubscriptionMiddleware(web.NewRequest(jsonReq), okNext, EnsureFamilySubscription{Feature: "reports", Strict: false}, family, freePlan)
	if resBlocked.Status != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for missing feature on resolved plan, got %d", resBlocked.Status)
	}
}

func TestEnsureFamilySubscriptionInactiveBlocksNonExemptRoutes(t *testing.T) {
	family := &models.Family{ID: 1, Slug: "acme"}
	inactive := plans.Entitlements{
		Configured: true,
		Features:   []string{"reports"},
		Inactive:   true,
	}
	okNext := func(*web.Request) *web.Response {
		return web.Text("ok")
	}

	jsonReq := httptest.NewRequest(http.MethodGet, "/acme/members", nil)
	jsonReq.Header.Set("Accept", "application/json")
	res := evaluateSubscriptionMiddleware(web.NewRequest(jsonReq), okNext, EnsureFamilySubscription{}, family, inactive)
	if res.Status != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for inactive subscription, got %d", res.Status)
	}
}
