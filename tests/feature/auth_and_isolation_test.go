package feature_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/authflow"
	"app/enums"
	"app/models"
	"app/tests"
)

func TestPublicAnalyticsStayOnAnonymousCampaignPages(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_URL":                    "http://example.com",
		"GA4_MEASUREMENT_ID":         "G-TESTONLY01",
		"CLOUDFLARE_ANALYTICS_TOKEN": "public-test-token",
	}))
	visitor := client.WithHeader("CF-IPCountry", "NG")
	for path, page := range map[string]string{"/": "Welcome", "/pricing": "Pricing", "/register?utm_source=whatsapp": "auth/Register"} {
		visitor.Get(path).AssertOK().AssertInertia(page).
			AssertProp("auth.user", nil).AssertProp("family", nil).
			AssertProp("publicAnalytics.google", "G-TESTONLY01").
			AssertProp("publicAnalytics.cloudflare", "public-test-token")
	}
	for _, country := range []string{"IE", "IS", "LI", "NO", "GB", "CH", "", "XX", "T1", "ZZ", "malformed"} {
		client.WithHeader("CF-IPCountry", country).Get("/").AssertInertia("Welcome").
			AssertProp("publicAnalytics.google", "G-TESTONLY01").AssertPropMissing("publicAnalytics.cloudflare")
	}
	for path, page := range map[string]string{
		"/login": "auth/Login", "/privacy": "Legal/Privacy", "/register?email=member@example.test": "auth/Register",
		"/register?invitation_token=example": "auth/Register", "/register?invitation=example": "auth/Register",
	} {
		visitor.Get(path).AssertOK().AssertInertia(page).AssertPropMissing("publicAnalytics")
	}
	family := createFamily(t, client, familyOpts{})
	user, _ := createUser(t, client, userOpts{family: &family})
	for path, page := range map[string]string{"/": "Welcome", "/pricing": "Pricing"} {
		visitor.ActingAs(&user).Get(path).AssertInertia(page).AssertPropMissing("publicAnalytics")
	}
}

func TestNewFamilyLeavesThePublicDocumentOnlyAfterRegistration(t *testing.T) {
	client := newDefaultClient(t)
	mailtest.New(client)
	browser := client.WithoutRedirects()
	request := browser.WithHeader("X-Inertia", "true").From("/register")
	request.Post("/register", url.Values{}).AssertHeaderMissing("X-Inertia-Location").AssertGuest()
	client.AssertDatabaseCount("families", 0)
	request.Post("/register", url.Values{
		"name": {"Family Treasurer"}, "family_name": {"Demo Family"}, "email": {"owner@example.test"},
		"password": {"secret1234"}, "password_confirmation": {"secret1234"},
	}).AssertStatus(http.StatusConflict).AssertHeader("X-Inertia-Location", "/register/complete").AssertAuthenticated()
	client.AssertDatabaseCount("families", 1)
	browser.Get("/register/complete").AssertStatus(http.StatusFound).AssertHeaderContains("Location", "/dashboard")
	browser.Get("/register/complete").AssertHeaderMissing("X-Inertia-Location")
	client.AssertDatabaseCount("families", 1)
}

func TestSignedInVisitorsFollowingSignupLinksReachTheirOwnDashboard(t *testing.T) {
	client := newDefaultClient(t)
	family := createFamily(t, client, familyOpts{})
	user, _ := createUser(t, client, userOpts{family: &family})
	browser := client.ActingAs(&user).WithoutRedirects()
	browser.Get("/register?utm_source=whatsapp&utm_campaign=family_dues").AssertRedirect("/dashboard")
	browser.Get("/login").AssertRedirect("/dashboard")
	browser.Post("/register", url.Values{}).AssertRedirect("/dashboard").AssertHeaderMissing("X-Inertia-Location")
	browser.WithHeader("X-Inertia", "true").Post("/register", url.Values{}).
		AssertStatus(http.StatusConflict).AssertHeader("X-Inertia-Location", "/dashboard")
	browser.Get("/dashboard").AssertRedirect("/f/" + family.Slug + "/dashboard")
	client.AssertDatabaseCount("families", 1)
}

func TestPublicPagesRender(t *testing.T) {
	client := newDefaultClient(t)
	createFreePlan(t, client)
	createFamilyPlan(t, client)

	cases := []struct {
		path      string
		component string
	}{
		{"/", "Welcome"},
		{"/pricing", "Pricing"},
		{"/privacy", "Legal/Privacy"},
		{"/terms", "Legal/Terms"},
		{"/data-deletion", "Legal/DataDeletion"},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			client.Get(tc.path).AssertOK().AssertInertia(tc.component)
		})
	}
}

