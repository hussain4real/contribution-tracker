package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

type Campaign struct {
	model.Model

	ID                  int64                         `json:"id" db:"id"`
	FamilyID            int64                         `json:"family_id" db:"family_id"`
	BranchID            *int64                        `json:"branch_id" db:"branch_id"`
	CreatedBy           *int64                        `json:"created_by" db:"created_by"`
	Name                string                        `json:"name" db:"name"`
	Description         *string                       `json:"description" db:"description"`
	Status              enums.CampaignStatus          `json:"status" db:"status,default"`
	ScheduleType        enums.CampaignScheduleType    `json:"schedule_type" db:"schedule_type,default"`
	TargetAmount        *int64                        `json:"target_amount" db:"target_amount"`
	AmountPerObligation int64                         `json:"amount_per_obligation" db:"amount_per_obligation"`
	InstallmentCount    int                           `json:"installment_count" db:"installment_count,default"`
	InstallmentInterval *string                       `json:"installment_interval" db:"installment_interval"`
	StartsOn            date.Date                     `json:"starts_on" db:"starts_on"`
	DueDate             date.Date                     `json:"due_date" db:"due_date"`
	AssignmentScope     enums.CampaignAssignmentScope `json:"assignment_scope" db:"assignment_scope,default"`
	AssignmentConfig    *db.JSON[map[string]any]      `json:"assignment_config" db:"assignment_config"`
	ActivatedAt         *time.Time                    `json:"activated_at" db:"activated_at"`
	ClosedAt            *time.Time                    `json:"closed_at" db:"closed_at"`
	CancelledAt         *time.Time                    `json:"cancelled_at" db:"cancelled_at"`
	CancellationReason  *string                       `json:"cancellation_reason" db:"cancellation_reason"`
	IdempotencyKey      string                        `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt           time.Time                     `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time                     `json:"updated_at" db:"updated_at"`

	Obligations []CampaignObligation        `json:"obligations,omitzero" model:"has_many"`
	Allocations []CampaignPaymentAllocation `json:"allocations,omitzero" model:"has_many"`
}
