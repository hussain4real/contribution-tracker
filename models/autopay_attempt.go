package models

import (
	"time"

	"go.laravel.com/model"

	"app/enums"
)

type AutopayAttempt struct {
	model.Model

	ID                    int64                      `json:"id" db:"id"`
	AutopayMandateID      int64                      `json:"autopay_mandate_id" db:"autopay_mandate_id"`
	FamilyID              int64                      `json:"family_id" db:"family_id"`
	BillingPeriod         string                     `json:"billing_period" db:"billing_period"`
	AttemptNumber         int                        `json:"attempt_number" db:"attempt_number"`
	Reference             string                     `json:"reference" db:"reference"`
	Amount                int64                      `json:"amount" db:"amount"`
	GrossAmountKobo       int64                      `json:"gross_amount_kobo" db:"gross_amount_kobo"`
	Status                enums.AutopayAttemptStatus `json:"status" db:"status,default"`
	PaystackTransactionID *int64                     `json:"paystack_transaction_id" db:"paystack_transaction_id"`
	ProviderStatus        *string                    `json:"provider_status" db:"provider_status"`
	ChallengeURL          *string                    `json:"challenge_url" db:"challenge_url"`
	FailureReason         *string                    `json:"failure_reason" db:"failure_reason"`
	AttemptedAt           *time.Time                 `json:"attempted_at" db:"attempted_at"`
	CompletedAt           *time.Time                 `json:"completed_at" db:"completed_at"`
	CreatedAt             time.Time                  `json:"created_at" db:"created_at"`
	UpdatedAt             time.Time                  `json:"updated_at" db:"updated_at"`

	Mandate     *AutopayMandate      `json:"mandate,omitzero" model:"belongs_to,foreign_key=autopay_mandate_id"`
	Transaction *PaystackTransaction `json:"transaction,omitzero" model:"belongs_to,foreign_key=paystack_transaction_id"`
}
