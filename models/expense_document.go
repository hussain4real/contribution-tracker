package models

import (
	"time"
	"uuid"

	"go.laravel.com/model"
)

type ExpenseDocument struct {
	model.Model

	ID               int64     `json:"id" db:"id"`
	FamilyID         int64     `json:"family_id" db:"family_id"`
	ExpenseRequestID *int64    `json:"expense_request_id" db:"expense_request_id"`
	ExpenseID        *int64    `json:"expense_id" db:"expense_id"`
	UploadedBy       *int64    `json:"uploaded_by" db:"uploaded_by"`
	IdempotencyKey   uuid.UUID `json:"idempotency_key" db:"idempotency_key"`
	Disk             string    `json:"disk" db:"disk"`
	Path             string    `json:"path" db:"path"`
	Filename         string    `json:"filename" db:"filename"`
	MimeType         string    `json:"mime_type" db:"mime_type"`
	Size             int64     `json:"size" db:"size"`
	SHA256           string    `json:"sha256" db:"sha256"`
	Ready            bool      `json:"ready" db:"ready,default"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
}
