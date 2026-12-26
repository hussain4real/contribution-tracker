package feature_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pdf "github.com/spatie/laravel-pdf-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/bootstrap"
	"app/enums"
	"app/models"
	"app/plans"
	"app/tests"
)

var helperSeq atomic.Int64

func nextSeq(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, helperSeq.Add(1))
}

func boolPtr(v bool) *bool    { return &v }
func int64Ptr(v int64) *int64 { return &v }
func strPtr(v string) *string { return &v }

func newClientWithFakePDF(t *testing.T, extra ...laraveltest.Option) (*laraveltest.Client, *pdf.FakeDriver) {
	t.Helper()
	fakePDF := &pdf.FakeDriver{}
	opts := bootstrap.Options()
	// Clone package slice with fake PDF driver installed.
	cloned := append(opts.Packages[:0:0], opts.Packages...)
	for i, pkg := range cloned {
		if _, ok := pkg.(*pdf.Package); ok {
			cloned[i] = pdf.New(func(cfg *pdf.Config) {
				cfg.Driver = "fake"
				cfg.Drivers = map[string]pdf.Driver{"fake": fakePDF}
			})
		}
	}
	opts.Packages = cloned

	with := append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"DATABASE_URL":         "sqlite::memory:",
			"DB_CONNECTION":        "",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"LARAVEL_PDF_DRIVER":   "fake",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	}, extra...)

	return laraveltest.New(t, opts, with...), fakePDF
}

func createPlan(t *testing.T, client *laraveltest.Client, slug, name string, price int64, maxMembers *int64, features []string) models.PlatformPlan {
	t.Helper()
	existing, err := model.Query[models.PlatformPlan]().WhereEq("slug", slug).First(client.Context())
	if err == nil {
		return existing
	}
	p := models.PlatformPlan{
		Name:       name,
		Slug:       slug,
		Price:      price,
		MaxMembers: maxMembers,
		Features:   &db.JSON[[]string]{V: features},
		IsActive:   boolPtr(true),
		SortOrder:  helperSeq.Add(1),
	}
	if err := model.Create(client.Context(), &p); err != nil {
		t.Fatalf("createPlan(%s): %v", slug, err)
	}
	return p
}

func createFreePlan(t *testing.T, client *laraveltest.Client) models.PlatformPlan {
	return createPlan(t, client, plans.Free, "Free", 0, int64Ptr(plans.FreeMemberLimit), plans.FreeFeatures())
}

func createFamilyPlan(t *testing.T, client *laraveltest.Client) models.PlatformPlan {
	return createPlan(t, client, plans.Family, "Family", 500000, int64Ptr(plans.FamilyMemberLimit), plans.FamilyFeatures())
}

func createGrowthPlan(t *testing.T, client *laraveltest.Client) models.PlatformPlan {
	return createPlan(t, client, plans.Growth, "Growth", 1000000, int64Ptr(plans.GrowthMemberLimit), plans.GrowthFeatures())
}

func createOrganizationPlan(t *testing.T, client *laraveltest.Client) models.PlatformPlan {
	return createPlan(t, client, plans.Organization, "Organization", 2500000, int64Ptr(plans.OrganizationMemberLimit), plans.AllPaidFeatures())
}

type familyOpts struct {
	name      string
	slug      string
	planID    *int64
	status    string
	archived  bool
	suspended bool
	branches  bool
	withTrial bool
	dueDay    int64
}

func createFamily(t *testing.T, client *laraveltest.Client, opts familyOpts) models.Family {
	t.Helper()
	seq := nextSeq("fam")
	name := opts.name
	if name == "" {
		name = "Family " + seq
	}
	slug := opts.slug
	if slug == "" {
		slug = strings.ToLower(seq)
	}
	status := opts.status
	if status == "" {
		status = "active"
	}
	dueDay := opts.dueDay
	if dueDay == 0 {
		dueDay = 28
	}
	now := time.Now().UTC()
	fam := models.Family{
		Name:                      name,
		Slug:                      slug,
		Currency:                  "NGN",
		DueDay:                    dueDay,
		SubscriptionStatus:        status,
		MemberFinancialVisibility: "summary",
		PlatformPlanID:            opts.planID,
		BranchesEnabled:           opts.branches,
	}
	if opts.withTrial {
		ends := now.AddDate(0, 6, 0)
		fam.TrialStartedAt = &now
		fam.TrialEndsAt = &ends
	}
	if opts.archived {
		fam.ArchivedAt = &now
	}
	if opts.suspended {
		fam.SuspendedAt = &now
	}
	if err := model.Create(client.Context(), &fam); err != nil {
		t.Fatalf("createFamily(%s): %v", slug, err)
	}
	return fam
}

