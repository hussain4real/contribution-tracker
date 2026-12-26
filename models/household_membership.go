package models

import (
	"time"

	"go.laravel.com/model"
)

type HouseholdMembership struct {
	model.Model

	ID                 int64     `json:"id" db:"id"`
	FamilyID           int64     `json:"family_id" db:"family_id"`
	HouseholdID        int64     `json:"household_id" db:"household_id"`
	FamilyMembershipID int64     `json:"family_membership_id" db:"family_membership_id"`
	CreatedAt          time.Time `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time `json:"updated_at" db:"updated_at"`

	Family           *Family           `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Household        *Household        `json:"household,omitzero" model:"belongs_to,foreign_key=household_id"`
	FamilyMembership *FamilyMembership `json:"family_membership,omitzero" model:"belongs_to,foreign_key=family_membership_id"`
}

func (HouseholdMembership) TableName() string {
	return "household_memberships"
}
