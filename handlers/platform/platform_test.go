package platform_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"app/agents"
	"app/audit"
	"app/bootstrap"
	"app/enums"
	"app/familymw"
	"app/handlers/platform"
	"app/models"
	"app/plans"
)

func newPlatformClient(t *testing.T) *laraveltest.Client {
	t.Helper()

	opts := bootstrap.Options()
	opts.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/reset-password/{token}", func(*web.Request) *web.Response { return web.NoContent() }).Name("password.reset")

		route.Middleware(auth.Authenticate{}).
			Post("/platform/stop-impersonating", platform.StopImpersonating)

		route.Prefix("/platform").
			Middleware(auth.Authenticate{}, auth.RequireVerifiedEmail{}, familymw.EnsurePlatformSuperAdmin{}).
			Group(func(g *routing.Router) {
				g.Get("/", platform.Dashboard)
				g.Get("/users", platform.UsersIndex)
				g.Get("/users/{user}", platform.UsersShow)
				g.Post("/users/{user}/password-reset", platform.SendUserPasswordReset)
				g.Post("/users/{user}/impersonate", platform.Impersonate)

				g.Get("/families", platform.FamiliesIndex)
				g.Get("/families/{family}", platform.FamiliesShow)
				g.Patch("/families/{family}/plan-override", platform.UpdatePlanOverride)
				g.Post("/families/{family}/archive", platform.Archive)
				g.Post("/families/{family}/restore", platform.Restore)
				g.Post("/families/{family}/suspend", platform.Suspend)
				g.Post("/families/{family}/unsuspend", platform.Unsuspend)
				g.Post("/families/{family}/legal-hold", platform.PlaceLegalHold)
				g.Delete("/families/{family}/legal-hold", platform.ReleaseLegalHold)

				g.Get("/plans", platform.PlansIndex)
				g.Get("/plans/create", platform.PlansCreate)
				g.Post("/plans", platform.PlansStore)
				g.Get("/plans/{plan}/edit", platform.PlansEdit)
				g.Put("/plans/{plan}", platform.PlansUpdate)
				g.Post("/plans/{plan}/toggle-active", platform.PlansToggleActive)
				g.Delete("/plans/{plan}", platform.PlansDestroy)

				g.Get("/whatsapp", platform.WhatsAppIndex)
				g.Get("/whatsapp/{message}", platform.WhatsAppShow)

				g.Get("/ai-usage", platform.AiUsage)

				g.Get("/feature-flags", platform.FeatureFlagsIndex)
				g.Post("/feature-flags/{flag}/toggle", platform.FeatureFlagsToggle)
				g.Post("/feature-flags/{flag}/activate", platform.FeatureFlagsActivate)
				g.Post("/feature-flags/{flag}/deactivate", platform.FeatureFlagsDeactivate)
				g.Post("/feature-flags/{flag}/users", platform.FeatureFlagsActivateUser)
				g.Delete("/feature-flags/{flag}/users/{user}", platform.FeatureFlagsDeactivateUser)
			})
		route.Get("/f/{current_family}/dashboard", func(r *web.Request) *web.Response {
			return web.Text("family-dashboard")
		})
	}

	return laraveltest.New(t, opts,
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"DATABASE_URL":         "sqlite::memory:",
			"DB_CONNECTION":        "",
			"FEATURE_STORE":        "database",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SESSION_DRIVER":       "memory",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	)
}