func createCategory(t *testing.T, client *laraveltest.Client, family models.Family, name string, amount int64) models.FamilyCategory {
	t.Helper()
	cat := models.FamilyCategory{
		FamilyID:      family.ID,
		Name:          name,
		Slug:          strings.ToLower(strings.ReplaceAll(name, " ", "-")) + "-" + nextSeq("c"),
		MonthlyAmount: amount,
		SortOrder:     0,
	}
	if err := model.Create(client.Context(), &cat); err != nil {
		t.Fatalf("createCategory(%s): %v", name, err)
	}
	return cat
}

type userOpts struct {
	name       string
	email      string
	password   string
	role       enums.Role
	family     *models.Family
	category   *models.FamilyCategory
	verified   *bool
	superAdmin bool
	archived   bool
}

func createUser(t *testing.T, client *laraveltest.Client, opts userOpts) (models.User, *models.FamilyMembership) {
	t.Helper()
	ctx := client.Context()
	seq := nextSeq("usr")
	name := opts.name
	if name == "" {
		name = "User " + seq
	}
	email := opts.email
	if email == "" {
		email = seq + "@familyfund.test"
	}
	password := opts.password
	if password == "" {
		password = "password"
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		t.Fatalf("hash.Make: %v", err)
	}
	role := opts.role
	if role == "" {
		role = enums.RoleMember
	}
	now := time.Now().UTC()
	var verifiedAt *time.Time
	if opts.verified == nil || *opts.verified {
		verifiedAt = &now
	}
	u := models.User{
		Name:            name,
		Email:           email,
		Password:        hashed,
		Role:            role,
		IsSuperAdmin:    opts.superAdmin,
		EmailVerifiedAt: verifiedAt,
	}
	if opts.family != nil {
		u.FamilyID = &opts.family.ID
		u.CurrentFamilyID = &opts.family.ID
	}
	if opts.category != nil {
		u.FamilyCategoryID = &opts.category.ID
	}
	if opts.archived {
		u.ArchivedAt = &now
	}
	if err := model.Create(ctx, &u); err != nil {
		t.Fatalf("createUser(%s): %v", email, err)
	}

	if opts.family == nil {
		return u, nil
	}
	mem := addMembership(t, client, opts.family, &u, role, opts.category)
	return u, &mem
}

func addMembership(t *testing.T, client *laraveltest.Client, family *models.Family, user *models.User, role enums.Role, category *models.FamilyCategory) models.FamilyMembership {
	t.Helper()
	m := models.FamilyMembership{
		FamilyID: family.ID,
		UserID:   user.ID,
		Role:     role,
	}
	if category != nil {
		m.FamilyCategoryID = &category.ID
	}
	if err := model.Create(client.Context(), &m); err != nil {
		t.Fatalf("addMembership: %v", err)
	}
	return m
}

func createContribution(t *testing.T, client *laraveltest.Client, family models.Family, user models.User, year, month int, expected int64) models.Contribution {
	t.Helper()
	due := date.Of(time.Date(year, time.Month(month), int(max(1, family.DueDay)), 0, 0, 0, 0, time.UTC))
	c := models.Contribution{
		FamilyID:       &family.ID,
		UserID:         user.ID,
		Year:           int64(year),
		Month:          int64(month),
		ExpectedAmount: expected,
		DueDate:        &due,
	}
	if err := model.Create(client.Context(), &c); err != nil {
		t.Fatalf("createContribution(%d-%02d): %v", year, month, err)
	}
	return c
}

func newDefaultClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	return tests.New(t)
}

func assertStatusIn(t *testing.T, got int, allowed ...int) {
	t.Helper()
	for _, code := range allowed {
		if got == code {
			return
		}
	}
	t.Errorf("HTTP status %d, want one of %v", got, allowed)
}

func isRedirectStatus(code int) bool {
	return code == http.StatusFound || code == http.StatusSeeOther || code == http.StatusMovedPermanently || code == http.StatusTemporaryRedirect
}
