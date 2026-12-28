package models

import (
	"context"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var ErrFinancialReversalAppendOnly = errors.New("financial reversals are append-only and cannot be modified or deleted")

type FinancialReversal struct {
	model.Model

	ID              int64     `json:"id" db:"id"`
	FamilyID        int64     `json:"family_id" db:"family_id"`
	ReversibleType  string    `json:"reversible_type" db:"reversible_type"`
	ReversibleID    int64     `json:"reversible_id" db:"reversible_id"`
	ReplacementType *string   `json:"replacement_type" db:"replacement_type"`
	ReplacementID   *int64    `json:"replacement_id" db:"replacement_id"`
	Reason          string    `json:"reason" db:"reason"`
	ReversedBy      *int64    `json:"reversed_by" db:"reversed_by"`
	RequestID       uuid.UUID `json:"request_id" db:"request_id"`
	CreatedAt       time.Time `json:"created_at" db:"created_at,default"`

	Family   *Family `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Reverser *User   `json:"reverser,omitzero" model:"belongs_to,foreign_key=reversed_by"`
}

func (FinancialReversal) TableName() string {
	return "financial_reversals"
}

func (r *FinancialReversal) Updating(_ context.Context, _ db.Values) error {
	return ErrFinancialReversalAppendOnly
}

func (r *FinancialReversal) Deleting(_ context.Context) error {
	return ErrFinancialReversalAppendOnly
}
