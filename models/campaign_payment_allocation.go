package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

var (
	ErrCampaignPaymentAllocationImmutable   = errors.New("campaign payment allocations are immutable")
	ErrCampaignPaymentAllocationUndeletable = errors.New("campaign payment allocations cannot be deleted")
)

type CampaignPaymentAllocation struct {
	model.Model

	ID                   int64     `json:"id" db:"id"`
	FamilyID             int64     `json:"family_id" db:"family_id"`
	CampaignID           int64     `json:"campaign_id" db:"campaign_id"`
	CampaignObligationID int64     `json:"campaign_obligation_id" db:"campaign_obligation_id"`
	PaymentBatchID       int64     `json:"payment_batch_id" db:"payment_batch_id"`
	Amount               int64     `json:"amount" db:"amount"`
	PaidAt               date.Date `json:"paid_at" db:"paid_at"`
	RecordedBy           *int64    `json:"recorded_by" db:"recorded_by"`
	Notes                *string   `json:"notes" db:"notes"`
	CreatedAt            time.Time `json:"created_at" db:"created_at"`
	UpdatedAt            time.Time `json:"updated_at" db:"updated_at"`

	Campaign   *Campaign           `json:"campaign,omitzero" model:"belongs_to"`
	Obligation *CampaignObligation `json:"obligation,omitzero" model:"belongs_to,foreign_key=campaign_obligation_id"`
}

func (a *CampaignPaymentAllocation) Updating(context.Context, db.Values) error {
	return ErrCampaignPaymentAllocationImmutable
}

func (a *CampaignPaymentAllocation) Deleting(context.Context) error {
	return ErrCampaignPaymentAllocationUndeletable
}
