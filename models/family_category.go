package models

import (
	"fmt"
	"time"

	"go.laravel.com/model"
)

type FamilyCategory struct {
	model.Model

	ID            int64     `json:"id" db:"id"`
	FamilyID      int64     `json:"family_id" db:"family_id"`
	Name          string    `json:"name" db:"name"`
	Slug          string    `json:"slug" db:"slug"`
	MonthlyAmount int64     `json:"monthly_amount" db:"monthly_amount"`
	SortOrder     int64     `json:"sort_order" db:"sort_order,default"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time `json:"updated_at" db:"updated_at"`

	Family                *Family                              `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Memberships           []FamilyMembership                   `json:"memberships,omitzero" model:"has_many,foreign_key=family_category_id"`
	Assignments           []FamilyMembershipCategoryAssignment `json:"assignments,omitzero" model:"has_many,foreign_key=family_category_id"`
	ContributionSnapshots []Contribution                       `json:"contribution_snapshots,omitzero" model:"has_many,foreign_key=family_category_id"`
}

func (FamilyCategory) TableName() string {
	return "family_categories"
}

func (c FamilyCategory) LabelWithAmount(formatted string) string {
	return fmt.Sprintf("%s (%s/month)", c.Name, formatted)
}
