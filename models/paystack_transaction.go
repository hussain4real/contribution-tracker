package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

type PaystackTransaction struct {
	model.Model

	ID                int64                    `json:"id" db:"id"`
	Reference         string                   `json:"reference" db:"reference"`
	UserID            int64                    `json:"user_id" db:"user_id"`
	FamilyID          int64                    `json:"family_id" db:"family_id"`
	Type              enums.TransactionType    `json:"type" db:"type"`
	Amount            int64                    `json:"amount" db:"amount"`
	Status            enums.TransactionStatus  `json:"status" db:"status,default"`
	PaymentBatchID    *int64                   `json:"payment_batch_id" db:"payment_batch_id"`
	FeeExpenseID      *int64                   `json:"fee_expense_id" db:"fee_expense_id"`
	VerifiedAt        *time.Time               `json:"verified_at" db:"verified_at"`
	AllocatedAt       *time.Time               `json:"allocated_at" db:"allocated_at"`
	FailedAt          *time.Time               `json:"failed_at" db:"failed_at"`
	FailureReason     *string                  `json:"failure_reason" db:"failure_reason"`
	PaystackResponse  *db.JSON[map[string]any] `json:"paystack_response" db:"paystack_response"`
	Metadata          *db.JSON[map[string]any] `json:"metadata" db:"metadata"`
	GrossAmountKobo   *int64                   `json:"gross_amount_kobo" db:"gross_amount_kobo"`
	EstimatedFeeKobo  *int64                   `json:"estimated_fee_kobo" db:"estimated_fee_kobo"`
	ActualFeeKobo     *int64                   `json:"actual_fee_kobo" db:"actual_fee_kobo"`
	SettledAmountKobo *int64                   `json:"settled_amount_kobo" db:"settled_amount_kobo"`
	FeePolicy         string                   `json:"fee_policy" db:"fee_policy,default"`
	CreatedAt         time.Time                `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time                `json:"updated_at" db:"updated_at"`

	FeeExpense     *Expense                `json:"fee_expense,omitzero" model:"belongs_to,foreign_key=fee_expense_id"`
	SettlementItem *ProviderSettlementItem `json:"settlement_item,omitzero" model:"has_one"`
}

func (t *PaystackTransaction) IsPending() bool {
	return t.Status == enums.TransactionStatusPending ||
		t.Status == enums.TransactionStatusInitiated ||
		t.Status == enums.TransactionStatusVerified
}

func (t *PaystackTransaction) IsSuccessful() bool {
	return t.Status == enums.TransactionStatusSuccess || t.Status == enums.TransactionStatusAllocated
}

func (t *PaystackTransaction) IsFailed() bool {
	return t.Status == enums.TransactionStatusFailed
}

func (t *PaystackTransaction) ExpectedGrossAmountKobo() int64 {
	if t.GrossAmountKobo != nil {
		return *t.GrossAmountKobo
	}
	return t.Amount * 100
}

func (t *PaystackTransaction) ContributionAmountKobo() int64 {
	return t.Amount * 100
}
