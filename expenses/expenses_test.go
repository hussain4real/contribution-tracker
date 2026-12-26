package expenses

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"app/models"
)

func TestNextRecurringDate(t *testing.T) {
	today := time.Date(2026, time.February, 20, 10, 0, 0, 0, time.UTC)
	if got := NextRecurringDate(31, today).String(); got != "2026-02-28" {
		t.Fatalf("got %s, want 2026-02-28", got)
	}
	if got := NextRecurringDate(15, today).String(); got != "2026-03-15" {
		t.Fatalf("got %s, want 2026-03-15", got)
	}
	if got := NextRecurringDate(20, today).String(); got != "2026-02-20" {
		t.Fatalf("got %s, want 2026-02-20", got)
	}
}

func TestRequiredApprovals(t *testing.T) {
	disabled := db.JSON[map[string]any]{V: map[string]any{"enabled": false}}
	fam := models.Family{ExpenseApprovalSettings: &disabled}
	got, err := RequiredApprovals(&fam, 50000)
	if err != nil || got != 0 {
		t.Fatalf("got (%d, %v), want (0, nil)", got, err)
	}

	enabled := db.JSON[map[string]any]{V: map[string]any{"enabled": true, "threshold": float64(10000), "approvers": float64(2)}}
	fam.ExpenseApprovalSettings = &enabled
	if got, err = RequiredApprovals(&fam, 9999); err != nil || got != 0 {
		t.Fatalf("below threshold: got (%d, %v), want (0, nil)", got, err)
	}
	if got, err = RequiredApprovals(&fam, 10000); err != nil || got != 2 {
		t.Fatalf("at threshold: got (%d, %v), want (2, nil)", got, err)
	}

	invalid := db.JSON[map[string]any]{V: map[string]any{"enabled": true, "threshold": float64(10000), "approvers": float64(12)}}
	fam.ExpenseApprovalSettings = &invalid
	if _, err = RequiredApprovals(&fam, 10000); err == nil {
		t.Fatal("expected error for invalid approvers > 10")
	}
}