func seedUser(t *testing.T, client *laraveltest.Client, name, email string, role enums.Role, superAdmin bool) models.User {
	t.Helper()
	now := time.Now().UTC()
	u := models.User{
		Name:            name,
		Email:           email,
		Password:        "hashed-password",
		Role:            role,
		IsSuperAdmin:    superAdmin,
		EmailVerifiedAt: &now,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := model.Create(client.Context(), &u); err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return u
}

func seedPlan(t *testing.T, client *laraveltest.Client, name, slug string, price int64, active bool, sortOrder int64, feats []string) models.PlatformPlan {
	t.Helper()
	now := time.Now().UTC()
	p := models.PlatformPlan{
		Name:      name,
		Slug:      slug,
		Price:     price,
		Features:  &db.JSON[[]string]{V: feats},
		IsActive:  &active,
		SortOrder: sortOrder,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(client.Context(), &p); err != nil {
		t.Fatalf("create plan %s: %v", slug, err)
	}
	return p
}

func seedFamily(t *testing.T, client *laraveltest.Client, name, slug string, owner *models.User, planID *int64) models.Family {
	t.Helper()
	now := time.Now().UTC()
	var ownerID *int64
	if owner != nil {
		id := owner.ID
		ownerID = &id
	}
	f := models.Family{
		Name:               name,
		Slug:               slug,
		Currency:           "NGN",
		DueDay:             28,
		SubscriptionStatus: "free",
		PlatformPlanID:     planID,
		CreatedBy:          ownerID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := model.Create(client.Context(), &f); err != nil {
		t.Fatalf("create family %s: %v", slug, err)
	}
	return f
}

func assertComponent(t *testing.T, res *webtest.Response, want string) *webtest.Response {
	t.Helper()
	body := res.Body
	const marker = `<script data-page="app" type="application/json">`
	if idx := strings.Index(body, marker); idx >= 0 {
		body = body[idx+len(marker):]
		if end := strings.Index(body, "</script>"); end >= 0 {
			body = body[:end]
		}
	}
	var page struct {
		Component string `json:"component"`
	}
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatalf("decode inertia page for %q: %v", want, err)
	}
	if page.Component != want {
		t.Fatalf("inertia component = %q, want %q", page.Component, want)
	}
	return res
}

func seedMembership(t *testing.T, client *laraveltest.Client, family models.Family, user models.User, role enums.Role, archived bool) models.FamilyMembership {
	t.Helper()
	now := time.Now().UTC()
	m := models.FamilyMembership{
		FamilyID:  family.ID,
		UserID:    user.ID,
		Role:      role,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if archived {
		m.ArchivedAt = &now
	}
	if err := model.Create(client.Context(), &m); err != nil {
		t.Fatalf("create membership: %v", err)
	}
	return m
}

func TestPlatformRequiresSuperAdmin(t *testing.T) {
	client := newPlatformClient(t)
	member := seedUser(t, client, "Regular Member", "member@example.com", enums.RoleMember, false)

	client.ActingAs(&member).Get("/platform").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member).Get("/platform/users").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member).Get("/platform/families").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member).Get("/platform/plans").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member).Get("/platform/whatsapp").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member).Get("/platform/ai-usage").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member).Get("/platform/feature-flags").AssertStatus(http.StatusForbidden)
}

