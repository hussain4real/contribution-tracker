package models

import (
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type ExpenseRequest struct {
	model.Model

	ID                int64      `json:"id" db:"id"`
	FamilyID          int64      `json:"family_id" db:"family_id"`
	RequestedBy       *int64     `json:"requested_by" db:"requested_by"`
	ExpenseCategoryID *int64     `json:"expense_category_id" db:"expense_category_id"`
	ExpenseTemplateID *int64     `json:"expense_template_id" db:"expense_template_id"`
	TemplateMonth     *date.Date `json:"template_month" db:"template_month"`
	Amount            int64      `json:"amount" db:"amount"`
	Description       string     `json:"description" db:"description"`
	SpentAt           date.Date  `json:"spent_at" db:"spent_at"`
	Status            string     `json:"status" db:"status,default"`
	RequiredApprovals int        `json:"required_approvals" db:"required_approvals"`
	IdempotencyKey    uuid.UUID  `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`

	Category  *ExpenseCategory  `json:"category,omitzero" model:"belongs_to,foreign_key=expense_category_id"`
	Approvals []ExpenseApproval `json:"approvals,omitzero" model:"has_many"`
	Documents []ExpenseDocument `json:"documents,omitzero" model:"has_many"`
	Expense   *Expense          `json:"expense,omitzero" model:"has_one"`
}