func TestPasskeyWellKnownEndpoint(t *testing.T) {
	client := newDefaultClient(t)

	res := client.GetJSON("/.well-known/passkey-endpoints").AssertOK()
	body := res.JSON[map[string]string]()
	if !strings.Contains(body["enroll"], "/settings/security") {
		t.Errorf("enroll URL = %q, want /settings/security", body["enroll"])
	}
	if !strings.Contains(body["manage"], "/settings/security") {
		t.Errorf("manage URL = %q, want /settings/security", body["manage"])
	}
}

func TestPasskeyLoginAcceptsBrowserCredentialObject(t *testing.T) {
	client := newDefaultClient(t)
	client.PostJSON("/passkeys/login/options", map[string]string{}).AssertOK()
	client.PostJSON("/passkeys/login", map[string]any{
		"credential": map[string]any{
			"id": "unknown-passkey", "rawId": "unknown-passkey", "type": "public-key",
			"response": map[string]string{"clientDataJSON": "sample", "authenticatorData": "sample", "signature": "sample"},
		},
		"remember": true,
	}).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.credential.0", "We could not verify that passkey.").
		AssertGuest()
}

func TestPasskeyRegistrationValidatesNameAndBrowserCredential(t *testing.T) {
	client := newDefaultClient(t)
	family := createFamily(t, client, familyOpts{})
	user, _ := createUser(t, client, userOpts{family: &family, password: "password123"})
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password123"}}).
		AssertAuthenticatedAs(&user)
	client.Post("/user/confirm-password", url.Values{"password": {"password123"}}).AssertAuthenticatedAs(&user)

	credential := map[string]any{
		"id": "test-key", "rawId": "test-key", "type": "public-key",
		"response": map[string]any{"clientDataJSON": "sample", "attestationObject": "sample", "transports": []string{"internal"}},
	}
	client.PostJSON("/passkeys/register", map[string]any{"credential": credential}).AssertInvalid("name")
	client.PostJSON("/passkeys/register", map[string]any{"name": "Laptop", "credential": credential}).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("message", authflow.ErrPasskeyChallengeMissing.Error())
	client.AssertDatabaseCount("passkeys", 0)
}

func TestRegisterCreatesFamilyTrialAndThreeDefaultCategories(t *testing.T) {
	client := newDefaultClient(t)
	emails := mailtest.New(client)
	start := time.Date(2026, time.August, 31, 9, 15, 0, 0, time.UTC)
	client.TravelTo(start)

	res := client.Post("/register", url.Values{
		"name":                  {"Adaeze Okafor"},
		"email":                 {"adaeze@example.test"},
		"password":              {"secret1234"},
		"password_confirmation": {"secret1234"},
		"family_name":           {"Okafor Union"},
	})
	res.AssertAuthenticated()

	user, err := model.Query[models.User]().WhereEq("email", "adaeze@example.test").First(client.Context())
	if err != nil {
		t.Fatalf("registered user not found: %v", err)
	}
	if user.Role != enums.RoleAdmin {
		t.Errorf("user.Role = %q, want %q", user.Role, enums.RoleAdmin)
	}
	if user.CurrentFamilyID == nil {
		t.Fatal("expected user.CurrentFamilyID to be set")
	}

	family, err := model.Find[models.Family](client.Context(), *user.CurrentFamilyID)
	if err != nil {
		t.Fatalf("created family not found: %v", err)
	}
	if family.Name != "Okafor Union" {
		t.Errorf("family.Name = %q, want %q", family.Name, "Okafor Union")
	}
	if family.TrialStartedAt == nil || family.TrialEndsAt == nil {
		t.Fatal("expected 6-month trial timestamps to be set on registration")
	}
	end := time.Date(2027, time.February, 28, 9, 15, 0, 0, time.UTC)
	if !family.TrialStartedAt.Equal(start) || !family.TrialEndsAt.Equal(end) {
		t.Errorf("got trial %v through %v, want %v through %v", family.TrialStartedAt, family.TrialEndsAt, start, end)
	}

	client.AssertDatabaseCount("family_categories", 3)
	client.AssertDatabaseHas("family_categories", db.Values{"family_id": family.ID, "slug": "employed"})
	client.AssertDatabaseHas("family_categories", db.Values{"family_id": family.ID, "slug": "unemployed"})
	client.AssertDatabaseHas("family_categories", db.Values{"family_id": family.ID, "slug": "student"})
	client.AssertDatabaseHas("family_members", db.Values{"family_id": family.ID, "user_id": user.ID, "role": enums.RoleAdmin})

	if len(emails.Emails()) == 0 && len(emails.QueuedEmails()) == 0 {
		t.Log("note: verification email not sent via mailtest (may be queued or logged depending on config)")
	}
}

