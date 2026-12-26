package models

import (
	"time"

	"go.laravel.com/model"
)

type PaymentReceiptDelivery struct {
	model.Model

	ID                int64      `json:"id" db:"id"`
	PaymentBatchID    int64      `json:"payment_batch_id" db:"payment_batch_id"`
	Channel           string     `json:"channel" db:"channel"`
	Status            string     `json:"status" db:"status"`
	ProviderMessageID *string    `json:"provider_message_id" db:"provider_message_id"`
	AttemptedAt       *time.Time `json:"attempted_at" db:"attempted_at"`
	AcceptedAt        *time.Time `json:"accepted_at" db:"accepted_at"`
	FailedAt          *time.Time `json:"failed_at" db:"failed_at"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`

	PaymentBatch *PaymentBatch `json:"payment_batch,omitzero" model:"belongs_to,foreign_key=payment_batch_id"`
}

func (PaymentReceiptDelivery) TableName() string {
	return "payment_receipt_deliveries"
}

func (d PaymentReceiptDelivery) DisplayStatus(providerStatus string) string {
	return deliveryDisplayStatus(d.Channel, d.Status, providerStatus)
}

func (d PaymentReceiptDelivery) FailureReason(providerStatus, errorCode string) string {
	return deliveryFailureReason(d.DisplayStatus(providerStatus), errorCode)
}
