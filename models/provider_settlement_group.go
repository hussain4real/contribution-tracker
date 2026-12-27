package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

const ProviderSettlementGroupMorphType = "provider_settlement_group"

type ProviderSettlementGroup struct {
	model.Model

	ID                int64     `json:"id" db:"id"`
	FamilyID          int64     `json:"family_id" db:"family_id"`
	BankTransactionID *int64    `json:"bank_transaction_id" db:"bank_transaction_id"`
	Provider          string    `json:"provider" db:"provider,default"`
	Reference         string    `json:"reference" db:"reference"`
	SettledAt         date.Date `json:"settled_at" db:"settled_at"`
	GrossAmount       int64     `json:"gross_amount" db:"gross_amount"`
	FeeAmount         int64     `json:"fee_amount" db:"fee_amount"`
	NetAmount         int64     `json:"net_amount" db:"net_amount"`
	BankAmount        *int64    `json:"bank_amount" db:"bank_amount"`
	Difference        int64     `json:"difference" db:"difference,default"`
	CreatedBy         *int64    `json:"created_by" db:"created_by"`
	Notes             *string   `json:"notes" db:"notes"`
	CreatedAt         time.Time `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time `json:"updated_at" db:"updated_at"`

	BankTransaction *BankTransaction         `json:"bank_transaction,omitzero" model:"belongs_to"`
	Items           []ProviderSettlementItem `json:"items,omitzero" model:"has_many"`
}