func TestDashboardStatsAndRecentLists(t *testing.T) {
	client := newPlatformClient(t)
	ctx := client.Context()
	now := time.Now().UTC()

	admin := seedUser(t, client, "Super Admin", "admin@example.com", enums.RoleAdmin, true)
	member := seedUser(t, client, "Ada Lovelace", "ada@example.com", enums.RoleMember, false)
	archived := seedUser(t, client, "Old Member", "old@example.com", enums.RoleMember, false)
	if err := model.Update(ctx, &archived, db.Values{"archived_at": now}); err != nil {
		t.Fatal(err)
	}

	fam := seedFamily(t, client, "Ada Family", "ada-family", &admin, nil)
	seedMembership(t, client, fam, admin, enums.RoleAdmin, false)
	seedMembership(t, client, fam, member, enums.RoleMember, false)

	contrib := models.Contribution{
		FamilyID:       &fam.ID,
		UserID:         member.ID,
		Year:           int64(now.Year()),
		Month:          int64(now.Month()),
		ExpectedAmount: 10000,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := model.Create(ctx, &contrib); err != nil {
		t.Fatal(err)
	}

	payment := models.Payment{
		ContributionID: contrib.ID,
		Amount:         7500,
		PaidAt:         date.Of(now),
		RecordedBy:     &admin.ID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := model.Create(ctx, &payment); err != nil {
		t.Fatal(err)
	}

	expense := models.Expense{
		FamilyID:    &fam.ID,
		Amount:      2000,
		Description: "Bank fees",
		SpentAt:     date.Of(now),
		RecordedBy:  &admin.ID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := model.Create(ctx, &expense); err != nil {
		t.Fatal(err)
	}

	// Reversed expense should not be counted in effective totals.
	reversedExp := models.Expense{
		FamilyID:    &fam.ID,
		Amount:      5000,
		Description: "Mistaken expense",
		SpentAt:     date.Of(now),
		RecordedBy:  &admin.ID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := model.Create(ctx, &reversedExp); err != nil {
		t.Fatal(err)
	}
	rev := models.FinancialReversal{
		FamilyID:       fam.ID,
		ReversibleType: audit.MorphExpense,
		ReversibleID:   reversedExp.ID,
		Reason:         "Duplicate",
		ReversedBy:     &admin.ID,
		CreatedAt:      now,
	}
	if err := model.Create(ctx, &rev); err != nil {
		t.Fatal(err)
	}

	res := client.ActingAs(&admin).Get("/platform").AssertOK()
	assertComponent(t, res, "Platform/Dashboard").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("stats", func(s *webtest.JSON) {
				s.Equals("total_families", 1).
					Equals("new_families_this_month", 1).
					Equals("total_users", 3).
					Equals("active_users", 2).
					Equals("archived_users", 1).
					Equals("total_contributions", 1).
					Equals("total_payments", 7500).
					Equals("formatted_total_payments", "₦7,500").
					Equals("total_expenses", 2000).
					Equals("formatted_total_expenses", "₦2,000").
					Etc()
			}).
				Equals("familyDashboardUrl", "/f/ada-family/dashboard").
				Count("recentFamilies", 1).
				First("recentFamilies", func(f *webtest.JSON) {
					f.Equals("name", "Ada Family").Equals("members_count", 2).Etc()
				}).
				Count("recentPayments", 1).
				First("recentPayments", func(p *webtest.JSON) {
					p.Equals("amount", 7500).Equals("member_name", "Ada Lovelace").Equals("recorder_name", "Super Admin").Etc()
				}).
				Etc()
		})
}

func TestUsersFiltersShowAndPasswordReset(t *testing.T) {
	client := newPlatformClient(t)
	mail := mailtest.New(client)
	now := time.Now().UTC()

	admin := seedUser(t, client, "Super Admin", "admin@example.com", enums.RoleAdmin, true)
	member := seedUser(t, client, "Chidi Okonkwo", "chidi@example.com", enums.RoleMember, false)
	archived := seedUser(t, client, "Archived User", "archived@example.com", enums.RoleMember, false)
	if err := model.Update(client.Context(), &archived, db.Values{"archived_at": now}); err != nil {
		t.Fatal(err)
	}

	fam := seedFamily(t, client, "Okonkwo Clan", "okonkwo-clan", &member, nil)
	seedMembership(t, client, fam, member, enums.RoleAdmin, false)

	usersRes := client.ActingAs(&admin).Get("/platform/users?search=chidi&active=1").AssertOK()
	assertComponent(t, usersRes, "Platform/Users/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("users", func(u *webtest.JSON) {
				u.Equals("total", 1).
					First("data", func(row *webtest.JSON) {
						row.Equals("email", "chidi@example.com").Equals("is_active", true).Etc()
					}).
					Etc()
			}).Etc()
		})

	userShowRes := client.ActingAs(&admin).Get(fmt.Sprintf("/platform/users/%d", member.ID)).AssertOK()
	assertComponent(t, userShowRes, "Platform/Users/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("user", func(u *webtest.JSON) {
				u.Equals("email", "chidi@example.com").Equals("can_impersonate", true).Equals("is_verified", true).Etc()
			}).
				Count("memberships", 1).
				First("memberships", func(m *webtest.JSON) {
					m.Equals("family_slug", "okonkwo-clan").Equals("role", "admin").Etc()
				}).
				Etc()
		})

	client.ActingAs(&admin).
		From("/platform/users").
		Post(fmt.Sprintf("/platform/users/%d/password-reset", member.ID), nil).
		AssertRedirectBack()
	if got := len(mail.QueuedEmails()); got != 1 {
		t.Fatalf("expected 1 queued password reset email, got %d", got)
	}
}

