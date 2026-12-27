package platform

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authflow"
	"app/enums"
	"app/models"
)

type UserListItem struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Email              string     `json:"email"`
	Role               enums.Role `json:"role"`
	RoleLabel          string     `json:"role_label"`
	CategoryLabel      *string    `json:"category_label"`
	FamilyID           *int64     `json:"family_id"`
	FamilyName         *string    `json:"family_name"`
	FamilySlug         *string    `json:"family_slug"`
	IsSuperAdmin       bool       `json:"is_super_admin"`
	IsActive           bool       `json:"is_active"`
	IsVerified         bool       `json:"is_verified"`
	HasTwoFactor       bool       `json:"has_two_factor"`
	WhatsappPhone      *string    `json:"whatsapp_phone"`
	WhatsappVerifiedAt *time.Time `json:"whatsapp_verified_at"`
	EmailVerifiedAt    *time.Time `json:"email_verified_at"`
	ArchivedAt         *time.Time `json:"archived_at"`
	CreatedAt          time.Time  `json:"created_at"`
	CanImpersonate     bool       `json:"can_impersonate"`
}

type UserMembershipItem struct {
	ID            int64      `json:"id"`
	FamilyID      int64      `json:"family_id"`
	FamilyName    string     `json:"family_name"`
	FamilySlug    string     `json:"family_slug"`
	FamilyStatus  string     `json:"family_status"`
	DisplayName   string     `json:"display_name"`
	Role          enums.Role `json:"role"`
	RoleLabel     string     `json:"role_label"`
	CategoryLabel *string    `json:"category_label"`
	MonthlyAmount *int64     `json:"monthly_amount"`
	IsActive      bool       `json:"is_active"`
	ArchivedAt    *time.Time `json:"archived_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type UserDetail struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Email              string     `json:"email"`
	Role               enums.Role `json:"role"`
	RoleLabel          string     `json:"role_label"`
	CategoryLabel      *string    `json:"category_label"`
	FamilyID           *int64     `json:"family_id"`
	FamilyName         *string    `json:"family_name"`
	FamilySlug         *string    `json:"family_slug"`
	CurrentFamilyID    *int64     `json:"current_family_id"`
	CurrentFamilyName  *string    `json:"current_family_name"`
	CurrentFamilySlug  *string    `json:"current_family_slug"`
	IsSuperAdmin       bool       `json:"is_super_admin"`
	IsActive           bool       `json:"is_active"`
	IsVerified         bool       `json:"is_verified"`
	HasTwoFactor       bool       `json:"has_two_factor"`
	WhatsappPhone      *string    `json:"whatsapp_phone"`
	WhatsappVerifiedAt *time.Time `json:"whatsapp_verified_at"`
	EmailVerifiedAt    *time.Time `json:"email_verified_at"`
	TwoFactorConfirmed *time.Time `json:"two_factor_confirmed_at"`
	ArchivedAt         *time.Time `json:"archived_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	CanImpersonate     bool       `json:"can_impersonate"`
}

type UserFilters struct {
	Search     string `json:"search"`
	Role       string `json:"role"`
	Active     string `json:"active"`
	SuperAdmin string `json:"super_admin"`
}

type SelectOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func UsersIndex(r *web.Request) *web.Response {
	raw, _ := r.Query[UserFilters]()
	filters := UserFilters{
		Search:     strings.TrimSpace(raw.Search),
		Role:       strings.TrimSpace(raw.Role),
		Active:     strings.TrimSpace(raw.Active),
		SuperAdmin: strings.TrimSpace(raw.SuperAdmin),
	}

	q := model.Query[models.User]().
		With("family", "family_category")

	if filters.Search != "" {
		pattern := containsPattern(filters.Search)
		q = q.WhereGroup(func(b *model.Builder[models.User]) *model.Builder[models.User] {
			return b.
				WhereRaw("LOWER(users.name) LIKE ?", pattern).
				OrWhereRaw("LOWER(users.email) LIKE ?", pattern).
				OrWhereRaw("EXISTS (SELECT 1 FROM families WHERE families.id = users.family_id AND LOWER(families.name) LIKE ?)", pattern)
		})
	}

	if role := enums.Role(filters.Role); filters.Role != "" && role.Valid() {
		q = q.WhereEq("role", role)
	}

	if active := boolQueryFilter(filters.Active); active != nil {
		if *active {
			q = q.WhereNull("archived_at")
		} else {
			q = q.WhereNotNull("archived_at")
		}
	}

	if isSuper := boolQueryFilter(filters.SuperAdmin); isSuper != nil {
		q = q.WhereEq("is_super_admin", *isSuper)
	}

	page, err := q.OrderByDesc("created_at").
		OrderByDesc("id").
		Paginate(r, r.Page(defaultPageSize))
	if err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	impersonating := r.HasSession() && r.Session().Has(impersonatingSessionKey)

	items := page.Appends(url.Values{
		"search":      {filters.Search},
		"role":        {filters.Role},
		"active":      {filters.Active},
		"super_admin": {filters.SuperAdmin},
	}).Map(func(u models.User) UserListItem {
		var familyName, familySlug *string
		if u.Family != nil {
			n, s := u.Family.Name, u.Family.Slug
			familyName, familySlug = &n, &s
		}

		return UserListItem{
			ID:                 u.ID,
			Name:               u.Name,
			Email:              u.Email,
			Role:               u.Role,
			RoleLabel:          u.Role.Label(),
			CategoryLabel:      userCategoryLabel(u),
			FamilyID:           u.FamilyID,
			FamilyName:         familyName,
			FamilySlug:         familySlug,
			IsSuperAdmin:       u.IsSuperAdmin,
			IsActive:           !u.IsArchived(),
			IsVerified:         u.HasVerifiedEmail(),
			HasTwoFactor:       u.TwoFactorConfirmedAt != nil,
			WhatsappPhone:      u.WhatsappPhone,
			WhatsappVerifiedAt: u.WhatsappVerifiedAt,
			EmailVerifiedAt:    u.EmailVerifiedAt,
			ArchivedAt:         u.ArchivedAt,
			CreatedAt:          u.CreatedAt,
			CanImpersonate:     canImpersonate(actor, &u, impersonating),
		}
	})

	roles := make([]SelectOption, 0, len(enums.AllRoles()))
	for _, role := range enums.AllRoles() {
		roles = append(roles, SelectOption{
			Value: string(role),
			Label: role.Label(),
		})
	}

	return inertia.Render("Platform/Users/Index", inertia.Props{
		"users":   items,
		"filters": filters,
		"roles":   roles,
	})
}

func UsersShow(r *web.Request) *web.Response {
	user, resp := loadRouteUser(r, "family", "current_family", "family_category", "family_memberships.family", "family_memberships.family_category")
	if resp != nil {
		return resp
	}

	actor := models.CurrentUser(r)
	impersonating := r.HasSession() && r.Session().Has(impersonatingSessionKey)

	var familyName, familySlug, currentFamilyName, currentFamilySlug *string
	if user.Family != nil {
		n, s := user.Family.Name, user.Family.Slug
		familyName, familySlug = &n, &s
	}
	if user.CurrentFamily != nil {
		n, s := user.CurrentFamily.Name, user.CurrentFamily.Slug
		currentFamilyName, currentFamilySlug = &n, &s
	}

	memberships := make([]UserMembershipItem, 0, len(user.FamilyMemberships))
	for _, m := range user.FamilyMemberships {
		item := UserMembershipItem{
			ID:            m.ID,
			FamilyID:      m.FamilyID,
			DisplayName:   m.DisplayName(),
			Role:          m.Role,
			RoleLabel:     m.Role.Label(),
			CategoryLabel: m.CategoryLabel(),
			MonthlyAmount: m.MonthlyAmount(),
			IsActive:      m.IsActive(),
			ArchivedAt:    m.ArchivedAt,
			CreatedAt:     m.CreatedAt,
		}
		if m.Family != nil {
			item.FamilyName = m.Family.Name
			item.FamilySlug = m.Family.Slug
			item.FamilyStatus = familyStatusLabel(*m.Family)
		}
		memberships = append(memberships, item)
	}

	return inertia.Render("Platform/Users/Show", inertia.Props{
		"user": UserDetail{
			ID:                 user.ID,
			Name:               user.Name,
			Email:              user.Email,
			Role:               user.Role,
			RoleLabel:          user.Role.Label(),
			CategoryLabel:      userCategoryLabel(user),
			FamilyID:           user.FamilyID,
			FamilyName:         familyName,
			FamilySlug:         familySlug,
			CurrentFamilyID:    user.CurrentFamilyID,
			CurrentFamilyName:  currentFamilyName,
			CurrentFamilySlug:  currentFamilySlug,
			IsSuperAdmin:       user.IsSuperAdmin,
			IsActive:           !user.IsArchived(),
			IsVerified:         user.HasVerifiedEmail(),
			HasTwoFactor:       user.TwoFactorConfirmedAt != nil,
			WhatsappPhone:      user.WhatsappPhone,
			WhatsappVerifiedAt: user.WhatsappVerifiedAt,
			EmailVerifiedAt:    user.EmailVerifiedAt,
			TwoFactorConfirmed: user.TwoFactorConfirmedAt,
			ArchivedAt:         user.ArchivedAt,
			CreatedAt:          user.CreatedAt,
			UpdatedAt:          user.UpdatedAt,
			CanImpersonate:     canImpersonate(actor, &user, impersonating),
		},
		"memberships": memberships,
	})
}

