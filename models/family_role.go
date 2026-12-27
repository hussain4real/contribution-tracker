package models

import (
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

const (
	FamilyRoleSystemOwner              = "owner"
	FamilyRoleSystemAdmin              = "admin"
	FamilyRoleSystemFinancialSecretary = "financial_secretary"
	FamilyRoleSystemMember             = "member"
)

type FamilyRole struct {
	model.Model

	ID          int64             `json:"id" db:"id"`
	FamilyID    int64             `json:"family_id" db:"family_id"`
	Name        string            `json:"name" db:"name"`
	Slug        string            `json:"slug" db:"slug"`
	IsSystem    bool              `json:"is_system" db:"is_system,default"`
	SystemKey   *string           `json:"system_key" db:"system_key"`
	AllBranches *bool             `json:"all_branches" db:"all_branches,default"`
	Permissions db.JSON[[]string] `json:"permissions" db:"permissions"`
	CreatedAt   time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at" db:"updated_at"`

	Family      *Family            `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Memberships []FamilyMembership `json:"memberships,omitzero" model:"has_many,foreign_key=family_role_id"`
}

func (FamilyRole) TableName() string {
	return "family_roles"
}

func (r FamilyRole) AllowsAllBranches() bool {
	return r.AllBranches == nil || *r.AllBranches
}

func (r FamilyRole) IsOwnerTemplate() bool {
	return r.IsSystem && r.SystemKey != nil && *r.SystemKey == FamilyRoleSystemOwner
}

func (r FamilyRole) HasPermission(permission enums.FamilyPermission) bool {
	if r.IsOwnerTemplate() {
		return true
	}

	return slices.Contains(r.Permissions.V, string(permission))
}
