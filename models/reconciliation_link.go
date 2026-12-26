package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var ErrReconciliationLinkImmutable = errors.New("reconciliation links are immutable; remove and recreate the link")

type ReconciliationLink struct {
	model.Model

	ID                int64     `json:"id" db:"id"`
	FamilyID          int64     `json:"family_id" db:"family_id"`
	BankTransactionID int64     `json:"bank_transaction_id" db:"bank_transaction_id"`
	ReconcilableType  string    `json:"reconcilable_type" db:"reconcilable_type"`
	ReconcilableID    int64     `json:"reconcilable_id" db:"reconcilable_id"`
	Amount            int64     `json:"amount" db:"amount"`
	CreatedBy         *int64    `json:"created_by" db:"created_by"`
	Notes             *string   `json:"notes" db:"notes"`
	CreatedAt         time.Time `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time `json:"updated_at" db:"updated_at"`

	BankTransaction *BankTransaction `json:"bank_transaction,omitzero" model:"belongs_to"`
}

func (l *ReconciliationLink) Updating(context.Context, db.Values) error {
	return ErrReconciliationLinkImmutable
}
