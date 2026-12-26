package models

import (
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type PlatformPlan struct {
	model.Model

	ID               int64              `json:"id" db:"id"`
	Name             string             `json:"name" db:"name"`
	Slug             string             `json:"slug" db:"slug"`
	Price            int64              `json:"price" db:"price,default"`
	MaxMembers       *int64             `json:"max_members" db:"max_members"`
	PaystackPlanCode *string            `json:"paystack_plan_code" db:"paystack_plan_code"`
	Features         *db.JSON[[]string] `json:"features" db:"features"`
	IsActive         *bool              `json:"is_active" db:"is_active,default"`
	SortOrder        int64              `json:"sort_order" db:"sort_order,default"`
	CreatedAt        time.Time          `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at" db:"updated_at"`

	Families           []Family `json:"families,omitzero" model:"has_many,foreign_key=platform_plan_id"`
	PlanOverrides      []Family `json:"plan_overrides,omitzero" model:"has_many,foreign_key=platform_plan_override_id"`
	FamiliesCount      *int     `json:"families_count,omitzero" model:"count"`
	PlanOverridesCount *int     `json:"plan_overrides_count,omitzero" model:"count"`
}

func (PlatformPlan) TableName() string {
	return "platform_plans"
}

func (p PlatformPlan) IsFree() bool {
	return p.Price == 0
}

func (p PlatformPlan) IsPaid() bool {
	return p.Price > 0
}

func (p PlatformPlan) HasUnlimitedMembers() bool {
	return p.MaxMembers == nil
}

func (p PlatformPlan) Active() bool {
	return p.IsActive == nil || *p.IsActive
}

func (p PlatformPlan) FormattedPrice() string {
	if p.IsFree() {
		return "Free"
	}

	return fmt.Sprintf("₦%s", formatWithCommasInt64(p.Price))
}

func formatWithCommasInt64(n int64) string {
	negative := n < 0
	if negative {
		n = -n
	}

	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if negative {
			return "-" + s
		}
		return s
	}

	var b strings.Builder
	if negative {
		b.WriteByte('-')
	}
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
		if len(s) > lead {
			b.WriteByte(',')
		}
	}
	for i := lead; i < len(s); i += 3 {
		if i > lead {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}

	return b.String()
}
