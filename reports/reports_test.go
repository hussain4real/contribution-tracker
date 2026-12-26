package reports

import (
	"bytes"
	"testing"
)

func TestSanitizeCSVCell(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"", ""},
		{"Alice", "Alice"},
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+cmd|' /C calc'!A0", "'+cmd|' /C calc'!A0"},
		{"-100", "'-100"},
		{"@SUM(1+1)", "'@SUM(1+1)"},
		{"  =1+1", "'  =1+1"},
		{"\t=1+1", "'\t=1+1"},
		{"\rfoo", "'\rfoo"},
	}

	for _, tc := range cases {
		if got := SanitizeCSVCell(tc.in); got != tc.want {
			t.Errorf("SanitizeCSVCell(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRenderCSVHasBOMAndSanitizesCells(t *testing.T) {
	svc := NewReportArtifactService()
	out, err := svc.RenderCSV(ReportData{
		Title: "Test",
		Columns: []ReportColumn{
			{Key: "name", Label: "Name"},
			{Key: "note", Label: "Note"},
		},
		Rows: []map[string]any{
			{"name": "Alice", "note": "=HYPERLINK(\"http://evil\")"},
		},
	})
	if err != nil {
		t.Fatalf("RenderCSV: %v", err)
	}
	if !bytes.HasPrefix(out, []byte(utf8BOM)) {
		t.Fatal("expected UTF-8 BOM prefix")
	}
	if !bytes.Contains(out, []byte("'=HYPERLINK")) {
		t.Fatalf("expected sanitized formula cell in CSV output: %q", string(out))
	}
}
