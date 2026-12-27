package models

import (
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
)

type ReportDelivery struct {
	model.Model

	ID               int64                      `json:"id" db:"id"`
	UUID             uuid.UUID                  `json:"uuid" db:"uuid"`
	ReportScheduleID int64                      `json:"report_schedule_id" db:"report_schedule_id"`
	ReportArtifactID *int64                     `json:"report_artifact_id" db:"report_artifact_id"`
	BranchID         *int64                     `json:"branch_id" db:"branch_id"`
	PeriodStart      date.Date                  `json:"period_start" db:"period_start"`
	PeriodEnd        date.Date                  `json:"period_end" db:"period_end"`
	Channel          string                     `json:"channel" db:"channel"`
	Recipient        string                     `json:"recipient" db:"recipient"`
	Status           enums.ReportDeliveryStatus `json:"status" db:"status"`
	IdempotencyKey   string                     `json:"idempotency_key" db:"idempotency_key"`
	AttemptedAt      *time.Time                 `json:"attempted_at" db:"attempted_at"`
	SentAt           *time.Time                 `json:"sent_at" db:"sent_at"`
	FailedAt         *time.Time                 `json:"failed_at" db:"failed_at"`
	Error            *string                    `json:"error" db:"error"`
	CreatedAt        time.Time                  `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time                  `json:"updated_at" db:"updated_at"`

	Schedule *ReportSchedule `json:"schedule,omitzero" model:"belongs_to,foreign_key=report_schedule_id"`
	Artifact *ReportArtifact `json:"artifact,omitzero" model:"belongs_to,foreign_key=report_artifact_id"`
}

func (ReportDelivery) RouteKeyName() string {
	return "uuid"
}
