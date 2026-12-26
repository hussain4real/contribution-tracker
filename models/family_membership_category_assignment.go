package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type FamilyMembershipCategoryAssignment struct {
	model.Model

	ID                 int64      `json:"id" db:"id"`
	FamilyMembershipID int64      `json:"family_membership_id" db:"family_membership_id"`
	FamilyCategoryID   int64      `json:"family_category_id" db:"family_category_id"`
	AssignedBy         *int64     `json:"assigned_by" db:"assigned_by"`
	CategoryName       string     `json:"category_name" db:"category_name"`
	CategorySlug       string     `json:"category_slug" db:"category_slug"`
	MonthlyAmount      int64      `json:"monthly_amount" db:"monthly_amount"`
	EffectiveFrom      date.Date  `json:"effective_from" db:"effective_from"`
	EffectiveUntil     *date.Date `json:"effective_until" db:"effective_until"`
	CreatedAt          time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at" db:"updated_at"`

	Membership *FamilyMembership `json:"membership,omitzero" model:"belongs_to,foreign_key=family_membership_id"`
	Category   *FamilyCategory   `json:"category,omitzero" model:"belongs_to,foreign_key=family_category_id"`
	Assigner   *User             `json:"assigner,omitzero" model:"belongs_to,foreign_key=assigned_by"`
}

func (FamilyMembershipCategoryAssignment) TableName() string {
	return "family_membership_category_assignments"
}

func CategoryAssignmentEffectiveOn(d date.Date) func(*model.Builder[FamilyMembershipCategoryAssignment]) *model.Builder[FamilyMembershipCategoryAssignment] {
	return func(q *model.Builder[FamilyMembershipCategoryAssignment]) *model.Builder[FamilyMembershipCategoryAssignment] {
		return q.WhereLe("effective_from", d).
			WhereGroup(func(q *model.Builder[FamilyMembershipCategoryAssignment]) *model.Builder[FamilyMembershipCategoryAssignment] {
				return q.WhereNull("effective_until").OrWhereGe("effective_until", d)
			})
	}
}
