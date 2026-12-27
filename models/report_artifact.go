package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

type ReportArtifact struct {
	model.Model

	ID          int64                   `json:"id" db:"id"`
	UUID        uuid.UUID               `json:"uuid" db:"uuid"`
	FamilyID    int64                   `json:"family_id" db:"family_id"`
	BranchID    *int64                  `json:"branch_id" db:"branch_id"`
	RequestedBy *int64                  `json:"requested_by" db:"requested_by"`
	Type        enums.ReportType        `json:"type" db:"type"`
	Format      enums.ReportFormat      `json:"format" db:"format"`
	Filters     db.JSON[map[string]any] `json:"filters" db:"filters"`
	FilterHash  string                  `json:"filter_hash" db:"filter_hash"`
	Disk        string                  `json:"disk" db:"disk,default"`
	Path        string                  `json:"path" db:"path"`
	Filename    string                  `json:"filename" db:"filename"`
	MimeType    string                  `json:"mime_type" db:"mime_type"`
	Size        int64                   `json:"size" db:"size"`
	ExpiresAt   *time.Time              `json:"expires_at" db:"expires_at"`
	CreatedAt   time.Time               `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at" db:"updated_at"`

	Deliveries []ReportDelivery `json:"deliveries,omitzero" model:"has_many"`
}

func (ReportArtifact) RouteKeyName() string {
	return "uuid"
}