func TestImpersonationFlowAndGuards(t *testing.T) {
	client := newPlatformClient(t)
	now := time.Now().UTC()

	admin := seedUser(t, client, "Platform Admin", "admin@example.com", enums.RoleAdmin, true)
	otherAdmin := seedUser(t, client, "Other Admin", "other@example.com", enums.RoleAdmin, true)
	member := seedUser(t, client, "Target Member", "target@example.com", enums.RoleMember, false)
	archived := seedUser(t, client, "Archived Member", "archived@example.com", enums.RoleMember, false)
	if err := model.Update(client.Context(), &archived, db.Values{"archived_at": now}); err != nil {
		t.Fatal(err)
	}

	fam := seedFamily(t, client, "Target Family", "target-family", &member, nil)
	seedMembership(t, client, fam, member, enums.RoleMember, false)

	// Guard: cannot impersonate self, another super admin, or archived user.
	client.ActingAs(&admin).
		Post(fmt.Sprintf("/platform/users/%d/impersonate", admin.ID), nil).
		AssertStatus(http.StatusForbidden)
	client.ActingAs(&admin).
		Post(fmt.Sprintf("/platform/users/%d/impersonate", otherAdmin.ID), nil).
		AssertStatus(http.StatusForbidden)
	client.ActingAs(&admin).
		Post(fmt.Sprintf("/platform/users/%d/impersonate", archived.ID), nil).
		AssertStatus(http.StatusForbidden)

	// Impersonate succeeds and redirects to target family dashboard.
	client.ActingAs(&admin).
		Post(fmt.Sprintf("/platform/users/%d/impersonate", member.ID), nil).
		AssertRedirect("/f/target-family/dashboard")

	// While impersonating, member cannot access /platform.
	client.Get("/platform").AssertStatus(http.StatusForbidden)

	// Nested impersonation is rejected even if attempted during an active impersonation session.
	client.Post(fmt.Sprintf("/platform/users/%d/impersonate", member.ID), nil).
		AssertStatus(http.StatusForbidden)

	// Stop impersonating succeeds without super-admin middleware and restores admin.
	client.Post("/platform/stop-impersonating", nil).
		AssertRedirect("/platform")

	assertComponent(t, client.Get("/platform").AssertOK(), "Platform/Dashboard")

	// Also verify nested impersonation guard directly when impersonating_from is already set on a super-admin session.
	nestedClient := newPlatformClient(t)
	nestedAdmin := seedUser(t, nestedClient, "Nested Admin", "nested-admin@example.com", enums.RoleAdmin, true)
	nestedTarget := seedUser(t, nestedClient, "Nested Target", "nested-target@example.com", enums.RoleMember, false)
	nestedClient.ActingAs(&nestedAdmin).
		WithSession(map[string]any{"impersonating_from": nestedAdmin.ID}).
		Post(fmt.Sprintf("/platform/users/%d/impersonate", nestedTarget.ID), nil).
		AssertStatus(http.StatusForbidden)
}

