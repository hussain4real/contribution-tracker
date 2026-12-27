package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

const PaymentBatchMorphType = "payment_batch"

var ErrPaymentBatchImmutable = errors.New("posted payment batches are immutable and cannot be modified or deleted")

type PaymentBatch struct {
	model.Model

	ID                 int64               `json:"id" db:"id"`
	FamilyID           int64               `json:"family_id" db:"family_id"`
	BranchID           *int64              `json:"branch_id" db:"branch_id"`
	FamilyMembershipID *int64              `json:"family_membership_id" db:"family_membership_id"`
	MemberName         string              `json:"member_name" db:"member_name"`
	TotalAmount        int64               `json:"total_amount" db:"total_amount"`
	PaidAt             date.Date           `json:"paid_at" db:"paid_at"`
	Method             enums.PaymentMethod `json:"method" db:"method"`
	Source             enums.PaymentSource `json:"source" db:"source"`
	Reference          *string             `json:"reference" db:"reference"`
	RecordedBy         *int64              `json:"recorded_by" db:"recorded_by"`
	Notes              *string             `json:"notes" db:"notes"`
	ReceiptNumber      int64               `json:"receipt_number" db:"receipt_number"`
	IdempotencyKey     string              `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt          time.Time           `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at" db:"updated_at"`

	Family            *Family                  `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Branch            *FamilyBranch            `json:"branch,omitzero" model:"belongs_to,foreign_key=branch_id"`
	Membership        *FamilyMembership        `json:"membership,omitzero" model:"belongs_to,foreign_key=family_membership_id"`
	Recorder          *User                    `json:"recorder,omitzero" model:"belongs_to,foreign_key=recorded_by"`
	Allocations       []Payment                `json:"allocations,omitzero" model:"has_many,foreign_key=payment_batch_id"`
	ReceiptDeliveries []PaymentReceiptDelivery `json:"receipt_deliveries,omitzero" model:"has_many,foreign_key=payment_batch_id"`
}

func (PaymentBatch) TableName() string {
	return "payment_batches"
}

func (PaymentBatch) MorphName() string {
	return PaymentBatchMorphType
}

func (b *PaymentBatch) Updating(_ context.Context, _ db.Values) error {
	return ErrPaymentBatchImmutable
}

func (b *PaymentBatch) Deleting(_ context.Context) error {
	return ErrPaymentBatchImmutable
}
