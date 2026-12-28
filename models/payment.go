package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

var ErrPaymentImmutable = errors.New("payment allocations are immutable and cannot be modified or deleted")

type Payment struct {
	model.Model

	ID             int64     `json:"id" db:"id"`
	ContributionID int64     `json:"contribution_id" db:"contribution_id"`
	PaymentBatchID *int64    `json:"payment_batch_id" db:"payment_batch_id"`
	Amount         int64     `json:"amount" db:"amount"`
	PaidAt         date.Date `json:"paid_at" db:"paid_at"`
	RecordedBy     *int64    `json:"recorded_by" db:"recorded_by"`
	Notes          *string   `json:"notes" db:"notes"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" db:"updated_at"`

	Contribution *Contribution `json:"contribution,omitzero" model:"belongs_to,foreign_key=contribution_id"`
	Batch        *PaymentBatch `json:"batch,omitzero" model:"belongs_to,foreign_key=payment_batch_id"`
	Recorder     *User         `json:"recorder,omitzero" model:"belongs_to,foreign_key=recorded_by"`
}

func (Payment) TableName() string {
	return "payments"
}

func (p *Payment) Updating(_ context.Context, _ db.Values) error {
	return ErrPaymentImmutable
}

func (p *Payment) Deleting(_ context.Context) error {
	return ErrPaymentImmutable
}

func (p Payment) Member() *User {
	if p.Contribution == nil {
		return nil
	}

	return p.Contribution.User
}

func (p Payment) PeriodLabel() string {
	if p.Contribution == nil {
		return ""
	}

	return p.Contribution.PeriodLabel()
}

func (Payment) Effective(q *model.Builder[Payment]) *model.Builder[Payment] {
	return q.WhereRaw(
		"(payments.payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))",
		PaymentBatchMorphType,
	)
}

func PaymentsRecordedBy(userID int64) func(*model.Builder[Payment]) *model.Builder[Payment] {
	return func(q *model.Builder[Payment]) *model.Builder[Payment] {
		return q.WhereEq("recorded_by", userID)
	}
}

func PaymentsPaidBetween(start, end date.Date) func(*model.Builder[Payment]) *model.Builder[Payment] {
	return func(q *model.Builder[Payment]) *model.Builder[Payment] {
		return q.WhereBetween("paid_at", start, end)
	}
}

func PaymentsLatestFirst(q *model.Builder[Payment]) *model.Builder[Payment] {
	return q.OrderByDesc("paid_at")
}
