package familymw

import (
	"context"
	"math/rand/v2"
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/agents"
	"app/enums"
	"app/features"
	"app/githubrelease"
	"app/models"
	"app/notifications"
	"app/plans"
	"app/services"
)

type inspiringQuote struct {
	message string
	author  string
}

var inspiringQuotes = []inspiringQuote{
	{message: "Act as if what you do makes a difference. It does.", author: "William James"},
	{message: "Order your soul. Reduce your wants.", author: "Augustine"},
	{message: "Simplicity is the essence of happiness.", author: "Cedric Bledsoe"},
	{message: "Well begun is half done.", author: "Aristotle"},
	{message: "No surplus words or unnecessary actions.", author: "Marcus Aurelius"},
	{message: "He who is contented is rich.", author: "Laozi"},
}

// ShareInertiaProps provides the default Inertia shared props matching HandleInertiaRequests.php.
func ShareInertiaProps(r *web.Request) (inertia.Props, error) {
	q := inspiringQuotes[rand.IntN(len(inspiringQuotes))]
	cfg := config.From(r)

	user := models.CurrentUser(r)
	currentFamily := CurrentFamily(r)
	var currentMembership *models.FamilyMembership

	if user != nil {
		_ = model.LoadMissing(r, user, "current_family", "family", "family_category")
		_ = model.Load(r, user, "family_memberships.family", "family_memberships.family_category", "family_memberships.family_role", "family_memberships.branch_memberships")

		if currentFamily == nil {
			if user.CurrentFamily != nil {
				currentFamily = user.CurrentFamily
			} else if user.Family != nil {
				currentFamily = user.Family
			}
		}

		if currentFamily != nil {
			currentMembership = user.MembershipForFamilyID(currentFamily.ID)
		}
		if currentMembership == nil {
			currentMembership = user.CurrentFamilyMembership()
		}
	}

	// A typed nil map encodes as {} in JSON v2, which looks signed in to React.
	var authUser, permissions any
	var featureFlagsProp any
	var notificationsProp any
	var familiesProp any
	var subscriptionProp any
	var changelogUpdateProp any
	var aiWorkflowReviewProp any
	var branchesProp any = []map[string]any{}

	if user != nil {
		u := user
		activeRole := user.Role
		if currentMembership != nil {
			activeRole = currentMembership.Role
		}

		var activeCategoryValue *string
		var activeCategoryLabel *string
		if currentMembership != nil {
			if currentMembership.FamilyCategory != nil {
				lbl := currentMembership.FamilyCategory.Name
				activeCategoryLabel = &lbl
			} else if currentMembership.Category != nil {
				lbl := currentMembership.Category.Label()
				activeCategoryLabel = &lbl
			}
			if currentMembership.Category != nil {
				val := string(*currentMembership.Category)
				activeCategoryValue = &val
			}
		} else {
			if user.FamilyCategory != nil {
				lbl := user.FamilyCategory.Name
				activeCategoryLabel = &lbl
			} else if user.Category != nil {
				lbl := user.Category.Label()
				activeCategoryLabel = &lbl
			}
			if user.Category != nil {
				val := string(*user.Category)
				activeCategoryValue = &val
			}
		}

		displayName := user.Name
		if currentMembership != nil && currentMembership.DisplayName() != "" {
			displayName = currentMembership.DisplayName()
		}

		var familyID *int64
		if currentFamily != nil {
			familyID = &currentFamily.ID
		}
		var familyCategoryID *int64
		if currentMembership != nil {
			familyCategoryID = currentMembership.FamilyCategoryID
		}

		authUser = map[string]any{
			"id":                   user.ID,
			"name":                 displayName,
			"email":                user.Email,
			"email_verified_at":    user.EmailVerifiedAt,
			"role":                 string(activeRole),
			"role_label":           activeRole.Label(),
			"category":             activeCategoryValue,
			"category_label":       activeCategoryLabel,
			"family_id":            familyID,
			"current_family_id":    user.CurrentFamilyID,
			"family_category_id":   familyCategoryID,
			"is_super_admin":       user.IsSuperAdmin,
			"whatsapp_phone":       user.WhatsappPhone,
			"whatsapp_verified_at": user.WhatsappVerifiedAt,
		}

		permissions = buildPermissions(user, currentFamily, activeRole)
		featureFlagsProp = inertia.Lazy(func(ctx context.Context) (map[string]bool, error) {
			return loadFeatureFlags(ctx, u)
		})
		notificationsProp = map[string]any{
			"unread_count": inertia.Lazy(func(ctx context.Context) (int, error) {
				return model.Query[models.Notification]().
					WhereEq("notifiable_type", model.MorphName[models.User]()).
					WhereEq("notifiable_id", u.ID).
					WhereNull("read_at").
					Count(ctx)
			}),
			"recent": inertia.Lazy(func(ctx context.Context) ([]notifications.InboxItem, error) {
				items, err := model.Query[models.Notification]().
					WhereEq("notifiable_type", model.MorphName[models.User]()).
					WhereEq("notifiable_id", u.ID).
					WhereNull("read_at").
					Latest().
					OrderByDesc("id").
					Limit(10).
					Get(ctx)
				if err != nil {
					return nil, err
				}
				return notifications.InboxItems(ctx, items, u.ID, currentFamily)
			}),
		}

		familiesProp = inertia.Lazy(func(context.Context) ([]map[string]any, error) {
			return userFamiliesList(u), nil
		})

		changelogFn := func(ctx context.Context) (githubrelease.UpdateData, error) {
			svc := services.From(ctx)
			if svc == nil || svc.GitHubRelease == nil {
				return githubrelease.UpdateData{}, nil
			}
			return svc.GitHubRelease.UpdateDataFor(ctx, u)
		}
		if r.RouteIs("changelog") {
			changelogUpdateProp = changelogFn
		} else {
			changelogUpdateProp = inertia.Defer(changelogFn)
		}

		if currentFamily != nil {
			fam := currentFamily
			subscriptionProp = inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
				return subscriptionData(ctx, fam)
			})
			if fam.BranchesEnabled {
				includeCrossBranch := r.RouteIs("reports.*")
				branchesProp = inertia.Lazy(func(ctx context.Context) ([]map[string]any, error) {
					return authorizedBranches(ctx, u, fam, includeCrossBranch)
				})
			}

			if reviewKey := strings.TrimSpace(r.URL.Query().Get("ai_review")); reviewKey != "" {
				routeName := r.Route().Name
				aiWorkflowReviewProp = inertia.Lazy(func(ctx context.Context) (*agents.ReviewPayload, error) {
					svc := services.From(ctx)
					if svc == nil || svc.AiWorkflows == nil {
						return nil, nil
					}
					return svc.AiWorkflows.Review(ctx, u, fam, reviewKey, routeName)
				})
			}
		}
	}

	var familyData any
	if currentFamily != nil {
		familyData = map[string]any{
			"id":               currentFamily.ID,
			"name":             currentFamily.Name,
			"slug":             currentFamily.Slug,
			"currency":         currentFamily.Currency,
			"due_day":          currentFamily.DueDay,
			"bank_name":        currentFamily.BankName,
			"account_name":     currentFamily.AccountName,
			"account_number":   currentFamily.AccountNumber,
			"branches_enabled": currentFamily.BranchesEnabled,
		}
	}

	sidebarCookie := r.CookieValue("sidebar_state")
	sidebarOpen := sidebarCookie == "" || sidebarCookie == "true"

	props := inertia.Props{
		"name": cfg.App.Name,
		"quote": map[string]string{
			"message": q.message,
			"author":  q.author,
		},
		"auth": map[string]any{
			"user": authUser,
			"can":  permissions,
		},
		"family":   familyData,
		"branches": branchesProp,
		"families": familiesProp,
		"flash": map[string]any{
			"success": sessionValue(r, "success"),
			"error":   sessionValue(r, "error"),
			"warning": sessionValue(r, "warning"),
		},
		"subscription":     subscriptionProp,
		"sidebarOpen":      sidebarOpen,
		"impersonating":    r.HasSession() && r.Session().Has("impersonating_from"),
		"featureFlags":     featureFlagsProp,
		"notifications":    notificationsProp,
		"changelogUpdate":  changelogUpdateProp,
		"aiWorkflowReview": aiWorkflowReviewProp,
	}

	if user == nil && currentFamily == nil && r.Method == http.MethodGet && r.Root() == cfg.App.URL {
		switch r.URL.Path {
		case "/", "/pricing", "/register":
			if analytics := publicAnalytics(r); len(analytics) > 0 {
				props["publicAnalytics"] = analytics
			}
		}
	}
	return props, nil
}

