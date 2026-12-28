package familymw

import (
	"net/http"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/authflow"
	"app/features"
	"app/models"
)

// RequireFamily returns the active family bound to the request, resolving the route
// family or the signed-in user's active family if needed, or an error if none exists.
func RequireFamily(r *web.Request) (*models.Family, error) {
	if family := CurrentFamily(r); family != nil {
		return family, nil
	}

	if family, err := resolveRouteFamily(r); err != nil {
		return nil, err
	} else if family != nil {
		return family, nil
	}

	if user := models.CurrentUser(r); user != nil {
		if user.CurrentFamily != nil {
			return user.CurrentFamily, nil
		}
		if user.Family != nil {
			return user.Family, nil
		}
		if family, _, err := authflow.ResolveUserActiveFamily(r, user); err != nil {
			return nil, err
		} else if family != nil {
			return family, nil
		}
	}

	return nil, &web.Error{
		Status:  http.StatusNotFound,
		Message: "Family not found.",
	}
}

type RedirectIfAuthenticated struct{}

func (RedirectIfAuthenticated) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		// Leave the guest document before resolving the member's family on /dashboard.
		return inertia.Location("/dashboard")
	}
	return next(r)
}

// EnsureUserIsNotArchived logs out and blocks archived accounts.
type EnsureUserIsNotArchived struct{}

func (EnsureUserIsNotArchived) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user != nil && user.IsArchived() {
		_ = auth.Logout(r)
		return web.Fail(&web.Error{
			Status:  http.StatusForbidden,
			Message: "Your account has been archived.",
		})
	}

	return next(r)
}

// SetFamilyContext resolves the signed-in user's active family into context if not already bound.
type SetFamilyContext struct{}

func (SetFamilyContext) Handle(r *web.Request, next web.Next) *web.Response {
	if CurrentFamily(r) != nil {
		return next(r)
	}

	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}

	family, membership, err := authflow.ResolveUserActiveFamily(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if family != nil {
		user.CurrentFamily = family
		user.Family = family
		if err := model.LoadMissing(r, user, "family_memberships.family_role", "family_memberships.branch_memberships"); err != nil {
			return web.Fail(err)
		}
		ctx := models.WithEnrichedUser(WithCurrentFamily(r, family, membership), user)
		r = r.WithContext(ctx)
	}

	return next(r)
}

// EnsureFamilyIsNotSuspended prevents non-super-admins from accessing suspended families.
type EnsureFamilyIsNotSuspended struct{}

func (EnsureFamilyIsNotSuspended) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || user.IsSuperAdminUser() {
		return next(r)
	}

	family, err := resolveRouteFamily(r)
	if err != nil {
		return web.Fail(err)
	}
	if family == nil {
		family, _, err = authflow.ResolveUserActiveFamily(r, user)
		if err != nil {
			return web.Fail(err)
		}
	}

	if family != nil && family.IsSuspended() {
		_ = auth.Logout(r)
		return web.Fail(&web.Error{
			Status:  http.StatusForbidden,
			Message: "Your family account has been suspended. Please contact support.",
		})
	}

	return next(r)
}

// EnsureFamilyMember verifies the user holds an active membership in the route's family.
type EnsureFamilyMember struct{}

func (EnsureFamilyMember) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(&web.Error{Status: http.StatusForbidden})
	}

	family, err := resolveRouteFamily(r)
	if err != nil {
		return web.Fail(err)
	}
	if family == nil {
		return web.Fail(&web.Error{Status: http.StatusForbidden})
	}

	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		With("family_category").
		First(r)
	if db.IsNotFound(err) {
		return web.Fail(&web.Error{Status: http.StatusForbidden})
	}
	if err != nil {
		return web.Fail(err)
	}

	if user.CurrentFamilyID == nil || *user.CurrentFamilyID != family.ID || user.FamilyID == nil || *user.FamilyID != family.ID {
		if err := model.Update(r, user, db.Values{
			"current_family_id": family.ID,
			"family_id":         family.ID,
		}); err != nil {
			return web.Fail(err)
		}
	}

	user.CurrentFamily = family
	user.Family = family
	if err := model.LoadMissing(r, user, "family_memberships.family_role", "family_memberships.branch_memberships"); err != nil {
		return web.Fail(err)
	}
	ctx := models.WithEnrichedUser(WithCurrentFamily(r, family, &membership), user)
	r = r.WithContext(ctx)

	return next(r)
}

