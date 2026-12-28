package models

import (
	"time"

	"go.laravel.com/model"
)

type FamilyBranch struct {
	model.Model

	ID           int64      `json:"id" db:"id"`
	FamilyID     int64      `json:"family_id" db:"family_id"`
	Name         string     `json:"name" db:"name"`
	Slug         string     `json:"slug" db:"slug"`
	Code         *string    `json:"code" db:"code"`
	IsHeadOffice bool       `json:"is_head_office" db:"is_head_office,default"`
	ArchivedAt   *time.Time `json:"archived_at" db:"archived_at"`
	ArchivedBy   *int64     `json:"archived_by" db:"archived_by"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`

	Family             *Family            `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Memberships        []BranchMembership `json:"memberships,omitzero" model:"has_many,foreign_key=branch_id"`
	PrimaryMemberships []FamilyMembership `json:"primary_memberships,omitzero" model:"has_many,foreign_key=primary_branch_id"`
}

func (FamilyBranch) TableName() string {
	return "family_branches"
}

func (b FamilyBranch) IsArchived() bool {
	return b.ArchivedAt != nil
}

func ActiveFamilyBranches(q *model.Builder[FamilyBranch]) *model.Builder[FamilyBranch] {
	return q.WhereNull("archived_at")
}
