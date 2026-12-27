package models

import (
	"time"
	"uuid"

	"go.laravel.com/model"
)

type CampaignObligationWaiver struct {
	model.Model

	ID                   int64     `json:"id" db:"id"`
	FamilyID             int64     `json:"family_id" db:"family_id"`
	CampaignObligationID int64     `json:"campaign_obligation_id" db:"campaign_obligation_id"`
	Amount               int64     `json:"amount" db:"amount"`
	Reason               string    `json:"reason" db:"reason"`
	WaivedBy             *int64    `json:"waived_by" db:"waived_by"`
	RequestID            uuid.UUID `json:"request_id" db:"request_id"`
	CreatedAt            time.Time `json:"created_at" db:"created_at"`
	UpdatedAt            time.Time `json:"updated_at" db:"updated_at"`

	Obligation *CampaignObligation `json:"obligation,omitzero" model:"belongs_to,foreign_key=campaign_obligation_id"`
}