var archivedFamilyAllowedRoutes = []string{
	"family.archive.show",
	"family.archive.restore",
	"family.archive.export",
}

// EnsureFamilyActive returns 423 Locked when the active family is archived, except on restore/export routes.
type EnsureFamilyActive struct{}

func (EnsureFamilyActive) Handle(r *web.Request, next web.Next) *web.Response {
	family := CurrentFamily(r)
	if family != nil && family.IsArchived() {
		if !slices.Contains(archivedFamilyAllowedRoutes, r.Route().Name) {
			return web.Fail(&web.Error{
				Status:  http.StatusLocked,
				Message: "This family is archived. Only restore and export are available.",
			})
		}
	}

	return next(r)
}

// EnsurePlatformSuperAdmin restricts a route group to platform super administrators.
type EnsurePlatformSuperAdmin struct{}

func (EnsurePlatformSuperAdmin) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.IsSuperAdminUser() {
		return web.Fail(&web.Error{
			Status:  http.StatusForbidden,
			Message: "This area is restricted to platform administrators.",
		})
	}

	return next(r)
}

// EnsureFeatureActive gates a route behind a feature flag definition.
type EnsureFeatureActive struct {
	Flag feature.Definition
}

func (m EnsureFeatureActive) Handle(r *web.Request, next web.Next) *web.Response {
	if m.Flag == nil {
		return web.Abort(http.StatusNotFound)
	}

	if userFlag, ok := m.Flag.(*feature.Flag[*models.User, bool]); ok {
		active, err := features.IsActiveForUser(r, models.CurrentUser(r), userFlag)
		if err != nil {
			return web.Fail(err)
		}
		if !active {
			return web.Abort(http.StatusNotFound)
		}
		return next(r)
	}

	val, err := feature.For(feature.Global{}).ValueOf(r, m.Flag)
	if err != nil {
		return web.Fail(err)
	}

	if !isTruthyFeatureValue(val) {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

func isTruthyFeatureValue(v any) bool {
	switch val := v.(type) {
	case nil:
		return false
	case bool:
		return val
	case string:
		return val != ""
	case int:
		return val != 0
	case int64:
		return val != 0
	case float64:
		return val != 0
	default:
		return true
	}
}

var tempPasswordAllowedRoutes = []string{
	"security.edit",
	"user-password.update",
	"logout",
	"password.confirm",
	"password.confirmation",
	"platform.stop-impersonating",
}

// EnsurePasswordIsNotTemporary forces users with a temporary password to update it first.
type EnsurePasswordIsNotTemporary struct{}

func (EnsurePasswordIsNotTemporary) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.MustChangePassword() {
		return next(r)
	}

	if slices.Contains(tempPasswordAllowedRoutes, r.Route().Name) {
		return next(r)
	}

	if r.ExpectsJSON() {
		return web.JSON(map[string]string{
			"message": "You must change your temporary password before continuing.",
		}).WithStatus(http.StatusLocked)
	}

	inertia.Flash(r, "warning", "Please change your temporary password before continuing.")
	if urls.Has(r, "security.edit") {
		return web.RedirectRoute("security.edit")
	}

	return web.Redirect("/settings/security")
}

// RequirePassword enforces recent password confirmation for sensitive routes.
type RequirePassword struct {
	MaxAge time.Duration
}

func (m RequirePassword) Handle(r *web.Request, next web.Next) *web.Response {
	if authflow.PasswordConfirmed(r, m.MaxAge) {
		return next(r)
	}

	if r.ExpectsJSON() {
		return web.JSON(map[string]string{
			"message": "Password confirmation required.",
		}).WithStatus(http.StatusLocked)
	}

	if r.HasSession() && r.Method == http.MethodGet {
		r.Session().Put("url.intended", r.FullURL())
	}

	if urls.Has(r, "password.confirm") {
		return web.RedirectRoute("password.confirm")
	}

	return web.Redirect("/confirm-password")
}

func resolveRouteFamily(r *web.Request) (*models.Family, error) {
	slug := r.PathValue("current_family")
	if slug == "" {
		slug = r.PathValue("family")
	}
	if slug == "" {
		return nil, nil
	}

	family, err := model.Query[models.Family]().WhereEq("slug", slug).First(r)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &family, nil
}
