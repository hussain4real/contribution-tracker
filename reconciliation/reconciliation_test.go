package reconciliation

import (
	"testing"

	"app/enums"
)

func TestDetectDelimiter(t *testing.T) {
	if got := DetectDelimiter([]byte("date,amount,direction\n2026-01-01,1000,credit")); got != "," {
		t.Fatalf("got %q, want ','", got)
	}
	if got := DetectDelimiter([]byte("date;amount;direction\n2026-01-01;1000;credit")); got != ";" {
		t.Fatalf("got %q, want ';'", got)
	}
	if got := DetectDelimiter([]byte("date\tamount\tdirection\n2026-01-01\t1000\tcredit")); got != "\t" {
		t.Fatalf("got %q, want '\\t'", got)
	}
}

func TestNormalizeRowCreditDebit(t *testing.T) {
	dateVal := "2026-03-15"
	creditVal := "₦12,500"
	refVal := "TX-123"
	creditCol := "Credit"
	debitCol := "Debit"
	refCol := "Reference"

	row, err := NormalizeRow(7, map[string]*string{
		"Date":      &dateVal,
		"Credit":    &creditVal,
		"Debit":     nil,
		"Reference": &refVal,
	}, ColumnMapping{
		Date:      "Date",
		Credit:    &creditCol,
		Debit:     &debitCol,
		Reference: &refCol,
	})
	if err != nil {
		t.Fatalf("NormalizeRow error: %v", err)
	}
	if row.Direction != enums.BankTransactionDirectionCredit {
		t.Fatalf("direction = %s, want credit", row.Direction)
	}
	if row.Amount != 12500 {
		t.Fatalf("amount = %d, want 12500", row.Amount)
	}
	if row.TransactedAt.String() != "2026-03-15" {
		t.Fatalf("date = %s, want 2026-03-15", row.TransactedAt.String())
	}
	if row.RowFingerprint == "" {
		t.Fatal("expected non-empty row fingerprint")
	}

	// Reject row with both credit and debit.
	debitVal := "500"
	_, err = NormalizeRow(7, map[string]*string{
		"Date":   &dateVal,
		"Credit": &creditVal,
		"Debit":  &debitVal,
	}, ColumnMapping{
		Date:   "Date",
		Credit: &creditCol,
		Debit:  &debitCol,
	})
	if err == nil {
		t.Fatal("expected error when both credit and debit are present")
	}
}

func TestParseWholeAmountRejectsFractions(t *testing.T) {
	if _, err := ParseWholeAmount("125.50", false); err == nil {
		t.Fatal("expected error for fractional amount")
	}
	got, err := ParseWholeAmount("12,500.00", false)
	if err != nil || got != 12500 {
		t.Fatalf("got (%d, %v), want (12500, nil)", got, err)
	}
}

func TestRoundedNairaAmount(t *testing.T) {
	if got := RoundedNairaAmount(10049); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
	if got := RoundedNairaAmount(10050); got != 101 {
		t.Fatalf("got %d, want 101", got)
	}
}
