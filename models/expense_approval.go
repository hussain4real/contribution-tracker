package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var ErrExpenseDecisionImmutable = errors.New("expense decisions are immutable")

type ExpenseApproval struct {
	model.Model

	ID               int64     `json:"id" db:"id"`
	FamilyID         int64     `json:"family_id" db:"family_id"`
	ExpenseRequestID int64     `json:"expense_request_id" db:"expense_request_id"`
	UserID           int64     `json:"user_id" db:"user_id"`
	Decision         string    `json:"decision" db:"decision"`
	Reason           *string   `json:"reason" db:"reason"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
}

func (a *ExpenseApproval) Updating(context.Context, db.Values) error {
	return ErrExpenseDecisionImmutable
}

func (a *ExpenseApproval) Deleting(context.Context) error {
	return ErrExpenseDecisionImmutable
}
