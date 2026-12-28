package models

import (
	"time"

	"go.laravel.com/model"
)

type Household struct {
	model.Model

	ID                       int64      `json:"id" db:"id"`
	FamilyID                 int64      `json:"family_id" db:"family_id"`
	Name                     string     `json:"name" db:"name"`
	PrimaryPayerMembershipID *int64     `json:"primary_payer_membership_id" db:"primary_payer_membership_id"`
	ArchivedAt               *time.Time `json:"archived_at" db:"archived_at"`
	CreatedBy                *int64     `json:"created_by" db:"created_by"`
	CreatedAt                time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at" db:"updated_at"`

	Family       *Family               `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	PrimaryPayer *FamilyMembership     `json:"primary_payer,omitzero" model:"belongs_to,foreign_key=primary_payer_membership_id"`
	Creator      *User                 `json:"creator,omitzero" model:"belongs_to,foreign_key=created_by"`
	Memberships  []HouseholdMembership `json:"memberships,omitzero" model:"has_many,foreign_key=household_id"`
}

func (Household) TableName() string {
	return "households"
}

func (h Household) IsArchived() bool {
	return h.ArchivedAt != nil
}

func ActiveHouseholds(q *model.Builder[Household]) *model.Builder[Household] {
	return q.WhereNull("archived_at")
}
