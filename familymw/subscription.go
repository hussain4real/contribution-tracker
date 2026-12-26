package familymw

import (
	"context"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/authflow"
	"app/models"
	"app/plans"
)

type TrialInfo = plans.TrialInfo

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
		family, _, err = authflow.ResolveUserActiveFamily(r, user)
		if err != nil {
			return web.Fail(err)
		}
	}
	if family == nil {
		return next(r)
	}

	ent, err := plans.ForFamily(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return evaluateSubscriptionMiddleware(r, next, m, family, ent)
}

func evaluateSubscriptionMiddleware(
	r *web.Request,
	next web.Next,
	m EnsureFamilySubscription,
	family *models.Family,
	ent plans.Entitlements,
) *web.Response {
	if !ent.Configured {
		if m.Feature != "" && m.Strict && !plans.AllowsStrict(ent, m.Feature) {
			return subscriptionBlocked(r, family.Slug, "This feature is not available on your current plan. Please upgrade.")
		}
		return next(r)
	}

	if r.RouteIs("members.store", "members.create", "members.restore", "family.invitations.store") {
		if msg, err := plans.MemberLimitError(r, family); err != nil {
			return web.Fail(err)
		} else if msg != nil {
			return subscriptionBlocked(r, family.Slug, *msg)
		}
	}

	if m.Feature != "" {
		allowed := plans.AllowsFrom(ent, m.Feature)
		if m.Strict {
			allowed = plans.AllowsStrict(ent, m.Feature)
		}
		if !allowed && !ent.Inactive {
			return subscriptionBlocked(r, family.Slug, "This feature is not available on your current plan. Please upgrade.")
		}
	}

	if ent.Inactive && !r.RouteIs("subscription.*", "family.settings", "dashboard") {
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

// ResolveFamilyAccess delegates effective entitlement resolution to plans.ForFamily.
func ResolveFamilyAccess(ctx context.Context, family *models.Family) (FamilyAccess, error) {
	ent, err := plans.ForFamily(ctx, family)
	if err != nil {
		return FamilyAccess{}, err
	}

	slug := ""
	if ent.EffectiveSlug != nil {
		slug = *ent.EffectiveSlug
	}

	return FamilyAccess{
		Plan:          ent.Plan,
		Features:      ent.Features,
		MaxMembers:    ent.MaxMembers,
		Inactive:      ent.Inactive,
		Configured:    ent.Configured,
		EffectiveSlug: slug,
		Trial:         ent.Trial,
	}, nil
}
