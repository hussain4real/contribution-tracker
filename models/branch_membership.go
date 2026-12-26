package models

import (
	"time"

	"go.laravel.com/model"
)

type BranchMembership struct {
	model.Model

	ID                 int64     `json:"id" db:"id"`
	FamilyID           int64     `json:"family_id" db:"family_id"`
	BranchID           int64     `json:"branch_id" db:"branch_id"`
	FamilyMembershipID int64     `json:"family_membership_id" db:"family_membership_id"`
	IsPrimary          bool      `json:"is_primary" db:"is_primary,default"`
	IsBranchOfficer    bool      `json:"is_branch_officer" db:"is_branch_officer,default"`
	CreatedAt          time.Time `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time `json:"updated_at" db:"updated_at"`

	Family           *Family           `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Branch           *FamilyBranch     `json:"branch,omitzero" model:"belongs_to,foreign_key=branch_id"`
	FamilyMembership *FamilyMembership `json:"family_membership,omitzero" model:"belongs_to,foreign_key=family_membership_id"`
}

func (BranchMembership) TableName() string {
	return "branch_memberships"
}
