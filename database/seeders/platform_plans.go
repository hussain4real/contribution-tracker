package seeders

import (
	"context"
	"encoding/json"
	"time"

	"go.laravel.com/db"
)

const (
	PlanFree         = "free"
	PlanFamily       = "family"
	PlanGrowth       = "growth"
	PlanOrganization = "organization"
)

var freeFeatures = []string{
	"basic_contributions",
	"manual_payments",
}

var allPaidFeatures = []string{
	"basic_contributions",
	"manual_payments",
	"online_payments",
	"email_reminders",
	"web_push_reminders",
	"whatsapp_reminders",
	"whatsapp_messaging",
	"reports",
	"exports",
	"reconciliation",
	"campaigns",
	"payment_proofs",
	"disputes",
	"autopay",
	"expense_approvals",
	"ai_assistant",
	"priority_support",
	"branches",
	"custom_roles",
}

type platformPlanSeed struct {
	Name       string
	Slug       string
	Price      int64
	MaxMembers int64
	Features   []string
	SortOrder  int
}

func platformPlans(ctx context.Context) error {
	now := time.Now().UTC()
	plans := []platformPlanSeed{
		{Name: "Free", Slug: PlanFree, Price: 0, MaxMembers: 5, Features: freeFeatures, SortOrder: 0},
		{Name: "Family", Slug: PlanFamily, Price: 3000, MaxMembers: 25, Features: allPaidFeatures, SortOrder: 1},
		{Name: "Growth", Slug: PlanGrowth, Price: 7500, MaxMembers: 75, Features: allPaidFeatures, SortOrder: 2},
		{Name: "Organization", Slug: PlanOrganization, Price: 20000, MaxMembers: 250, Features: allPaidFeatures, SortOrder: 3},
	}

	for _, plan := range plans {
		featuresJSON, err := json.Marshal(plan.Features)
		if err != nil {
			return err
		}

		values := db.Values{
			"name":        plan.Name,
			"price":       plan.Price,
			"max_members": plan.MaxMembers,
			"features":    string(featuresJSON),
			"is_active":   true,
			"sort_order":  plan.SortOrder,
			"updated_at":  now,
		}

		exists, err := db.Table("platform_plans").WhereEq("slug", plan.Slug).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			if _, err := db.Table("platform_plans").WhereEq("slug", plan.Slug).Update(ctx, values); err != nil {
				return err
			}
			continue
		}

		values["slug"] = plan.Slug
		values["created_at"] = now
		if err := db.Table("platform_plans").Insert(ctx, values); err != nil {
			return err
		}
	}

	_, err := db.Table("platform_plans").
		WhereIn("slug", []string{"starter", "pro", "enterprise"}).
		Update(ctx, db.Values{
			"is_active":  false,
			"updated_at": now,
		})

	return err
}