func publicAnalytics(r *web.Request) map[string]string {
	for key := range r.URL.Query() {
		switch key {
		case "utm_source", "utm_medium", "utm_campaign", "utm_content":
		default:
			return nil
		}
	}
	cfg := services.From(r).Config
	ids := make(map[string]string)
	if cfg.GA4MeasurementID != "" {
		ids["google"] = cfg.GA4MeasurementID
	}
	if cfg.CloudflareAnalyticsToken != "" && allowCloudflareAnalytics(r.Header.Get("CF-IPCountry")) {
		ids["cloudflare"] = cfg.CloudflareAnalyticsToken
	}
	return ids
}

// Keep Cloudflare's automatic exclusion (EEA, UK and Switzerland) with manual installation.
func allowCloudflareAnalytics(country string) bool {
	switch country {
	case "XX", "T1", "ZZ", "AT", "BE", "BG", "CH", "CY", "CZ", "DE", "DK", "EE", "ES", "FI", "FR",
		"GB", "GR", "HR", "HU", "IE", "IS", "IT", "LI", "LT", "LU", "LV", "MT", "NL", "NO", "PL",
		"PT", "RO", "SE", "SI", "SK":
		return false
	}
	return len(country) == 2 && country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z'
}

func buildPermissions(user *models.User, family *models.Family, activeRole enums.Role) map[string]any {
	isOfficer := false
	if family != nil {
		if m := user.MembershipForFamilyID(family.ID); m != nil && m.Role.CanViewAllMembers() {
			isOfficer = true
		}
	}

	canViewTransactions := family != nil && (isOfficer || family.MemberFinancialVisibility == "transactions")
	canViewTotals := canViewTransactions || (family != nil && (family.MemberFinancialVisibility == "summary" || family.MemberFinancialVisibility == "transactions"))

	addMembers := user.CanAddMembers()
	manageMembers := user.CanManageMembers()
	recordPayments := user.CanRecordPayments()
	generateReports := activeRole.CanGenerateReports()
	manageBranches := false
	manageRoles := false
	crossBranchReports := false

	if family != nil {
		manageMembers = user.HasFamilyPermission(enums.FamilyPermissionMembersManage, family)
		recordPayments = user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
			user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)
		addMembers = manageMembers || user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family)
		generateReports = user.HasFamilyPermission(enums.FamilyPermissionReportsView, family)
		manageBranches = user.HasFamilyPermission(enums.FamilyPermissionBranchesManage, family)
		manageRoles = user.HasFamilyPermission(enums.FamilyPermissionRolesManage, family)
		crossBranchReports = user.HasFamilyPermission(enums.FamilyPermissionReportsCrossBranch, family)
	}

	return map[string]any{
		"view_financial_transactions": canViewTransactions,
		"view_family_totals":          canViewTotals,
		"add_members":                 addMembers,
		"manage_members":              manageMembers,
		"record_payments":             recordPayments,
		"generate_reports":            generateReports,
		"manage_branches":             manageBranches,
		"manage_roles":                manageRoles,
		"cross_branch_reports":        crossBranchReports,
	}
}

