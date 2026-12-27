package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

// ContributionCategorySnapshot captures the category pricing effective for a contribution period.
type ContributionCategorySnapshot struct {
	FamilyCategoryID *int64
	CategoryName     *string
	CategorySlug     *string
	CategoryAmount   *int64
}

type FamilyMembership struct {
	model.Model

	ID                      int64                    `json:"id" db:"id"`
	FamilyID                int64                    `json:"family_id" db:"family_id"`
	UserID                  int64                    `json:"user_id" db:"user_id"`
	DisplayNameValue        *string                  `json:"display_name" db:"display_name"`
	Role                    enums.Role               `json:"role" db:"role"`
	FamilyRoleID            *int64                   `json:"family_role_id" db:"family_role_id"`
	Category                *enums.MemberCategory    `json:"category" db:"category"`
	FamilyCategoryID        *int64                   `json:"family_category_id" db:"family_category_id"`
	PrimaryBranchID         *int64                   `json:"primary_branch_id" db:"primary_branch_id"`
	ArchivedAt              *time.Time               `json:"archived_at" db:"archived_at"`
	ArchivedBy              *int64                   `json:"archived_by" db:"archived_by"`
	ArchiveReason           *string                  `json:"archive_reason" db:"archive_reason"`
	ReminderChannels        *db.JSON[[]string]       `json:"reminder_channels" db:"reminder_channels"`
	NotificationPreferences *db.JSON[map[string]any] `json:"notification_preferences" db:"notification_preferences"`
	CreatedAt               time.Time                `json:"created_at" db:"created_at"`
	UpdatedAt               time.Time                `json:"updated_at" db:"updated_at"`

	Family              *Family                              `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	User                *User                                `json:"user,omitzero" model:"belongs_to,foreign_key=user_id"`
	FamilyCategory      *FamilyCategory                      `json:"family_category,omitzero" model:"belongs_to,foreign_key=family_category_id"`
	FamilyRole          *FamilyRole                          `json:"family_role,omitzero" model:"belongs_to,foreign_key=family_role_id"`
	PrimaryBranch       *FamilyBranch                        `json:"primary_branch,omitzero" model:"belongs_to,foreign_key=primary_branch_id"`
	BranchMemberships   []BranchMembership                   `json:"branch_memberships,omitzero" model:"has_many,foreign_key=family_membership_id"`
	CategoryAssignments []FamilyMembershipCategoryAssignment `json:"category_assignments,omitzero" model:"has_many,foreign_key=family_membership_id"`
	HouseholdMembership *HouseholdMembership                 `json:"household_membership,omitzero" model:"has_one,foreign_key=family_membership_id"`
}

func (FamilyMembership) TableName() string {
	return "family_members"
}

func (m FamilyMembership) DisplayName() string {
	if m.DisplayNameValue != nil && *m.DisplayNameValue != "" {
		return *m.DisplayNameValue
	}
	if m.User != nil {
		return m.User.Name
	}

	return ""
}

func (m FamilyMembership) IsArchived() bool {
	return m.ArchivedAt != nil
}

func (m FamilyMembership) IsActive() bool {
	return m.ArchivedAt == nil
}

func (m FamilyMembership) MonthlyAmount() *int64 {
	if m.FamilyCategory != nil {
		return &m.FamilyCategory.MonthlyAmount
	}
	if m.Category != nil {
		amount := int64(m.Category.MonthlyAmount())
		return &amount
	}

	return nil
}

// ContributionCategorySnapshot resolves the category snapshot effective for year/month,
// honoring historical assignments before falling back to the membership's current category.
func (m FamilyMembership) ContributionCategorySnapshot(ctx context.Context, year, month int) ContributionCategorySnapshot {
	period := date.Date{Year: year, Month: time.Month(month), Day: 1}
	if assign, err := model.Query[FamilyMembershipCategoryAssignment]().
		WhereEq("family_membership_id", m.ID).
		Scope(CategoryAssignmentEffectiveOn(period)).
		OrderByDesc("effective_from").
		OrderByDesc("id").
		First(ctx); err == nil {
		catID := assign.FamilyCategoryID
		name := assign.CategoryName
		slug := assign.CategorySlug
		amt := assign.MonthlyAmount
		return ContributionCategorySnapshot{
			FamilyCategoryID: &catID,
			CategoryName:     &name,
			CategorySlug:     &slug,
			CategoryAmount:   &amt,
		}
	}

	if m.FamilyCategory != nil {
		catID := m.FamilyCategory.ID
		name := m.FamilyCategory.Name
		slug := m.FamilyCategory.Slug
		amt := m.FamilyCategory.MonthlyAmount
		return ContributionCategorySnapshot{
			FamilyCategoryID: &catID,
			CategoryName:     &name,
			CategorySlug:     &slug,
			CategoryAmount:   &amt,
		}
	}
	if m.FamilyCategoryID != nil {
		if cat, err := model.Query[FamilyCategory]().WhereEq("id", *m.FamilyCategoryID).First(ctx); err == nil {
			catID := cat.ID
			name := cat.Name
			slug := cat.Slug
			amt := cat.MonthlyAmount
			return ContributionCategorySnapshot{
				FamilyCategoryID: &catID,
				CategoryName:     &name,
				CategorySlug:     &slug,
				CategoryAmount:   &amt,
			}
		}
	}
	if m.Category != nil {
		name := m.Category.Label()
		slug := string(*m.Category)
		amt := int64(m.Category.MonthlyAmount())
		return ContributionCategorySnapshot{
			CategoryName:   &name,
			CategorySlug:   &slug,
			CategoryAmount: &amt,
		}
	}

	return ContributionCategorySnapshot{}
}

func (m FamilyMembership) CategoryLabel() *string {
	if m.FamilyCategory != nil {
		return &m.FamilyCategory.Name
	}
	if m.Category != nil {
		label := m.Category.Label()
		return &label
	}

	return nil
}

func ActiveFamilyMemberships(q *model.Builder[FamilyMembership]) *model.Builder[FamilyMembership] {
	return q.WhereNull("archived_at")
}

func ArchivedFamilyMemberships(q *model.Builder[FamilyMembership]) *model.Builder[FamilyMembership] {
	return q.WhereNotNull("archived_at")
}
