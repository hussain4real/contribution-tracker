package subscription

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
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

type CallbackQuery struct {
	Reference string `json:"reference"`
}

// Index displays subscription plans and current family billing state.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := currentFamily(r, user)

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

// Subscribe initializes a Paystack subscription checkout session.
func Subscribe(r *web.Request) *web.Response {
	form, err := r.Validate[SubscribeForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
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

// Callback verifies a Paystack subscription payment and activates the family plan.
func Callback(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	slug := ""
	if family != nil {
		slug = family.Slug
	}

	query, err := r.Query[CallbackQuery]()
	if err != nil {
		return web.Fail(err)
	}
	reference := strings.TrimSpace(query.Reference)
	if reference == "" {
		return redirectIndex(r, slug).With("error", "No payment reference received.")
	}

	tx, err := model.Query[models.PaystackTransaction]().WhereEq("reference", reference).First(r)
	if errors.Is(err, sql.ErrNoRows) {
		return redirectIndex(r, slug).With("error", "Payment reference not found.")
	}
	if err != nil {
		return web.Fail(err)
	}

	verification, err := services.From(r).Paystack.VerifyTransaction(r, reference)
	if err != nil {
		r.Report(err)
		return redirectIndex(r, slug).With("error", "Could not verify payment. Please contact support if you were charged.")
	}

	data, _ := verification["data"].(map[string]any)
	status, _ := data["status"].(string)
	if status != "success" {
		return redirectIndex(r, slug).With("error", "Payment was not successful. Please try again.")
	}

	respJSON, _ := json.Marshal(data)
	updated, err := model.Query[models.PaystackTransaction]().
		WhereEq("reference", reference).
		WhereEq("status", enums.TransactionStatusPending).
		Update(r, db.Values{
			"status":            enums.TransactionStatusSuccess,
			"paystack_response": string(respJSON),
			"updated_at":        date.Now(r),
		})
	if err != nil {
		return web.Fail(err)
	}
	if updated == 0 {
		return redirectIndex(r, slug).With("success", "Subscription is already active.")
	}

	targetFamily, err := model.Query[models.Family]().WhereEq("id", tx.FamilyID).First(r)
	if err == nil && tx.Metadata != nil && tx.Metadata.V != nil {
		if planID, ok := toInt64(tx.Metadata.V["plan_id"]); ok && planID > 0 {
			var periodEnd *time.Time
			if paidAtRaw, ok := data["paid_at"].(string); ok && paidAtRaw != "" {
				if parsed, err := time.Parse(time.RFC3339, paidAtRaw); err == nil {
					next := parsed.UTC().AddDate(0, 1, 0)
					periodEnd = &next
				}
			}
			_ = model.Update(r, &targetFamily, db.Values{
				"platform_plan_id":    planID,
				"subscription_status": "active",
				"current_period_end":  periodEnd,
				"updated_at":          date.Now(r),
			})
		}
	}

	return redirectIndex(r, slug).With("success", "Subscription activated successfully!")
}

// Cancel disables the active Paystack subscription for the family.
func Cancel(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.IsAdmin() {
		return web.Abort(http.StatusForbidden)
	}

	family := currentFamily(r, user)
	if family == nil || family.PaystackSubscriptionCode == nil || *family.PaystackSubscriptionCode == "" ||
		family.PaystackSubscriptionEmailToken == nil || *family.PaystackSubscriptionEmailToken == "" {
		slug := ""
		if family != nil {
			slug = family.Slug
		}
		return redirectIndex(r, slug).With("error", "No active subscription to cancel.")
	}

	if _, err := services.From(r).Paystack.DisableSubscription(r, map[string]any{
		"code":  *family.PaystackSubscriptionCode,
		"token": *family.PaystackSubscriptionEmailToken,
	}); err != nil {
		r.Report(err)
		return redirectIndex(r, family.Slug).With("error", "Failed to cancel subscription. Please try again.")
	}

	if err := model.Update(r, family, db.Values{
		"subscription_status": "cancelled",
		"updated_at":          date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}

	return redirectIndex(r, family.Slug).With("success", "Subscription cancelled. You will retain access until the end of the current billing period.")
}

func currentFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user == nil {
		return nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	return user.Family
}

func redirectIndex(r *web.Request, slug string) *web.Response {
	if slug != "" && urls.Has(r, "subscription.index") {
		return web.RedirectRoute("subscription.index", "current_family", slug)
	}
	if slug != "" {
		return web.Redirect("/f/" + slug + "/subscription")
	}
	return web.Redirect("/subscription")
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case string:
		parsed, err := strconv.ParseInt(n, 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}
