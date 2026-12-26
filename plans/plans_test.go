package plans

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"app/models"
)

func TestMonthlyQuotas(t *testing.T) {
	tests := []struct {
		slug string
		want *int
	}{
		{Free, intPtr(0)},
		{Family, intPtr(100)},
		{Growth, intPtr(300)},
		{Organization, intPtr(1000)},
		{"custom", nil},
	}

	for _, tc := range tests {
		gotAI := MonthlyAIRequestLimit(tc.slug)
		gotWA := MonthlyWhatsAppMessageLimit(tc.slug)
		if !equalIntPtr(gotAI, tc.want) {
			t.Errorf("MonthlyAIRequestLimit(%q) = %v, want %v", tc.slug, gotAI, tc.want)
		}
		if !equalIntPtr(gotWA, tc.want) {
			t.Errorf("MonthlyWhatsAppMessageLimit(%q) = %v, want %v", tc.slug, gotWA, tc.want)
		}
	}
}

func TestAddMonthsNoOverflow(t *testing.T) {
	start := time.Date(2026, time.August, 31, 12, 30, 0, 0, time.UTC)
	got := NewTrialAt(start).TrialEndsAt
	want := time.Date(2027, time.February, 28, 12, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("NewTrialAt(%v).TrialEndsAt = %v, want %v", start, got, want)
	}
}

func TestAllowsLegacyVsStrict(t *testing.T) {
	unconfigured := Entitlements{Configured: false, Features: []string{}}
	if !AllowsFrom(unconfigured, Reports) {
		t.Fatal("expected non-strict unconfigured entitlements to pass through")
	}
	if AllowsStrict(unconfigured, Reports) {
		t.Fatal("expected strict unconfigured entitlements to fail closed")
	}

	configured := Entitlements{Configured: true, Features: []string{BasicContributions, ManualPayments}}
	if AllowsFrom(configured, Reports) {
		t.Fatal("expected configured plan without Reports to deny Reports")
	}
	if !AllowsFrom(configured, BasicContributions) {
		t.Fatal("expected configured plan with BasicContributions to allow it")
	}
	if AllowsStrict(configured, Reports) {
		t.Fatal("expected strict configured plan without Reports to deny Reports")
	}

	inactive := Entitlements{Configured: true, Inactive: true, Features: []string{Reports}}
	if AllowsFrom(inactive, Reports) {
		t.Fatal("expected inactive plan to deny Reports")
	}
}

func TestSubscriptionCard(t *testing.T) {
	features := db.JSON[[]string]{V: FamilyFeatures()}
	maxMembers := FamilyMemberLimit
	plan := models.PlatformPlan{
		ID:         2,
		Name:       "Family",
		Slug:       Family,
		Price:      3000,
		MaxMembers: &maxMembers,
		Features:   &features,
	}

	card := SubscriptionCard(plan, &plan)
	if !card.IsCurrent || !card.IsRecommended {
		t.Fatalf("unexpected card flags: current=%v recommended=%v", card.IsCurrent, card.IsRecommended)
	}
	if card.FormattedPrice != "₦3,000" {
		t.Fatalf("FormattedPrice = %q, want ₦3,000", card.FormattedPrice)
	}
	if card.MonthlyAIRequests == nil || *card.MonthlyAIRequests != 100 {
		t.Fatalf("MonthlyAIRequests = %v, want 100", card.MonthlyAIRequests)
	}
}

func intPtr(v int) *int { return &v }

func equalIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