func TestFamiliesCrudOverrideArchiveAndLegalHold(t *testing.T) {
	client := newPlatformClient(t)
	ctx := client.Context()

	admin := seedUser(t, client, "Platform Admin", "admin@example.com", enums.RoleAdmin, true)
	owner := seedUser(t, client, "Family Owner", "owner@example.com", enums.RoleAdmin, false)

	freePlan := seedPlan(t, client, "Free", "free", 0, true, 1, plans.FreeFeatures())
	growthPlan := seedPlan(t, client, "Growth", "growth", 15000, true, 2, plans.GrowthFeatures())
	inactivePlan := seedPlan(t, client, "Legacy", "legacy", 5000, false, 3, plans.FreeFeatures())

	fam := seedFamily(t, client, "Kano Clan", "kano-clan", &owner, &freePlan.ID)
	seedMembership(t, client, fam, owner, enums.RoleAdmin, false)

	famIdxRes := client.ActingAs(&admin).Get("/platform/families?search=kano&plan=free").AssertOK()
	assertComponent(t, famIdxRes, "Platform/Families/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("families", func(f *webtest.JSON) {
				f.Equals("total", 1).
					First("data", func(row *webtest.JSON) {
						row.Equals("slug", "kano-clan").Equals("members_count", 1).Equals("status", "active").Etc()
					}).
					Etc()
			}).Etc()
		})

	famShowRes := client.ActingAs(&admin).Get("/platform/families/kano-clan").AssertOK()
	assertComponent(t, famShowRes, "Platform/Families/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("family", func(f *webtest.JSON) {
				f.Equals("slug", "kano-clan").Equals("platform_plan_name", "Free").Etc()
			}).
				Scope("summary", func(s *webtest.JSON) {
					s.Equals("active_members", 1).Equals("archived_members", 0).Etc()
				}).
				Count("activePlans", 2).
				Etc()
		})

	// Reject inactive plan override.
	client.ActingAs(&admin).
		PatchJSON(fmt.Sprintf("/platform/families/%d/plan-override", fam.ID), map[string]any{
			"plan": strconv.FormatInt(inactivePlan.ID, 10),
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	// Apply active plan override and verify audit event.
	client.ActingAs(&admin).
		From("/platform/families/kano-clan").
		PatchJSON(fmt.Sprintf("/platform/families/%d/plan-override", fam.ID), map[string]any{
			"plan": strconv.FormatInt(growthPlan.ID, 10),
		}).
		AssertRedirectBack()

	reloaded, err := model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.PlatformPlanOverrideID == nil || *reloaded.PlatformPlanOverrideID != growthPlan.ID {
		t.Fatalf("expected override %d, got %v", growthPlan.ID, reloaded.PlatformPlanOverrideID)
	}
	auditExists, err := model.Query[models.AuditEvent]().
		WhereEq("family_id", fam.ID).
		WhereEq("action", "family.plan_override_changed").
		Exists(ctx)
	if err != nil || !auditExists {
		t.Fatalf("expected audit event family.plan_override_changed, exists=%v err=%v", auditExists, err)
	}

	// Clear override.
	client.ActingAs(&admin).
		From("/platform/families/kano-clan").
		PatchJSON(fmt.Sprintf("/platform/families/%d/plan-override", fam.ID), map[string]any{
			"plan": "subscription",
		}).
		AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if reloaded.PlatformPlanOverrideID != nil {
		t.Fatalf("expected cleared override, got %v", reloaded.PlatformPlanOverrideID)
	}

	// Suspend / Unsuspend.
	client.ActingAs(&admin).From("/platform/families/kano-clan").Post(fmt.Sprintf("/platform/families/%d/suspend", fam.ID), nil).AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if !reloaded.IsSuspended() {
		t.Fatal("expected family to be suspended")
	}
	client.ActingAs(&admin).From("/platform/families/kano-clan").Post(fmt.Sprintf("/platform/families/%d/unsuspend", fam.ID), nil).AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if reloaded.IsSuspended() {
		t.Fatal("expected family to be unsuspended")
	}

	// Legal hold rejected before archive.
	client.ActingAs(&admin).
		PostJSON(fmt.Sprintf("/platform/families/%d/legal-hold", fam.ID), map[string]any{"reason": "Audit"}).
		AssertStatus(http.StatusUnprocessableEntity)

	// Archive, place/release legal hold, and restore.
	client.ActingAs(&admin).
		From("/platform/families/kano-clan").
		PostJSON(fmt.Sprintf("/platform/families/%d/archive", fam.ID), map[string]any{"reason": "Cleanup"}).
		AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if !reloaded.IsArchived() {
		t.Fatal("expected family to be archived")
	}

	client.ActingAs(&admin).
		From("/platform/families/kano-clan").
		PostJSON(fmt.Sprintf("/platform/families/%d/legal-hold", fam.ID), map[string]any{"reason": "Compliance"}).
		AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if !reloaded.IsOnLegalHold() {
		t.Fatal("expected legal hold to be set")
	}

	client.ActingAs(&admin).
		From("/platform/families/kano-clan").
		Delete(fmt.Sprintf("/platform/families/%d/legal-hold", fam.ID)).
		AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if reloaded.IsOnLegalHold() {
		t.Fatal("expected legal hold to be released")
	}

	client.ActingAs(&admin).From("/platform/families/kano-clan").Post(fmt.Sprintf("/platform/families/%d/restore", fam.ID), nil).AssertRedirectBack()
	reloaded, _ = model.Query[models.Family]().WhereEq("id", fam.ID).First(ctx)
	if reloaded.IsArchived() {
		t.Fatal("expected family to be restored")
	}
}

func TestPlansCrudToggleAndDeleteGuard(t *testing.T) {
	client := newPlatformClient(t)
	ctx := client.Context()

	admin := seedUser(t, client, "Platform Admin", "admin@example.com", enums.RoleAdmin, true)

	assertComponent(t, client.ActingAs(&admin).Get("/platform/plans/create").AssertOK(), "Platform/Plans/Form")

	// Reject unknown feature.
	client.ActingAs(&admin).
		PostJSON("/platform/plans", map[string]any{
			"name":       "Starter",
			"slug":       "starter",
			"price":      5000,
			"sort_order": 1,
			"features":   []string{"nonexistent_feature"},
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	// Create valid plan.
	maxMembers := int64(30)
	client.ActingAs(&admin).
		PostJSON("/platform/plans", map[string]any{
			"name":        "Starter",
			"slug":        "starter",
			"price":       5000,
			"max_members": maxMembers,
			"sort_order":  1,
			"is_active":   true,
			"features":    []string{plans.BasicContributions, plans.ManualPayments},
		}).
		AssertRedirect("/platform/plans")

	created, err := model.Query[models.PlatformPlan]().WhereEq("slug", "starter").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Edit page renders and Update keeps own slug cleanly.
	assertComponent(t, client.ActingAs(&admin).Get(fmt.Sprintf("/platform/plans/%d/edit", created.ID)).AssertOK(), "Platform/Plans/Form")

	client.ActingAs(&admin).
		PutJSON(fmt.Sprintf("/platform/plans/%d", created.ID), map[string]any{
			"name":       "Starter Plus",
			"slug":       "starter",
			"price":      7500,
			"sort_order": 2,
			"is_active":  true,
			"features":   []string{plans.BasicContributions, plans.ManualPayments, plans.Reports},
		}).
		AssertRedirect("/platform/plans")

	// Toggle active.
	client.ActingAs(&admin).
		From("/platform/plans").
		Post(fmt.Sprintf("/platform/plans/%d/toggle-active", created.ID), nil).
		AssertRedirectBack()
	reloaded, _ := model.Query[models.PlatformPlan]().WhereEq("id", created.ID).First(ctx)
	if reloaded.Active() {
		t.Fatal("expected plan to be deactivated after toggle")
	}

	// Assign to a family and verify deletion is prevented.
	fam := seedFamily(t, client, "Bound Family", "bound-family", &admin, &created.ID)
	client.ActingAs(&admin).
		From("/platform/plans").
		Delete(fmt.Sprintf("/platform/plans/%d", created.ID)).
		AssertRedirectBackWithErrors("plan")
	if exists, err := model.Query[models.PlatformPlan]().WhereEq("id", created.ID).Exists(ctx); err != nil || !exists {
		t.Fatalf("expected assigned plan to remain, exists=%v err=%v", exists, err)
	}

	// Unassign and delete succeeds.
	if err := model.Update(ctx, &fam, db.Values{"platform_plan_id": nil}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).
		Delete(fmt.Sprintf("/platform/plans/%d", created.ID)).
		AssertRedirect("/platform/plans")
}

func TestWhatsAppIndexStatsAndShow(t *testing.T) {
	client := newPlatformClient(t)
	ctx := client.Context()
	now := time.Now().UTC()

	admin := seedUser(t, client, "Platform Admin", "admin@example.com", enums.RoleAdmin, true)
	member := seedUser(t, client, "Tunde Bakare", "tunde@example.com", enums.RoleMember, false)
	fam := seedFamily(t, client, "Bakare Family", "bakare-family", &admin, nil)

	toPhone := "+2348012345678"
	tmpl := "payment_reminder"
	errMsg := "Recipient unreachable"
	msgDelivered := models.WhatsAppMessage{
		Direction:    models.WhatsAppDirectionOutbound,
		To:           &toPhone,
		Type:         "template",
		TemplateName: &tmpl,
		Payload:      &db.JSON[map[string]any]{V: map[string]any{"provider": "meta", "attempt": 1}},
		Status:       "delivered",
		FamilyID:     &fam.ID,
		UserID:       &member.ID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	msgFailed := models.WhatsAppMessage{
		Direction:    models.WhatsAppDirectionOutbound,
		To:           &toPhone,
		Type:         "template",
		TemplateName: &tmpl,
		Status:       "failed",
		ErrorMessage: &errMsg,
		FamilyID:     &fam.ID,
		UserID:       &member.ID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(ctx, &msgDelivered); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &msgFailed); err != nil {
		t.Fatal(err)
	}

	waIdxRes := client.ActingAs(&admin).Get("/platform/whatsapp?direction=outbound&status=failed&search=unreachable").AssertOK()
	assertComponent(t, waIdxRes, "Platform/WhatsApp/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("stats", func(s *webtest.JSON) {
				s.Equals("attempts_today", 2).
					Equals("confirmed_today", 1).
					Equals("failed_today", 1).
					Equals("confirmation_rate_7d", 50).
					Etc()
			}).
				Scope("messages", func(m *webtest.JSON) {
					m.Equals("total", 1).
						First("data", func(row *webtest.JSON) {
							row.Equals("status", "failed").Equals("to_masked", "•••• 5678").Equals("family_name", "Bakare Family").Etc()
						}).
						Etc()
				}).
				Etc()
		})

	if err := model.Create(ctx, &models.WhatsAppMessage{
		Direction: models.WhatsAppDirectionOutbound, Type: models.WhatsAppPrivate, Status: "played",
		FamilyID: &fam.ID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	played := client.ActingAs(&admin).Get("/platform/whatsapp?status=played").AssertOK()
	assertComponent(t, played, "Platform/WhatsApp/Index").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Scope("stats", func(s *webtest.JSON) {
			s.Equals("attempts_today", 3).Equals("confirmed_today", 2).Equals("confirmation_rate_7d", 66.7).Etc()
		}).Scope("messages", func(m *webtest.JSON) {
			m.Equals("total", 1).First("data", func(row *webtest.JSON) {
				row.Equals("status_label", "Played").Equals("status_color", "success").Etc()
			}).Etc()
		}).Etc()
	})

	waShowRes := client.ActingAs(&admin).Get(fmt.Sprintf("/platform/whatsapp/%d", msgDelivered.ID)).AssertOK()
	assertComponent(t, waShowRes, "Platform/WhatsApp/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("message", func(m *webtest.JSON) {
				m.Equals("to", "+2348012345678").
					Equals("status_label", "Delivered").
					Equals("user_email", "tunde@example.com").
					Scope("payload", func(p *webtest.JSON) {
						p.Equals("provider", "meta").Equals("attempt", "1")
					}).
					Etc()
			}).Etc()
		})
}

