package familymw

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/models"
)

const (
	planSlugFree   = "free"
	planSlugFamily = "family"

	freeMemberLimit   int64 = 5
	familyMemberLimit int64 = 25
)

var (
	defaultFreeFeatures = []string{
		"basic_contributions",
		"manual_payments",
	}

	defaultFamilyFeatures = []string{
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
)

type TrialInfo struct {
	Active       bool   `json:"active"`
	EndsAt       string `json:"ends_at"`
	FallbackPlan string `json:"fallback_plan"`
}

// FamilyAccess holds resolved plan entitlements for a family.
type FamilyAccess struct {
	Plan          *models.PlatformPlan
	Features      []string
	MaxMembers    *int64
	Inactive      bool
	Configured    bool
	EffectiveSlug string
	Trial         *TrialInfo
}

// EnsureFamilySubscription enforces family plan entitlements.
// When Strict is false and no plan or active free plan resolves, legacy pass-through applies.
// When Strict is true and Feature is non-empty, missing plan resolution fails closed (403/redirect).
// Resolved plans always enforce their explicit feature list.
type EnsureFamilySubscription struct {
	Feature string
	Strict  bool
}

func (m EnsureFamilySubscription) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}

	family := CurrentFamily(r)
	if family == nil {
		var err error
		family, _, err = authflowResolveFamily(r, user)
		if err != nil {
			return web.Fail(err)
		}
	}
	if family == nil {
		return next(r)
	}

	access, err := ResolveFamilyAccess(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return evaluateSubscriptionMiddleware(r, next, m, family, access)
}

func evaluateSubscriptionMiddleware(
	r *web.Request,
	next web.Next,
	m EnsureFamilySubscription,
	family *models.Family,
	access FamilyAccess,
) *web.Response {
	if !access.Configured {
		if m.Feature != "" && m.Strict {
			return subscriptionBlocked(r, family.Slug, "This feature is not available on your current plan. Please upgrade.")
		}
		return next(r)
	}

	if r.RouteIs("members.store", "members.create", "members.restore", "family.invitations.store") {
		if msg, err := memberLimitError(r, family, access); err != nil {
			return web.Fail(err)
		} else if msg != "" {
			return subscriptionBlocked(r, family.Slug, msg)
		}
	}

	if m.Feature != "" && !slices.Contains(access.Features, m.Feature) {
		return subscriptionBlocked(r, family.Slug, "This feature is not available on your current plan. Please upgrade.")
	}

	if access.Inactive && !r.RouteIs("subscription.*", "family.settings", "dashboard") {
		msg := "Your subscription is inactive. Please renew to continue."
		if r.ExpectsJSON() {
			msg = "Your subscription is inactive. Please update your subscription."
		}
		return subscriptionBlocked(r, family.Slug, msg)
	}

	return next(r)
}

func subscriptionBlocked(r *web.Request, familySlug, message string) *web.Response {
	if r.ExpectsJSON() {
		return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusForbidden)
	}

	inertia.Flash(r, "error", message)
	if r.HasSession() {
		r.Session().Flash("error", message)
	}

	if urls.Has(r, "subscription.index") {
		return web.RedirectRoute("subscription.index", "current_family", familySlug)
	}

	return web.Redirect("/f/" + familySlug + "/subscription")
}