func loadFeatureFlags(ctx context.Context, user *models.User) (map[string]bool, error) {
	ai, err := features.IsActiveForUser(ctx, user, features.AiAssistant)
	if err != nil {
		return nil, err
	}
	autopay, err := features.IsActiveForUser(ctx, user, features.PaystackAutopay)
	if err != nil {
		return nil, err
	}
	predictive, err := features.IsActiveForUser(ctx, user, features.PredictiveAnalytics)
	if err != nil {
		return nil, err
	}

	return map[string]bool{
		"ai_assistant":         ai,
		"paystack_autopay":     autopay,
		"predictive_analytics": predictive,
	}, nil
}

func subscriptionData(ctx context.Context, family *models.Family) (map[string]any, error) {
	access, err := plans.ForFamily(ctx, family)
	if err != nil {
		return nil, err
	}

	memberCount, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		Count(ctx)
	if err != nil {
		return nil, err
	}

	var planName any
	if access.Trial != nil && access.Trial.Active {
		planName = "Family plan trial"
	} else if access.Plan != nil {
		planName = access.Plan.Name
	}

	canAddMembers := !access.Inactive && (access.MaxMembers == nil || int64(memberCount) < *access.MaxMembers)
	feats := access.Features
	if access.Inactive {
		feats = []string{}
	}

	return map[string]any{
		"plan_name":       planName,
		"member_count":    memberCount,
		"max_members":     access.MaxMembers,
		"can_add_members": canAddMembers,
		"features":        feats,
		"trial":           access.Trial,
	}, nil
}

func userFamiliesList(user *models.User) []map[string]any {
	out := make([]map[string]any, 0, len(user.FamilyMemberships))
	for i := range user.FamilyMemberships {
		m := &user.FamilyMemberships[i]
		if m.IsArchived() || m.Family == nil {
			continue
		}
		out = append(out, map[string]any{
			"id":         m.Family.ID,
			"name":       m.Family.Name,
			"slug":       m.Family.Slug,
			"role":       string(m.Role),
			"role_label": m.Role.Label(),
		})
	}
	return out
}

func authorizedBranches(ctx context.Context, user *models.User, family *models.Family, crossBranch bool) ([]map[string]any, error) {
	q := model.Query[models.FamilyBranch]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		OrderByDesc("is_head_office").
		OrderBy("name")

	if !crossBranch || !user.HasFamilyPermission(enums.FamilyPermissionReportsCrossBranch, family) {
		ids := user.AccessibleBranchIDs(family)
		if ids != nil {
			if len(ids) == 0 {
				return []map[string]any{}, nil
			}
			q = q.WhereIn("id", ids)
		}
	}

	branches, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(branches))
	for _, b := range branches {
		out = append(out, map[string]any{
			"id":             b.ID,
			"name":           b.Name,
			"code":           b.Code,
			"is_head_office": b.IsHeadOffice,
		})
	}

	return out, nil
}

func sessionValue(r *web.Request, key string) any {
	if !r.HasSession() {
		return nil
	}
	return r.Session().Get(key)
}
