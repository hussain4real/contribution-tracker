package finance

import (
	"testing"
	"time"
)

func TestSanitizeCell(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{true, "Yes"},
		{false, "No"},
		{"hello", "hello"},
		{12345, "12345"},
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+1234", "'+1234"},
		{"-1234", "'-1234"},
		{"@cmd", "'@cmd"},
		{"\tleadingtab", "'\tleadingtab"},
		{"\rleadingcr", "'\rleadingcr"},
	}

	for _, tc := range tests {
		if got := SanitizeCell(tc.in); got != tc.want {
			t.Errorf("SanitizeCell(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestComputeAllocationPreviewFIFO(t *testing.T) {
	now := time.Date(2026, time.May, 10, 0, 0, 0, 0, time.UTC)
	existing := []previewBucket{
		{year: 2026, month: 3, expected: 5000, paid: 2000}, // bal 3000
		{year: 2026, month: 4, expected: 5000, paid: 0},    // bal 5000
		{year: 2026, month: 5, expected: 5000, paid: 0},    // bal 5000
	}

	res, err := ComputeAllocationPreview(existing, 10000, now, nil, nil, func(year, month int64) (int64, error) {
		return 5000, nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outstanding != 13000 {
		t.Fatalf("outstanding = %d, want 13000", res.Outstanding)
	}
	if res.Advance != 0 {
		t.Fatalf("advance = %d, want 0", res.Advance)
	}
	if len(res.Allocations) != 3 {
		t.Fatalf("len(allocations) = %d, want 3", len(res.Allocations))
	}
	if res.Allocations[0].Amount != 3000 || res.Allocations[1].Amount != 5000 || res.Allocations[2].Amount != 2000 {
		t.Fatalf("unexpected allocations: %+v", res.Allocations)
	}
}

func TestComputeAllocationPreviewAdvanceAndLimit(t *testing.T) {
	now := time.Date(2026, time.May, 10, 0, 0, 0, 0, time.UTC)
	existing := []previewBucket{
		{year: 2026, month: 5, expected: 5000, paid: 0},
	}

	res, err := ComputeAllocationPreview(existing, 10000, now, nil, nil, func(year, month int64) (int64, error) {
		return 5000, nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Advance != 5000 {
		t.Fatalf("advance = %d, want 5000", res.Advance)
	}
	if len(res.Allocations) != 2 || res.Allocations[1].Month != 6 {
		t.Fatalf("unexpected advance allocations: %+v", res.Allocations)
	}

	// Exceeding 6-month cap should fail.
	_, err = ComputeAllocationPreview(existing, 50000, now, nil, nil, func(year, month int64) (int64, error) {
		return 5000, nil
	})
	if err == nil {
		t.Fatal("expected error when exceeding six-month advance-payment limit")
	}
}

func TestSystemRoleTemplates(t *testing.T) {
	tpls := SystemRoleTemplates()
	if len(tpls) != 4 {
		t.Fatalf("expected 4 system templates, got %d", len(tpls))
	}
	if len(tpls["member"].Permissions) != 0 {
		t.Fatalf("member template should have no default permissions, got %v", tpls["member"].Permissions)
	}
}

func TestSlugify(t *testing.T) {
	if got := slugify("Al-Hidayah Family Fund!"); got != "al-hidayah-family-fund" {
		t.Fatalf("slugify = %q", got)
	}
}
