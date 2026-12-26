package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

type ReportSchedule struct {
	model.Model

	ID         int64                         `json:"id" db:"id"`
	FamilyID   int64                         `json:"family_id" db:"family_id"`
	BranchID   *int64                        `json:"branch_id" db:"branch_id"`
	CreatedBy  *int64                        `json:"created_by" db:"created_by"`
	Name       string                        `json:"name" db:"name"`
	ReportType enums.ReportType              `json:"report_type" db:"report_type"`
	Format     enums.ReportFormat            `json:"format" db:"format,default"`
	Filters    db.JSON[map[string]any]       `json:"filters" db:"filters"`
	Channels   db.JSON[[]string]             `json:"channels" db:"channels"`
	Recipients db.JSON[[]string]             `json:"recipients" db:"recipients"`
	Frequency  enums.ReportScheduleFrequency `json:"frequency" db:"frequency"`
	Timezone   string                        `json:"timezone" db:"timezone,default"`
	NextRunAt  time.Time                     `json:"next_run_at" db:"next_run_at"`
	LastRunAt  *time.Time                    `json:"last_run_at" db:"last_run_at"`
	IsActive   bool                          `json:"is_active" db:"is_active,default"`
	CreatedAt  time.Time                     `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time                     `json:"updated_at" db:"updated_at"`

	Deliveries []ReportDelivery `json:"deliveries,omitzero" model:"has_many"`
}
