package models

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

var (
	ErrBankTransactionImmutable   = errors.New("normalized bank transaction data is immutable")
	ErrBankTransactionUndeletable = errors.New("imported bank transactions cannot be deleted")
)

type BankTransaction struct {
	model.Model

	ID                     int64                          `json:"id" db:"id"`
	FamilyID               int64                          `json:"family_id" db:"family_id"`
	ReconciliationImportID int64                          `json:"reconciliation_import_id" db:"reconciliation_import_id"`
	RowNumber              int                            `json:"row_number" db:"row_number"`
	Direction              enums.BankTransactionDirection `json:"direction" db:"direction"`
	TransactedAt           date.Date                      `json:"transacted_at" db:"transacted_at"`
	Amount                 int64                          `json:"amount" db:"amount"`
	Reference              *string                        `json:"reference" db:"reference"`
	Description            *string                        `json:"description" db:"description"`
	SourceAccount          *string                        `json:"source_account" db:"source_account"`
	RawData                db.JSON[map[string]*string]    `json:"raw_data" db:"raw_data"`
	RowFingerprint         string                         `json:"row_fingerprint" db:"row_fingerprint"`
	Status                 enums.ReconciliationStatus     `json:"status" db:"status,default"`
	IgnoredReason          *string                        `json:"ignored_reason" db:"ignored_reason"`
	DisputedReason         *string                        `json:"disputed_reason" db:"disputed_reason"`
	CreatedAt              time.Time                      `json:"created_at" db:"created_at"`
	UpdatedAt              time.Time                      `json:"updated_at" db:"updated_at"`

	Import *ReconciliationImport `json:"import,omitzero" model:"belongs_to,foreign_key=reconciliation_import_id"`
	Links  []ReconciliationLink  `json:"links,omitzero" model:"has_many"`
}

func (t *BankTransaction) Updating(_ context.Context, values db.Values) error {
	if !onlyAllowedColumns(values, "status", "ignored_reason", "disputed_reason", "updated_at") {
		return ErrBankTransactionImmutable
	}
	return nil
}

func (t *BankTransaction) Deleting(context.Context) error {
	return ErrBankTransactionUndeletable
}

func onlyAllowedColumns(values db.Values, allowed ...string) bool {
	for column := range values {
		if !slices.Contains(allowed, column) {
			return false
		}
	}
	return true
}
