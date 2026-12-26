package models

import (
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type ExpenseTemplate struct {
	model.Model

	ID                int64      `json:"id" db:"id"`
	FamilyID          int64      `json:"family_id" db:"family_id"`
	ExpenseCategoryID *int64     `json:"expense_category_id" db:"expense_category_id"`
	Amount            int64      `json:"amount" db:"amount"`
	Description       string     `json:"description" db:"description"`
	DayOfMonth        int        `json:"day_of_month" db:"day_of_month"`
	NextRunOn         *date.Date `json:"next_run_on" db:"next_run_on"`
	IdempotencyKey    uuid.UUID  `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`

	Category *ExpenseCategory `json:"category,omitzero" model:"belongs_to,foreign_key=expense_category_id"`
}
