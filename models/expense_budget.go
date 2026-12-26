package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type ExpenseBudget struct {
	model.Model

	ID                int64     `json:"id" db:"id"`
	FamilyID          int64     `json:"family_id" db:"family_id"`
	ExpenseCategoryID int64     `json:"expense_category_id" db:"expense_category_id"`
	Month             date.Date `json:"month" db:"month"`
	Amount            int64     `json:"amount" db:"amount"`
	CreatedAt         time.Time `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time `json:"updated_at" db:"updated_at"`

	Category *ExpenseCategory `json:"category,omitzero" model:"belongs_to,foreign_key=expense_category_id"`
}
