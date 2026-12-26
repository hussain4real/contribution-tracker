package models

import (
	"context"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

const FundAdjustmentMorphType = "fund_adjustment"

var ErrFundAdjustmentImmutable = errors.New("posted fund adjustments are immutable and cannot be modified or deleted")

type FundAdjustment struct {
	model.Model

	ID             int64      `json:"id" db:"id"`
	FamilyID       *int64     `json:"family_id" db:"family_id"`
	BranchID       *int64     `json:"branch_id" db:"branch_id"`
	Amount         int64      `json:"amount" db:"amount"`
	Description    string     `json:"description" db:"description"`
	RecordedAt     date.Date  `json:"recorded_at" db:"recorded_at"`
	RecordedBy     *int64     `json:"recorded_by" db:"recorded_by"`
	IdempotencyKey *uuid.UUID `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at"`

	Family   *Family       `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Branch   *FamilyBranch `json:"branch,omitzero" model:"belongs_to,foreign_key=branch_id"`
	Recorder *User         `json:"recorder,omitzero" model:"belongs_to,foreign_key=recorded_by"`
}

func (FundAdjustment) TableName() string {
	return "fund_adjustments"
}

func (FundAdjustment) MorphName() string {
	return FundAdjustmentMorphType
}

func (a *FundAdjustment) Updating(_ context.Context, _ db.Values) error {
	return ErrFundAdjustmentImmutable
}

func (a *FundAdjustment) Deleting(_ context.Context) error {
	return ErrFundAdjustmentImmutable
}

func FundAdjustmentsLatestFirst(q *model.Builder[FundAdjustment]) *model.Builder[FundAdjustment] {
	return q.OrderByDesc("recorded_at")
}