// ResolveFamilyAccess computes effective entitlements for family without importing sibling Wave 2 packages.
func ResolveFamilyAccess(ctx context.Context, family *models.Family) (FamilyAccess, error) {
	if family.PlatformPlanOverrideID != nil {
		override, err := findPlanByID(ctx, *family.PlatformPlanOverrideID)
		if err != nil {
			return FamilyAccess{}, err
		}
		if override != nil {
			return FamilyAccess{
				Plan:          override,
				Features:      planFeatures(override),
				MaxMembers:    override.MaxMembers,
				Inactive:      false,
				Configured:    true,
				EffectiveSlug: override.Slug,
			}, nil
		}
	}

	var basePlan *models.PlatformPlan
	var err error
	if family.PlatformPlanID != nil {
		basePlan, err = findPlanByID(ctx, *family.PlatformPlanID)
		if err != nil {
			return FamilyAccess{}, err
		}
	}
	if basePlan == nil {
		basePlan, err = findActivePlanBySlug(ctx, planSlugFree)
		if err != nil {
			return FamilyAccess{}, err
		}
	}

	now := time.Now().UTC()
	var trial *TrialInfo
	if family.TrialStartedAt != nil && family.TrialEndsAt != nil {
		fallback := "Free"
		if basePlan != nil && (basePlan.IsFree() || family.HasActiveSubscription()) {
			fallback = basePlan.Name
		}
		trial = &TrialInfo{
			Active:       !family.TrialStartedAt.After(now) && now.Before(*family.TrialEndsAt),
			EndsAt:       family.TrialEndsAt.UTC().Format(time.RFC3339),
			FallbackPlan: fallback,
		}
	}

	plan := basePlan
	inactive := plan != nil && plan.IsPaid() && (family.SubscriptionStatus == "cancelled" || family.SubscriptionStatus == "past_due")
	features := planFeatures(plan)
	limit := planMaxMembers(plan)
	effectiveSlug := planSlug(plan)

	if trial != nil && (inactive || (plan != nil && plan.IsPaid() && !family.HasActiveSubscription())) {
		freePlan, err := findActivePlanBySlug(ctx, planSlugFree)
		if err != nil {
			return FamilyAccess{}, err
		}
		plan = freePlan
		if freePlan != nil {
			features = planFeatures(freePlan)
			limit = freePlan.MaxMembers
		} else {
			features = append([]string(nil), defaultFreeFeatures...)
			l := freeMemberLimit
			limit = &l
		}
		effectiveSlug = planSlugFree
		inactive = false
	}

	if trial != nil && trial.Active {
		trialPlan, err := findPlanBySlug(ctx, planSlugFamily)
		if err != nil {
			return FamilyAccess{}, err
		}
		trialFeatures := defaultFamilyFeatures
		trialLimit := int64Ptr(familyMemberLimit)
		if trialPlan != nil {
			if len(planFeatures(trialPlan)) > 0 {
				trialFeatures = planFeatures(trialPlan)
			}
			trialLimit = trialPlan.MaxMembers
		}

		features = mergeUniqueStrings(features, trialFeatures)
		if trialLimit == nil || (plan != nil && limit == nil) {
			limit = nil
		} else {
			maxVal := *trialLimit
			if limit != nil && *limit > maxVal {
				maxVal = *limit
			}
			limit = &maxVal
		}
		if effectiveSlug == "" || effectiveSlug == planSlugFree {
			effectiveSlug = planSlugFamily
		}
	} else if trial != nil && plan == nil {
		features = append([]string(nil), defaultFreeFeatures...)
		limit = int64Ptr(freeMemberLimit)
		effectiveSlug = planSlugFree
	}

	return FamilyAccess{
		Plan:          plan,
		Features:      features,
		MaxMembers:    limit,
		Inactive:      inactive,
		Configured:    plan != nil || trial != nil,
		EffectiveSlug: effectiveSlug,
		Trial:         trial,
	}, nil
}

func memberLimitError(ctx context.Context, family *models.Family, access FamilyAccess) (string, error) {
	if access.MaxMembers == nil {
		return "", nil
	}

	count, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		Count(ctx)
	if err != nil {
		return "", err
	}

	if int64(count) >= *access.MaxMembers {
		planName := "current"
		if access.Trial != nil && access.Trial.Active {
			planName = "Family plan trial"
		} else if access.Plan != nil {
			planName = access.Plan.Name
		}
		return fmt.Sprintf("You have reached the maximum of %d active members on your %s plan. Please upgrade to add more members.", *access.MaxMembers, planName), nil
	}

	return "", nil
}

func findPlanByID(ctx context.Context, id int64) (*models.PlatformPlan, error) {
	p, err := model.Query[models.PlatformPlan]().WhereEq("id", id).First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func findActivePlanBySlug(ctx context.Context, slug string) (*models.PlatformPlan, error) {
	p, err := model.Query[models.PlatformPlan]().
		WhereEq("slug", slug).
		WhereEq("is_active", true).
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func findPlanBySlug(ctx context.Context, slug string) (*models.PlatformPlan, error) {
	p, err := model.Query[models.PlatformPlan]().WhereEq("slug", slug).First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func planFeatures(p *models.PlatformPlan) []string {
	if p == nil || p.Features == nil {
		return []string{}
	}
	return append([]string(nil), p.Features.V...)
}

func planMaxMembers(p *models.PlatformPlan) *int64 {
	if p == nil {
		return nil
	}
	return p.MaxMembers
}

func planSlug(p *models.PlatformPlan) string {
	if p == nil {
		return ""
	}
	return p.Slug
}

func mergeUniqueStrings(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func int64Ptr(v int64) *int64 { return &v }

func authflowResolveFamily(ctx context.Context, user *models.User) (*models.Family, *models.FamilyMembership, error) {
	familyID, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil, nil, nil
	}

	family, err := model.Query[models.Family]().WhereEq("id", familyID).First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	return &family, nil, nil
}
