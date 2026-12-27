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

var (
	ErrReconciliationPeriodImmutable   = errors.New("closed reconciliation snapshots are immutable")
	ErrReconciliationPeriodUndeletable = errors.New("closed reconciliation periods cannot be deleted")
)

type ReconciliationPeriod struct {
	model.Model

	ID             int64                            `json:"id" db:"id"`
	FamilyID       int64                            `json:"family_id" db:"family_id"`
	BranchID       *int64                           `json:"branch_id" db:"branch_id"`
	StartsAt       date.Date                        `json:"starts_at" db:"starts_at"`
	EndsAt         date.Date                        `json:"ends_at" db:"ends_at"`
	Status         enums.ReconciliationPeriodStatus `json:"status" db:"status,default"`
	OpeningBalance *int64                           `json:"opening_balance" db:"opening_balance"`
	ClosingBalance *int64                           `json:"closing_balance" db:"closing_balance"`
	BankNet        *int64                           `json:"bank_net" db:"bank_net"`
	LedgerNet      *int64                           `json:"ledger_net" db:"ledger_net"`
	Variance       *int64                           `json:"variance" db:"variance"`
	ClosedAt       *time.Time                       `json:"closed_at" db:"closed_at"`
	ClosedBy       *int64                           `json:"closed_by" db:"closed_by"`
	ReopenedAt     *time.Time                       `json:"reopened_at" db:"reopened_at"`
	ReopenedBy     *int64                           `json:"reopened_by" db:"reopened_by"`
	ReopenReason   *string                          `json:"reopen_reason" db:"reopen_reason"`
	CreatedAt      time.Time                        `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time                        `json:"updated_at" db:"updated_at"`
}

func (p *ReconciliationPeriod) IsLocked() bool {
	return p.Status == enums.ReconciliationPeriodStatusClosed
}

func (p *ReconciliationPeriod) Updating(_ context.Context, values db.Values) error {
	if !p.IsLocked() {
		return nil
	}
	if !onlyAllowedColumns(values, "status", "reopened_at", "reopened_by", "reopen_reason", "updated_at") {
		return ErrReconciliationPeriodImmutable
	}
	return nil
}

func (p *ReconciliationPeriod) Deleting(context.Context) error {
	if p.IsLocked() {
		return ErrReconciliationPeriodUndeletable
	}
	return nil
}