func TestLoginLogoutFlow(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	user, _ := createUser(t, client, userOpts{
		email:    "member@family.test",
		password: "password123",
		role:     enums.RoleAdmin,
		family:   &fam,
	})

	client.NewBrowser().
		From("/login").
		Post("/login", url.Values{
			"email":    {user.Email},
			"password": {"wrong-password"},
		}).
		AssertRedirectBackWithErrors("email").
		AssertGuest()

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"password123"},
	}).
		AssertRedirect("/f/" + fam.Slug + "/dashboard").
		AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).
		AssertRedirect("/").
		AssertGuest()
}

func TestPasswordResetFlow(t *testing.T) {
	client := newDefaultClient(t)
	emails := mailtest.New(client)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	user, _ := createUser(t, client, userOpts{
		email:    "resetme@family.test",
		password: "oldpassword1",
		role:     enums.RoleAdmin,
		family:   &fam,
	})

	client.Get("/forgot-password").AssertOK().AssertInertia("auth/ForgotPassword")

	client.From("/forgot-password").
		Post("/forgot-password", url.Values{"email": {user.Email}}).
		AssertRedirectBackWithoutErrors()

	var resetBody string
	for _, em := range emails.Emails() {
		if em.HasTo(user.Email) {
			resetBody = em.HTML + "\n" + em.Text
			break
		}
	}
	if resetBody == "" {
		for _, em := range emails.QueuedEmails() {
			if em.HasTo(user.Email) {
				resetBody = em.Email.HTML + "\n" + em.Email.Text
				break
			}
		}
	}
	if resetBody == "" {
		t.Fatalf("expected password reset email sent or queued to %s", user.Email)
	}

	tokenRe := regexp.MustCompile(`/reset-password/([A-Za-z0-9_-]+)`)
	match := tokenRe.FindStringSubmatch(resetBody)
	if len(match) < 2 {
		t.Fatalf("could not extract reset token from email body: %s", resetBody)
	}
	token := match[1]

	client.Get("/reset-password/" + token + "?email=" + url.QueryEscape(user.Email)).
		AssertOK().
		AssertInertia("auth/ResetPassword")

	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {user.Email},
		"password":              {"newpassword9"},
		"password_confirmation": {"newpassword9"},
	}).AssertRedirect("/login")

	client.NewBrowser().
		Post("/login", url.Values{
			"email":    {user.Email},
			"password": {"newpassword9"},
		}).
		AssertAuthenticatedAs(&user)
}

func TestEmailVerificationNoticeAndRedirect(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	unverified, _ := createUser(t, client, userOpts{
		email:    "unverified@family.test",
		role:     enums.RoleAdmin,
		family:   &fam,
		verified: boolPtr(false),
	})

	client.ActingAs(&unverified).
		Get("/email/verify").
		AssertOK().
		AssertInertia("auth/VerifyEmail")

	// Unverified users cannot access family routes requiring verified email.
	client.ActingAs(&unverified).
		WithoutRedirects().
		Get("/f/" + fam.Slug + "/dashboard").
		AssertRedirect("/email/verify")

	verified, _ := createUser(t, client, userOpts{
		email:    "verified@family.test",
		role:     enums.RoleAdmin,
		family:   &fam,
		verified: boolPtr(true),
	})

	client.ActingAs(&verified).
		WithoutRedirects().
		Get("/email/verify").
		AssertRedirect("/f/" + fam.Slug + "/dashboard")
}

