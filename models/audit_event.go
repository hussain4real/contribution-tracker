package models

import (
	"context"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var ErrAuditEventAppendOnly = errors.New("audit events are append-only and cannot be modified or deleted")

type AuditEvent struct {
	model.Model

	ID            int64                    `json:"id" db:"id"`
	FamilyID      *int64                   `json:"family_id" db:"family_id"`
	ActorID       *int64                   `json:"actor_id" db:"actor_id"`
	Action        string                   `json:"action" db:"action"`
	AuditableType string                   `json:"auditable_type" db:"auditable_type"`
	AuditableID   int64                    `json:"auditable_id" db:"auditable_id"`
	RequestID     uuid.UUID                `json:"request_id" db:"request_id"`
	Before        *db.JSON[map[string]any] `json:"before" db:"before"`
	After         *db.JSON[map[string]any] `json:"after" db:"after"`
	Metadata      *db.JSON[map[string]any] `json:"metadata" db:"metadata"`
	CreatedAt     time.Time                `json:"created_at" db:"created_at,default"`

	Family *Family `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Actor  *User   `json:"actor,omitzero" model:"belongs_to,foreign_key=actor_id"`
}

func (AuditEvent) TableName() string {
	return "audit_events"
}

func (e *AuditEvent) Updating(_ context.Context, _ db.Values) error {
	return ErrAuditEventAppendOnly
}

func (e *AuditEvent) Deleting(_ context.Context) error {
	return ErrAuditEventAppendOnly
}