func TestAiUsageReportAndEvents(t *testing.T) {
	client := newPlatformClient(t)
	ctx := client.Context()
	now := time.Now().UTC()

	admin := seedUser(t, client, "Platform Admin", "admin@example.com", enums.RoleAdmin, true)
	fam := seedFamily(t, client, "AI Family", "ai-family", &admin, nil)

	prov := "openai"
	modelName := "gpt-4o-mini"
	cost := int64(250_000)
	if err := agents.NewAiUsage().Record(ctx, models.AiUsageEvent{
		ID:               "evt-1",
		UserID:           &admin.ID,
		FamilyID:         &fam.ID,
		OccurredAt:       now,
		Kind:             "model",
		Provider:         &prov,
		ModelName:        &modelName,
		InputTokens:      1200,
		OutputTokens:     300,
		EstimatedNanoUSD: &cost,
	}); err != nil {
		t.Fatal(err)
	}

	aiRes := client.ActingAs(&admin).Get(fmt.Sprintf("/platform/ai-usage?days=30&group=family&family_id=%d", fam.ID)).AssertOK()
	assertComponent(t, aiRes, "Platform/AiUsage").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("group", "family").
				Scope("totals", func(totals *webtest.JSON) {
					totals.Equals("requests", 1).
						Equals("total_tokens", 1500).
						Equals("estimated_usd", "$0.000250").
						Etc()
				}).
				Scope("events", func(ev *webtest.JSON) {
					ev.Equals("total", 1).
						First("data", func(row *webtest.JSON) {
							row.Equals("id", "evt-1").Equals("family_name", "AI Family").Etc()
						}).
						Etc()
				}).
				Etc()
		})
}

