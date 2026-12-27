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

const ExpenseMorphType = "expense"

var (
	ErrExpenseImmutable   = errors.New("posted expenses are immutable")
	ErrExpenseUndeletable = errors.New("posted expenses cannot be deleted")
)

type Expense struct {
	model.Model

	ID                int64      `json:"id" db:"id"`
	FamilyID          *int64     `json:"family_id" db:"family_id"`
	BranchID          *int64     `json:"branch_id" db:"branch_id"`
	ExpenseRequestID  *int64     `json:"expense_request_id" db:"expense_request_id"`
	ExpenseCategoryID *int64     `json:"expense_category_id" db:"expense_category_id"`
	Amount            int64      `json:"amount" db:"amount"`
	Description       string     `json:"description" db:"description"`
	SpentAt           date.Date  `json:"spent_at" db:"spent_at"`
	RecordedBy        *int64     `json:"recorded_by" db:"recorded_by"`
	IdempotencyKey    *uuid.UUID `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`

	Category  *ExpenseCategory  `json:"category,omitzero" model:"belongs_to,foreign_key=expense_category_id"`
	Documents []ExpenseDocument `json:"documents,omitzero" model:"has_many"`
}

func (e *Expense) Updating(context.Context, db.Values) error {
	return ErrExpenseImmutable
}

func (e *Expense) Deleting(context.Context) error {
	return ErrExpenseUndeletable
}
