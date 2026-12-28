package subscription

import (
	"database/sql"
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/familymw"
	"app/finance"
	"app/models"
	"app/paystack"
	"app/plans"
	"app/services"
)

type SubscribeForm struct {
	PlanID int64 `json:"plan_id"`
}

func (f *SubscribeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PlanID, rule.Required, rule.Min(1)),
	)
}

// Index displays subscription plans and current family billing state.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := CurrentFamily(r)

	var (
		access      *plans.Entitlements
		currentPlan *models.PlatformPlan
		adminAssign bool
		billedName  *string
		memberCount int
		periodEnd   *string
		subStatus   = "free"
		canCancel   bool
	)

	if family != nil {
		ent, err := plans.ForFamily(r, family)
		if err != nil {
			return web.Fail(err)
		}
		access = &ent
		currentPlan = ent.Plan
		adminAssign = family.PlatformPlanOverrideID != nil
		if adminAssign && family.PlatformPlanID != nil {
			if bp, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanID).First(r); err == nil {
				n := bp.Name
				billedName = &n
			}
		}
		count, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			Count(r)
		if err != nil {
			return web.Fail(err)
		}
		memberCount = count
		if family.SubscriptionStatus != "" {
			subStatus = family.SubscriptionStatus
		}
		if family.CurrentPeriodEnd != nil {
			s := family.CurrentPeriodEnd.UTC().Format("2006-01-02")
			periodEnd = &s
		}
		canCancel = user != nil && user.IsAdmin() &&
			family.PaystackSubscriptionCode != nil &&
			family.PaystackSubscriptionEmailToken != nil &&
			family.SubscriptionStatus != "cancelled"
	}

	activePlans, err := model.Query[models.PlatformPlan]().
		WhereEq("is_active", true).
		OrderBy("sort_order").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	cards := make([]plans.SubscriptionCardData, 0, len(activePlans))
	for _, p := range activePlans {
		cards = append(cards, plans.SubscriptionCard(p, currentPlan))
	}

	var currentPlanSummary map[string]any
	if currentPlan != nil {
		currentPlanSummary = map[string]any{
			"id":    currentPlan.ID,
			"name":  currentPlan.Name,
			"slug":  currentPlan.Slug,
			"price": currentPlan.Price,
		}
	}

	var trial any
	if access != nil {
		trial = access.Trial
	}

	return inertia.Render("Subscription/Index", inertia.Props{
		"plans":                   cards,
		"trial":                   trial,
		"current_plan":            currentPlanSummary,
		"admin_assigned_plan":     adminAssign,
		"billed_plan_name":        billedName,
		"can_cancel_subscription": canCancel,
		"subscription_status":     subStatus,
		"current_period_end":      periodEnd,
		"member_count":            memberCount,
		"is_admin":                user != nil && user.IsAdmin(),
		"paystack_public_key":     paystack.ConfigFromEnv().PublicKey,
		"available_features":      plans.FeatureLabels(),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SubscribeForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := CurrentFamily(r)
	if family == nil {
		return web.JSON(map[string]string{
			"message": "You must belong to a family to subscribe.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	if family.PlatformPlanOverrideID != nil {
		return web.JSON(map[string]string{
			"message": "Contact the platform team to change your assigned plan.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	plan, err := model.Query[models.PlatformPlan]().WhereEq("id", form.PlanID).First(r)
	if errors.Is(err, sql.ErrNoRows) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if plan.IsFree() {
		return web.JSON(map[string]string{
			"message": "Cannot subscribe to the free plan via payment.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	callbackURL := "/f/" + family.Slug + "/subscription/callback"
	if urls.Has(r, "subscription.callback") {
		if u, err := urls.Route(r, "subscription.callback", "current_family", family.Slug); err == nil {
			callbackURL = u
		}
	}

	result, err := finance.SubscribeFamilyToPlan(r, services.From(r).Paystack, user, family, &plan, callbackURL)
	if err != nil {
		r.Report(err)
		return web.JSON(map[string]string{
			"message": "Failed to initialize subscription. Please try again.",
		}).WithStatus(http.StatusInternalServerError)
	}

	return web.JSON(result)
}

func CurrentFamily(r *web.Request) *models.Family {
	family, err := familymw.RequireFamily(r)
	if err != nil {
		return nil
	}
	return family
}

func RedirectIndex(r *web.Request, slug string) *web.Response {
	if slug != "" && urls.Has(r, "subscription.index") {
		return web.RedirectRoute("subscription.index", "current_family", slug)
	}
	if slug != "" {
		return web.Redirect("/f/" + slug + "/subscription")
	}
	return web.Redirect("/subscription")
}