func TestFeatureFlagsGlobalToggleActivateDeactivate(t *testing.T) {
	client := newPlatformClient(t)
	admin := seedUser(t, client, "Platform Admin", "admin@example.com", enums.RoleAdmin, true)
	member := seedUser(t, client, "Beta Member", "beta@example.com", enums.RoleMember, false)

	assertFlagActive := func(key string, want bool) {
		t.Helper()
		res := client.ActingAs(&admin).Get("/platform/feature-flags").AssertOK()
		assertComponent(t, res, "Platform/FeatureFlags").
			AssertInertiaMatches(func(props *webtest.JSON) {
				props.Equals("scopeMode", "global_and_user").
					First("flags", func(flag *webtest.JSON) {
						flag.Equals("key", key).Equals("active", want).Etc()
					}).
					Etc()
			})
	}

	assertFlagActive("ai-assistant", false)

	client.ActingAs(&admin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/ai-assistant/activate", nil).
		AssertRedirectBack()
	assertFlagActive("ai-assistant", true)

	client.ActingAs(&admin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/ai-assistant/toggle", nil).
		AssertRedirectBack()
	assertFlagActive("ai-assistant", false)

	client.ActingAs(&admin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/ai-assistant/activate", nil).
		AssertRedirectBack()
	assertFlagActive("ai-assistant", true)

	client.ActingAs(&admin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/ai-assistant/deactivate", nil).
		AssertRedirectBack()
	assertFlagActive("ai-assistant", false)

	// Per-user activation and deactivation.
	client.ActingAs(&admin).
		From("/platform/feature-flags").
		PostJSON("/platform/feature-flags/ai-assistant/users", map[string]any{"user_id": member.ID}).
		AssertRedirectBack()

	res := client.ActingAs(&admin).Get("/platform/feature-flags").AssertOK()
	assertComponent(t, res, "Platform/FeatureFlags").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("scopeMode", "global_and_user").
				First("flags", func(flag *webtest.JSON) {
					flag.Equals("key", "ai-assistant").
						Equals("active", false).
						Equals("activated_count", 1).
						First("activated_users", func(u *webtest.JSON) {
							u.Equals("id", member.ID).Equals("email", member.Email).Etc()
						}).
						Etc()
				}).
				Etc()
		})

	client.ActingAs(&admin).
		From("/platform/feature-flags").
		Delete(fmt.Sprintf("/platform/feature-flags/ai-assistant/users/%d", member.ID)).
		AssertRedirectBack()

	res = client.ActingAs(&admin).Get("/platform/feature-flags").AssertOK()
	assertComponent(t, res, "Platform/FeatureFlags").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.First("flags", func(flag *webtest.JSON) {
				flag.Equals("key", "ai-assistant").Equals("activated_count", 0).Etc()
			}).Etc()
		})

	client.ActingAs(&admin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/unknown-flag/toggle", nil).
		AssertStatus(http.StatusNotFound)
}
