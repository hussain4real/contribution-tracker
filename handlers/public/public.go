package public

import (
	"database/sql"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/plans"
)

func Welcome(r *web.Request) *web.Response {
	activePlans, err := model.Query[models.PlatformPlan]().
		WhereEq("is_active", true).
		OrderBy("sort_order").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	previewPlans := make([]plans.SubscriptionCardData, 0, len(activePlans))
	for _, p := range activePlans {
		previewPlans = append(previewPlans, plans.SubscriptionCard(p, nil))
	}

	return inertia.Render("Welcome", inertia.Props{
		"canRegister":         true,
		"pricingPreviewPlans": previewPlans,
		"availableFeatures":   plans.FeatureLabels(),
	})
}

func Pricing(r *web.Request) *web.Response {
	activePlans, err := model.Query[models.PlatformPlan]().
		WhereEq("is_active", true).
		OrderBy("sort_order").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	cards := make([]plans.SubscriptionCardData, 0, len(activePlans))
	for _, p := range activePlans {
		cards = append(cards, plans.SubscriptionCard(p, nil))
	}

	var currentFamilySlug *string
	if user := models.CurrentUser(r); user != nil {
		_ = model.LoadMissing(r, user, "current_family", "family")
		if user.CurrentFamily != nil {
			s := user.CurrentFamily.Slug
			currentFamilySlug = &s
		} else if user.Family != nil {
			s := user.Family.Slug
			currentFamilySlug = &s
		}
	}

	return inertia.Render("Pricing", inertia.Props{
		"plans":               cards,
		"available_features":  plans.FeatureLabels(),
		"canRegister":         true,
		"current_family_slug": currentFamilySlug,
	})
}

func Privacy(r *web.Request) *web.Response {
	return inertia.Render("Legal/Privacy")
}

func Terms(r *web.Request) *web.Response {
	return inertia.Render("Legal/Terms")
}

func DataDeletion(r *web.Request) *web.Response {
	return inertia.Render("Legal/DataDeletion")
}

func LegacyDashboard(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(403)
	}

	_ = model.LoadMissing(r, user, "current_family", "family")
	family := user.CurrentFamily
	if family == nil {
		family = user.Family
	}
	if family == nil {
		m, err := model.Query[models.FamilyMembership]().
			WhereEq("user_id", user.ID).
			WhereNull("archived_at").
			With("family").
			OrderBy("id").
			First(r)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return web.Fail(err)
		}
		if err == nil && m.Family != nil {
			family = m.Family
		}
	}

	if family == nil {
		return web.Redirect("/")
	}

	if (user.CurrentFamilyID == nil || *user.CurrentFamilyID != family.ID) ||
		(user.FamilyID == nil || *user.FamilyID != family.ID) {
		if err := model.Update(r, user, db.Values{
			"current_family_id": family.ID,
			"family_id":         family.ID,
		}); err != nil {
			return web.Fail(err)
		}
	}

	return web.Redirect("/f/" + family.Slug + "/dashboard")
}