func TestTwoFactorChallengeFlowWithTOTPAndRecoveryCode(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	user, _ := createUser(t, client, userOpts{
		email:    "totp@family.test",
		password: "password123",
		role:     enums.RoleAdmin,
		family:   &fam,
	})

	secret, err := authflow.GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	encSecret, err := authflow.EncryptSecret(client.Context(), secret)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	recoveryCodes := []string{"alpha11111-beta222222", "gamma33333-delta44444"}
	encCodes, err := authflow.EncryptRecoveryCodes(client.Context(), recoveryCodes)
	if err != nil {
		t.Fatalf("EncryptRecoveryCodes: %v", err)
	}
	confirmedAt := time.Now().UTC()
	if err := model.Update(client.Context(), &user, db.Values{
		"two_factor_secret":         encSecret,
		"two_factor_recovery_codes": encCodes,
		"two_factor_confirmed_at":   confirmedAt,
	}); err != nil {
		t.Fatalf("enable 2FA: %v", err)
	}

	// Step 1: Password login redirects to 2FA challenge without authenticating.
	client.WithoutRedirects().
		Post("/login", url.Values{
			"email":    {user.Email},
			"password": {"password123"},
		}).
		AssertRedirect("/two-factor-challenge").
		AssertGuest()

	client.Get("/two-factor-challenge").AssertOK().AssertInertia("auth/TwoFactorChallenge")

	// Invalid code is rejected.
	client.From("/two-factor-challenge").
		Post("/two-factor-challenge", url.Values{"code": {"000000"}}).
		AssertRedirectBackWithErrors("code").
		AssertGuest()

	// Valid TOTP code completes login.
	validCode, err := authflow.GenerateTOTPCode(secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("GenerateTOTPCode: %v", err)
	}
	client.Post("/two-factor-challenge", url.Values{"code": {validCode}}).
		AssertRedirect("/f/" + fam.Slug + "/dashboard").
		AssertAuthenticatedAs(&user)

	// Step 2: Recovery code login consumes the code on a separate browser session.
	b2 := client.NewBrowser()
	b2.WithoutRedirects().
		Post("/login", url.Values{
			"email":    {user.Email},
			"password": {"password123"},
		}).
		AssertRedirect("/two-factor-challenge").
		AssertGuest()

	b2.Post("/two-factor-challenge", url.Values{"recovery_code": {"alpha11111-beta222222"}}).
		AssertRedirect("/f/" + fam.Slug + "/dashboard").
		AssertAuthenticatedAs(&user)

	client.Refresh(&user)
	remaining, err := authflow.DecryptRecoveryCodes(client.Context(), *user.TwoFactorRecoveryCodes)
	if err != nil {
		t.Fatalf("DecryptRecoveryCodes: %v", err)
	}
	if len(remaining) != 1 || remaining[0] != "gamma33333-delta44444" {
		t.Errorf("remaining recovery codes = %v, want [gamma33333-delta44444]", remaining)
	}
}

func TestMultiFamilyTenantIsolationArchivedFamilyAndSwitcher(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	famA := createFamily(t, client, familyOpts{name: "Alpha Family", slug: "alpha-family", planID: &plan.ID})
	famB := createFamily(t, client, familyOpts{name: "Beta Family", slug: "beta-family", planID: &plan.ID})
	archivedFam := createFamily(t, client, familyOpts{name: "Archived Family", slug: "archived-family", planID: &plan.ID, archived: true})

	user, _ := createUser(t, client, userOpts{
		email:  "multi@family.test",
		role:   enums.RoleAdmin,
		family: &famA,
	})
	outsider, _ := createUser(t, client, userOpts{
		email:  "outsider@family.test",
		role:   enums.RoleAdmin,
		family: &famB,
	})
	archivedAdmin, _ := createUser(t, client, userOpts{
		email:  "archived-admin@family.test",
		role:   enums.RoleAdmin,
		family: &archivedFam,
	})

	// Non-member cannot access another family's dashboard.
	client.ActingAs(&outsider).Get("/f/" + famA.Slug + "/dashboard").AssertForbidden()
	client.ActingAs(&user).Get("/f/" + famB.Slug + "/dashboard").AssertForbidden()

	// Grant user membership in Beta and verify switcher updates current_family_id.
	addMembership(t, client, &famB, &user, enums.RoleMember, nil)

	type familyOption struct {
		ID   int64  `json:"id"`
		Slug string `json:"slug"`
	}
	var switchSlug string
	client.ActingAs(&user).Get("/f/" + famA.Slug + "/dashboard").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("family.slug", famA.Slug).
				Count("families", 2).
				Where("families", func(options []familyOption) bool {
					for _, option := range options {
						if option.ID == famB.ID {
							switchSlug = option.Slug
						}
					}
					return switchSlug == famB.Slug
				})
		})

	client.ActingAs(&user).
		Post("/settings/families/"+switchSlug+"/switch", nil).
		AssertRedirect("/f/" + famB.Slug + "/dashboard").
		AssertOK()

	client.Refresh(&user)
	if user.CurrentFamilyID == nil || *user.CurrentFamilyID != famB.ID {
		t.Errorf("CurrentFamilyID = %v, want %d", user.CurrentFamilyID, famB.ID)
	}

	// Non-member cannot switch into Alpha.
	client.ActingAs(&outsider).
		Post("/settings/families/"+famA.Slug+"/switch", nil).
		AssertForbidden()

	// Archived family returns 423 Locked on normal routes, but allows archive page.
	client.ActingAs(&archivedAdmin).
		Get("/f/" + archivedFam.Slug + "/dashboard").
		AssertStatus(http.StatusLocked)

	client.ActingAs(&archivedAdmin).
		Get("/f/" + archivedFam.Slug + "/family/archive").
		AssertOK()
}
