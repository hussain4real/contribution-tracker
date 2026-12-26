package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type CampaignObligation struct {
	model.Model

	ID                 int64     `json:"id" db:"id"`
	FamilyID           int64     `json:"family_id" db:"family_id"`
	CampaignID         int64     `json:"campaign_id" db:"campaign_id"`
	InstallmentNumber  int       `json:"installment_number" db:"installment_number,default"`
	FamilyMembershipID *int64    `json:"family_membership_id" db:"family_membership_id"`
	HouseholdID        *int64    `json:"household_id" db:"household_id"`
	SubjectType        string    `json:"subject_type" db:"subject_type"`
	SubjectName        string    `json:"subject_name" db:"subject_name"`
	ExpectedAmount     int64     `json:"expected_amount" db:"expected_amount"`
	DueDate            date.Date `json:"due_date" db:"due_date"`
	MaterializationKey string    `json:"materialization_key" db:"materialization_key"`
	CreatedAt          time.Time `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time `json:"updated_at" db:"updated_at"`

	Campaign    *Campaign                   `json:"campaign,omitzero" model:"belongs_to"`
	Waivers     []CampaignObligationWaiver  `json:"waivers,omitzero" model:"has_many"`
	Allocations []CampaignPaymentAllocation `json:"allocations,omitzero" model:"has_many"`
}