func SendUserPasswordReset(r *web.Request) *web.Response {
	user, resp := loadRouteUser(r)
	if resp != nil {
		return resp
	}

	if err := auth.SendResetLink[models.User](r, user.Email); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, "Password reset email sent to "+user.Email+".")
	return web.Back()
}

func Impersonate(r *web.Request) *web.Response {
	actor := models.CurrentUser(r)
	if actor == nil || !actor.IsSuperAdminUser() {
		return forbiddenError("This area is restricted to platform administrators.")
	}
	if r.HasSession() && r.Session().Has(impersonatingSessionKey) {
		return forbiddenError("Cannot start nested impersonation. Stop impersonating first.")
	}

	target, resp := loadRouteUser(r)
	if resp != nil {
		return resp
	}

	if target.ID == actor.ID {
		return forbiddenError("You cannot impersonate yourself.")
	}
	if target.IsSuperAdminUser() {
		return forbiddenError("You cannot impersonate another platform administrator.")
	}
	if target.IsArchived() {
		return forbiddenError("You cannot impersonate an archived user.")
	}

	if !r.HasSession() {
		return web.Abort(http.StatusInternalServerError)
	}

	r.Session().Put(impersonatingSessionKey, actor.ID)
	if err := auth.Login(r, &target, false); err != nil {
		r.Session().Forget(impersonatingSessionKey)
		return web.Fail(err)
	}

	dest, err := authflow.HomeURL(r, &target)
	if err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, "Now impersonating "+target.Name+".")
	return web.Redirect(dest)
}

func StopImpersonating(r *web.Request) *web.Response {
	originalUserID, ok := pullSessionInt64(r, impersonatingSessionKey)
	if !ok {
		return authflow.RedirectHome(r, models.CurrentUser(r))
	}

	originalUser, err := model.Query[models.User]().
		WhereEq("id", originalUserID).
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	if !originalUser.IsSuperAdminUser() || originalUser.IsArchived() {
		return forbiddenError("Original account can no longer access the platform panel.")
	}

	if err := auth.Login(r, &originalUser, false); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, "Stopped impersonating.")
	return web.Redirect("/platform")
}

func loadRouteUser(r *web.Request, relations ...string) (models.User, *web.Response) {
	id, ok := parseID(routeParam(r, "user", "id"))
	if !ok {
		return models.User{}, web.Abort(http.StatusNotFound)
	}

	q := model.Query[models.User]().WhereEq("id", id)
	if len(relations) > 0 {
		q = q.With(relations...)
	}

	user, err := q.First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.User{}, web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return models.User{}, web.Fail(err)
	}
	return user, nil
}

func userCategoryLabel(u models.User) *string {
	if u.FamilyCategory != nil {
		name := u.FamilyCategory.Name
		return &name
	}
	if u.Category != nil {
		label := u.Category.Label()
		return &label
	}
	return nil
}

func canImpersonate(actor, target *models.User, alreadyImpersonating bool) bool {
	if actor == nil || target == nil || alreadyImpersonating {
		return false
	}
	if !actor.IsSuperAdminUser() || actor.ID == target.ID {
		return false
	}
	return !target.IsSuperAdminUser() && !target.IsArchived()
}
