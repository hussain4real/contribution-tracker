package models

import (
	"time"

	"go.laravel.com/model"
)

type ProviderSettlementItem struct {
	model.Model

	ID                        int64     `json:"id" db:"id"`
	ProviderSettlementGroupID int64     `json:"provider_settlement_group_id" db:"provider_settlement_group_id"`
	PaystackTransactionID     int64     `json:"paystack_transaction_id" db:"paystack_transaction_id"`
	PaymentBatchID            int64     `json:"payment_batch_id" db:"payment_batch_id"`
	GrossAmount               int64     `json:"gross_amount" db:"gross_amount"`
	FeeAmount                 int64     `json:"fee_amount" db:"fee_amount"`
	NetAmount                 int64     `json:"net_amount" db:"net_amount"`
	CreatedAt                 time.Time `json:"created_at" db:"created_at"`
	UpdatedAt                 time.Time `json:"updated_at" db:"updated_at"`

	Group               *ProviderSettlementGroup `json:"group,omitzero" model:"belongs_to,foreign_key=provider_settlement_group_id"`
	PaystackTransaction *PaystackTransaction     `json:"paystack_transaction,omitzero" model:"belongs_to"`
}
