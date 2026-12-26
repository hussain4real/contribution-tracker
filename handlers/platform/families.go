package platform

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/finance"
	"app/models"
	"app/plans"
)

const morphFamily = "family"

type FamilyListItem struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Slug               string     `json:"slug"`
	OwnerName          *string    `json:"owner_name"`
	PlanName           *string    `json:"plan_name"`
	PlanOverrideID     *int64     `json:"plan_override_id"`
	SubscriptionStatus string     `json:"subscription_status"`
	Currency           string     `json:"currency"`
	DueDay             int64      `json:"due_day"`
	MembersCount       int        `json:"members_count"`
	Status             string     `json:"status"`
	IsSuspended        bool       `json:"is_suspended"`
	IsArchived         bool       `json:"is_archived"`
	IsOnLegalHold      bool       `json:"is_on_legal_hold"`
	SuspendedAt        *time.Time `json:"suspended_at"`
	ArchivedAt         *time.Time `json:"archived_at"`
	TrialEndsAt        *time.Time `json:"trial_ends_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

type FamilySummary struct {
	TotalContributions int     `json:"total_contributions"`
	TotalCollected     int64   `json:"total_collected"`
	FormattedCollected string  `json:"formatted_collected"`
	TotalExpected      int64   `json:"total_expected"`
	FormattedExpected  string  `json:"formatted_expected"`
	CollectionRate     float64 `json:"collection_rate"`
	ActiveMembers      int     `json:"active_members"`
	ArchivedMembers    int     `json:"archived_members"`
}

type FamilyDetail struct {
	ID                       int64      `json:"id"`
	Name                     string     `json:"name"`
	Slug                     string     `json:"slug"`
	Currency                 string     `json:"currency"`
	DueDay                   int64      `json:"due_day"`
	OwnerID                  *int64     `json:"owner_id"`
	OwnerName                *string    `json:"owner_name"`
	SubscriptionStatus       string     `json:"subscription_status"`
	CurrentPeriodEnd         *time.Time `json:"current_period_end"`
	PlatformPlanID           *int64     `json:"platform_plan_id"`
	PlatformPlanName         *string    `json:"platform_plan_name"`
	PlatformPlanOverrideID   *int64     `json:"platform_plan_override_id"`
	PlatformPlanOverrideName *string    `json:"platform_plan_override_name"`
	EffectivePlanName        *string    `json:"effective_plan_name"`
	TrialStartedAt           *time.Time `json:"trial_started_at"`
	TrialEndsAt              *time.Time `json:"trial_ends_at"`
	MaxMembers               *int64     `json:"max_members"`
	Status                   string     `json:"status"`
	IsSuspended              bool       `json:"is_suspended"`
	IsArchived               bool       `json:"is_archived"`
	IsOnLegalHold            bool       `json:"is_on_legal_hold"`
	SuspendedAt              *time.Time `json:"suspended_at"`
	ArchivedAt               *time.Time `json:"archived_at"`
	ArchiveReason            *string    `json:"archive_reason"`
	PurgeAfter               *time.Time `json:"purge_after"`
	LegalHoldAt              *time.Time `json:"legal_hold_at"`
	LegalHoldReason          *string    `json:"legal_hold_reason"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`
}

type FamilyCategoryItem struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	MonthlyAmount   int64  `json:"monthly_amount"`
	FormattedAmount string `json:"formatted_amount"`
}

type FamilyMemberItem struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"user_id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	RoleLabel     string     `json:"role_label"`
	CategoryLabel *string    `json:"category_label"`
	IsActive      bool       `json:"is_active"`
	ArchivedAt    *time.Time `json:"archived_at"`
}

type FamilyFilters struct {
	Search    string `json:"search"`
	Status    string `json:"status"`
	Suspended string `json:"suspended"`
	Plan      string `json:"plan"`
}

type PlanOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	IsActive bool   `json:"is_active"`
}

type UpdatePlanOverrideForm struct {
	Plan string `json:"plan"`
}

func (f *UpdatePlanOverrideForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required),
	)
}

type ReasonForm struct {
	Reason string `json:"reason"`
}

func (f *ReasonForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(1000)),
	)
}

type ArchiveFamilyForm struct {
	Reason string `json:"reason"`
}

func (f *ArchiveFamilyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Max(1000)),
	)
}

func FamiliesIndex(r *web.Request) *web.Response {
	raw, _ := r.Query[FamilyFilters]()
	filters := FamilyFilters{
		Search:    strings.TrimSpace(raw.Search),
		Status:    strings.TrimSpace(raw.Status),
		Suspended: strings.TrimSpace(raw.Suspended),
		Plan:      strings.TrimSpace(raw.Plan),
	}

	q := model.Query[models.Family]().
		With("owner", "platform_plan", "platform_plan_override").
		WithCount("members")

	if filters.Search != "" {
		pattern := containsPattern(filters.Search)
		q = q.WhereGroup(func(b *model.Builder[models.Family]) *model.Builder[models.Family] {
			return b.
				WhereRaw("LOWER(families.name) LIKE ?", pattern).
				OrWhereRaw("LOWER(families.slug) LIKE ?", pattern).
				OrWhereRaw("EXISTS (SELECT 1 FROM users WHERE users.id = families.created_by AND LOWER(users.name) LIKE ?)", pattern)
		})
	}

	switch strings.ToLower(filters.Status) {
	case "active":
		q = q.WhereNull("suspended_at").WhereNull("archived_at")
	case "suspended":
		q = q.WhereNotNull("suspended_at")
	case "archived":
		q = q.WhereNotNull("archived_at")
	case "legal_hold":
		q = q.WhereNotNull("legal_hold_at")
	}

	if suspended := boolQueryFilter(filters.Suspended); suspended != nil {
		if *suspended {
			q = q.WhereNotNull("suspended_at")
		} else {
			q = q.WhereNull("suspended_at")
		}
	}

	if filters.Plan != "" {
		if planID, ok := parseID(filters.Plan); ok {
			q = q.WhereRaw("COALESCE(families.platform_plan_override_id, families.platform_plan_id) = ?", planID)
		} else {
			q = q.WhereRaw("EXISTS (SELECT 1 FROM platform_plans WHERE platform_plans.id = COALESCE(families.platform_plan_override_id, families.platform_plan_id) AND platform_plans.slug = ?)", filters.Plan)
		}
	}

	page, err := q.OrderByDesc("created_at").
		OrderByDesc("id").
		Paginate(r, r.Page(defaultPageSize))
	if err != nil {
		return web.Fail(err)
	}

	items := page.Appends(url.Values{
		"search":    {filters.Search},
		"status":    {filters.Status},
		"suspended": {filters.Suspended},
		"plan":      {filters.Plan},
	}).Map(func(f models.Family) FamilyListItem {
		var ownerName, planName *string
		if f.Owner != nil {
			n := f.Owner.Name
			ownerName = &n
		}
		if f.PlatformPlanOverride != nil {
			n := f.PlatformPlanOverride.Name
			planName = &n
		} else if f.PlatformPlan != nil {
			n := f.PlatformPlan.Name
			planName = &n
		}

		membersCount := 0
		if f.MembersCount != nil {
			membersCount = *f.MembersCount
		}

		return FamilyListItem{
			ID:                 f.ID,
			Name:               f.Name,
			Slug:               f.Slug,
			OwnerName:          ownerName,
			PlanName:           planName,
			PlanOverrideID:     f.PlatformPlanOverrideID,
			SubscriptionStatus: f.SubscriptionStatus,
			Currency:           f.Currency,
			DueDay:             f.DueDay,
			MembersCount:       membersCount,
			Status:             familyStatusLabel(f),
			IsSuspended:        f.IsSuspended(),
			IsArchived:         f.IsArchived(),
			IsOnLegalHold:      f.IsOnLegalHold(),
			SuspendedAt:        f.SuspendedAt,
			ArchivedAt:         f.ArchivedAt,
			TrialEndsAt:        f.TrialEndsAt,
			CreatedAt:          f.CreatedAt,
		}
	})

	allPlans, err := model.Query[models.PlatformPlan]().
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	planOptions := make([]PlanOption, 0, len(allPlans))
	for _, p := range allPlans {
		planOptions = append(planOptions, PlanOption{
			ID:       p.ID,
			Name:     p.Name,
			Slug:     p.Slug,
			IsActive: p.Active(),
		})
	}

	return inertia.Render("Platform/Families/Index", inertia.Props{
		"families": items,
		"filters":  filters,
		"plans":    planOptions,
	})
}

func FamiliesShow(r *web.Request) *web.Response {
	family, resp := loadRouteFamily(r,
		"owner",
		"platform_plan",
		"platform_plan_override",
		"categories",
		"memberships.user",
		"memberships.family_category",
	)
	if resp != nil {
		return resp
	}

	totalContributions, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}
	totalCollected, err := finance.EffectivePaymentsTotal(r, family.ID, nil)
	if err != nil {
		return web.Fail(err)
	}
	totalExpected, err := db.Table("contributions").
		WhereEq("family_id", family.ID).
		Sum[int64](r, "expected_amount")
	if err != nil {
		return web.Fail(err)
	}
	activeMembers, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		Scope(models.ActiveFamilyMemberships).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}
	archivedMembers, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		Scope(models.ArchivedFamilyMemberships).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}

	var collectionRate float64
	if totalExpected > 0 {
		collectionRate = math.Round((float64(totalCollected)/float64(totalExpected))*1000) / 10
	}

	entitlements, err := plans.ForFamily(r, &family)
	if err != nil {
		return web.Fail(err)
	}

	activePlans, err := model.Query[models.PlatformPlan]().
		WhereEq("is_active", true).
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	planOptions := make([]PlanOption, 0, len(activePlans))
	for _, p := range activePlans {
		planOptions = append(planOptions, PlanOption{
			ID:       p.ID,
			Name:     p.Name,
			Slug:     p.Slug,
			IsActive: p.Active(),
		})
	}

	categories := make([]FamilyCategoryItem, 0, len(family.Categories))
	for _, c := range family.Categories {
		categories = append(categories, FamilyCategoryItem{
			ID:              c.ID,
			Name:            c.Name,
			MonthlyAmount:   c.MonthlyAmount,
			FormattedAmount: formatNaira(c.MonthlyAmount),
		})
	}

	members := make([]FamilyMemberItem, 0, len(family.Memberships))
	for _, m := range family.Memberships {
		item := FamilyMemberItem{
			ID:            m.ID,
			UserID:        m.UserID,
			Name:          m.DisplayName(),
			Role:          string(m.Role),
			RoleLabel:     m.Role.Label(),
			CategoryLabel: m.CategoryLabel(),
			IsActive:      m.IsActive(),
			ArchivedAt:    m.ArchivedAt,
		}
		if m.User != nil {
			item.Email = m.User.Email
			if item.Name == "" {
				item.Name = m.User.Name
			}
		}
		members = append(members, item)
	}

	var ownerName, planName, overrideName, effectivePlanName *string
	if family.Owner != nil {
		n := family.Owner.Name
		ownerName = &n
	}
	if family.PlatformPlan != nil {
		n := family.PlatformPlan.Name
		planName = &n
	}
	if family.PlatformPlanOverride != nil {
		n := family.PlatformPlanOverride.Name
		overrideName = &n
	}
	if entitlements.Plan != nil {
		n := entitlements.Plan.Name
		effectivePlanName = &n
	}

	return inertia.Render("Platform/Families/Show", inertia.Props{
		"family": FamilyDetail{
			ID:                       family.ID,
			Name:                     family.Name,
			Slug:                     family.Slug,
			Currency:                 family.Currency,
			DueDay:                   family.DueDay,
			OwnerID:                  family.CreatedBy,
			OwnerName:                ownerName,
			SubscriptionStatus:       family.SubscriptionStatus,
			CurrentPeriodEnd:         family.CurrentPeriodEnd,
			PlatformPlanID:           family.PlatformPlanID,
			PlatformPlanName:         planName,
			PlatformPlanOverrideID:   family.PlatformPlanOverrideID,
			PlatformPlanOverrideName: overrideName,
			EffectivePlanName:        effectivePlanName,
			TrialStartedAt:           family.TrialStartedAt,
			TrialEndsAt:              family.TrialEndsAt,
			MaxMembers:               family.MaxMembers,
			Status:                   familyStatusLabel(family),
			IsSuspended:              family.IsSuspended(),
			IsArchived:               family.IsArchived(),
			IsOnLegalHold:            family.IsOnLegalHold(),
			SuspendedAt:              family.SuspendedAt,
			ArchivedAt:               family.ArchivedAt,
			ArchiveReason:            family.ArchiveReason,
			PurgeAfter:               family.PurgeAfter,
			LegalHoldAt:              family.LegalHoldAt,
			LegalHoldReason:          family.LegalHoldReason,
			CreatedAt:                family.CreatedAt,
			UpdatedAt:                family.UpdatedAt,
		},
		"summary": FamilySummary{
			TotalContributions: totalContributions,
			TotalCollected:     totalCollected,
			FormattedCollected: formatNaira(totalCollected),
			TotalExpected:      totalExpected,
			FormattedExpected:  formatNaira(totalExpected),
			CollectionRate:     collectionRate,
			ActiveMembers:      activeMembers,
			ArchivedMembers:    archivedMembers,
		},
		"entitlements": entitlements,
		"activePlans":  planOptions,
		"categories":   categories,
		"members":      members,
	})
}

func UpdatePlanOverride(r *web.Request) *web.Response {
	form, err := r.Validate[UpdatePlanOverrideForm]()
	if err != nil {
		return web.Fail(err)
	}

	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	rawPlan := strings.TrimSpace(form.Plan)
	var targetPlanID *int64
	if rawPlan != "subscription" {
		id, ok := parseID(rawPlan)
		if !ok {
			return web.Invalid("plan", "Select a valid active plan or subscription.")
		}
		targetPlanID = &id
	}

	var invalidPlan bool
	if err := db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().
			WhereEq("id", family.ID).
			LockForUpdate().
			First(ctx)
		if err != nil {
			return err
		}

		previousPlanID := locked.PlatformPlanOverrideID
		var nextPlanID *int64
		if targetPlanID != nil {
			plan, err := model.Query[models.PlatformPlan]().
				WhereEq("id", *targetPlanID).
				WhereEq("is_active", true).
				LockForUpdate().
				First(ctx)
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				invalidPlan = true
				return nil
			}
			if err != nil {
				return err
			}
			id := plan.ID
			nextPlanID = &id
		}

		if sameInt64Ptr(previousPlanID, nextPlanID) {
			return nil
		}

		if err := model.Update(ctx, &locked, db.Values{
			"platform_plan_override_id": nextPlanID,
			"updated_at":                date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}

		fid := locked.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			Action:        "family.plan_override_changed",
			AuditableType: morphFamily,
			AuditableID:   locked.ID,
			Before:        map[string]any{"platform_plan_override_id": previousPlanID},
			After:         map[string]any{"platform_plan_override_id": nextPlanID},
		})
		return err
	}); err != nil {
		return web.Fail(err)
	}

	if invalidPlan {
		return web.Invalid("plan", "The selected plan does not exist or is inactive.")
	}

	flashSuccess(r, "Family plan updated.")
	return web.Back()
}

func Archive(r *web.Request) *web.Response {
	form, err := r.Validate[ArchiveFamilyForm]()
	if err != nil {
		return web.Fail(err)
	}

	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	actor := models.CurrentUser(r)
	if actor == nil {
		return forbiddenError("This area is restricted to platform administrators.")
	}

	if family.IsArchived() {
		flashSuccess(r, `Family "`+family.Name+`" is already archived.`)
		return web.Back()
	}

	reason := strings.TrimSpace(form.Reason)
	if reason == "" {
		reason = "Archived by platform administrator."
	}

	if _, err := finance.ArchiveFamily(r, &family, actor, reason); err != nil {
		return web.Fail(err)
	}

	fid := family.ID
	if _, err := audit.Record(r, audit.Entry{
		FamilyID:      &fid,
		ActorID:       &actor.ID,
		Action:        "family.archived",
		AuditableType: morphFamily,
		AuditableID:   family.ID,
		After:         map[string]any{"archive_reason": reason},
	}); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `Family "`+family.Name+`" has been archived.`)
	return web.Back()
}

func Restore(r *web.Request) *web.Response {
	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	if !family.IsArchived() {
		flashSuccess(r, `Family "`+family.Name+`" is already active.`)
		return web.Back()
	}

	if _, err := finance.RestoreFamily(r, &family); err != nil {
		return web.Invalid("family", err.Error())
	}

	fid := family.ID
	if _, err := audit.Record(r, audit.Entry{
		FamilyID:      &fid,
		Action:        "family.restored",
		AuditableType: morphFamily,
		AuditableID:   family.ID,
	}); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `Family "`+family.Name+`" has been restored.`)
	return web.Back()
}

func Suspend(r *web.Request) *web.Response {
	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	if !family.IsSuspended() {
		now := date.Now(r).UTC()
		if err := model.Update(r, &family, db.Values{
			"suspended_at": now,
			"updated_at":   now,
		}); err != nil {
			return web.Fail(err)
		}

		fid := family.ID
		if _, err := audit.Record(r, audit.Entry{
			FamilyID:      &fid,
			Action:        "family.suspended",
			AuditableType: morphFamily,
			AuditableID:   family.ID,
		}); err != nil {
			return web.Fail(err)
		}
	}

	flashSuccess(r, `Family "`+family.Name+`" has been suspended.`)
	return web.Back()
}

func Unsuspend(r *web.Request) *web.Response {
	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	if family.IsSuspended() {
		now := date.Now(r).UTC()
		if err := model.Update(r, &family, db.Values{
			"suspended_at": nil,
			"updated_at":   now,
		}); err != nil {
			return web.Fail(err)
		}

		fid := family.ID
		if _, err := audit.Record(r, audit.Entry{
			FamilyID:      &fid,
			Action:        "family.unsuspended",
			AuditableType: morphFamily,
			AuditableID:   family.ID,
		}); err != nil {
			return web.Fail(err)
		}
	}

	flashSuccess(r, `Family "`+family.Name+`" has been unsuspended.`)
	return web.Back()
}

func PlaceLegalHold(r *web.Request) *web.Response {
	form, err := r.Validate[ReasonForm]()
	if err != nil {
		return web.Fail(err)
	}

	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	if !family.IsArchived() {
		return web.Invalid("family", "Legal hold can only be placed on an archived family.")
	}

	actor := models.CurrentUser(r)
	var actorID *int64
	if actor != nil {
		id := actor.ID
		actorID = &id
	}

	now := date.Now(r).UTC()
	reason := strings.TrimSpace(form.Reason)
	if err := model.Update(r, &family, db.Values{
		"legal_hold_at":     now,
		"legal_hold_by":     actorID,
		"legal_hold_reason": reason,
		"updated_at":        now,
	}); err != nil {
		return web.Fail(err)
	}

	flashSuccess(r, `Legal hold placed on "`+family.Name+`".`)
	return web.Back()
}

func ReleaseLegalHold(r *web.Request) *web.Response {
	family, resp := loadRouteFamily(r)
	if resp != nil {
		return resp
	}

	if family.IsOnLegalHold() {
		now := date.Now(r).UTC()
		if err := model.Update(r, &family, db.Values{
			"legal_hold_at":     nil,
			"legal_hold_by":     nil,
			"legal_hold_reason": nil,
			"updated_at":        now,
		}); err != nil {
			return web.Fail(err)
		}
	}

	flashSuccess(r, `Legal hold released from "`+family.Name+`".`)
	return web.Back()
}

func loadRouteFamily(r *web.Request, relations ...string) (models.Family, *web.Response) {
	key := routeParam(r, "family", "id")
	if key == "" {
		return models.Family{}, web.Abort(http.StatusNotFound)
	}

	q := model.Query[models.Family]()
	if id, ok := parseID(key); ok {
		q = q.WhereEq("id", id)
	} else {
		q = q.WhereEq("slug", key)
	}
	if len(relations) > 0 {
		q = q.With(relations...)
	}

	family, err := q.First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.Family{}, web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return models.Family{}, web.Fail(err)
	}
	return family, nil
}

func familyStatusLabel(f models.Family) string {
	switch {
	case f.IsOnLegalHold():
		return "legal_hold"
	case f.IsArchived():
		return "archived"
	case f.IsSuspended():
		return "suspended"
	default:
		return "active"
	}
}

func sameInt64Ptr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
