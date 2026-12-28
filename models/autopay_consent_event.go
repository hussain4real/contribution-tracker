package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var (
	ErrAutopayConsentEventImmutable   = errors.New("autopay consent history is immutable")
	ErrAutopayConsentEventUndeletable = errors.New("autopay consent history cannot be deleted")
)

type AutopayConsentEvent struct {
	model.Model

	ID               int64                    `json:"id" db:"id"`
	AutopayMandateID int64                    `json:"autopay_mandate_id" db:"autopay_mandate_id"`
	FamilyID         int64                    `json:"family_id" db:"family_id"`
	ActorID          *int64                   `json:"actor_id" db:"actor_id"`
	EventType        string                   `json:"event_type" db:"event_type"`
	Metadata         *db.JSON[map[string]any] `json:"metadata" db:"metadata"`
	IPAddress        *string                  `json:"ip_address" db:"ip_address"`
	UserAgent        *string                  `json:"user_agent" db:"user_agent"`
	CreatedAt        time.Time                `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time                `json:"updated_at" db:"updated_at"`

	Mandate *AutopayMandate `json:"mandate,omitzero" model:"belongs_to,foreign_key=autopay_mandate_id"`
}

func (e *AutopayConsentEvent) Updating(context.Context, db.Values) error {
	return ErrAutopayConsentEventImmutable
}

func (e *AutopayConsentEvent) Deleting(context.Context) error {
	return ErrAutopayConsentEventUndeletable
}
