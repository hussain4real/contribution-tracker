package feature_test

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	backup "github.com/spatie/laravel-backup-go"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/authflow"
	"app/bootstrap"
	"app/campaigns"
	"app/commands"
	"app/enums"
	"app/expenses"
	"app/features"
	"app/finance"
	"app/handlers/settings"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/notifications"
	"app/paystack"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

func TestSensitiveModelSecretsAreOmittedFromJSON(t *testing.T) {
	emailToken := "sub_secret_email_token"
	fam := models.Family{
		ID:                             1,
		Name:                           "Secret Test Family",
		Slug:                           "secret-test",
		PaystackSubscriptionEmailToken: &emailToken,
	}
	famJSON, err := json.Marshal(fam)
	if err != nil {
		t.Fatalf("marshal family: %v", err)
	}
	if strings.Contains(string(famJSON), emailToken) || strings.Contains(string(famJSON), "paystack_subscription_email_token") {
		t.Errorf("Family JSON leaked PaystackSubscriptionEmailToken: %s", famJSON)
	}

	authTok := "push_auth_secret_token"
	sub := models.PushSubscription{
		ID:        1,
		Endpoint:  "https://push.example.test/sub",
		AuthToken: &authTok,
	}
	subJSON, err := json.Marshal(sub)
	if err != nil {
		t.Fatalf("marshal push subscription: %v", err)
	}
	if strings.Contains(string(subJSON), authTok) || strings.Contains(string(subJSON), "auth_token") {
		t.Errorf("PushSubscription JSON leaked AuthToken: %s", subJSON)
	}

	inv := models.FamilyInvitation{
		ID:    1,
		Token: "invite_secret_raw_token",
	}
	invJSON, err := json.Marshal(inv)
	if err != nil {
		t.Fatalf("marshal family invitation: %v", err)
	}
	if strings.Contains(string(invJSON), inv.Token) || strings.Contains(string(invJSON), `"token"`) {
		t.Errorf("FamilyInvitation JSON leaked Token: %s", invJSON)
	}

	psAuth := models.PaystackAuthorization{
		ID:                         1,
		AuthorizationCodeEncrypted: crypt.NewEncrypted("AUTH_secret_code"),
	}
	psJSON, err := json.Marshal(psAuth)
	if err != nil {
		t.Fatalf("marshal paystack authorization: %v", err)
	}
	if strings.Contains(string(psJSON), "AUTH_secret_code") || strings.Contains(string(psJSON), "authorization_code_encrypted") {
		t.Errorf("PaystackAuthorization JSON leaked AuthorizationCodeEncrypted: %s", psJSON)
	}
}

func TestMyStatementStrictlyFiltersByAuthenticatedUser(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Statement Family", planID: &plan.ID})
	memberA, _ := createUser(t, client, userOpts{name: "Alice Statement", role: enums.RoleMember, family: &fam})
	memberB, _ := createUser(t, client, userOpts{name: "Bob Secret", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	createContribution(t, client, fam, memberA, now.Year(), int(now.Month()), 12345)
	createContribution(t, client, fam, memberB, now.Year(), int(now.Month()), 67890)

	// Member A tries to read Member B's statement by passing ?member_id=<memberB.ID>.
	res := client.ActingAs(&memberA).
		Get("/f/" + fam.Slug + "/contributions/my/statement?format=csv&member_id=" + int64ToStr(memberB.ID))
	res.AssertOK()
	if !strings.Contains(res.Body, "Alice Statement") || !strings.Contains(res.Body, "12345") {
		t.Errorf("expected own contribution in statement CSV, got: %q", res.Body)
	}
	if strings.Contains(res.Body, "Bob Secret") || strings.Contains(res.Body, "67890") {
		t.Errorf("my-statement leaked another member's contribution: %q", res.Body)
	}
}

func TestPlatformExportsRequireSuperAdmin(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	superAdmin, _ := createUser(t, client, userOpts{superAdmin: true})
	member, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	for _, tc := range []struct {
		path     string
		redirect string
	}{
		{"/platform/users/export", "/platform/users"},
		{"/platform/families/export", "/platform/families"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			client.NewBrowser().WithoutRedirects().Get(tc.path).AssertRedirect("/login")
			client.NewBrowser().ActingAs(&member).WithoutRedirects().Get(tc.path).AssertForbidden()
			client.NewBrowser().ActingAs(&superAdmin).WithoutRedirects().Get(tc.path).
				AssertStatus(http.StatusFound).
				AssertRedirect(tc.redirect)
		})
	}
}

func TestPlatformFeatureFlagsGlobalAndPerUserDatabaseEndToEnd(t *testing.T) {
	client := testsNewWithEnv(t, map[string]string{
		"FEATURE_STORE": "database",
	})
	ctx := client.Context()

	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Flag Family", planID: &plan.ID})
	superAdmin, _ := createUser(t, client, userOpts{name: "Flag Admin", superAdmin: true})
	targetUser, _ := createUser(t, client, userOpts{name: "Beta Target", role: enums.RoleAdmin, family: &fam})
	otherUser, _ := createUser(t, client, userOpts{name: "Regular User", role: enums.RoleAdmin, family: &fam})

	// Activate globally and deactivate globally.
	client.ActingAs(&superAdmin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/ai-assistant/activate", nil).
		AssertRedirectBack()
	if active, err := features.IsGloballyActive(ctx, features.AiAssistant); err != nil || !active {
		t.Fatalf("expected global ai-assistant active, got active=%v err=%v", active, err)
	}
	client.ActingAs(&superAdmin).
		From("/platform/feature-flags").
		Post("/platform/feature-flags/ai-assistant/deactivate", nil).
		AssertRedirectBack()
	if active, err := features.IsGloballyActive(ctx, features.AiAssistant); err != nil || active {
		t.Fatalf("expected global ai-assistant inactive, got active=%v err=%v", active, err)
	}

	// Activate per-user override for targetUser only (global remains OFF).
	client.ActingAs(&superAdmin).
		From("/platform/feature-flags").
		PostJSON("/platform/feature-flags/ai-assistant/users", map[string]any{
			"user_id": targetUser.ID,
		}).
		AssertRedirectBack()

	// Fresh HTTP requests observe the per-user override immediately.
	client.ActingAs(&targetUser).Get("/f/" + fam.Slug + "/ai").AssertOK().AssertInertia("Ai/Chat")
	client.ActingAs(&otherUser).Get("/f/" + fam.Slug + "/ai").AssertNotFound()

	// Also verify /platform/feature-flags Inertia props reflect activated_count and activated_users.
	client.ActingAs(&superAdmin).
		Get("/platform/feature-flags").
		AssertOK().
		AssertInertia("Platform/FeatureFlags").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("scopeMode", "global_and_user").
				First("flags", func(flag *webtest.JSON) {
					flag.Equals("key", "ai-assistant").
						Equals("active", false).
						Equals("activated_count", 1).
						Count("activated_users", 1).
						First("activated_users", func(u *webtest.JSON) {
							u.Equals("id", int(targetUser.ID)).Etc()
						}).
						Etc()
				}).
				Etc()
		})

	client.AssertDatabaseHas("features", db.Values{
		"name":  "ai-assistant",
		"scope": feature.KeyOf("User", targetUser.ID),
		"value": "true",
	})

	// Deactivate per-user override and confirm DB, UI props, and fresh HTTP requests all reflect false.
	client.ActingAs(&superAdmin).
		From("/platform/feature-flags").
		Delete("/platform/feature-flags/ai-assistant/users/" + int64ToStr(targetUser.ID)).
		AssertRedirectBack()

	client.AssertDatabaseHas("features", db.Values{
		"name":  "ai-assistant",
		"scope": feature.KeyOf("User", targetUser.ID),
		"value": "false",
	})
	client.ActingAs(&targetUser).Get("/f/" + fam.Slug + "/ai").AssertNotFound()
	client.ActingAs(&superAdmin).
		Get("/platform/feature-flags").
		AssertOK().
		AssertInertia("Platform/FeatureFlags").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("scopeMode", "global_and_user").
				First("flags", func(flag *webtest.JSON) {
					flag.Equals("key", "ai-assistant").
						Equals("activated_count", 0).
						Count("activated_users", 0).
						Etc()
				}).
				Etc()
		})
}

func TestInvitationTwoFactorAndWhatsAppOTPDeliveries(t *testing.T) {
	t.Run("invitation creation sends FamilyInvitationMail", func(t *testing.T) {
		client := newDefaultClient(t)
		emails := mailtest.New(client)
		plan := createFamilyPlan(t, client)
		fam := createFamily(t, client, familyOpts{name: "Invite Family", planID: &plan.ID})
		admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

		client.ActingAs(&admin).
			From("/f/"+fam.Slug+"/family/invitations").
			Post("/f/"+fam.Slug+"/family/invitations", url.Values{
				"email":           {"newmember@familyfund.test"},
				"delivery_method": {"email"},
				"role":            {string(enums.RoleMember)},
			}).
			AssertRedirectBackWithoutErrors()

		emails.AssertSent(func(m mails.FamilyInvitationMail, e *mail.Email) bool {
			return m.FamilyName == fam.Name &&
				strings.Contains(m.AcceptURL, "/invitations/") &&
				strings.Contains(e.Subject, fam.Name)
		})
	})

	t.Run("2FA confirm and recovery regeneration send TwoFactorRecoveryCodesMail", func(t *testing.T) {
		client := newDefaultClient(t)
		ctx := client.Context()
		emails := mailtest.New(client)
		user, _ := createUser(t, client, userOpts{name: "2FA User", password: "Password123!@#"})

		browser := client.NewBrowser()
		browser.Post("/login", url.Values{
			"email":    {user.Email},
			"password": {"Password123!@#"},
		}).AssertAuthenticatedAs(&user)
		browser.Post("/user/confirm-password", url.Values{
			"password": {"Password123!@#"},
		})

		browser.PostJSON("/settings/two-factor", map[string]any{}).
			AssertOK()

		reloaded, err := model.Find[models.User](ctx, user.ID)
		if err != nil || reloaded.TwoFactorSecret == nil {
			t.Fatalf("expected two_factor_secret set, err=%v", err)
		}
		secret, err := authflow.DecryptSecret(ctx, *reloaded.TwoFactorSecret)
		if err != nil {
			t.Fatalf("decrypt secret: %v", err)
		}
		code, err := authflow.GenerateTOTPCode(secret, time.Now().UTC())
		if err != nil {
			t.Fatalf("generate TOTP: %v", err)
		}

		browser.PostJSON("/settings/two-factor/confirm", map[string]any{"code": code}).
			AssertOK()
		emails.AssertSentTimes[mails.TwoFactorRecoveryCodesMail](1)

		browser.PostJSON("/settings/two-factor/recovery-codes", map[string]any{}).
			AssertOK()
		emails.AssertSentTimes[mails.TwoFactorRecoveryCodesMail](2)
	})

	t.Run("WhatsApp OTP calls services.From(ctx).WhatsApp", func(t *testing.T) {
		client := newDefaultClient(t)
		ctx := client.Context()
		plan := createFamilyPlan(t, client)
		fam := createFamily(t, client, familyOpts{planID: &plan.ID})
		user, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

		origSender := settings.WhatsAppCodeSender
		settings.WhatsAppCodeSender = nil
		t.Cleanup(func() { settings.WhatsAppCodeSender = origSender })

		var hits atomic.Int32
		var capturedBody string
		waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			raw, _ := io.ReadAll(r.Body)
			capturedBody = string(raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.otp.123"}]}`))
		}))
		defer waServer.Close()

		services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
			BaseURL:       waServer.URL,
			APIVersion:    "v25.0",
			PhoneNumberID: "998877",
			AccessToken:   "wa-otp-token",
		})

		client.ActingAs(&user).
			From("/settings/profile").
			Post("/settings/whatsapp/send-code", url.Values{
				"whatsapp_phone": {"+2348099998888"},
			}).
			AssertRedirectBackWithoutErrors()

		if hits.Load() != 1 {
			t.Fatalf("expected 1 WhatsApp OTP request, got %d", hits.Load())
		}
		if !regexp.MustCompile(`verification code is \d{6}`).MatchString(capturedBody) {
			t.Errorf("expected WhatsApp payload to contain 6-digit OTP, got: %s", capturedBody)
		}
		if !strings.Contains(capturedBody, "2348099998888") {
			t.Fatal("OTP was addressed to the wrong phone")
		}
		client.AssertDatabaseHas("whatsapp_messages", db.Values{
			"direction": string(models.WhatsAppDirectionOutbound),
			"type":      models.WhatsAppPrivate, "to": nil, "body": nil, "payload": nil, "user_id": nil,
			"status": "sent",
		})
	})
}

func TestProductionBackupsFailWithoutArchivePassword(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "backup-test.sqlite")
	if err := os.WriteFile(dbPath, nil, 0o600); err != nil {
		t.Fatalf("create temp sqlite file: %v", err)
	}
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV":                 "production",
		"APP_DEBUG":               "true",
		"BACKUP_ARCHIVE_PASSWORD": "",
		"BCRYPT_ROUNDS":           "4",
		"BROADCAST_CONNECTION":    "discard",
		"CACHE_STORE":             "memory",
		"DATABASE_URL":            "sqlite://" + dbPath,
		"DB_CONNECTION":           "",
		"FEATURE_STORE":           "memory",
		"INERTIA_SSR":             "false",
		"LARAVEL_PDF_DRIVER":      "chrome",
		"MAIL_MAILER":             "log",
		"OTEL_SDK_DISABLED":       "true",
		"QUEUE_CONNECTION":        "sync",
		"SEARCH_ENGINE":           "database",
		"SESSION_DRIVER":          "memory",
		"SMS_SENDER":              "log",
		"WORKFLOW_STORE":          "memory",
	}))
	ctx := client.Context()

	// Direct ResolveDisk call fails in production without BACKUP_ARCHIVE_PASSWORD.
	if _, err := backup.From(ctx).Disk(ctx, "", "local"); err == nil || !errors.Is(err, commands.ErrUnencryptedProductionBackups) {
		t.Fatalf("backup.Disk in production without password: got %v, want %v", err, commands.ErrUnencryptedProductionBackups)
	}

	// Direct backup:run via backup.From(ctx).Run(...) fails through ResolveDisk.
	_, err := backup.From(ctx).Run(ctx, backup.RunOptions{
		OnlyDB:               true,
		OnlyToDisk:           "local",
		DisableNotifications: true,
	})
	if err == nil || !errors.Is(err, commands.ErrUnencryptedProductionBackups) {
		t.Fatalf("backup.Run in production without password: got %v, want %v", err, commands.ErrUnencryptedProductionBackups)
	}

	// backups:sync-google-drive fails in production without BACKUP_ARCHIVE_PASSWORD.
	res := client.Command("backups:sync-google-drive").AssertFailed()
	if !strings.Contains(res.Stdout+res.Stderr, commands.ErrUnencryptedProductionBackups.Error()) {
		t.Errorf("expected error output to mention unencrypted production backups, got stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
}

func TestPaystackSettlementEncryptsAuthUpdateAndSetsFeeIdempotencyKey(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Settle Family", planID: &plan.ID})
	member, membership := createUser(t, client, userOpts{name: "Settle Member", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 10000)

	// Pre-seed an existing authorization with the same signature so Settle takes the UPDATE branch.
	sig := "SIG_existing_card_123"
	existingAuth := models.PaystackAuthorization{
		FamilyID:                   fam.ID,
		FamilyMembershipID:         membership.ID,
		UserID:                     member.ID,
		AuthorizationCodeEncrypted: crypt.NewEncrypted("AUTH_old_code"),
		AuthorizationEmail:         member.Email,
		Signature:                  &sig,
		Channel:                    "card",
		Reusable:                   true,
	}
	if err := model.Create(ctx, &existingAuth); err != nil {
		t.Fatalf("create existing auth: %v", err)
	}

	grossKobo := int64(1_000_000)
	txModel := models.PaystackTransaction{
		Reference:       "REF-SETTLE-TEST-1",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeContribution,
		Amount:          10000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &grossKobo,
		Metadata:        &db.JSON[map[string]any]{V: map[string]any{"save_authorization": true}},
	}
	if err := model.Create(ctx, &txModel); err != nil {
		t.Fatalf("create paystack tx: %v", err)
	}

	svc := paystack.NewContributionSettlementService(nil)
	const rotatedCode = "AUTH_rotated_secret_999"
	settled, err := svc.Settle(ctx, txModel.Reference, map[string]any{
		"status":  "success",
		"amount":  grossKobo,
		"fees":    int64(15_000), // 150 NGN fee shortfall
		"paid_at": now.Format(time.RFC3339),
		"customer": map[string]any{
			"email": member.Email,
		},
		"authorization": map[string]any{
			"reusable":           true,
			"authorization_code": rotatedCode,
			"signature":          sig,
			"channel":            "card",
			"card_type":          "visa",
			"last4":              "4081",
		},
	})
	if err != nil {
		t.Fatalf("Settle failed: %v", err)
	}

	// Verify raw DB column is encrypted (not plaintext) and decrypts to rotatedCode.
	rawAuthCode, err := db.Table("paystack_authorizations").
		WhereEq("id", existingAuth.ID).
		Value[string](ctx, "authorization_code_encrypted")
	if err != nil {
		t.Fatalf("query raw auth code: %v", err)
	}
	if rawAuthCode == "" || strings.Contains(rawAuthCode, rotatedCode) {
		t.Fatalf("expected encrypted authorization_code_encrypted in DB, got: %q", rawAuthCode)
	}
	reloadedAuth, err := model.Find[models.PaystackAuthorization](ctx, existingAuth.ID)
	if err != nil {
		t.Fatalf("reload auth: %v", err)
	}
	if reloadedAuth.AuthorizationCodeEncrypted.Value != rotatedCode {
		t.Errorf("decrypted auth code = %q, want %q", reloadedAuth.AuthorizationCodeEncrypted.Value, rotatedCode)
	}

	// Verify fee shortfall expense has IdempotencyKey matching expenses.PaystackFeeIdempotencyKey(txModel.ID).
	if settled.FeeExpenseID == nil {
		t.Fatal("expected settled transaction to record a fee_expense_id")
	}
	wantKey := expenses.PaystackFeeIdempotencyKey(txModel.ID).String()
	rawKey, err := db.Table("expenses").
		WhereEq("id", *settled.FeeExpenseID).
		Value[string](ctx, "idempotency_key")
	if err != nil {
		t.Fatalf("query expense idempotency_key: %v", err)
	}
	if rawKey != wantKey {
		t.Errorf("expense idempotency_key = %q, want %q", rawKey, wantKey)
	}
}

func TestManifestWebmanifestExistsAndIsServed(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "public", "manifest.webmanifest")
	diskBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read public/manifest.webmanifest: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(diskBytes, &parsed); err != nil {
		t.Fatalf("manifest.webmanifest is not valid JSON: %v", err)
	}
	if parsed["name"] == "" || parsed["start_url"] == "" {
		t.Errorf("manifest missing required fields: %v", parsed)
	}

	client := newDefaultClient(t)
	res := client.Get("/manifest.webmanifest")
	res.AssertOK()
	if !strings.Contains(res.Body, "FamilyFunds") {
		t.Errorf("expected served /manifest.webmanifest to contain FamilyFunds, got: %q", res.Body)
	}
}

func TestAdminPermissionsPreservedAcrossSessionAndActingAs(t *testing.T) {
	client := newDefaultClient(t)
	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Perms Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{
		name:     "Admin Perms",
		email:    "admin-perms@familyfund.test",
		password: "Password123!@#",
		role:     enums.RoleAdmin,
		family:   &fam,
	})
	member, _ := createUser(t, client, userOpts{
		name:   "Member Perms",
		email:  "member-perms@familyfund.test",
		role:   enums.RoleMember,
		family: &fam,
	})
	now := time.Now().UTC()
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 10000)

	checkRoutes := func(t *testing.T, label string, c *laraveltest.Client) {
		t.Helper()
		t.Run(label, func(t *testing.T) {
			c.Get("/f/" + fam.Slug + "/members").
				AssertOK().
				AssertInertia("Members/Index").
				AssertInertiaMatches(func(props *webtest.JSON) {
					props.Equals("canAddMembers", true).
						Equals("canManageMembers", true).
						Etc()
				})

			c.Get("/f/" + fam.Slug + "/members/create").
				AssertOK().
				AssertInertia("Members/Create")

			c.Get("/f/" + fam.Slug + "/members/" + int64ToStr(member.ID) + "/edit").
				AssertOK().
				AssertInertia("Members/Edit")

			c.Get("/f/" + fam.Slug + "/contributions/" + int64ToStr(contrib.ID)).
				AssertOK().
				AssertInertia("Contributions/Show").
				AssertInertiaMatches(func(props *webtest.JSON) {
					props.Equals("can_record_payment", true).
						Equals("can_send_email_reminder", true).
						Equals("can_send_whatsapp_reminder", true).
						Equals("can_send_web_push_reminder", true).
						Etc()
				})
		})
	}

	// 1. ActingAs with a bare user (no preloaded family_memberships).
	checkRoutes(t, "acting_as", client.ActingAs(&admin))

	// 2. Real session-authenticated browser flow (loads user via authflow.Users.Find).
	browser := client.NewBrowser()
	browser.Post("/login", url.Values{
		"email":    {admin.Email},
		"password": {"Password123!@#"},
	}).AssertRedirect("/f/" + fam.Slug + "/dashboard").
		AssertAuthenticatedAs(&admin)
	checkRoutes(t, "session", browser)
}

func TestReversedBatchesExcludedFromContributionPayments(t *testing.T) {
	client := newDefaultClient(t)
	_ = queuetest.New(client)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Reversal Pay Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	batch, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:     &member,
		Family:     &fam,
		RecordedBy: &admin,
		Amount:     5000,
		PaidAt:     date.Of(now),
		Method:     enums.PaymentMethodCash,
		Source:     enums.PaymentSourceManual,
	})
	if err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}

	// Before reversal, contribution is fully paid and hidden from checkout.
	loaded, err := model.Query[models.Contribution]().With("payments").Find(ctx, contrib.ID)
	if err != nil {
		t.Fatalf("load paid contribution: %v", err)
	}
	if loaded.TotalPaid() != 5000 || loaded.RemainingAmount() != 0 {
		t.Fatalf("before reversal: totalPaid=%d remaining=%d, want 5000/0", loaded.TotalPaid(), loaded.RemainingAmount())
	}

	// Record reversal against the batch.
	rev := models.FinancialReversal{
		FamilyID:       fam.ID,
		ReversibleType: models.PaymentBatchMorphType,
		ReversibleID:   batch.ID,
		ReversedBy:     &admin.ID,
		Reason:         "Reversed for testing",
	}
	if err := model.Create(ctx, &rev); err != nil {
		t.Fatalf("create reversal: %v", err)
	}

	// After reversal, effective payments exclude the reversed batch.
	reloaded, err := model.Query[models.Contribution]().With("payments").Find(ctx, contrib.ID)
	if err != nil {
		t.Fatalf("reload reversed contribution: %v", err)
	}
	if reloaded.TotalPaid() != 0 || reloaded.RemainingAmount() != 5000 {
		t.Fatalf("after reversal: totalPaid=%d remaining=%d, want 0/5000", reloaded.TotalPaid(), reloaded.RemainingAmount())
	}

	// Checkout page (/pay) must list the contribution as pending/payable again.
	client.ActingAs(&member).
		Get("/f/" + fam.Slug + "/pay").
		AssertOK().
		AssertInertia("Pay/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("pending_contributions", 1).
				First("pending_contributions", func(item *webtest.JSON) {
					item.Equals("id", int(contrib.ID)).
						Equals("total_paid", 0).
						Equals("balance", 5000).
						Etc()
				}).
				Etc()
		})
}

func TestSuspendedFamilyMiddlewareBlocksNonSuperAdmins(t *testing.T) {
	client := newDefaultClient(t)
	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Suspended Family", planID: &plan.ID, suspended: true})
	member, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	superAdmin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam, superAdmin: true})

	client.ActingAs(&member).
		Get("/f/" + fam.Slug + "/dashboard").
		AssertForbidden()

	client.ActingAs(&superAdmin).
		Get("/f/" + fam.Slug + "/dashboard").
		AssertOK()
}

func TestCreateBatchDispatchesPaymentReceiptJobs(t *testing.T) {
	client := newDefaultClient(t)
	queued := queuetest.New(client)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Receipt Dispatch Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	// Member WITHOUT verified WhatsApp: only mail job dispatched.
	emailOnlyMember, _ := createUser(t, client, userOpts{name: "Mail Only", role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	createContribution(t, client, fam, emailOnlyMember, now.Year(), int(now.Month()), 3000)

	idemMail := "idem-receipt-mail-only"
	mailBatch, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:         &emailOnlyMember,
		Family:         &fam,
		RecordedBy:     &admin,
		Amount:         3000,
		PaidAt:         date.Of(now),
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceManual,
		IdempotencyKey: idemMail,
	})
	if err != nil {
		t.Fatalf("CreateBatch mail-only: %v", err)
	}
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == mailBatch.ID && j.Job.Channel == "mail"
	})
	queued.AssertNotPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == mailBatch.ID && j.Job.Channel == "whatsapp"
	})

	// Idempotent replay must NOT dispatch duplicate jobs.
	if _, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:         &emailOnlyMember,
		Family:         &fam,
		RecordedBy:     &admin,
		Amount:         3000,
		PaidAt:         date.Of(now),
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceManual,
		IdempotencyKey: idemMail,
	}); err != nil {
		t.Fatalf("CreateBatch replay: %v", err)
	}
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](1)

	// Member WITH verified WhatsApp: both mail and whatsapp dispatched.
	waMember, _ := createUser(t, client, userOpts{name: "WA Member", role: enums.RoleMember, family: &fam})
	phone := "+2348012345678"
	if err := model.Update(ctx, &waMember, db.Values{
		"whatsapp_phone":       phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		t.Fatalf("update waMember: %v", err)
	}
	createContribution(t, client, fam, waMember, now.Year(), int(now.Month()), 4000)

	waBatch, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:     &waMember,
		Family:     &fam,
		RecordedBy: &admin,
		Amount:     4000,
		PaidAt:     date.Of(now),
		Method:     enums.PaymentMethodBankTransfer,
		Source:     enums.PaymentSourceManual,
	})
	if err != nil {
		t.Fatalf("CreateBatch waMember: %v", err)
	}
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == waBatch.ID && j.Job.Channel == "mail"
	})
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == waBatch.ID && j.Job.Channel == "whatsapp"
	})
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](3)

	// Backfill payment must NOT dispatch any receipt job.
	backfillMember, _ := createUser(t, client, userOpts{name: "Backfill Member", role: enums.RoleMember, family: &fam})
	createContribution(t, client, fam, backfillMember, now.Year(), int(now.Month()), 2000)
	if _, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:     &backfillMember,
		Family:     &fam,
		RecordedBy: &admin,
		Amount:     2000,
		PaidAt:     date.Of(now),
		Method:     enums.PaymentMethodCash,
		Source:     enums.PaymentSourceBackfill,
	}); err != nil {
		t.Fatalf("CreateBatch backfill: %v", err)
	}
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](3)
}

func TestTemporaryPasswordMiddlewareEnforcement(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Temp Pass Family", planID: &plan.ID})
	tempUser, _ := createUser(t, client, userOpts{
		name:     "Temp Password User",
		email:    "temppass@familyfund.test",
		password: "TempPassword123!",
		role:     enums.RoleMember,
		family:   &fam,
	})
	now := time.Now().UTC()
	if err := model.Update(ctx, &tempUser, db.Values{"must_change_password_at": now}); err != nil {
		t.Fatalf("set must_change_password_at: %v", err)
	}

	browser := client.NewBrowser().WithoutRedirects()
	browser.Post("/login", url.Values{
		"email":    {tempUser.Email},
		"password": {"TempPassword123!"},
	}).AssertAuthenticatedAs(&tempUser)

	// Dashboard is blocked until password is updated.
	browser.Get("/f/" + fam.Slug + "/dashboard").
		AssertStatus(http.StatusFound).
		AssertRedirect("/settings/security")

	// JSON requests receive HTTP 423 Locked.
	client.ActingAs(&tempUser).
		GetJSON("/f/" + fam.Slug + "/dashboard").
		AssertStatus(http.StatusLocked)

	// Password confirmation GET & POST are allowed so /settings/security is reachable.
	browser.Get("/user/confirm-password").AssertOK()
	browser.Post("/user/confirm-password", url.Values{
		"password": {"TempPassword123!"},
	}).AssertStatus(http.StatusFound)

	browser.Get("/settings/security").AssertOK()

	// Updating password clears must_change_password_at and unblocks dashboard.
	browser.From("/settings/security").
		Put("/settings/password", url.Values{
			"current_password":      {"TempPassword123!"},
			"password":              {"NewStrongPass123!@#"},
			"password_confirmation": {"NewStrongPass123!@#"},
		}).
		AssertRedirectBackWithoutErrors()

	reloaded, err := model.Find[models.User](ctx, tempUser.ID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if reloaded.MustChangePasswordAt != nil {
		t.Fatalf("expected must_change_password_at cleared, got %v", reloaded.MustChangePasswordAt)
	}

	browser.Get("/f/" + fam.Slug + "/dashboard").AssertOK()
}

func TestPaystackSettlementAllocatesMultiplePeriodsAndRejectsUnallocatable(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Multi Period Paystack", planID: &plan.ID})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	next := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	c1 := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 2000)
	c2 := createContribution(t, client, fam, member, next.Year(), int(next.Month()), 3000)

	gross := int64(500000)
	txModel := models.PaystackTransaction{
		Reference:       "ps_multi_month_ok",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeContribution,
		Amount:          5000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &gross,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{
			"target_year":  now.Year(),
			"target_month": int(now.Month()),
		}},
	}
	if err := model.Create(ctx, &txModel); err != nil {
		t.Fatalf("create txModel: %v", err)
	}

	svc := paystack.NewContributionSettlementService(nil)
	settled, err := svc.Settle(ctx, txModel.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(gross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("Settle multi-month: %v", err)
	}
	if settled.Status != enums.TransactionStatusAllocated || settled.PaymentBatchID == nil {
		t.Fatalf("settled status=%q batch=%v, want allocated with batch", settled.Status, settled.PaymentBatchID)
	}

	r1, err := model.Query[models.Contribution]().With("payments").Find(ctx, c1.ID)
	if err != nil {
		t.Fatalf("reload c1: %v", err)
	}
	r2, err := model.Query[models.Contribution]().With("payments").Find(ctx, c2.ID)
	if err != nil {
		t.Fatalf("reload c2: %v", err)
	}
	if r1.TotalPaid() != 2000 || r2.TotalPaid() != 3000 {
		t.Fatalf("allocations c1=%d c2=%d, want 2000/3000", r1.TotalPaid(), r2.TotalPaid())
	}

	// Unallocatable excess (member has no category monthly amount and no remaining unpaid balance).
	excessGross := int64(900000)
	excessTx := models.PaystackTransaction{
		Reference:       "ps_multi_month_excess",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeContribution,
		Amount:          9000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &excessGross,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{
			"target_year":  now.Year(),
			"target_month": int(now.Month()),
		}},
	}
	if err := model.Create(ctx, &excessTx); err != nil {
		t.Fatalf("create excessTx: %v", err)
	}

	if _, err := svc.Settle(ctx, excessTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(excessGross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	}); err == nil {
		t.Fatal("expected Settle to fail when full amount cannot be allocated")
	}

	client.AssertDatabaseMissing("payment_batches", db.Values{"idempotency_key": "paystack:" + excessTx.Reference})
	reloadedExcess, err := model.Find[models.PaystackTransaction](ctx, excessTx.ID)
	if err != nil {
		t.Fatalf("reload excessTx: %v", err)
	}
	if reloadedExcess.AllocatedAt != nil || reloadedExcess.Status != enums.TransactionStatusFailed {
		t.Fatalf("excessTx status=%q allocated_at=%v, want failed/nil", reloadedExcess.Status, reloadedExcess.AllocatedAt)
	}
}

func TestPaystackSettlementEnforcesClosedReconciliationPeriod(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Closed Period Paystack", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, memberMembership := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	// Close period covering 2026-01-01 through 2026-01-31.
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/reconciliation").
		Post("/f/"+fam.Slug+"/reconciliation/periods", url.Values{
			"starts_at": {"2026-01-01"},
			"ends_at":   {"2026-01-31"},
		}).
		AssertRedirectBackWithoutErrors()

	period, err := model.Query[models.ReconciliationPeriod]().WhereEq("family_id", fam.ID).First(ctx)
	if err != nil {
		t.Fatalf("reconciliation period missing: %v", err)
	}
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/reconciliation").
		Post("/f/"+fam.Slug+"/reconciliation/periods/"+int64ToStr(period.ID)+"/close", nil).
		AssertRedirectBackWithoutErrors()

	svc := paystack.NewContributionSettlementService(nil)

	// 1. Contribution settlement inside closed period must fail and roll back.
	createContribution(t, client, fam, member, 2026, 1, 2500)
	cGross := int64(250000)
	cTx := models.PaystackTransaction{
		Reference:       "ps_closed_contrib",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeContribution,
		Amount:          2500,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &cGross,
	}
	if err := model.Create(ctx, &cTx); err != nil {
		t.Fatalf("create cTx: %v", err)
	}
	if _, err := svc.Settle(ctx, cTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(cGross),
		"fees":    float64(0),
		"paid_at": "2026-01-15T12:00:00Z",
	}); err == nil {
		t.Fatal("expected contribution settlement in closed period to fail")
	}
	client.AssertDatabaseMissing("payment_batches", db.Values{"idempotency_key": "paystack:" + cTx.Reference})

	// 2. Campaign settlement inside closed period must fail and roll back.
	startsOn, _ := date.Parse("2026-01-01")
	dueDate, _ := date.Parse("2026-02-01")
	camp := models.Campaign{
		FamilyID:            fam.ID,
		Name:                "Closed Period Campaign",
		Status:              enums.CampaignStatusActive,
		ScheduleType:        enums.CampaignScheduleTypeOneTime,
		AssignmentScope:     enums.CampaignAssignmentScopeAllMembers,
		AmountPerObligation: 3000,
		StartsOn:            startsOn,
		DueDate:             dueDate,
		CreatedBy:           &admin.ID,
		IdempotencyKey:      "camp-closed-period-test",
	}
	if err := model.Create(ctx, &camp); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	ob := models.CampaignObligation{
		FamilyID:           fam.ID,
		CampaignID:         camp.ID,
		FamilyMembershipID: &memberMembership.ID,
		SubjectType:        "family_membership",
		SubjectName:        member.Name,
		ExpectedAmount:     3000,
		DueDate:            dueDate,
		MaterializationKey: "camp-closed-ob-1",
	}
	if err := model.Create(ctx, &ob); err != nil {
		t.Fatalf("create obligation: %v", err)
	}
	campGross := int64(300000)
	campTx := models.PaystackTransaction{
		Reference:       "ps_closed_campaign",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeCampaign,
		Amount:          3000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &campGross,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{
			"campaign_obligation_id": ob.ID,
		}},
	}
	if err := model.Create(ctx, &campTx); err != nil {
		t.Fatalf("create campTx: %v", err)
	}
	if _, err := svc.Settle(ctx, campTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(campGross),
		"fees":    float64(0),
		"paid_at": "2026-01-15T12:00:00Z",
	}); err == nil {
		t.Fatal("expected campaign settlement in closed period to fail")
	}
	client.AssertDatabaseMissing("payment_batches", db.Values{"idempotency_key": "paystack:" + campTx.Reference})
	client.AssertDatabaseCount("payment_batches", 0)
}

func TestAutopayRechecksPlanEntitlement(t *testing.T) {
	client := newDefaultClient(t)
	queued := queuetest.New(client)
	ctx := client.Context()

	freePlan := createFreePlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Free Autopay Family", planID: &freePlan.ID})
	bankCode := "058"
	accountNum := "0123456789"
	if err := model.Update(ctx, &fam, db.Values{
		"bank_code":      bankCode,
		"account_number": accountNum,
	}); err != nil {
		t.Fatalf("update family bank details: %v", err)
	}
	member, membership := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	// Enable PaystackAutopay feature flag for this user; plan entitlement still forbids it.
	if err := feature.For(&member).Activate(ctx, features.PaystackAutopay); err != nil {
		t.Fatalf("activate autopay feature: %v", err)
	}

	auth := models.PaystackAuthorization{
		FamilyID:                   fam.ID,
		FamilyMembershipID:         membership.ID,
		UserID:                     member.ID,
		AuthorizationCodeEncrypted: crypt.NewEncrypted("AUTH_free_plan_test"),
		AuthorizationEmail:         member.Email,
		Channel:                    "card",
		Reusable:                   true,
	}
	if err := model.Create(ctx, &auth); err != nil {
		t.Fatalf("create auth: %v", err)
	}
	mandate := models.AutopayMandate{
		FamilyID:                fam.ID,
		FamilyMembershipID:      membership.ID,
		UserID:                  member.ID,
		PaystackAuthorizationID: auth.ID,
		Status:                  enums.AutopayStatusActive,
		AmountPolicy:            enums.AutopayAmountPolicyMonthlyDue,
		MaxChargeAmount:         50000,
		ChargeDayOfMonth:        1,
		ConsentVersion:          "v1",
		ConsentedAt:             now,
	}
	if err := model.Create(ctx, &mandate); err != nil {
		t.Fatalf("create mandate: %v", err)
	}

	// Configure a non-empty Paystack client so IsConfigured() returns true.
	services.From(ctx).Paystack = paystack.NewClient(paystack.Config{
		RestrictedKey: "rk_test_entitlement_guard",
	})

	// 1. Direct job execution must bail before creating attempts or transactions.
	job := jobs.ProcessAutopayCharge{FamilyID: fam.ID, AutopayMandateID: mandate.ID}
	if err := job.Handle(ctx); err != nil {
		t.Fatalf("ProcessAutopayCharge.Handle: %v", err)
	}
	client.AssertDatabaseCount("autopay_attempts", 0)
	client.AssertDatabaseCount("paystack_transactions", 0)

	// 2. Dispatch command must skip ineligible families.
	client.Command("autopay:dispatch-charges").AssertSuccessful()
	queued.AssertNothingPushed()
}

func TestFactorManagementRoutesRequirePasswordConfirmation(t *testing.T) {
	client := newDefaultClient(t)
	user, _ := createUser(t, client, userOpts{name: "Factor Guard User", password: "Password123!@#"})

	browser := client.NewBrowser()
	browser.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"Password123!@#"},
	}).AssertAuthenticatedAs(&user)

	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/settings/two-factor"},
		{http.MethodPost, "/settings/two-factor/confirm"},
		{http.MethodDelete, "/settings/two-factor"},
		{http.MethodGet, "/settings/two-factor/recovery-codes"},
		{http.MethodPost, "/settings/two-factor/recovery-codes"},
		{http.MethodPost, "/passkeys/register/options"},
		{http.MethodPost, "/passkeys/register"},
		{http.MethodDelete, "/passkeys/1"},
	}

	for _, ep := range endpoints {
		switch ep.method {
		case http.MethodGet:
			browser.GetJSON(ep.path).AssertStatus(http.StatusLocked)
		case http.MethodPost:
			browser.PostJSON(ep.path, map[string]any{}).AssertStatus(http.StatusLocked)
		case http.MethodDelete:
			browser.WithHeader("Accept", "application/json").Delete(ep.path).AssertStatus(http.StatusLocked)
		}
	}

	// Once password is confirmed, factor-management endpoints pass the guard.
	browser.Post("/user/confirm-password", url.Values{
		"password": {"Password123!@#"},
	})
	browser.PostJSON("/settings/two-factor", map[string]any{}).AssertOK()
}

func TestContributionGenerationUsesHistoricalCategoryAssignment(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "History Category Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	oldCat := createCategory(t, client, fam, "OldCat", 1000)
	newCat := createCategory(t, client, fam, "NewCat", 2500)
	member, membership := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam, category: &oldCat})

	// Schedule category change effective next month (updates family_category_id immediately).
	if _, err := finance.AssignFamilyCategory(ctx, membership, &newCat, &admin, false); err != nil {
		t.Fatalf("AssignFamilyCategory: %v", err)
	}

	now := time.Now().UTC()
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/contributions").
		Post("/f/"+fam.Slug+"/contributions/generate", url.Values{
			"year":  {int64ToStr(int64(now.Year()))},
			"month": {int64ToStr(int64(now.Month()))},
		}).
		AssertRedirectBackWithoutErrors()

	c, err := model.Query[models.Contribution]().
		WhereEq("family_id", fam.ID).
		WhereEq("user_id", member.ID).
		WhereEq("year", now.Year()).
		WhereEq("month", int(now.Month())).
		First(ctx)
	if err != nil {
		t.Fatalf("generated contribution missing: %v", err)
	}
	if c.ExpectedAmount != 1000 {
		t.Errorf("ExpectedAmount = %d, want 1000 (historical OldCat)", c.ExpectedAmount)
	}
	if c.FamilyCategoryID == nil || *c.FamilyCategoryID != oldCat.ID {
		t.Errorf("FamilyCategoryID = %v, want %d", c.FamilyCategoryID, oldCat.ID)
	}
	if c.CategoryName == nil || *c.CategoryName != "OldCat" {
		t.Errorf("CategoryName = %v, want OldCat", c.CategoryName)
	}
}

func TestScheduledReportSendsSignedDeliveryLink(t *testing.T) {
	client, _ := newClientWithFakePDF(t)
	ctx := client.Context()

	var capturedBody string
	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		capturedBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.report.1"}]}`))
	}))
	defer waServer.Close()

	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		AccessToken:   "test_token",
		PhoneNumberID: "12345",
		BaseURL:       waServer.URL,
	})

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Signed Report Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	periodStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	periodEnd := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	sched := models.ReportSchedule{
		FamilyID:   fam.ID,
		CreatedBy:  &admin.ID,
		Name:       "WA Signed Report",
		ReportType: enums.ReportTypeContributionRegister,
		Format:     enums.ReportFormatCsv,
		Filters:    db.JSON[map[string]any]{V: map[string]any{}},
		Channels:   db.JSON[[]string]{V: []string{"whatsapp"}},
		Recipients: db.JSON[[]string]{V: []string{"+2348011112222"}},
		Frequency:  enums.ReportScheduleFrequencyMonthly,
		Timezone:   "UTC",
		NextRunAt:  now,
		IsActive:   true,
	}
	if err := model.Create(ctx, &sched); err != nil {
		t.Fatalf("create schedule: %v", err)
	}

	client.Attempt(jobs.GenerateScheduledReport{
		ScheduleID:  sched.ID,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
	}).AssertSucceeded()

	urlRe := regexp.MustCompile(`https?://[^\s"]+/report-deliveries/[^\s"]+`)
	signedURL := urlRe.FindString(capturedBody)
	if signedURL == "" {
		t.Fatalf("expected signed /report-deliveries/ URL in WhatsApp message, got: %s", capturedBody)
	}
	parsed, err := url.Parse(signedURL)
	if err != nil {
		t.Fatalf("parse signed URL %q: %v", signedURL, err)
	}
	if parsed.Query().Get("expires") == "" || parsed.Query().Get("signature") == "" {
		t.Fatalf("signed URL missing expires/signature: %s", signedURL)
	}

	// Unauthenticated recipient can download via the signed URL.
	guest := client.NewBrowser()
	guest.Get(signedURL).AssertOK()

	// Tampering with the signature is rejected.
	q := parsed.Query()
	q.Set("signature", "tampered")
	parsed.RawQuery = q.Encode()
	guest.Get(parsed.String()).AssertForbidden()
}

func TestSendPaymentReceiptMarksFailedAfterExhaustedAttempts(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"message":"upstream down"}}`))
	}))
	defer waServer.Close()

	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		AccessToken:   "test_token",
		PhoneNumberID: "12345",
		BaseURL:       waServer.URL,
	})

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Receipt Failure Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, membership := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	phone := "+2348012345679"
	if err := model.Update(ctx, &member, db.Values{
		"whatsapp_phone":       phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		t.Fatalf("update member whatsapp: %v", err)
	}

	batch := models.PaymentBatch{
		FamilyID:           fam.ID,
		FamilyMembershipID: &membership.ID,
		MemberName:         member.Name,
		TotalAmount:        2000,
		PaidAt:             date.Of(now),
		Method:             enums.PaymentMethodCash,
		Source:             enums.PaymentSourceManual,
		RecordedBy:         &admin.ID,
		ReceiptNumber:      1,
		IdempotencyKey:     "receipt-fail-test-batch",
	}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}

	waDel := models.PaymentReceiptDelivery{
		PaymentBatchID: batch.ID,
		Channel:        "whatsapp",
		Status:         "queued",
	}
	if err := model.Create(ctx, &waDel); err != nil {
		t.Fatalf("create whatsapp delivery: %v", err)
	}

	if err := queue.DispatchSync(ctx, jobs.SendPaymentReceipt{
		PaymentBatchID: batch.ID,
		Channel:        "whatsapp",
	}); err == nil {
		t.Fatal("expected WhatsApp receipt job to fail")
	}

	reloadedWA, err := model.Find[models.PaymentReceiptDelivery](ctx, waDel.ID)
	if err != nil {
		t.Fatalf("reload whatsapp delivery: %v", err)
	}
	if reloadedWA.Status != "failed" || reloadedWA.FailedAt == nil {
		t.Fatalf("whatsapp delivery status=%q failed_at=%v, want failed with timestamp", reloadedWA.Status, reloadedWA.FailedAt)
	}

	// Mail delivery marked failed if Failed hook runs (e.g., PDF attachment failure exhausted retries).
	mailDel := models.PaymentReceiptDelivery{
		PaymentBatchID: batch.ID,
		Channel:        "mail",
		Status:         "queued",
	}
	if err := model.Create(ctx, &mailDel); err != nil {
		t.Fatalf("create mail delivery: %v", err)
	}
	if err := (jobs.SendPaymentReceipt{PaymentBatchID: batch.ID, Channel: "mail"}).Failed(ctx, errors.New("pdf failed")); err != nil {
		t.Fatalf("Failed hook: %v", err)
	}
	reloadedMail, err := model.Find[models.PaymentReceiptDelivery](ctx, mailDel.ID)
	if err != nil {
		t.Fatalf("reload mail delivery: %v", err)
	}
	if reloadedMail.Status != "failed" || reloadedMail.FailedAt == nil {
		t.Fatalf("mail delivery status=%q failed_at=%v, want failed with timestamp", reloadedMail.Status, reloadedMail.FailedAt)
	}
}

func TestCorrectPaymentBatchRestoresReplacedBalance(t *testing.T) {
	client := newDefaultClient(t)
	_ = queuetest.New(client)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Correction Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	jan := createContribution(t, client, fam, member, 2026, 1, 3000)
	feb := createContribution(t, client, fam, member, 2026, 2, 3000)
	paidAt := date.Date{Year: 2026, Month: time.January, Day: 15}

	orig, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:         &member,
		Family:         &fam,
		RecordedBy:     &admin,
		Amount:         3000,
		PaidAt:         paidAt,
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceManual,
		IdempotencyKey: "orig-jan-batch",
	})
	if err != nil {
		t.Fatalf("CreateBatch original: %v", err)
	}

	if _, err := finance.CorrectPaymentBatch(ctx, orig, &admin, "Fix payment amount", 2500, paidAt, enums.PaymentMethodCash, nil, nil, nil, nil, "corr-jan-batch"); err != nil {
		t.Fatalf("CorrectPaymentBatch: %v", err)
	}

	janReload, err := model.Query[models.Contribution]().With("payments").Find(ctx, jan.ID)
	if err != nil {
		t.Fatalf("reload jan: %v", err)
	}
	febReload, err := model.Query[models.Contribution]().With("payments").Find(ctx, feb.ID)
	if err != nil {
		t.Fatalf("reload feb: %v", err)
	}
	if janReload.TotalPaid() != 2500 || febReload.TotalPaid() != 0 {
		t.Fatalf("after correction: jan=%d feb=%d, want 2500/0", janReload.TotalPaid(), febReload.TotalPaid())
	}
}

func TestPaystackCampaignSettlementRevalidatesStatusAndBalance(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Campaign Settle Guard", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, memberMembership := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	startsOn := date.Of(now)
	dueDate := date.Of(now.AddDate(0, 1, 0))
	camp := models.Campaign{
		FamilyID:            fam.ID,
		Name:                "Guard Campaign",
		Status:              enums.CampaignStatusActive,
		ScheduleType:        enums.CampaignScheduleTypeOneTime,
		AssignmentScope:     enums.CampaignAssignmentScopeAllMembers,
		AmountPerObligation: 3000,
		StartsOn:            startsOn,
		DueDate:             dueDate,
		CreatedBy:           &admin.ID,
		IdempotencyKey:      "camp-settle-guard-1",
	}
	if err := model.Create(ctx, &camp); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	ob := models.CampaignObligation{
		FamilyID:           fam.ID,
		CampaignID:         camp.ID,
		FamilyMembershipID: &memberMembership.ID,
		SubjectType:        "family_membership",
		SubjectName:        member.Name,
		ExpectedAmount:     3000,
		DueDate:            dueDate,
		MaterializationKey: "camp-settle-guard-ob-1",
	}
	if err := model.Create(ctx, &ob); err != nil {
		t.Fatalf("create obligation: %v", err)
	}

	// Waiver reduces remaining obligation balance from 3000 to 1000.
	waiver := models.CampaignObligationWaiver{
		FamilyID:             fam.ID,
		CampaignObligationID: ob.ID,
		Amount:               2000,
		Reason:               "Partial waiver before callback",
		WaivedBy:             &admin.ID,
	}
	if err := model.Create(ctx, &waiver); err != nil {
		t.Fatalf("create waiver: %v", err)
	}

	svc := paystack.NewContributionSettlementService(nil)

	// 1. Overpayment (3000 > remaining 1000) must fail and leave no batch.
	overGross := int64(300000)
	overTx := models.PaystackTransaction{
		Reference:       "ps_camp_overpay",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeCampaign,
		Amount:          3000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &overGross,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{
			"campaign_obligation_id": ob.ID,
		}},
	}
	if err := model.Create(ctx, &overTx); err != nil {
		t.Fatalf("create overTx: %v", err)
	}
	if _, err := svc.Settle(ctx, overTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(overGross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	}); err == nil {
		t.Fatal("expected overpayment campaign settlement to fail")
	}
	client.AssertDatabaseMissing("payment_batches", db.Values{"idempotency_key": "paystack:" + overTx.Reference})

	// 2. Closed/inactive campaign must reject settlement.
	if err := model.Update(ctx, &camp, db.Values{"status": enums.CampaignStatusClosed}); err != nil {
		t.Fatalf("close campaign: %v", err)
	}
	closedGross := int64(100000)
	closedTx := models.PaystackTransaction{
		Reference:       "ps_camp_closed",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeCampaign,
		Amount:          1000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &closedGross,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{
			"campaign_obligation_id": ob.ID,
		}},
	}
	if err := model.Create(ctx, &closedTx); err != nil {
		t.Fatalf("create closedTx: %v", err)
	}
	if _, err := svc.Settle(ctx, closedTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(closedGross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	}); err == nil {
		t.Fatal("expected closed campaign settlement to fail")
	}
	client.AssertDatabaseMissing("payment_batches", db.Values{"idempotency_key": "paystack:" + closedTx.Reference})

	// 3. Reactivated campaign with valid remaining amount succeeds and records audit event.
	if err := model.Update(ctx, &camp, db.Values{"status": enums.CampaignStatusActive}); err != nil {
		t.Fatalf("reopen campaign: %v", err)
	}
	okTx := models.PaystackTransaction{
		Reference:       "ps_camp_valid_ok",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeCampaign,
		Amount:          1000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &closedGross,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{
			"campaign_obligation_id": ob.ID,
		}},
	}
	if err := model.Create(ctx, &okTx); err != nil {
		t.Fatalf("create okTx: %v", err)
	}
	settled, err := svc.Settle(ctx, okTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(closedGross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("expected valid campaign settlement to succeed: %v", err)
	}
	if settled.PaymentBatchID == nil {
		t.Fatal("expected payment_batch_id set on settled campaign tx")
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"family_id":      fam.ID,
		"action":         "payment.posted",
		"auditable_type": models.PaymentBatchMorphType,
		"auditable_id":   *settled.PaymentBatchID,
	})
}

func TestPaystackContributionSettlementRecordsAuditEvents(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Audit Settle Family", planID: &plan.ID})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	gross := int64(500000)
	txModel := models.PaystackTransaction{
		Reference:       "ps_contrib_audit_ok",
		UserID:          member.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeContribution,
		Amount:          5000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &gross,
	}
	if err := model.Create(ctx, &txModel); err != nil {
		t.Fatalf("create txModel: %v", err)
	}

	svc := paystack.NewContributionSettlementService(nil)
	settled, err := svc.Settle(ctx, txModel.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(gross),
		"fees":    float64(15000), // fee shortfall creates Paystack fee expense
		"paid_at": now.Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("Settle: %v", err)
	}
	if settled.PaymentBatchID == nil || settled.FeeExpenseID == nil {
		t.Fatalf("expected batch and fee expense IDs, got batch=%v fee=%v", settled.PaymentBatchID, settled.FeeExpenseID)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"family_id":      fam.ID,
		"action":         "payment.posted",
		"auditable_type": models.PaymentBatchMorphType,
		"auditable_id":   *settled.PaymentBatchID,
	})
	client.AssertDatabaseHas("audit_events", db.Values{
		"family_id":      fam.ID,
		"action":         "expense.posted",
		"auditable_type": "expense",
		"auditable_id":   *settled.FeeExpenseID,
	})
}

func TestGenerateExpenseDraftsChecksEligibilityAndPreservesDayOfMonth(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	freePlan := createFreePlan(t, client)
	orgPlan := createOrganizationPlan(t, client)

	freeFam := createFamily(t, client, familyOpts{name: "Free Draft Family", planID: &freePlan.ID})
	suspendedFam := createFamily(t, client, familyOpts{name: "Suspended Draft Family", planID: &orgPlan.ID, suspended: true})
	eligibleFam := createFamily(t, client, familyOpts{name: "Eligible Draft Family", planID: &orgPlan.ID})

	feb15 := date.Date{Year: 2026, Month: time.February, Day: 15}
	feb28 := date.Date{Year: 2026, Month: time.February, Day: 28}

	freeTpl := models.ExpenseTemplate{
		FamilyID:       freeFam.ID,
		Amount:         1500,
		Description:    "Free plan recurring",
		DayOfMonth:     15,
		NextRunOn:      &feb15,
		IdempotencyKey: uuid.New(),
	}
	if err := model.Create(ctx, &freeTpl); err != nil {
		t.Fatalf("create freeTpl: %v", err)
	}
	suspTpl := models.ExpenseTemplate{
		FamilyID:       suspendedFam.ID,
		Amount:         2000,
		Description:    "Suspended recurring",
		DayOfMonth:     15,
		NextRunOn:      &feb15,
		IdempotencyKey: uuid.New(),
	}
	if err := model.Create(ctx, &suspTpl); err != nil {
		t.Fatalf("create suspTpl: %v", err)
	}
	eligibleTpl := models.ExpenseTemplate{
		FamilyID:       eligibleFam.ID,
		Amount:         3500,
		Description:    "Month-end recurring",
		DayOfMonth:     31,
		NextRunOn:      &feb28,
		IdempotencyKey: uuid.New(),
	}
	if err := model.Create(ctx, &eligibleTpl); err != nil {
		t.Fatalf("create eligibleTpl: %v", err)
	}

	client.CommandArgs([]string{"expenses:generate-drafts", "--date=2026-02-28"}).AssertSuccessful()

	// Only eligibleFam gets a draft.
	client.AssertDatabaseCount("expense_requests", 1)
	client.AssertDatabaseHas("expense_requests", db.Values{
		"family_id":           eligibleFam.ID,
		"expense_template_id": eligibleTpl.ID,
		"status":              "draft",
		"spent_at":            "2026-02-28",
	})

	// Ineligible templates must NOT advance.
	freeReload, _ := model.Find[models.ExpenseTemplate](ctx, freeTpl.ID)
	suspReload, _ := model.Find[models.ExpenseTemplate](ctx, suspTpl.ID)
	if freeReload.NextRunOn == nil || freeReload.NextRunOn.String() != "2026-02-15" {
		t.Fatalf("free template advanced unexpectedly: %v", freeReload.NextRunOn)
	}
	if suspReload.NextRunOn == nil || suspReload.NextRunOn.String() != "2026-02-15" {
		t.Fatalf("suspended template advanced unexpectedly: %v", suspReload.NextRunOn)
	}

	// Eligible template configured for day 31 advances from clamped Feb 28 to Mar 31 (NOT Mar 28).
	eligReload, _ := model.Find[models.ExpenseTemplate](ctx, eligibleTpl.ID)
	if eligReload.NextRunOn == nil || eligReload.NextRunOn.String() != "2026-03-31" {
		t.Fatalf("eligible template next_run_on = %v, want 2026-03-31", eligReload.NextRunOn)
	}
}

func TestWhatsAppNotificationChannelDeliversMessages(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	var capturedBody string
	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		capturedBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.channel.1"}]}`))
	}))
	defer waServer.Close()

	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		AccessToken:   "test_token",
		PhoneNumberID: "12345",
		BaseURL:       waServer.URL,
	})

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "WA Channel Family", planID: &plan.ID})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	phone := "+234 801-234-5670"
	if err := model.Update(ctx, &member, db.Values{
		"whatsapp_phone":       phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		t.Fatalf("update member whatsapp: %v", err)
	}
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	notif := notifications.NewContributionReminderNotification(contrib, fam, "reminder").
		OnlyChannels("whatsapp")
	if err := notification.Send(ctx, notif, &member); err != nil {
		t.Fatalf("notification.Send whatsapp channel: %v", err)
	}

	if !strings.Contains(capturedBody, "2348012345670") {
		t.Fatalf("expected WhatsApp payload sent to normalised phone, got: %s", capturedBody)
	}
	client.AssertDatabaseHas("whatsapp_messages", db.Values{
		"family_id":     fam.ID,
		"user_id":       member.ID,
		"wa_message_id": "wamid.channel.1",
	})
}

func TestContributionReminderTracksDeliveryOutcomesAndRetries(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	emails := mailtest.New(client)

	var shouldFail atomic.Bool
	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if shouldFail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":{"message":"provider down"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.rem.ok.1"}]}`))
	}))
	defer waServer.Close()

	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		AccessToken:   "test_token",
		PhoneNumberID: "12345",
		BaseURL:       waServer.URL,
	})

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Reminder Outcome Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	phone := "+2348019998888"
	if err := model.Update(ctx, &member, db.Values{
		"whatsapp_phone":       phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		t.Fatalf("update member whatsapp: %v", err)
	}
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	// 1. Mail reminder transitions queued -> accepted.
	mailDel := models.ContributionReminderDelivery{
		ContributionID: contrib.ID,
		ReminderType:   "reminder",
		Channel:        "mail",
		Status:         "queued",
	}
	if err := model.Create(ctx, &mailDel); err != nil {
		t.Fatalf("create mail delivery: %v", err)
	}
	if err := queue.DispatchSync(ctx, notifications.SendContributionReminder{DeliveryID: mailDel.ID}); err != nil {
		t.Fatalf("dispatch mail reminder: %v", err)
	}
	mailReload, _ := model.Find[models.ContributionReminderDelivery](ctx, mailDel.ID)
	if mailReload.Status != "accepted" || mailReload.AttemptedAt == nil || mailReload.AcceptedAt == nil {
		t.Fatalf("mail delivery status=%q attempted=%v accepted=%v, want accepted with timestamps", mailReload.Status, mailReload.AttemptedAt, mailReload.AcceptedAt)
	}
	emails.AssertSentTimes[mails.ContributionReminderMail](1)

	// 2. WhatsApp reminder success transitions queued -> accepted with provider_message_id.
	waOKDel := models.ContributionReminderDelivery{
		ContributionID: contrib.ID,
		ReminderType:   "reminder",
		Channel:        "whatsapp",
		Status:         "queued",
	}
	if err := model.Create(ctx, &waOKDel); err != nil {
		t.Fatalf("create waOK delivery: %v", err)
	}
	if err := queue.DispatchSync(ctx, notifications.SendContributionReminder{DeliveryID: waOKDel.ID}); err != nil {
		t.Fatalf("dispatch waOK reminder: %v", err)
	}
	waOKReload, _ := model.Find[models.ContributionReminderDelivery](ctx, waOKDel.ID)
	if waOKReload.Status != "accepted" || waOKReload.ProviderMessageID == nil || *waOKReload.ProviderMessageID != "wamid.rem.ok.1" {
		t.Fatalf("waOK delivery status=%q provider_id=%v, want accepted / wamid.rem.ok.1", waOKReload.Status, waOKReload.ProviderMessageID)
	}

	// 3. WhatsApp failure transitions queued -> failed, enabling retry via HTTP endpoint.
	shouldFail.Store(true)
	waFailDel := models.ContributionReminderDelivery{
		ContributionID: contrib.ID,
		ReminderType:   "reminder",
		Channel:        "whatsapp",
		Status:         "queued",
	}
	if err := model.Create(ctx, &waFailDel); err != nil {
		t.Fatalf("create waFail delivery: %v", err)
	}
	if err := queue.DispatchSync(ctx, notifications.SendContributionReminder{DeliveryID: waFailDel.ID}); err == nil {
		t.Fatal("expected failing WhatsApp reminder to return error")
	}
	waFailReload, _ := model.Find[models.ContributionReminderDelivery](ctx, waFailDel.ID)
	if waFailReload.Status != "failed" || waFailReload.FailedAt == nil {
		t.Fatalf("waFail delivery status=%q failed_at=%v, want failed with timestamp", waFailReload.Status, waFailReload.FailedAt)
	}

	queued := queuetest.New(client)
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/contributions/"+int64ToStr(contrib.ID)).
		Post("/f/"+fam.Slug+"/reminder-deliveries/"+int64ToStr(waFailDel.ID)+"/retry", nil).
		AssertRedirectBackWithoutErrors()

	retriedReload, _ := model.Find[models.ContributionReminderDelivery](ctx, waFailDel.ID)
	if retriedReload.Status != "queued" {
		t.Fatalf("retried delivery status=%q, want queued", retriedReload.Status)
	}
	queued.AssertPushed(func(j queuetest.Job[notifications.SendContributionReminder]) bool {
		return j.Job.DeliveryID == waFailDel.ID
	})
}

func TestPurgeArchivedFamilyDeletesMembershipAIConversations(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	archivedFam := createFamily(t, client, familyOpts{name: "Purge AI Family", planID: &plan.ID, archived: true})
	past := time.Now().UTC().Add(-24 * time.Hour)
	if err := model.Update(ctx, &archivedFam, db.Values{"purge_after": past}); err != nil {
		t.Fatalf("set purge_after: %v", err)
	}
	_, archivedMem := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &archivedFam})

	otherFam := createFamily(t, client, familyOpts{name: "Keep AI Family", planID: &plan.ID})
	_, otherMem := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &otherFam})

	now := time.Now().UTC()
	archivedOwner := "family_membership:" + int64ToStr(archivedMem.ID)
	otherOwner := "family_membership:" + int64ToStr(otherMem.ID)

	for _, tc := range []struct {
		id    string
		owner string
	}{
		{"conv-purge-1", archivedOwner},
		{"conv-keep-1", otherOwner},
	} {
		if err := db.Table("agent_conversations").Insert(ctx, db.Values{
			"id":         tc.id,
			"user_id":    tc.owner,
			"agent":      "family_assistant",
			"title":      tc.id,
			"created_at": now,
			"updated_at": now,
		}); err != nil {
			t.Fatalf("insert conversation %s: %v", tc.id, err)
		}
		if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
			"id":              tc.id + "-m1",
			"conversation_id": tc.id,
			"user_id":         tc.owner,
			"agent":           "family_assistant",
			"role":            "user",
			"status":          "completed",
			"content":         "Secret chat",
			"parts":           `[{"type":"text","text":"Secret chat"}]`,
			"created_at":      now,
			"updated_at":      now,
		}); err != nil {
			t.Fatalf("insert message %s: %v", tc.id, err)
		}
	}

	if err := (jobs.PurgeArchivedFamily{FamilyID: archivedFam.ID}).Handle(ctx); err != nil {
		t.Fatalf("PurgeArchivedFamily.Handle: %v", err)
	}

	client.AssertDatabaseMissing("families", db.Values{"id": archivedFam.ID})
	client.AssertDatabaseMissing("agent_conversations", db.Values{"id": "conv-purge-1"})
	client.AssertDatabaseMissing("agent_conversation_messages", db.Values{"conversation_id": "conv-purge-1"})

	client.AssertDatabaseHas("families", db.Values{"id": otherFam.ID})
	client.AssertDatabaseHas("agent_conversations", db.Values{"id": "conv-keep-1"})
	client.AssertDatabaseHas("agent_conversation_messages", db.Values{"conversation_id": "conv-keep-1"})
}

func TestReconciliationWorkspacePaginationPreservesFilters(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Reconciliation Page Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	imp := models.ReconciliationImport{
		FamilyID:        fam.ID,
		UploadedBy:      &admin.ID,
		Disk:            "local",
		Path:            "statements/test.csv",
		OriginalName:    "test.csv",
		MimeType:        "text/csv",
		Size:            128,
		FileFingerprint: "fp-rec-page-test",
		Delimiter:       ",",
		Headers:         db.JSON[[]string]{V: []string{"date", "description", "amount"}},
		PreviewRows:     db.JSON[[]map[string]*string]{V: []map[string]*string{}},
		Status:          enums.ReconciliationImportStatusImported,
		RowCount:        28,
		ImportedCount:   28,
	}
	if err := model.Create(ctx, &imp); err != nil {
		t.Fatalf("create reconciliation import: %v", err)
	}

	baseDate := time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= 25; i++ {
		desc := "RENT-" + int64ToStr(int64(i))
		ref := "REF-" + int64ToStr(int64(i))
		bt := models.BankTransaction{
			FamilyID:               fam.ID,
			ReconciliationImportID: imp.ID,
			RowNumber:              i,
			Direction:              enums.BankTransactionDirectionCredit,
			TransactedAt:           date.Of(baseDate.AddDate(0, 0, -i)),
			Amount:                 1000 + int64(i),
			Reference:              &ref,
			Description:            &desc,
			RawData:                db.JSON[map[string]*string]{V: map[string]*string{"description": &desc}},
			RowFingerprint:         "rec-page-match-" + int64ToStr(int64(i)),
			Status:                 enums.ReconciliationStatusUnmatched,
		}
		if err := model.Create(ctx, &bt); err != nil {
			t.Fatalf("create matching bank transaction %d: %v", i, err)
		}
	}

	nonMatching := []struct {
		row    int
		dir    enums.BankTransactionDirection
		status enums.ReconciliationStatus
		desc   string
	}{
		{26, enums.BankTransactionDirectionCredit, enums.ReconciliationStatusMatched, "RENT-MATCHED"},
		{27, enums.BankTransactionDirectionDebit, enums.ReconciliationStatusUnmatched, "RENT-DEBIT"},
		{28, enums.BankTransactionDirectionCredit, enums.ReconciliationStatusUnmatched, "OTHER-TX"},
	}
	for _, tc := range nonMatching {
		desc := tc.desc
		ref := "REF-" + int64ToStr(int64(tc.row))
		bt := models.BankTransaction{
			FamilyID:               fam.ID,
			ReconciliationImportID: imp.ID,
			RowNumber:              tc.row,
			Direction:              tc.dir,
			TransactedAt:           date.Of(baseDate),
			Amount:                 500,
			Reference:              &ref,
			Description:            &desc,
			RawData:                db.JSON[map[string]*string]{V: map[string]*string{"description": &desc}},
			RowFingerprint:         "rec-page-other-" + int64ToStr(int64(tc.row)),
			Status:                 tc.status,
		}
		if err := model.Create(ctx, &bt); err != nil {
			t.Fatalf("create non-matching bank transaction %d: %v", tc.row, err)
		}
	}

	assertURLHasFilters := func(raw string, wantPage string) bool {
		parsed, err := url.Parse(raw)
		if err != nil {
			return false
		}
		q := parsed.Query()
		return q.Get("page") == wantPage &&
			q.Get("status") == "unmatched" &&
			q.Get("direction") == "credit" &&
			q.Get("search") == "RENT"
	}

	page1IDs := make(map[int64]bool, 20)
	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reconciliation?status=unmatched&direction=credit&search=RENT").
		AssertOK().
		AssertInertia("Reconciliation/Index").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Equals("total", 25).
				Scope("transactions", func(p *webtest.JSON) {
					p.Equals("current_page", 1).
						Equals("last_page", 2).
						Equals("per_page", 20).
						Equals("total", 25).
						Equals("from", 1).
						Equals("to", 20).
						Count("data", 20).
						Where("next_page_url", func(u string) bool {
							return assertURLHasFilters(u, "2")
						}).
						Each("data", func(row *webtest.JSON) {
							row.Where("id", func(id int64) bool {
								page1IDs[id] = true
								return id > 0
							}).Etc()
						}).
						Etc()
				}).
				Etc()
		})

	if len(page1IDs) != 20 {
		t.Fatalf("page 1 unique IDs = %d, want 20", len(page1IDs))
	}

	page2Count := 0
	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reconciliation?status=unmatched&direction=credit&search=RENT&page=2").
		AssertOK().
		AssertInertia("Reconciliation/Index").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Equals("total", 25).
				Scope("transactions", func(p *webtest.JSON) {
					p.Equals("current_page", 2).
						Equals("last_page", 2).
						Equals("per_page", 20).
						Equals("total", 25).
						Equals("from", 21).
						Equals("to", 25).
						Count("data", 5).
						Where("prev_page_url", func(u string) bool {
							return assertURLHasFilters(u, "1")
						}).
						Each("data", func(row *webtest.JSON) {
							row.Where("id", func(id int64) bool {
								if page1IDs[id] {
									t.Errorf("transaction id %d repeated on page 2", id)
									return false
								}
								page2Count++
								return id > 0
							}).Etc()
						}).
						Etc()
				}).
				Etc()
		})

	if page2Count != 5 {
		t.Fatalf("page 2 distinct IDs = %d, want 5", page2Count)
	}
}

func TestOfflineSyncManualPaymentEnforcesBranchAccess(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Offline Branch Family", planID: &plan.ID})
	if err := model.Update(ctx, &fam, db.Values{"branches_enabled": true}); err != nil {
		t.Fatalf("enable branches: %v", err)
	}
	fam.BranchesEnabled = true

	branchA := models.FamilyBranch{
		FamilyID:     fam.ID,
		Name:         "Branch A",
		Slug:         "branch-a",
		IsHeadOffice: true,
	}
	if err := model.Create(ctx, &branchA); err != nil {
		t.Fatalf("create branch A: %v", err)
	}
	branchB := models.FamilyBranch{
		FamilyID: fam.ID,
		Name:     "Branch B",
		Slug:     "branch-b",
	}
	if err := model.Create(ctx, &branchB); err != nil {
		t.Fatalf("create branch B: %v", err)
	}

	officer, officerMem := createUser(t, client, userOpts{role: enums.RoleFinancialSecretary, family: &fam})
	if err := model.Update(ctx, officerMem, db.Values{"primary_branch_id": branchA.ID}); err != nil {
		t.Fatalf("assign officer branch: %v", err)
	}

	memberA, memA := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	if err := model.Update(ctx, memA, db.Values{"primary_branch_id": branchA.ID}); err != nil {
		t.Fatalf("assign memberA branch: %v", err)
	}
	memberB, memB := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	if err := model.Update(ctx, memB, db.Values{"primary_branch_id": branchB.ID}); err != nil {
		t.Fatalf("assign memberB branch: %v", err)
	}

	now := time.Now().UTC()
	paidAt := date.Of(now).String()
	createContribution(t, client, fam, memberA, now.Year(), int(now.Month()), 5000)
	createContribution(t, client, fam, memberB, now.Year(), int(now.Month()), 5000)

	// Officer assigned only to Branch A cannot sync payment for Branch B member.
	reqB := uuid.New().String()
	client.ActingAs(&officer).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": reqB,
			"type":              "manual_payment",
			"payload": map[string]any{
				"member_id": memberB.ID,
				"amount":    5000,
				"paid_at":   paidAt,
				"method":    "cash",
			},
		}).
		AssertStatus(http.StatusForbidden).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").
				Equals("code", "forbidden").
				Etc()
		})
	client.AssertDatabaseMissing("payment_batches", db.Values{"family_id": fam.ID, "idempotency_key": reqB})

	// Same officer CAN sync payment for Branch A member.
	reqA := uuid.New().String()
	client.ActingAs(&officer).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": reqA,
			"type":              "manual_payment",
			"payload": map[string]any{
				"member_id": memberA.ID,
				"amount":    5000,
				"paid_at":   paidAt,
				"method":    "cash",
			},
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Etc()
		})
	client.AssertDatabaseHas("payment_batches", db.Values{"family_id": fam.ID, "idempotency_key": reqA})
}

func TestOfflineSyncRejectsMismatchedReplaysAcrossMutationTypes(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Offline Replay Family", planID: &plan.ID})
	officer1, _ := createUser(t, client, userOpts{name: "Officer One", role: enums.RoleFinancialSecretary, family: &fam})
	officer2, _ := createUser(t, client, userOpts{name: "Officer Two", role: enums.RoleFinancialSecretary, family: &fam})
	member, _ := createUser(t, client, userOpts{name: "Paying Member", role: enums.RoleMember, family: &fam})

	cat1 := models.ExpenseCategory{FamilyID: fam.ID, Name: "Utilities"}
	cat2 := models.ExpenseCategory{FamilyID: fam.ID, Name: "Supplies"}
	if err := model.Create(ctx, &cat1); err != nil {
		t.Fatalf("create cat1: %v", err)
	}
	if err := model.Create(ctx, &cat2); err != nil {
		t.Fatalf("create cat2: %v", err)
	}

	now := time.Now().UTC()
	today := date.Of(now).String()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	// 1. Manual payment replay checks.
	payReqID := uuid.New().String()
	payPayload := map[string]any{
		"member_id": member.ID,
		"amount":    3000,
		"paid_at":   today,
		"method":    "cash",
		"notes":     "First sync",
	}
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": payReqID,
			"type":              "manual_payment",
			"payload":           payPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Etc()
		})
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": payReqID,
			"type":              "manual_payment",
			"payload":           payPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Equals("duplicate", true).Etc()
		})
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": payReqID,
			"type":              "manual_payment",
			"payload": map[string]any{
				"member_id": member.ID,
				"amount":    3500,
				"paid_at":   today,
				"method":    "cash",
				"notes":     "First sync",
			},
		}).
		AssertStatus(http.StatusConflict).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").Equals("code", "idempotency_mismatch").Etc()
		})
	client.ActingAs(&officer2).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": payReqID,
			"type":              "manual_payment",
			"payload":           payPayload,
		}).
		AssertStatus(http.StatusConflict).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").Equals("code", "idempotency_mismatch").Etc()
		})

	// 2. Expense replay checks.
	expReqID := uuid.New().String()
	expPayload := map[string]any{
		"amount":              2000,
		"description":         "Water bill",
		"spent_at":            today,
		"expense_category_id": cat1.ID,
	}
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": expReqID,
			"type":              "expense",
			"payload":           expPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Etc()
		})
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": expReqID,
			"type":              "expense",
			"payload":           expPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Equals("duplicate", true).Etc()
		})
	for _, mutated := range []map[string]any{
		{"amount": 2500, "description": "Water bill", "spent_at": today, "expense_category_id": cat1.ID},
		{"amount": 2000, "description": "Gas bill", "spent_at": today, "expense_category_id": cat1.ID},
		{"amount": 2000, "description": "Water bill", "spent_at": today, "expense_category_id": cat2.ID},
	} {
		client.ActingAs(&officer1).
			PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
				"client_request_id": expReqID,
				"type":              "expense",
				"payload":           mutated,
			}).
			AssertStatus(http.StatusConflict).
			AssertJSONMatches(func(j *webtest.JSON) {
				j.Equals("status", "conflict").Equals("code", "idempotency_mismatch").Etc()
			})
	}
	client.ActingAs(&officer2).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": expReqID,
			"type":              "expense",
			"payload":           expPayload,
		}).
		AssertStatus(http.StatusConflict).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").Equals("code", "idempotency_mismatch").Etc()
		})

	// 3. Fund adjustment replay checks.
	adjReqID := uuid.New().String()
	adjPayload := map[string]any{
		"amount":      1500,
		"description": "Opening float",
		"recorded_at": today,
	}
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": adjReqID,
			"type":              "fund_adjustment",
			"payload":           adjPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Etc()
		})
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": adjReqID,
			"type":              "fund_adjustment",
			"payload":           adjPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Equals("duplicate", true).Etc()
		})
	client.ActingAs(&officer1).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": adjReqID,
			"type":              "fund_adjustment",
			"payload": map[string]any{
				"amount":      1900,
				"description": "Opening float",
				"recorded_at": today,
			},
		}).
		AssertStatus(http.StatusConflict).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").Equals("code", "idempotency_mismatch").Etc()
		})
	client.ActingAs(&officer2).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": adjReqID,
			"type":              "fund_adjustment",
			"payload":           adjPayload,
		}).
		AssertStatus(http.StatusConflict).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").Equals("code", "idempotency_mismatch").Etc()
		})
}

func TestFundAdjustmentPeriodGuardRunsInsideTransactionAndOfflineSync(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Adj Period Lock Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	// Record an adjustment while February 2026 is still open.
	existingReqID := uuid.New().String()
	existingPayload := map[string]any{
		"amount":      750,
		"description": "Pre-close adjustment",
		"recorded_at": "2026-02-10",
	}
	client.ActingAs(&admin).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": existingReqID,
			"type":              "fund_adjustment",
			"payload":           existingPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Etc()
		})

	// Close February 2026.
	startsAt, _ := date.Parse("2026-02-01")
	endsAt, _ := date.Parse("2026-02-28")
	now := time.Now().UTC()
	period := models.ReconciliationPeriod{
		FamilyID: fam.ID,
		StartsAt: startsAt,
		EndsAt:   endsAt,
		Status:   enums.ReconciliationPeriodStatusClosed,
		ClosedAt: &now,
		ClosedBy: &admin.ID,
	}
	if err := model.Create(ctx, &period); err != nil {
		t.Fatalf("create closed period: %v", err)
	}

	// Direct HTTP POST into the closed period must be rejected with a recorded_at error.
	httpReqID := uuid.New().String()
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/fund-adjustments").
		Post("/f/"+fam.Slug+"/fund-adjustments", url.Values{
			"amount":          {"500"},
			"description":     {"Closed period adjustment"},
			"recorded_at":     {"2026-02-15"},
			"idempotency_key": {httpReqID},
		}).
		AssertRedirectBackWithErrors("recorded_at")
	client.AssertDatabaseMissing("fund_adjustments", db.Values{"family_id": fam.ID, "idempotency_key": httpReqID})

	// Offline sync into the closed period must return 409 closed_period.
	offlineReqID := uuid.New().String()
	client.ActingAs(&admin).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": offlineReqID,
			"type":              "fund_adjustment",
			"payload": map[string]any{
				"amount":      500,
				"description": "Closed offline adjustment",
				"recorded_at": "2026-02-15",
			},
		}).
		AssertStatus(http.StatusConflict).
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "conflict").Equals("code", "closed_period").Etc()
		})
	client.AssertDatabaseMissing("fund_adjustments", db.Values{"family_id": fam.ID, "idempotency_key": offlineReqID})

	// Exact replay of the pre-close adjustment still succeeds as a duplicate.
	client.ActingAs(&admin).
		PostJSON("/f/"+fam.Slug+"/offline-sync", map[string]any{
			"client_request_id": existingReqID,
			"type":              "fund_adjustment",
			"payload":           existingPayload,
		}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("status", "completed").Equals("duplicate", true).Etc()
		})
}

func TestContributionReminderPreservesEmptyChannelsAndTypePreferences(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	mailtest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Reminder Prefs Family", planID: &plan.ID})
	member, memRow := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	// Explicitly disable all external reminder channels.
	client.ActingAs(&member).
		From("/f/"+fam.Slug+"/notifications").
		PutJSON("/f/"+fam.Slug+"/notifications/reminder-preferences", map[string]any{
			"channels": []string{},
		}).
		AssertRedirectBackWithoutErrors()

	unrestricted := notifications.NewContributionReminderNotification(contrib, fam, "reminder")
	got := unrestricted.ResolveChannels(ctx, &member)
	if !slices.Equal(got, []string{"database"}) {
		t.Fatalf("empty channels ResolveChannels = %v, want [database]", got)
	}
	if mailOnly := unrestricted.OnlyChannels("mail").ResolveChannels(ctx, &member); len(mailOnly) != 0 {
		t.Fatalf("empty channels OnlyChannels(mail) = %v, want []", mailOnly)
	}

	client.ActingAs(&member).
		Get("/f/" + fam.Slug + "/notifications").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Count("reminderChannels", 0).Etc()
		})

	// Enable mail+whatsapp channels, but disable contribution_due (keep only contribution_follow_up).
	client.ActingAs(&member).
		From("/f/"+fam.Slug+"/notifications").
		PutJSON("/f/"+fam.Slug+"/notifications/reminder-preferences", map[string]any{
			"channels":       []string{"mail", "whatsapp"},
			"reminder_types": []string{"contribution_follow_up"},
		}).
		AssertRedirectBackWithoutErrors()

	dueNotif := notifications.NewContributionReminderNotification(contrib, fam, "reminder")
	if dueCh := dueNotif.ResolveChannels(ctx, &member); !slices.Equal(dueCh, []string{"database"}) {
		t.Fatalf("disabled contribution_due ResolveChannels = %v, want [database]", dueCh)
	}
	if dueMail := dueNotif.OnlyChannels("mail").ResolveChannels(ctx, &member); len(dueMail) != 0 {
		t.Fatalf("disabled contribution_due OnlyChannels(mail) = %v, want []", dueMail)
	}

	followUpNotif := notifications.NewContributionReminderNotification(contrib, fam, "follow_up")
	fuCh := followUpNotif.ResolveChannels(ctx, &member)
	for _, want := range []string{"database", "mail", "whatsapp"} {
		if !slices.Contains(fuCh, want) {
			t.Fatalf("enabled contribution_follow_up ResolveChannels = %v, missing %q", fuCh, want)
		}
	}

	// Verify queued mail delivery whose reminder type is now disabled becomes "unavailable".
	del := models.ContributionReminderDelivery{
		ContributionID: contrib.ID,
		ReminderType:   "reminder",
		Channel:        "mail",
		Status:         "queued",
	}
	if err := model.Create(ctx, &del); err != nil {
		t.Fatalf("create delivery: %v", err)
	}
	if err := (notifications.SendContributionReminder{DeliveryID: del.ID}).Handle(ctx); err != nil {
		t.Fatalf("SendContributionReminder.Handle: %v", err)
	}
	reloadedDel, err := model.Find[models.ContributionReminderDelivery](ctx, del.ID)
	if err != nil {
		t.Fatalf("reload delivery: %v", err)
	}
	if reloadedDel.Status != "unavailable" {
		t.Fatalf("delivery status = %q, want unavailable", reloadedDel.Status)
	}
	_ = memRow
}

func TestContributionReminderFiltersByPlanEntitlements(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	freeFeatures := db.JSON[[]string]{V: plans.FreeFeatures()}
	freeLimit := plans.FreeMemberLimit
	isActive := true
	freePlan := models.PlatformPlan{
		Slug:       "free-rem-test-" + uuid.New().String()[:8],
		Name:       "Free",
		IsActive:   &isActive,
		MaxMembers: &freeLimit,
		Features:   &freeFeatures,
		Price:      0,
	}
	if err := model.Create(ctx, &freePlan); err != nil {
		t.Fatalf("create free plan: %v", err)
	}

	now := time.Now().UTC()
	past := now.Add(-48 * time.Hour)

	// 1. Free plan family with expired trial: only "database" allowed.
	freeFam := createFamily(t, client, familyOpts{name: "Free Reminder Family", planID: &freePlan.ID})
	if err := model.Update(ctx, &freeFam, db.Values{"trial_ends_at": past}); err != nil {
		t.Fatalf("expire freeFam trial: %v", err)
	}
	freeFam.TrialEndsAt = &past
	freeMember, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &freeFam})
	freeContrib := createContribution(t, client, freeFam, freeMember, now.Year(), int(now.Month()), 5000)

	freeNotif := notifications.NewContributionReminderNotification(freeContrib, freeFam, "reminder")
	if got := freeNotif.ResolveChannels(ctx, &freeMember); !slices.Equal(got, []string{"database"}) {
		t.Fatalf("free plan ResolveChannels = %v, want [database]", got)
	}
	for _, ch := range []string{"mail", "whatsapp", "webpush"} {
		if got := freeNotif.OnlyChannels(ch).ResolveChannels(ctx, &freeMember); len(got) != 0 {
			t.Fatalf("free plan OnlyChannels(%s) = %v, want []", ch, got)
		}
	}

	// 2. Paid plan family whose subscription is inactive and trial expired: only "database" allowed.
	paidPlan := createOrganizationPlan(t, client)
	inactiveFam := createFamily(t, client, familyOpts{name: "Inactive Reminder Family", planID: &paidPlan.ID})
	if err := model.Update(ctx, &inactiveFam, db.Values{
		"trial_ends_at":       past,
		"subscription_status": "past_due",
	}); err != nil {
		t.Fatalf("set inactiveFam status: %v", err)
	}
	inactiveFam.TrialEndsAt = &past
	inactiveFam.SubscriptionStatus = "past_due"
	inactiveMember, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &inactiveFam})
	inactiveContrib := createContribution(t, client, inactiveFam, inactiveMember, now.Year(), int(now.Month()), 5000)

	inactiveNotif := notifications.NewContributionReminderNotification(inactiveContrib, inactiveFam, "reminder")
	if got := inactiveNotif.ResolveChannels(ctx, &inactiveMember); !slices.Equal(got, []string{"database"}) {
		t.Fatalf("inactive paid plan ResolveChannels = %v, want [database]", got)
	}

	// 3. Active paid plan family: all external channels + database allowed.
	activeFam := createFamily(t, client, familyOpts{name: "Active Reminder Family", planID: &paidPlan.ID})
	activeMember, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &activeFam})
	activeContrib := createContribution(t, client, activeFam, activeMember, now.Year(), int(now.Month()), 5000)

	activeCh := notifications.NewContributionReminderNotification(activeContrib, activeFam, "reminder").
		ResolveChannels(ctx, &activeMember)
	for _, want := range []string{"database", "mail", "whatsapp", "webpush"} {
		if !slices.Contains(activeCh, want) {
			t.Fatalf("active paid plan ResolveChannels = %v, missing %q", activeCh, want)
		}
	}
}

func TestQueueContributionReminderCreatesDatabaseNotification(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	queued := queuetest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "DB Notif Family", planID: &plan.ID})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	notif := notifications.NewContributionReminderNotification(contrib, fam, "reminder")
	if err := notifications.NewQueueContributionReminder(nil).Queue(ctx, &member, notif); err != nil {
		t.Fatalf("Queue: %v", err)
	}

	client.AssertDatabaseHas("notifications", db.Values{
		"notifiable_type": model.MorphName[models.User](),
		"notifiable_id":   member.ID,
		"type":            "App\\Notifications\\ContributionReminderNotification",
	})
	client.AssertDatabaseHas("contribution_reminder_deliveries", db.Values{
		"contribution_id": contrib.ID,
		"reminder_type":   "reminder",
		"channel":         "database",
		"status":          "accepted",
	})
	queued.AssertPushed(func(j queuetest.Job[notifications.SendContributionReminder]) bool {
		return j.Job.DeliveryID > 0
	})

	client.ActingAs(&member).
		Get("/f/" + fam.Slug + "/notifications").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Scope("notificationSummary", func(s *webtest.JSON) {
				s.Equals("total", 1).
					Equals("unread", 1).
					Equals("reminders", 1).
					Etc()
			}).
				Scope("notificationFeed", func(f *webtest.JSON) {
					f.Count("data", 1).
						First("data", func(item *webtest.JSON) {
							item.Scope("data", func(d *webtest.JSON) {
								d.Equals("type", "reminder").
									Equals("contribution_id", contrib.ID).
									Has("title").
									Has("message").
									Has("url").
									Etc()
							}).Etc()
						}).
						Etc()
				}).
				Etc()
		})
}

func TestPaystackOnlineSettlementQueuesReceiptsAndSkipsReplays(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	queued := queuetest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Paystack Receipt Family", planID: &plan.ID})
	waMember, _ := createUser(t, client, userOpts{name: "WA Online Member", role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	phone := "+2348011112222"
	if err := model.Update(ctx, &waMember, db.Values{
		"whatsapp_phone":       phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		t.Fatalf("update waMember: %v", err)
	}
	createContribution(t, client, fam, waMember, now.Year(), int(now.Month()), 5000)

	gross := int64(500000)
	txModel := models.PaystackTransaction{
		Reference:       "ps_receipt_online_1",
		UserID:          waMember.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeContribution,
		Amount:          5000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &gross,
	}
	if err := model.Create(ctx, &txModel); err != nil {
		t.Fatalf("create txModel: %v", err)
	}

	svc := paystack.NewContributionSettlementService(nil)
	providerData := map[string]any{
		"status":  "success",
		"amount":  float64(gross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	}
	settled, err := svc.Settle(ctx, txModel.Reference, providerData)
	if err != nil {
		t.Fatalf("Settle online contribution: %v", err)
	}
	if settled.PaymentBatchID == nil {
		t.Fatal("expected PaymentBatchID on settled transaction")
	}

	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": *settled.PaymentBatchID,
		"channel":          "mail",
		"status":           "queued",
	})
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": *settled.PaymentBatchID,
		"channel":          "whatsapp",
		"status":           "queued",
	})
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == *settled.PaymentBatchID && j.Job.Channel == "mail"
	})
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == *settled.PaymentBatchID && j.Job.Channel == "whatsapp"
	})
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](2)

	// Replaying settlement must NOT push duplicate receipt jobs.
	if _, err := svc.Settle(ctx, txModel.Reference, providerData); err != nil {
		t.Fatalf("Settle replay: %v", err)
	}
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](2)

	// Autopay for member without verified WhatsApp queues mail only and marks whatsapp unavailable.
	mailOnlyMember, _ := createUser(t, client, userOpts{name: "Autopay Mail Only", role: enums.RoleMember, family: &fam})
	createContribution(t, client, fam, mailOnlyMember, now.Year(), int(now.Month()), 3000)
	autoGross := int64(300000)
	autoTx := models.PaystackTransaction{
		Reference:       "ps_receipt_autopay_1",
		UserID:          mailOnlyMember.ID,
		FamilyID:        fam.ID,
		Type:            enums.TransactionTypeAutopay,
		Amount:          3000,
		Status:          enums.TransactionStatusInitiated,
		GrossAmountKobo: &autoGross,
	}
	if err := model.Create(ctx, &autoTx); err != nil {
		t.Fatalf("create autoTx: %v", err)
	}
	autoSettled, err := svc.Settle(ctx, autoTx.Reference, map[string]any{
		"status":  "success",
		"amount":  float64(autoGross),
		"fees":    float64(0),
		"paid_at": now.Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("Settle autopay: %v", err)
	}
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": *autoSettled.PaymentBatchID,
		"channel":          "mail",
		"status":           "queued",
	})
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": *autoSettled.PaymentBatchID,
		"channel":          "whatsapp",
		"status":           "unavailable",
	})
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](3)
}

func TestArchiveExportIncludesBankReconciliationAndSettlementData(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Archive Export Family", planID: &plan.ID})
	admin, mem := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	otherFam := createFamily(t, client, familyOpts{name: "Other Archive Family", planID: &plan.ID})
	otherAdmin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &otherFam})

	today := date.Of(time.Now().UTC())
	desc := "ARCHIVE-BANK-LINE"
	ref := "ARCHIVE-REF-1"
	imp := models.ReconciliationImport{
		FamilyID:        fam.ID,
		UploadedBy:      &admin.ID,
		Disk:            "local",
		Path:            "statements/archive.csv",
		OriginalName:    "archive.csv",
		MimeType:        "text/csv",
		Size:            64,
		FileFingerprint: "fp-archive-1",
		Delimiter:       ",",
		Headers:         db.JSON[[]string]{V: []string{"date", "amount"}},
		PreviewRows:     db.JSON[[]map[string]*string]{V: []map[string]*string{}},
		Status:          enums.ReconciliationImportStatusImported,
		RowCount:        1,
		ImportedCount:   1,
	}
	if err := model.Create(ctx, &imp); err != nil {
		t.Fatalf("create imp: %v", err)
	}
	bt := models.BankTransaction{
		FamilyID:               fam.ID,
		ReconciliationImportID: imp.ID,
		RowNumber:              1,
		Direction:              enums.BankTransactionDirectionCredit,
		TransactedAt:           today,
		Amount:                 9500,
		Reference:              &ref,
		Description:            &desc,
		RawData:                db.JSON[map[string]*string]{V: map[string]*string{"description": &desc}},
		RowFingerprint:         "fp-archive-bt-1",
		Status:                 enums.ReconciliationStatusMatched,
	}
	if err := model.Create(ctx, &bt); err != nil {
		t.Fatalf("create bt: %v", err)
	}
	batch := models.PaymentBatch{
		FamilyID:           fam.ID,
		FamilyMembershipID: &mem.ID,
		MemberName:         admin.Name,
		TotalAmount:        9500,
		PaidAt:             today,
		Method:             enums.PaymentMethodPaystack,
		Source:             enums.PaymentSourcePaystack,
		RecordedBy:         &admin.ID,
		ReceiptNumber:      1,
		IdempotencyKey:     "archive-batch-1",
	}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	link := models.ReconciliationLink{
		FamilyID:          fam.ID,
		BankTransactionID: bt.ID,
		ReconcilableType:  models.PaymentBatchMorphType,
		ReconcilableID:    batch.ID,
		Amount:            9500,
		CreatedBy:         &admin.ID,
	}
	if err := model.Create(ctx, &link); err != nil {
		t.Fatalf("create link: %v", err)
	}

	psTx := models.PaystackTransaction{
		Reference:      "ps_archive_1",
		UserID:         admin.ID,
		FamilyID:       fam.ID,
		Type:           enums.TransactionTypeContribution,
		Amount:         9500,
		Status:         enums.TransactionStatusAllocated,
		PaymentBatchID: &batch.ID,
	}
	if err := model.Create(ctx, &psTx); err != nil {
		t.Fatalf("create psTx: %v", err)
	}
	group := models.ProviderSettlementGroup{
		FamilyID:          fam.ID,
		BankTransactionID: &bt.ID,
		Provider:          "paystack",
		Reference:         "SET-ARCHIVE-1",
		SettledAt:         today,
		GrossAmount:       10000,
		FeeAmount:         500,
		NetAmount:         9500,
		CreatedBy:         &admin.ID,
	}
	if err := model.Create(ctx, &group); err != nil {
		t.Fatalf("create group: %v", err)
	}
	item := models.ProviderSettlementItem{
		ProviderSettlementGroupID: group.ID,
		PaystackTransactionID:     psTx.ID,
		PaymentBatchID:            batch.ID,
		GrossAmount:               10000,
		FeeAmount:                 500,
		NetAmount:                 9500,
	}
	if err := model.Create(ctx, &item); err != nil {
		t.Fatalf("create item: %v", err)
	}

	// Other family records must NOT leak into fam's archive export.
	otherImp := models.ReconciliationImport{
		FamilyID:        otherFam.ID,
		UploadedBy:      &otherAdmin.ID,
		Disk:            "local",
		Path:            "statements/other.csv",
		OriginalName:    "other.csv",
		MimeType:        "text/csv",
		Size:            32,
		FileFingerprint: "fp-archive-other",
		Delimiter:       ",",
		Headers:         db.JSON[[]string]{V: []string{"date"}},
		PreviewRows:     db.JSON[[]map[string]*string]{V: []map[string]*string{}},
		Status:          enums.ReconciliationImportStatusImported,
	}
	if err := model.Create(ctx, &otherImp); err != nil {
		t.Fatalf("create otherImp: %v", err)
	}
	otherGroup := models.ProviderSettlementGroup{
		FamilyID:    otherFam.ID,
		Provider:    "paystack",
		Reference:   "SET-OTHER-1",
		SettledAt:   today,
		GrossAmount: 1000,
		FeeAmount:   0,
		NetAmount:   1000,
		CreatedBy:   &otherAdmin.ID,
	}
	if err := model.Create(ctx, &otherGroup); err != nil {
		t.Fatalf("create otherGroup: %v", err)
	}

	res := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/family/archive/export").
		AssertOK()

	var exported struct {
		Family struct {
			ReconciliationImports []struct {
				ID           int64 `json:"id"`
				Transactions []struct {
					ID    int64 `json:"id"`
					Links []struct {
						ID     int64 `json:"id"`
						Amount int64 `json:"amount"`
					} `json:"links"`
				} `json:"transactions"`
			} `json:"reconciliation_imports"`
			ProviderSettlementGroups []struct {
				ID    int64 `json:"id"`
				Items []struct {
					ID        int64 `json:"id"`
					NetAmount int64 `json:"net_amount"`
				} `json:"items"`
			} `json:"provider_settlement_groups"`
		} `json:"family"`
	}
	if err := json.Unmarshal([]byte(res.Body), &exported); err != nil {
		t.Fatalf("unmarshal archive export: %v", err)
	}

	if len(exported.Family.ReconciliationImports) != 1 || exported.Family.ReconciliationImports[0].ID != imp.ID {
		t.Fatalf("reconciliation_imports = %+v, want single import id=%d", exported.Family.ReconciliationImports, imp.ID)
	}
	txs := exported.Family.ReconciliationImports[0].Transactions
	if len(txs) != 1 || txs[0].ID != bt.ID {
		t.Fatalf("transactions = %+v, want single bt id=%d", txs, bt.ID)
	}
	if len(txs[0].Links) != 1 || txs[0].Links[0].ID != link.ID || txs[0].Links[0].Amount != 9500 {
		t.Fatalf("links = %+v, want single link id=%d amount=9500", txs[0].Links, link.ID)
	}
	groups := exported.Family.ProviderSettlementGroups
	if len(groups) != 1 || groups[0].ID != group.ID {
		t.Fatalf("provider_settlement_groups = %+v, want single group id=%d", groups, group.ID)
	}
	if len(groups[0].Items) != 1 || groups[0].Items[0].ID != item.ID || groups[0].Items[0].NetAmount != 9500 {
		t.Fatalf("settlement items = %+v, want single item id=%d net=9500", groups[0].Items, item.ID)
	}
}

func TestAnnualReportExcludesReversedAndCorrectedPayments(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	queuetest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Annual Report Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	createContribution(t, client, fam, member, 2026, 1, 5000)
	paidAt, _ := date.Parse("2026-01-15")
	origBatch, err := finance.CreateBatch(ctx, finance.CreateBatchInput{
		Member:         &member,
		Family:         &fam,
		RecordedBy:     &admin,
		Amount:         5000,
		PaidAt:         paidAt,
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceManual,
		IdempotencyKey: uuid.New().String(),
	})
	if err != nil {
		t.Fatalf("CreateBatch orig: %v", err)
	}

	targetYear := int64(2026)
	targetMonth := int64(1)
	if _, err := finance.CorrectPaymentBatch(
		ctx, origBatch, &admin, "Entered wrong amount",
		3000, paidAt, enums.PaymentMethodCash, nil, nil,
		&targetYear, &targetMonth, uuid.New().String(),
	); err != nil {
		t.Fatalf("CorrectPaymentBatch: %v", err)
	}

	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/annual?year=2026").
		AssertOK().
		AssertInertia("Reports/Annual").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Scope("total", func(tot *webtest.JSON) {
				tot.Equals("expected", 5000).
					Equals("collected", 3000).
					Equals("outstanding", 2000).
					Equals("collection_rate", 60).
					Etc()
			}).
				First("monthly_breakdown", func(jan *webtest.JSON) {
					jan.Equals("month", 1).
						Equals("expected", 5000).
						Equals("collected", 3000).
						Equals("outstanding", 2000).
						Equals("collection_rate", 60).
						Etc()
				}).
				Etc()
		})
}

func TestMonthlyContributionReviewAndReportPreserveHistoricalCategories(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Historical Review Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, mem := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	studentCat := models.FamilyCategory{
		FamilyID:      fam.ID,
		Name:          "Student",
		Slug:          "student",
		MonthlyAmount: 2000,
	}
	if err := model.Create(ctx, &studentCat); err != nil {
		t.Fatalf("create student category: %v", err)
	}
	employedCat := models.FamilyCategory{
		FamilyID:      fam.ID,
		Name:          "Employed",
		Slug:          "employed",
		MonthlyAmount: 5000,
	}
	if err := model.Create(ctx, &employedCat); err != nil {
		t.Fatalf("create employed category: %v", err)
	}

	jan1, _ := date.Parse("2026-01-01")
	feb28, _ := date.Parse("2026-02-28")
	mar1, _ := date.Parse("2026-03-01")
	oldAssign := models.FamilyMembershipCategoryAssignment{
		FamilyMembershipID: mem.ID,
		FamilyCategoryID:   studentCat.ID,
		AssignedBy:         &admin.ID,
		CategoryName:       studentCat.Name,
		CategorySlug:       studentCat.Slug,
		MonthlyAmount:      studentCat.MonthlyAmount,
		EffectiveFrom:      jan1,
		EffectiveUntil:     &feb28,
	}
	if err := model.Create(ctx, &oldAssign); err != nil {
		t.Fatalf("create oldAssign: %v", err)
	}
	newAssign := models.FamilyMembershipCategoryAssignment{
		FamilyMembershipID: mem.ID,
		FamilyCategoryID:   employedCat.ID,
		AssignedBy:         &admin.ID,
		CategoryName:       employedCat.Name,
		CategorySlug:       employedCat.Slug,
		MonthlyAmount:      employedCat.MonthlyAmount,
		EffectiveFrom:      mar1,
	}
	if err := model.Create(ctx, &newAssign); err != nil {
		t.Fatalf("create newAssign: %v", err)
	}
	if err := model.Update(ctx, mem, db.Values{"family_category_id": employedCat.ID}); err != nil {
		t.Fatalf("update member category to employed: %v", err)
	}

	// January contribution saved with historical Student snapshot.
	janSlug := studentCat.Slug
	janName := studentCat.Name
	janAmt := studentCat.MonthlyAmount
	dueJan := models.ContributionDueDateForMonth(2026, 1, 15)
	fid := fam.ID
	janContrib := models.Contribution{
		FamilyID:         &fid,
		FamilyCategoryID: &studentCat.ID,
		CategoryName:     &janName,
		CategorySlug:     &janSlug,
		CategoryAmount:   &janAmt,
		UserID:           member.ID,
		Year:             2026,
		Month:            1,
		ExpectedAmount:   2000,
		DueDate:          &dueJan,
	}
	if err := model.Create(ctx, &janContrib); err != nil {
		t.Fatalf("create janContrib: %v", err)
	}

	// Monthly report for January must report Student, not Employed.
	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/monthly?year=2026&month=1").
		AssertOK().
		AssertInertia("Reports/Monthly").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Scope("by_category", func(cats *webtest.JSON) {
				cats.Missing("employed").
					Scope("student", func(st *webtest.JSON) {
						st.Equals("label", "Student").
							Equals("expected", 2000).
							Equals("count", 1).
							Etc()
					}).
					Etc()
			}).Etc()
		})

	// February has no contribution row yet: falls back to effective historical assignment (Student).
	febReview, err := finance.BuildContributionReview(ctx, &fam, finance.ContributionReviewFilters{Year: 2026, Month: 2})
	if err != nil {
		t.Fatalf("BuildContributionReview Feb: %v", err)
	}
	foundFebMember := false
	for _, row := range febReview.Rows {
		if row.UserID == member.ID {
			foundFebMember = true
			if row.Category != "student" || row.CategoryLabel != "Student" || row.ExpectedAmount != 2000 {
				t.Fatalf("Feb review row = %+v, want student/Student/2000", row)
			}
		}
	}
	if !foundFebMember {
		t.Fatal("member missing from Feb review")
	}

	// March resolves to the new Employed assignment.
	marReview, err := finance.BuildContributionReview(ctx, &fam, finance.ContributionReviewFilters{Year: 2026, Month: 3})
	if err != nil {
		t.Fatalf("BuildContributionReview Mar: %v", err)
	}
	foundMarMember := false
	for _, row := range marReview.Rows {
		if row.UserID == member.ID {
			foundMarMember = true
			if row.Category != "employed" || row.CategoryLabel != "Employed" || row.ExpectedAmount != 5000 {
				t.Fatalf("Mar review row = %+v, want employed/Employed/5000", row)
			}
		}
	}
	if !foundMarMember {
		t.Fatal("member missing from Mar review")
	}
}

func TestReportExportLinksDownloadValidCSV(t *testing.T) {
	client := newDefaultClient(t)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "CSV Export Links Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{name: "Ada Export", role: enums.RoleMember, family: &fam})

	createContribution(t, client, fam, member, 2026, 3, 5000)

	monthlyRes := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/export?type=contribution_register&format=csv&year=2026&month=3").
		AssertOK()
	if ct := monthlyRes.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("monthly CSV Content-Type = %q, want text/csv", ct)
	}
	if !strings.Contains(monthlyRes.Body, "Ada Export") {
		t.Fatalf("monthly CSV missing member name, body=%q", monthlyRes.Body)
	}

	annualRes := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/export?type=contribution_register&format=csv&year=2026").
		AssertOK()
	if ct := annualRes.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("annual CSV Content-Type = %q, want text/csv", ct)
	}
}

func TestGoalProgressRespectsGoalReportingWindow(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Goal Window Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	today := date.Of(now)
	addDays := func(d int) date.Date {
		return date.Of(time.Date(today.Year, today.Month, today.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, d))
	}

	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 30000)
	addPayment := func(amount int64, paidAt date.Date) {
		p := models.Payment{
			ContributionID: contrib.ID,
			Amount:         amount,
			PaidAt:         paidAt,
			RecordedBy:     &admin.ID,
		}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatalf("create payment %d on %s: %v", amount, paidAt, err)
		}
	}
	fid := fam.ID
	addExpense := func(amount int64, spentAt date.Date, desc string) {
		e := models.Expense{
			FamilyID:    &fid,
			Amount:      amount,
			Description: desc,
			SpentAt:     spentAt,
			RecordedBy:  &admin.ID,
		}
		if err := model.Create(ctx, &e); err != nil {
			t.Fatalf("create expense %d on %s: %v", amount, spentAt, err)
		}
	}
	addAdjustment := func(amount int64, recordedAt date.Date, desc string) {
		a := models.FundAdjustment{
			FamilyID:    &fid,
			Amount:      amount,
			Description: desc,
			RecordedAt:  recordedAt,
			RecordedBy:  &admin.ID,
		}
		if err := model.Create(ctx, &a); err != nil {
			t.Fatalf("create adjustment %d on %s: %v", amount, recordedAt, err)
		}
	}

	// Before goal start (today - 40d)
	addPayment(1000, addDays(-40))
	addExpense(200, addDays(-40), "Old expense")
	addAdjustment(300, addDays(-40), "Old adjustment")

	// Inside both goals (today - 10d)
	addPayment(4000, addDays(-10))
	addExpense(500, addDays(-10), "Window expense")
	addAdjustment(200, addDays(-10), "Window adjustment")

	// After overdue goal deadline (-5d) but still <= today (today - 2d)
	addPayment(6000, addDays(-2))

	// Future-dated (today + 5d)
	addPayment(7000, addDays(5))

	netGoal := models.FamilyGoal{
		FamilyID:       fam.ID,
		CreatedBy:      &admin.ID,
		Name:           "Active Net Savings",
		Measure:        enums.GoalMeasureNetSavings,
		TargetAmount:   10000,
		StartsOn:       addDays(-20),
		Deadline:       addDays(20),
		IdempotencyKey: uuid.New(),
	}
	overdueGoal := models.FamilyGoal{
		FamilyID:       fam.ID,
		CreatedBy:      &admin.ID,
		Name:           "Overdue Contributions",
		Measure:        enums.GoalMeasureContributions,
		TargetAmount:   10000,
		StartsOn:       addDays(-20),
		Deadline:       addDays(-5),
		IdempotencyKey: uuid.New(),
	}
	upcomingGoal := models.FamilyGoal{
		FamilyID:       fam.ID,
		CreatedBy:      &admin.ID,
		Name:           "Upcoming Net Savings",
		Measure:        enums.GoalMeasureNetSavings,
		TargetAmount:   5000,
		StartsOn:       addDays(10),
		Deadline:       addDays(40),
		IdempotencyKey: uuid.New(),
	}
	for _, g := range []*models.FamilyGoal{&netGoal, &overdueGoal, &upcomingGoal} {
		if err := model.Create(ctx, g); err != nil {
			t.Fatalf("create goal %q: %v", g.Name, err)
		}
	}

	rows, err := finance.ListGoalProgress(ctx, &fam)
	if err != nil {
		t.Fatalf("ListGoalProgress: %v", err)
	}
	byName := make(map[string]finance.GoalProgressRow, len(rows))
	for _, r := range rows {
		byName[r.Goal.Name] = r
	}

	if got := byName["Active Net Savings"].CurrentAmount; got != 9700 {
		t.Fatalf("Active Net Savings current = %d, want 9700", got)
	}
	if got := byName["Overdue Contributions"].CurrentAmount; got != 4000 {
		t.Fatalf("Overdue Contributions current = %d, want 4000", got)
	}
	if got := byName["Upcoming Net Savings"]; got.CurrentAmount != 0 || got.ProgressPct != 0 {
		t.Fatalf("Upcoming Net Savings = (%d, %.1f%%), want (0, 0.0%%)", got.CurrentAmount, got.ProgressPct)
	}
}

func TestInvitationAcceptanceRejectsArchivedAndSuspendedFamilies(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	homeFam := createFamily(t, client, familyOpts{name: "Home Inv Family", planID: &plan.ID})
	invitee, _ := createUser(t, client, userOpts{name: "Invitee User", email: "invitee@familyfund.test", role: enums.RoleMember, family: &homeFam})

	archivedFam := createFamily(t, client, familyOpts{name: "Archived Inv Family", planID: &plan.ID, archived: true})
	suspendedFam := createFamily(t, client, familyOpts{name: "Suspended Inv Family", planID: &plan.ID, suspended: true})

	expires := time.Now().UTC().Add(48 * time.Hour)
	email := invitee.Email
	archInv := models.FamilyInvitation{
		FamilyID:       archivedFam.ID,
		Email:          &email,
		DeliveryMethod: enums.InvitationDeliveryMethodEmail,
		Role:           enums.RoleMember,
		Token:          "tok-archived-" + uuid.New().String()[:8],
		ExpiresAt:      expires,
	}
	if err := model.Create(ctx, &archInv); err != nil {
		t.Fatalf("create archInv: %v", err)
	}
	suspInv := models.FamilyInvitation{
		FamilyID:       suspendedFam.ID,
		Email:          &email,
		DeliveryMethod: enums.InvitationDeliveryMethodEmail,
		Role:           enums.RoleMember,
		Token:          "tok-suspended-" + uuid.New().String()[:8],
		ExpiresAt:      expires,
	}
	if err := model.Create(ctx, &suspInv); err != nil {
		t.Fatalf("create suspInv: %v", err)
	}

	// Authenticated matching user cannot accept invitations for archived or suspended families.
	for _, tc := range []struct {
		name string
		fam  models.Family
		inv  models.FamilyInvitation
	}{
		{"archived", archivedFam, archInv},
		{"suspended", suspendedFam, suspInv},
	} {
		client.WithoutRedirects().ActingAs(&invitee).
			Get("/invitations/" + tc.inv.Token + "/accept").
			AssertStatus(http.StatusFound).
			AssertRedirect("/")
		client.AssertDatabaseMissing("family_members", db.Values{
			"family_id": tc.fam.ID,
			"user_id":   invitee.ID,
		})
		reloadedInv, err := model.Find[models.FamilyInvitation](ctx, tc.inv.ID)
		if err != nil {
			t.Fatalf("reload %s inv: %v", tc.name, err)
		}
		if reloadedInv.AcceptedAt != nil {
			t.Fatalf("%s invitation should remain unaccepted, got %v", tc.name, reloadedInv.AcceptedAt)
		}
	}

	reloadedInvitee, err := model.Find[models.User](ctx, invitee.ID)
	if err != nil {
		t.Fatalf("reload invitee: %v", err)
	}
	if reloadedInvitee.CurrentFamilyID == nil || *reloadedInvitee.CurrentFamilyID != homeFam.ID {
		t.Fatalf("invitee current_family_id = %v, want %d", reloadedInvitee.CurrentFamilyID, homeFam.ID)
	}

	// Unauthenticated visitor also redirects instead of seeing AcceptInvitation for archived family.
	client.WithoutRedirects().Get("/invitations/" + archInv.Token + "/accept").
		AssertStatus(http.StatusFound).
		AssertRedirect("/")
}

func TestInvitationRegistrationLocksAndRejectsReusedWhatsAppInvite(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	mailtest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "WA Invite Family", planID: &plan.ID})
	_, _ = createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	phone := "+2348099998888"
	expires := time.Now().UTC().Add(48 * time.Hour)
	waInv := models.FamilyInvitation{
		FamilyID:       fam.ID,
		DeliveryMethod: enums.InvitationDeliveryMethodWhatsApp,
		WhatsappPhone:  &phone,
		Role:           enums.RoleMember,
		Token:          "tok-wa-lock-" + uuid.New().String()[:8],
		ExpiresAt:      expires,
	}
	if err := model.Create(ctx, &waInv); err != nil {
		t.Fatalf("create waInv: %v", err)
	}

	browser1 := client.NewBrowser().WithoutRedirects()
	browser1.WithHeader("X-Inertia", "true").From("/register").
		Post("/register", url.Values{
			"name":                  {"First Invitee"},
			"email":                 {"first.wa@familyfund.test"},
			"password":              {"StrongPass123!@#"},
			"password_confirmation": {"StrongPass123!@#"},
			"invitation_token":      {waInv.Token},
		}).
		AssertHeaderMissing("X-Inertia-Location").
		AssertStatus(http.StatusFound)

	reloadedInv, err := model.Find[models.FamilyInvitation](ctx, waInv.ID)
	if err != nil {
		t.Fatalf("reload waInv: %v", err)
	}
	if reloadedInv.AcceptedAt == nil {
		t.Fatal("expected waInv to be marked accepted after first registration")
	}

	// Second registration with a different email reusing the same WhatsApp token must be rejected.
	browser2 := client.NewBrowser().WithoutRedirects()
	browser2.From("/register").
		Post("/register", url.Values{
			"name":                  {"Second Invitee"},
			"email":                 {"second.wa@familyfund.test"},
			"password":              {"StrongPass123!@#"},
			"password_confirmation": {"StrongPass123!@#"},
			"invitation_token":      {waInv.Token},
		}).
		AssertRedirectBackWithErrors("invitation_token")
	client.AssertDatabaseMissing("users", db.Values{"email": "second.wa@familyfund.test"})

	// Registration against a family already at its member limit must fail and leave invite pending.
	isActive := true
	maxOne := int64(1)
	feats := db.JSON[[]string]{V: plans.FreeFeatures()}
	oneMemberPlan := models.PlatformPlan{
		Slug:       "one-member-" + uuid.New().String()[:8],
		Name:       "One Member",
		IsActive:   &isActive,
		MaxMembers: &maxOne,
		Features:   &feats,
		Price:      0,
	}
	if err := model.Create(ctx, &oneMemberPlan); err != nil {
		t.Fatalf("create oneMemberPlan: %v", err)
	}
	fullFam := createFamily(t, client, familyOpts{name: "Full Cap Family", planID: &oneMemberPlan.ID})
	past := time.Now().UTC().Add(-48 * time.Hour)
	if err := model.Update(ctx, &fullFam, db.Values{"trial_ends_at": past}); err != nil {
		t.Fatalf("expire fullFam trial: %v", err)
	}
	_, _ = createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fullFam})

	capEmail := "overflow@familyfund.test"
	capInv := models.FamilyInvitation{
		FamilyID:       fullFam.ID,
		Email:          &capEmail,
		DeliveryMethod: enums.InvitationDeliveryMethodEmail,
		Role:           enums.RoleMember,
		Token:          "tok-cap-" + uuid.New().String()[:8],
		ExpiresAt:      expires,
	}
	if err := model.Create(ctx, &capInv); err != nil {
		t.Fatalf("create capInv: %v", err)
	}

	browser3 := client.NewBrowser().WithoutRedirects()
	browser3.From("/register").
		Post("/register", url.Values{
			"name":                  {"Overflow Member"},
			"email":                 {capEmail},
			"password":              {"StrongPass123!@#"},
			"password_confirmation": {"StrongPass123!@#"},
			"invitation_token":      {capInv.Token},
		}).
		AssertRedirectBackWithErrors("invitation")
	client.AssertDatabaseMissing("users", db.Values{"email": capEmail})
	reloadedCapInv, err := model.Find[models.FamilyInvitation](ctx, capInv.ID)
	if err != nil {
		t.Fatalf("reload capInv: %v", err)
	}
	if reloadedCapInv.AcceptedAt != nil {
		t.Fatal("expected capInv to remain unaccepted")
	}
}

func TestArchivedFamilyPagePreservesSharedFamilySlug(t *testing.T) {
	client := newDefaultClient(t)

	plan := createOrganizationPlan(t, client)
	archivedFam := createFamily(t, client, familyOpts{name: "Slug Preserved Archive", planID: &plan.ID, archived: true})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &archivedFam})

	client.ActingAs(&admin).
		Get("/f/" + archivedFam.Slug + "/family/archive").
		AssertOK().
		AssertInertia("Family/Archived").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Scope("family", func(f *webtest.JSON) {
				f.Equals("slug", archivedFam.Slug).Etc()
			}).
				Scope("archive", func(a *webtest.JSON) {
					a.Equals("slug", archivedFam.Slug).
						Equals("name", archivedFam.Name).
						Has("archived_at").
						Etc()
				}).
				Etc()
		})
}

func TestCommittedSpendDetailsMatchBudgetSummaryApprovalEligibility(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Committed Budget Family", planID: &plan.ID})
	settings := db.JSON[map[string]any]{V: map[string]any{
		"enabled":   true,
		"threshold": 1000,
		"approvers": 1,
	}}
	if err := model.Update(ctx, &fam, db.Values{"expense_approval_settings": settings}); err != nil {
		t.Fatalf("update approval settings: %v", err)
	}
	fam.ExpenseApprovalSettings = &settings

	requester, _ := createUser(t, client, userOpts{name: "Requester", role: enums.RoleAdmin, family: &fam})
	approver, _ := createUser(t, client, userOpts{name: "Approver", role: enums.RoleFinancialSecretary, family: &fam})

	cat := models.ExpenseCategory{FamilyID: fam.ID, Name: "Utilities"}
	if err := model.Create(ctx, &cat); err != nil {
		t.Fatalf("create category: %v", err)
	}

	spentAt, _ := date.Parse("2026-03-10")
	// 1. Fully approved request (1/1 independent approval).
	approvedReq := models.ExpenseRequest{
		FamilyID:          fam.ID,
		RequestedBy:       &requester.ID,
		ExpenseCategoryID: &cat.ID,
		Amount:            3000,
		Description:       "Approved generator fuel",
		SpentAt:           spentAt,
		Status:            "approved",
		RequiredApprovals: 1,
		IdempotencyKey:    uuid.New(),
	}
	// 2. Pending request awaiting approval (0/1).
	pendingReq := models.ExpenseRequest{
		FamilyID:          fam.ID,
		RequestedBy:       &requester.ID,
		ExpenseCategoryID: &cat.ID,
		Amount:            4000,
		Description:       "Pending repair quote",
		SpentAt:           spentAt,
		Status:            "submitted",
		RequiredApprovals: 1,
		IdempotencyKey:    uuid.New(),
	}
	// 3. Under-approved request (1/2 snapshotted approvals).
	underApprovedReq := models.ExpenseRequest{
		FamilyID:          fam.ID,
		RequestedBy:       &requester.ID,
		ExpenseCategoryID: &cat.ID,
		Amount:            5000,
		Description:       "Under-approved roofing quote",
		SpentAt:           spentAt,
		Status:            "submitted",
		RequiredApprovals: 2,
		IdempotencyKey:    uuid.New(),
	}
	for _, r := range []*models.ExpenseRequest{&approvedReq, &pendingReq, &underApprovedReq} {
		if err := model.Create(ctx, r); err != nil {
			t.Fatalf("create request %q: %v", r.Description, err)
		}
	}

	for _, reqID := range []int64{approvedReq.ID, underApprovedReq.ID} {
		app := models.ExpenseApproval{
			FamilyID:         fam.ID,
			ExpenseRequestID: reqID,
			UserID:           approver.ID,
			Decision:         "approved",
		}
		if err := model.Create(ctx, &app); err != nil {
			t.Fatalf("create approval for req %d: %v", reqID, err)
		}
	}

	rows, err := expenses.BudgetSummary(ctx, &fam, "2026-03")
	if err != nil {
		t.Fatalf("BudgetSummary: %v", err)
	}
	var summaryCommitted int64
	for _, row := range rows {
		if row.CategoryID != nil && *row.CategoryID == cat.ID {
			summaryCommitted = row.Committed
		}
	}
	if summaryCommitted != 3000 {
		t.Fatalf("BudgetSummary committed = %d, want 3000", summaryCommitted)
	}

	client.ActingAs(&requester).
		Get("/f/" + fam.Slug + "/expense-budgets/details?month=2026-03&category=" + int64ToStr(cat.ID) + "&kind=committed").
		AssertOK().
		AssertInertia("Expenses/BudgetDetails").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Equals("total", 3000).
				Scope("entries", func(e *webtest.JSON) {
					e.Equals("total", 1).
						Count("data", 1).
						First("data", func(item *webtest.JSON) {
							item.Equals("id", approvedReq.ID).
								Equals("amount", 3000).
								Etc()
						}).
						Etc()
				}).
				Etc()
		})
}

func TestArchivedGoalsComputePeriodBoundedProgress(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Archived Goal Progress Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	today := date.Of(now)
	addDays := func(d int) date.Date {
		return date.Of(time.Date(today.Year, today.Month, today.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, d))
	}

	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 10000)
	// Payment inside window (4000) and after deadline (6000).
	for _, entry := range []struct {
		amount int64
		days   int
	}{
		{4000, -10},
		{6000, -2},
	} {
		p := models.Payment{
			ContributionID: contrib.ID,
			Amount:         entry.amount,
			PaidAt:         addDays(entry.days),
			RecordedBy:     &admin.ID,
		}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatalf("create payment %d: %v", entry.amount, err)
		}
	}

	archivedAt := now.Add(-time.Hour)
	archGoal := models.FamilyGoal{
		FamilyID:       fam.ID,
		CreatedBy:      &admin.ID,
		Name:           "Archived Funded Goal",
		Measure:        enums.GoalMeasureContributions,
		TargetAmount:   8000,
		StartsOn:       addDays(-20),
		Deadline:       addDays(-5),
		ArchivedAt:     &archivedAt,
		IdempotencyKey: uuid.New(),
	}
	if err := model.Create(ctx, &archGoal); err != nil {
		t.Fatalf("create archived goal: %v", err)
	}

	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/goals?archived=1").
		AssertOK().
		AssertInertia("Family/Goals").
		AssertInertiaMatches(func(j *webtest.JSON) {
			j.Scope("goals", func(g *webtest.JSON) {
				g.Count("data", 1).
					First("data", func(row *webtest.JSON) {
						row.Equals("current_amount", 4000).
							Equals("progress_pct", 50).
							Etc()
					}).
					Etc()
			}).Etc()
		})
}

func TestAutopayAndPayIndexUseCustomFamilyCategoryMonthlyAmount(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Custom Cat Autopay Family", planID: &plan.ID})
	if err := features.ActivateForEveryone(ctx, features.PaystackAutopay); err != nil {
		t.Fatalf("activate PaystackAutopay: %v", err)
	}

	cat := models.FamilyCategory{
		FamilyID:      fam.ID,
		Name:          "Executive",
		Slug:          "executive",
		MonthlyAmount: 7500,
	}
	if err := model.Create(ctx, &cat); err != nil {
		t.Fatalf("create custom category: %v", err)
	}

	member, mem := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	if err := model.Update(ctx, mem, db.Values{
		"family_category_id": cat.ID,
		"category":           nil,
	}); err != nil {
		t.Fatalf("assign custom category: %v", err)
	}

	client.ActingAs(&member).
		Get("/f/"+fam.Slug+"/pay/autopay").
		AssertOK().
		AssertInertia("Pay/Autopay").
		AssertProp("monthly_amount", 7500)

	client.ActingAs(&member).
		Get("/f/"+fam.Slug+"/pay").
		AssertOK().
		AssertInertia("Pay/Index").
		AssertProp("formatted_amount", fam.Currency+" 7500.00")
}

func TestCampaignPaymentQueuesReceiptsAndSkipsBackfillAndReplays(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	queued := queuetest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Campaign Receipt Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, mem := createUser(t, client, userOpts{name: "WA Campaign Member", role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	phone := "+2348033334444"
	if err := model.Update(ctx, &member, db.Values{
		"whatsapp_phone":       phone,
		"whatsapp_verified_at": now,
	}); err != nil {
		t.Fatalf("update member whatsapp: %v", err)
	}

	due := date.Of(now.AddDate(0, 1, 0))
	camp := models.Campaign{
		FamilyID:       fam.ID,
		Name:           "Roof Repair",
		Status:         enums.CampaignStatusActive,
		StartsOn:       date.Of(now),
		DueDate:        due,
		IdempotencyKey: uuid.New().String(),
		CreatedBy:      &admin.ID,
	}
	if err := model.Create(ctx, &camp); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	ob := models.CampaignObligation{
		FamilyID:           fam.ID,
		CampaignID:         camp.ID,
		SubjectType:        "member",
		SubjectName:        member.Name,
		FamilyMembershipID: &mem.ID,
		ExpectedAmount:     10000,
		DueDate:            due,
		MaterializationKey: "camp-rec-" + uuid.New().String()[:8],
	}
	if err := model.Create(ctx, &ob); err != nil {
		t.Fatalf("create obligation: %v", err)
	}

	idemKey := uuid.New()
	batch, err := campaigns.RecordPayment(ctx, campaigns.RecordPaymentInput{
		Obligation:     &ob,
		Amount:         4000,
		PaidAt:         date.Of(now),
		RecordedBy:     &admin,
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceManual,
		IdempotencyKey: &idemKey,
	})
	if err != nil {
		t.Fatalf("RecordPayment manual: %v", err)
	}
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": batch.ID,
		"channel":          "mail",
		"status":           "queued",
	})
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": batch.ID,
		"channel":          "whatsapp",
		"status":           "queued",
	})
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == batch.ID && j.Job.Channel == "mail"
	})
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == batch.ID && j.Job.Channel == "whatsapp"
	})
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](2)

	// Idempotent replay must NOT push duplicate receipt jobs.
	if _, err := campaigns.RecordPayment(ctx, campaigns.RecordPaymentInput{
		Obligation:     &ob,
		Amount:         4000,
		PaidAt:         date.Of(now),
		RecordedBy:     &admin,
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceManual,
		IdempotencyKey: &idemKey,
	}); err != nil {
		t.Fatalf("RecordPayment replay: %v", err)
	}
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](2)

	// Backfill payment must NOT create delivery rows or dispatch jobs.
	backfillKey := uuid.New()
	backfillBatch, err := campaigns.RecordPayment(ctx, campaigns.RecordPaymentInput{
		Obligation:     &ob,
		Amount:         2000,
		PaidAt:         date.Of(now),
		RecordedBy:     &admin,
		Method:         enums.PaymentMethodCash,
		Source:         enums.PaymentSourceBackfill,
		IdempotencyKey: &backfillKey,
	})
	if err != nil {
		t.Fatalf("RecordPayment backfill: %v", err)
	}
	client.AssertDatabaseMissing("payment_receipt_deliveries", db.Values{
		"payment_batch_id": backfillBatch.ID,
	})
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](2)
}

func TestHouseholdCampaignPaymentPrefersActivePrimaryPayerAndSkipsArchived(t *testing.T) {
	client, fakePDF := newClientWithFakePDF(t)
	queuetest.New(client)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Household Payer Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	_, archivedFirstMem := createUser(t, client, userOpts{name: "Archived First", role: enums.RoleMember, family: &fam})
	_, secondActiveMem := createUser(t, client, userOpts{name: "Second Active", role: enums.RoleMember, family: &fam})
	primaryThird, primaryThirdMem := createUser(t, client, userOpts{name: "Primary Third", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	if err := model.Update(ctx, archivedFirstMem, db.Values{"archived_at": now}); err != nil {
		t.Fatalf("archive first member: %v", err)
	}

	household := models.Household{
		FamilyID:                 fam.ID,
		Name:                     "Test Household",
		PrimaryPayerMembershipID: &primaryThirdMem.ID,
		CreatedBy:                &admin.ID,
	}
	if err := model.Create(ctx, &household); err != nil {
		t.Fatalf("create household: %v", err)
	}
	for _, memID := range []int64{archivedFirstMem.ID, secondActiveMem.ID, primaryThirdMem.ID} {
		hm := models.HouseholdMembership{
			FamilyID:           fam.ID,
			HouseholdID:        household.ID,
			FamilyMembershipID: memID,
		}
		if err := model.Create(ctx, &hm); err != nil {
			t.Fatalf("create household membership %d: %v", memID, err)
		}
	}

	due := date.Of(now.AddDate(0, 1, 0))
	camp := models.Campaign{
		FamilyID:       fam.ID,
		Name:           "Household Levy",
		Status:         enums.CampaignStatusActive,
		StartsOn:       date.Of(now),
		DueDate:        due,
		IdempotencyKey: uuid.New().String(),
		CreatedBy:      &admin.ID,
	}
	if err := model.Create(ctx, &camp); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	ob := models.CampaignObligation{
		FamilyID:           fam.ID,
		CampaignID:         camp.ID,
		SubjectType:        "household",
		SubjectName:        household.Name,
		HouseholdID:        &household.ID,
		ExpectedAmount:     10000,
		DueDate:            due,
		MaterializationKey: "hh-ob-" + uuid.New().String()[:8],
	}
	if err := model.Create(ctx, &ob); err != nil {
		t.Fatalf("create household obligation: %v", err)
	}

	// First payment must assign ownership to active primary payer (primaryThirdMem).
	batch1, err := campaigns.RecordPayment(ctx, campaigns.RecordPaymentInput{
		Obligation: &ob,
		Amount:     4000,
		PaidAt:     date.Of(now),
		RecordedBy: &admin,
		Method:     enums.PaymentMethodCash,
		Source:     enums.PaymentSourceManual,
	})
	if err != nil {
		t.Fatalf("RecordPayment 1: %v", err)
	}
	if batch1.FamilyMembershipID == nil || *batch1.FamilyMembershipID != primaryThirdMem.ID {
		t.Fatalf("batch1 membership = %v, want primary payer %d", batch1.FamilyMembershipID, primaryThirdMem.ID)
	}
	client.ActingAs(&primaryThird).
		Get("/f/" + fam.Slug + "/payment-batches/" + int64ToStr(batch1.ID) + "/receipt").
		AssertOK()
	if len(fakePDF.Requests()) == 0 {
		t.Fatal("expected FakeDriver to record receipt PDF render request")
	}

	// After primary payer is archived, fallback must pick the first ACTIVE member (secondActiveMem).
	if err := model.Update(ctx, primaryThirdMem, db.Values{"archived_at": now}); err != nil {
		t.Fatalf("archive primary payer: %v", err)
	}
	batch2, err := campaigns.RecordPayment(ctx, campaigns.RecordPaymentInput{
		Obligation: &ob,
		Amount:     3000,
		PaidAt:     date.Of(now),
		RecordedBy: &admin,
		Method:     enums.PaymentMethodCash,
		Source:     enums.PaymentSourceManual,
	})
	if err != nil {
		t.Fatalf("RecordPayment 2: %v", err)
	}
	if batch2.FamilyMembershipID == nil || *batch2.FamilyMembershipID != secondActiveMem.ID {
		t.Fatalf("batch2 membership = %v, want active fallback %d", batch2.FamilyMembershipID, secondActiveMem.ID)
	}
}

func TestEnableFamilyBranchesBackfillsHistoricalRecordsToHeadOffice(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Branch Backfill Family", planID: &plan.ID})
	admin, mem := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	otherFam := createFamily(t, client, familyOpts{name: "Other Branch Family", planID: &plan.ID})
	otherAdmin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &otherFam})

	now := time.Now().UTC()
	today := date.Of(now)
	contrib := createContribution(t, client, fam, admin, now.Year(), int(now.Month()), 5000)
	batch := models.PaymentBatch{
		FamilyID:           fam.ID,
		FamilyMembershipID: &mem.ID,
		MemberName:         admin.Name,
		TotalAmount:        5000,
		PaidAt:             today,
		Method:             enums.PaymentMethodCash,
		Source:             enums.PaymentSourceManual,
		RecordedBy:         &admin.ID,
		ReceiptNumber:      1,
		IdempotencyKey:     "bf-batch-1",
	}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	fid := fam.ID
	exp := models.Expense{
		FamilyID:    &fid,
		Amount:      1200,
		Description: "Historical expense",
		SpentAt:     today,
		RecordedBy:  &admin.ID,
	}
	if err := model.Create(ctx, &exp); err != nil {
		t.Fatalf("create expense: %v", err)
	}
	otherFID := otherFam.ID
	otherExp := models.Expense{
		FamilyID:    &otherFID,
		Amount:      900,
		Description: "Other family expense",
		SpentAt:     today,
		RecordedBy:  &otherAdmin.ID,
	}
	if err := model.Create(ctx, &otherExp); err != nil {
		t.Fatalf("create other expense: %v", err)
	}
	adj := models.FundAdjustment{
		FamilyID:    &fid,
		Amount:      400,
		Description: "Historical adjustment",
		RecordedAt:  today,
		RecordedBy:  &admin.ID,
	}
	if err := model.Create(ctx, &adj); err != nil {
		t.Fatalf("create adjustment: %v", err)
	}
	camp := models.Campaign{
		FamilyID:       fam.ID,
		Name:           "Historical Campaign",
		Status:         enums.CampaignStatusDraft,
		StartsOn:       today,
		DueDate:        today,
		IdempotencyKey: uuid.New().String(),
		CreatedBy:      &admin.ID,
	}
	if err := model.Create(ctx, &camp); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	period := models.ReconciliationPeriod{
		FamilyID: fam.ID,
		StartsAt: today,
		EndsAt:   today,
		Status:   enums.ReconciliationPeriodStatusOpen,
	}
	if err := model.Create(ctx, &period); err != nil {
		t.Fatalf("create period: %v", err)
	}
	if err := db.Table("report_schedules").Insert(ctx, db.Values{
		"family_id":   fam.ID,
		"created_by":  admin.ID,
		"name":        "Monthly",
		"report_type": "contribution_register",
		"format":      "pdf",
		"filters":     `{}`,
		"channels":    `["mail"]`,
		"recipients":  `["admin@test.com"]`,
		"frequency":   "monthly",
		"timezone":    "UTC",
		"next_run_at": now,
		"is_active":   true,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		t.Fatalf("insert report_schedule: %v", err)
	}
	sched, err := model.Query[models.ReportSchedule]().WhereEq("family_id", fam.ID).First(ctx)
	if err != nil {
		t.Fatalf("load report_schedule: %v", err)
	}
	if err := db.Table("report_artifacts").Insert(ctx, db.Values{
		"uuid":         uuid.New().String(),
		"family_id":    fam.ID,
		"requested_by": admin.ID,
		"type":         "contribution_register",
		"format":       "pdf",
		"filters":      `{}`,
		"filter_hash":  "hash-bf-1",
		"disk":         "local",
		"path":         "reports/bf.pdf",
		"filename":     "bf.pdf",
		"mime_type":    "application/pdf",
		"size":         128,
		"created_at":   now,
		"updated_at":   now,
	}); err != nil {
		t.Fatalf("insert report_artifact: %v", err)
	}
	if err := db.Table("report_deliveries").Insert(ctx, db.Values{
		"uuid":               uuid.New().String(),
		"report_schedule_id": sched.ID,
		"period_start":       today.String(),
		"period_end":         today.String(),
		"channel":            "mail",
		"recipient":          "admin@test.com",
		"status":             "queued",
		"idempotency_key":    "bf-del-1",
		"created_at":         now,
		"updated_at":         now,
	}); err != nil {
		t.Fatalf("insert report_delivery: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/branches").
		Post("/f/"+fam.Slug+"/branches/enable", nil).
		AssertRedirectBackWithoutErrors()

	hq, err := model.Query[models.FamilyBranch]().
		WhereEq("family_id", fam.ID).
		WhereEq("is_head_office", true).
		First(ctx)
	if err != nil {
		t.Fatalf("find head office branch: %v", err)
	}

	for _, tc := range []struct {
		table string
		vals  db.Values
	}{
		{"contributions", db.Values{"id": contrib.ID, "branch_id": hq.ID}},
		{"payment_batches", db.Values{"id": batch.ID, "branch_id": hq.ID}},
		{"expenses", db.Values{"id": exp.ID, "branch_id": hq.ID}},
		{"fund_adjustments", db.Values{"id": adj.ID, "branch_id": hq.ID}},
		{"campaigns", db.Values{"id": camp.ID, "branch_id": hq.ID}},
		{"reconciliation_periods", db.Values{"id": period.ID, "branch_id": hq.ID}},
		{"report_schedules", db.Values{"id": sched.ID, "branch_id": hq.ID}},
		{"report_artifacts", db.Values{"family_id": fam.ID, "branch_id": hq.ID}},
		{"report_deliveries", db.Values{"report_schedule_id": sched.ID, "branch_id": hq.ID}},
	} {
		client.AssertDatabaseHas(tc.table, tc.vals)
	}

	// Other family's historical expense must remain untouched (branch_id NULL).
	otherReload, err := model.Find[models.Expense](ctx, otherExp.ID)
	if err != nil {
		t.Fatalf("reload other expense: %v", err)
	}
	if otherReload.BranchID != nil {
		t.Fatalf("other family expense branch_id = %v, want nil", otherReload.BranchID)
	}
}

func TestSendPaymentReceiptSkipsAndMarksUnavailableWhenReversedOrArchived(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	emails := mailtest.New(client)

	var waHits atomic.Int32
	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		waHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.should.not.send"}]}`))
	}))
	defer waServer.Close()
	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		BaseURL:       waServer.URL,
		APIVersion:    "v25.0",
		PhoneNumberID: "123456",
		AccessToken:   "wa-test-token",
		PaymentReceipt: whatsapp.TemplateConfig{
			Name:     "payment_receipt",
			Language: "en",
		},
	})

	plan := createOrganizationPlan(t, client)
	now := time.Now().UTC()
	today := date.Of(now)
	phone := "+2348055556666"

	makeBatch := func(fam models.Family, mem models.FamilyMembership, user models.User, key string, channels ...string) models.PaymentBatch {
		b := models.PaymentBatch{
			FamilyID:           fam.ID,
			FamilyMembershipID: &mem.ID,
			MemberName:         user.Name,
			TotalAmount:        2500,
			PaidAt:             today,
			Method:             enums.PaymentMethodCash,
			Source:             enums.PaymentSourceManual,
			RecordedBy:         &user.ID,
			ReceiptNumber:      1,
			IdempotencyKey:     key,
		}
		if err := model.Create(ctx, &b); err != nil {
			t.Fatalf("create batch %s: %v", key, err)
		}
		for _, ch := range channels {
			d := models.PaymentReceiptDelivery{
				PaymentBatchID: b.ID,
				Channel:        ch,
				Status:         "queued",
			}
			if err := model.Create(ctx, &d); err != nil {
				t.Fatalf("create delivery %s/%s: %v", key, ch, err)
			}
		}
		return b
	}

	// 1. Reversed batch: neither mail nor WhatsApp is sent; both become unavailable.
	revFam := createFamily(t, client, familyOpts{name: "Reversed Receipt Fam", planID: &plan.ID})
	revUser, revMem := createUser(t, client, userOpts{role: enums.RoleMember, family: &revFam})
	if err := model.Update(ctx, &revUser, db.Values{"whatsapp_phone": phone, "whatsapp_verified_at": now}); err != nil {
		t.Fatalf("set whatsapp: %v", err)
	}
	revBatch := makeBatch(revFam, *revMem, revUser, "rcpt-rev-1", "mail", "whatsapp")
	rev := models.FinancialReversal{
		FamilyID:       revFam.ID,
		ReversibleType: models.PaymentBatchMorphType,
		ReversibleID:   revBatch.ID,
		Reason:         "Duplicate entry",
		ReversedBy:     &revUser.ID,
	}
	if err := model.Create(ctx, &rev); err != nil {
		t.Fatalf("create reversal: %v", err)
	}
	for _, ch := range []string{"mail", "whatsapp"} {
		if err := (jobs.SendPaymentReceipt{PaymentBatchID: revBatch.ID, Channel: ch}).Handle(ctx); err != nil {
			t.Fatalf("Handle reversed %s: %v", ch, err)
		}
		client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
			"payment_batch_id": revBatch.ID,
			"channel":          ch,
			"status":           "unavailable",
		})
	}

	// 2. Archived membership: mail is skipped and marked unavailable.
	archMemFam := createFamily(t, client, familyOpts{name: "Arch Mem Receipt Fam", planID: &plan.ID})
	archMemUser, archMem := createUser(t, client, userOpts{role: enums.RoleMember, family: &archMemFam})
	archMemBatch := makeBatch(archMemFam, *archMem, archMemUser, "rcpt-archmem-1", "mail")
	if err := model.Update(ctx, archMem, db.Values{"archived_at": now}); err != nil {
		t.Fatalf("archive membership: %v", err)
	}
	if err := (jobs.SendPaymentReceipt{PaymentBatchID: archMemBatch.ID, Channel: "mail"}).Handle(ctx); err != nil {
		t.Fatalf("Handle archived membership: %v", err)
	}
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": archMemBatch.ID,
		"channel":          "mail",
		"status":           "unavailable",
	})

	// 3. Archived family: mail is skipped and marked unavailable.
	archFam := createFamily(t, client, familyOpts{name: "Arch Fam Receipt", planID: &plan.ID})
	archFamUser, archFamMem := createUser(t, client, userOpts{role: enums.RoleMember, family: &archFam})
	archFamBatch := makeBatch(archFam, *archFamMem, archFamUser, "rcpt-archfam-1", "mail")
	if err := model.Update(ctx, &archFam, db.Values{"archived_at": now}); err != nil {
		t.Fatalf("archive family: %v", err)
	}
	if err := (jobs.SendPaymentReceipt{PaymentBatchID: archFamBatch.ID, Channel: "mail"}).Handle(ctx); err != nil {
		t.Fatalf("Handle archived family: %v", err)
	}
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": archFamBatch.ID,
		"channel":          "mail",
		"status":           "unavailable",
	})

	emails.AssertNothingSent()
	if waHits.Load() != 0 {
		t.Fatalf("expected 0 WhatsApp calls for ineligible receipts, got %d", waHits.Load())
	}
}

func TestForeignFamilyCategoryRejectedInExpensesAndInvitations(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	emails := mailtest.New(client)

	plan := createOrganizationPlan(t, client)
	famA := createFamily(t, client, familyOpts{name: "Category Guard A", planID: &plan.ID})
	famB := createFamily(t, client, familyOpts{name: "Category Guard B", planID: &plan.ID})
	settings := db.JSON[map[string]any]{V: map[string]any{
		"enabled":   true,
		"threshold": 1000,
		"approvers": 1,
	}}
	if err := model.Update(ctx, &famA, db.Values{"expense_approval_settings": settings}); err != nil {
		t.Fatalf("update approval settings: %v", err)
	}
	admin, _ := createUser(t, client, userOpts{name: "Guard Admin", role: enums.RoleAdmin, family: &famA})

	catA := models.ExpenseCategory{FamilyID: famA.ID, Name: "Utilities A"}
	catB := models.ExpenseCategory{FamilyID: famB.ID, Name: "Utilities B"}
	if err := model.Create(ctx, &catA); err != nil {
		t.Fatalf("create catA: %v", err)
	}
	if err := model.Create(ctx, &catB); err != nil {
		t.Fatalf("create catB: %v", err)
	}

	famCatA := models.FamilyCategory{FamilyID: famA.ID, Name: "VIP A", Slug: "vip-a", MonthlyAmount: 5000, SortOrder: 99}
	famCatB := models.FamilyCategory{FamilyID: famB.ID, Name: "VIP B", Slug: "vip-b", MonthlyAmount: 5000, SortOrder: 99}
	if err := model.Create(ctx, &famCatA); err != nil {
		t.Fatalf("create famCatA: %v", err)
	}
	if err := model.Create(ctx, &famCatB); err != nil {
		t.Fatalf("create famCatB: %v", err)
	}

	// Expense requests reject foreign category and accept owned category.
	client.ActingAs(&admin).
		From("/f/"+famA.Slug+"/expense-requests").
		Post("/f/"+famA.Slug+"/expense-requests", url.Values{
			"expense_category_id": {strconv.FormatInt(catB.ID, 10)},
			"amount":              {"2500"},
			"description":         {"Cross-family expense request"},
			"spent_at":            {"2026-03-10"},
			"idempotency_key":     {uuid.New().String()},
		}).
		AssertRedirectBackWithErrors("expense_category_id")

	reqCount, err := model.Query[models.ExpenseRequest]().WhereEq("family_id", famA.ID).Count(ctx)
	if err != nil || reqCount != 0 {
		t.Fatalf("expected 0 expense requests after foreign category, got %d (err=%v)", reqCount, err)
	}

	client.ActingAs(&admin).
		From("/f/"+famA.Slug+"/expense-requests").
		Post("/f/"+famA.Slug+"/expense-requests", url.Values{
			"expense_category_id": {strconv.FormatInt(catA.ID, 10)},
			"amount":              {"2500"},
			"description":         {"Owned expense request"},
			"spent_at":            {"2026-03-10"},
			"idempotency_key":     {uuid.New().String()},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertDatabaseHas("expense_requests", db.Values{
		"family_id":           famA.ID,
		"expense_category_id": catA.ID,
		"description":         "Owned expense request",
	})

	// Expense templates reject foreign category and accept owned category.
	client.ActingAs(&admin).
		From("/f/"+famA.Slug+"/expense-templates").
		Post("/f/"+famA.Slug+"/expense-templates", url.Values{
			"expense_category_id": {strconv.FormatInt(catB.ID, 10)},
			"amount":              {"4000"},
			"description":         {"Cross-family template"},
			"day_of_month":        {"5"},
			"idempotency_key":     {uuid.New().String()},
		}).
		AssertRedirectBackWithErrors("expense_category_id")

	tmplCount, err := model.Query[models.ExpenseTemplate]().WhereEq("family_id", famA.ID).Count(ctx)
	if err != nil || tmplCount != 0 {
		t.Fatalf("expected 0 expense templates after foreign category, got %d (err=%v)", tmplCount, err)
	}

	client.ActingAs(&admin).
		From("/f/"+famA.Slug+"/expense-templates").
		Post("/f/"+famA.Slug+"/expense-templates", url.Values{
			"expense_category_id": {strconv.FormatInt(catA.ID, 10)},
			"amount":              {"4000"},
			"description":         {"Owned template"},
			"day_of_month":        {"5"},
			"idempotency_key":     {uuid.New().String()},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertDatabaseHas("expense_templates", db.Values{
		"family_id":           famA.ID,
		"expense_category_id": catA.ID,
		"description":         "Owned template",
	})

	// Invitations reject foreign family category and accept owned family category.
	client.ActingAs(&admin).
		From("/f/"+famA.Slug+"/family/invitations").
		Post("/f/"+famA.Slug+"/family/invitations", url.Values{
			"email":              {"foreign-cat@familyfund.test"},
			"delivery_method":    {"email"},
			"role":               {string(enums.RoleMember)},
			"family_category_id": {strconv.FormatInt(famCatB.ID, 10)},
		}).
		AssertRedirectBackWithErrors("family_category_id")

	invCount, err := model.Query[models.FamilyInvitation]().WhereEq("family_id", famA.ID).Count(ctx)
	if err != nil || invCount != 0 {
		t.Fatalf("expected 0 invitations after foreign family category, got %d (err=%v)", invCount, err)
	}

	client.ActingAs(&admin).
		From("/f/"+famA.Slug+"/family/invitations").
		Post("/f/"+famA.Slug+"/family/invitations", url.Values{
			"email":              {"owned-cat@familyfund.test"},
			"delivery_method":    {"email"},
			"role":               {string(enums.RoleMember)},
			"family_category_id": {strconv.FormatInt(famCatA.ID, 10)},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertDatabaseHas("family_invitations", db.Values{
		"family_id":          famA.ID,
		"family_category_id": famCatA.ID,
		"email":              "owned-cat@familyfund.test",
	})

	emails.AssertSent(func(m mails.FamilyInvitationMail, e *mail.Email) bool {
		return m.FamilyName == famA.Name && strings.Contains(e.Subject, famA.Name)
	})
}

func TestRoleAssignmentPreservesOwnerInvariant(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Owner Guard Family", planID: &plan.ID})
	creator, creatorMem := createUser(t, client, userOpts{name: "Creator Admin", role: enums.RoleAdmin, family: &fam})
	if err := model.Update(ctx, &fam, db.Values{"created_by": creator.ID}); err != nil {
		t.Fatalf("set created_by: %v", err)
	}
	coOwner, coOwnerMem := createUser(t, client, userOpts{name: "Co Owner", role: enums.RoleAdmin, family: &fam})
	_, _ = createUser(t, client, userOpts{name: "Regular Member", role: enums.RoleMember, family: &fam})

	client.ActingAs(&creator).
		Get("/f/" + fam.Slug + "/roles").
		AssertOK()

	ownerRole, err := model.Query[models.FamilyRole]().
		WhereEq("family_id", fam.ID).
		WhereEq("system_key", models.FamilyRoleSystemOwner).
		First(ctx)
	if err != nil {
		t.Fatalf("find owner role: %v", err)
	}
	adminRole, err := model.Query[models.FamilyRole]().
		WhereEq("family_id", fam.ID).
		WhereEq("system_key", models.FamilyRoleSystemAdmin).
		First(ctx)
	if err != nil {
		t.Fatalf("find admin role: %v", err)
	}
	memberRole, err := model.Query[models.FamilyRole]().
		WhereEq("family_id", fam.ID).
		WhereEq("system_key", models.FamilyRoleSystemMember).
		First(ctx)
	if err != nil {
		t.Fatalf("find member role: %v", err)
	}

	reloadedCreatorMem, err := model.Find[models.FamilyMembership](ctx, creatorMem.ID)
	if err != nil || reloadedCreatorMem.FamilyRoleID == nil || *reloadedCreatorMem.FamilyRoleID != ownerRole.ID {
		t.Fatalf("expected creator to have Owner role, got %+v (err=%v)", reloadedCreatorMem.FamilyRoleID, err)
	}
	reloadedCoOwnerMem, err := model.Find[models.FamilyMembership](ctx, coOwnerMem.ID)
	if err != nil || reloadedCoOwnerMem.FamilyRoleID == nil || *reloadedCoOwnerMem.FamilyRoleID != adminRole.ID {
		t.Fatalf("expected coOwner to have Admin role, got %+v (err=%v)", reloadedCoOwnerMem.FamilyRoleID, err)
	}

	// Promote coOwner to Owner.
	client.ActingAs(&creator).
		From("/f/"+fam.Slug+"/roles").
		Put("/f/"+fam.Slug+"/roles/members/"+strconv.FormatInt(coOwnerMem.ID, 10)+"/role", url.Values{
			"family_role_id": {strconv.FormatInt(ownerRole.ID, 10)},
		}).
		AssertRedirectBackWithoutErrors()

	// Creator cannot be demoted even when another active Owner exists.
	client.ActingAs(&creator).
		From("/f/"+fam.Slug+"/roles").
		Put("/f/"+fam.Slug+"/roles/members/"+strconv.FormatInt(creatorMem.ID, 10)+"/role", url.Values{
			"family_role_id": {strconv.FormatInt(memberRole.ID, 10)},
		}).
		AssertRedirectBackWithErrors("family_role_id")

	reloadedCreatorMem, err = model.Find[models.FamilyMembership](ctx, creatorMem.ID)
	if err != nil || reloadedCreatorMem.FamilyRoleID == nil || *reloadedCreatorMem.FamilyRoleID != ownerRole.ID || reloadedCreatorMem.Role != enums.RoleAdmin {
		t.Fatalf("expected creator to remain Owner/Admin, got role=%s family_role_id=%v (err=%v)", reloadedCreatorMem.Role, reloadedCreatorMem.FamilyRoleID, err)
	}

	// Non-creator Owner CAN be demoted while creator remains an active Owner.
	client.ActingAs(&creator).
		From("/f/"+fam.Slug+"/roles").
		Put("/f/"+fam.Slug+"/roles/members/"+strconv.FormatInt(coOwnerMem.ID, 10)+"/role", url.Values{
			"family_role_id": {strconv.FormatInt(memberRole.ID, 10)},
		}).
		AssertRedirectBackWithoutErrors()

	reloadedCoOwnerMem, err = model.Find[models.FamilyMembership](ctx, coOwnerMem.ID)
	if err != nil || reloadedCoOwnerMem.Role != enums.RoleMember {
		t.Fatalf("expected coOwner membership to become member, got %s (err=%v)", reloadedCoOwnerMem.Role, err)
	}
	reloadedCoOwnerUser, err := model.Find[models.User](ctx, coOwner.ID)
	if err != nil || reloadedCoOwnerUser.Role != enums.RoleMember {
		t.Fatalf("expected coOwner user role to sync to member, got %s (err=%v)", reloadedCoOwnerUser.Role, err)
	}

	// Sole active Owner cannot be demoted even when CreatedBy is nil and an archived Owner exists.
	fam2 := createFamily(t, client, familyOpts{name: "Sole Owner Family", planID: &plan.ID})
	soleOwner, soleMem := createUser(t, client, userOpts{name: "Sole Owner", role: enums.RoleAdmin, family: &fam2})
	_, archivedOwnerMem := createUser(t, client, userOpts{name: "Archived Owner", role: enums.RoleAdmin, family: &fam2})
	fam2BuiltIn, err := finance.EnsureBuiltInRoles(ctx, &fam2)
	if err != nil {
		t.Fatalf("ensure built-in roles on fam2: %v", err)
	}
	fam2OwnerRole := fam2BuiltIn[models.FamilyRoleSystemOwner]
	fam2MemberRole := fam2BuiltIn[models.FamilyRoleSystemMember]
	if err := model.Update(ctx, archivedOwnerMem, db.Values{
		"family_role_id": fam2OwnerRole.ID,
		"archived_at":    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("archive second owner: %v", err)
	}

	client.ActingAs(&soleOwner).
		From("/f/"+fam2.Slug+"/roles").
		Put("/f/"+fam2.Slug+"/roles/members/"+strconv.FormatInt(soleMem.ID, 10)+"/role", url.Values{
			"family_role_id": {strconv.FormatInt(fam2MemberRole.ID, 10)},
		}).
		AssertRedirectBackWithErrors("family_role_id")

	reloadedSoleMem, err := model.Find[models.FamilyMembership](ctx, soleMem.ID)
	if err != nil || reloadedSoleMem.FamilyRoleID == nil || *reloadedSoleMem.FamilyRoleID != fam2OwnerRole.ID || reloadedSoleMem.Role != enums.RoleAdmin {
		t.Fatalf("expected sole active owner to remain Owner/Admin, got role=%s family_role_id=%v (err=%v)", reloadedSoleMem.Role, reloadedSoleMem.FamilyRoleID, err)
	}
}

func TestGenerateScheduledReportIsolatesPerRecipientFailuresAndAdvancesSchedule(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	emails := mailtest.New(client)

	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(body), "2348011111111") {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"permanent recipient failure"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.report.ok"}]}`))
	}))
	defer waServer.Close()
	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		BaseURL:       waServer.URL,
		APIVersion:    "v25.0",
		PhoneNumberID: "123456",
		AccessToken:   "wa-test-token",
	})

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Isolated Report Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Report Admin", role: enums.RoleAdmin, family: &fam})

	initialNextRun := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	sched := models.ReportSchedule{
		FamilyID:   fam.ID,
		CreatedBy:  &admin.ID,
		Name:       "Monthly Multi-Recipient Report",
		ReportType: enums.ReportTypeContributionRegister,
		Format:     enums.ReportFormatCsv,
		Filters:    db.JSON[map[string]any]{V: map[string]any{}},
		Channels:   db.JSON[[]string]{V: []string{"whatsapp", "email"}},
		Recipients: db.JSON[[]string]{V: []string{"+2348011111111", "+2348022222222", "treasurer@familyfund.test"}},
		Frequency:  enums.ReportScheduleFrequencyMonthly,
		Timezone:   "UTC",
		NextRunAt:  initialNextRun,
		IsActive:   true,
	}
	if err := model.Create(ctx, &sched); err != nil {
		t.Fatalf("create schedule: %v", err)
	}

	client.Attempt(jobs.GenerateScheduledReport{
		ScheduleID:  sched.ID,
		PeriodStart: "2026-02-01",
		PeriodEnd:   "2026-02-28",
	}).AssertSucceeded()

	failedDel, err := model.Query[models.ReportDelivery]().
		WhereEq("report_schedule_id", sched.ID).
		WhereEq("recipient", "+2348011111111").
		First(ctx)
	if err != nil {
		t.Fatalf("find failed delivery: %v", err)
	}
	if failedDel.Status != enums.ReportDeliveryStatusFailed || failedDel.FailedAt == nil || failedDel.Error == nil || *failedDel.Error == "" {
		t.Fatalf("expected failed delivery with error and failed_at, got status=%s failed_at=%v err=%v", failedDel.Status, failedDel.FailedAt, failedDel.Error)
	}

	sentWA, err := model.Query[models.ReportDelivery]().
		WhereEq("report_schedule_id", sched.ID).
		WhereEq("recipient", "+2348022222222").
		First(ctx)
	if err != nil {
		t.Fatalf("find second whatsapp delivery: %v", err)
	}
	if sentWA.Status != enums.ReportDeliveryStatusSent || sentWA.SentAt == nil {
		t.Fatalf("expected second whatsapp delivery sent, got status=%s sent_at=%v", sentWA.Status, sentWA.SentAt)
	}

	sentEmail, err := model.Query[models.ReportDelivery]().
		WhereEq("report_schedule_id", sched.ID).
		WhereEq("recipient", "treasurer@familyfund.test").
		First(ctx)
	if err != nil {
		t.Fatalf("find email delivery: %v", err)
	}
	if sentEmail.Status != enums.ReportDeliveryStatusSent || sentEmail.SentAt == nil {
		t.Fatalf("expected email delivery sent, got status=%s sent_at=%v", sentEmail.Status, sentEmail.SentAt)
	}

	emails.AssertSent(func(m mails.ScheduledReportMail, e *mail.Email) bool {
		return m.FamilyName == fam.Name
	})

	reloadedSched, err := model.Find[models.ReportSchedule](ctx, sched.ID)
	if err != nil {
		t.Fatalf("reload schedule: %v", err)
	}
	if reloadedSched.LastRunAt == nil || !reloadedSched.NextRunAt.After(initialNextRun) {
		t.Fatalf("expected schedule to advance past %s, got last_run_at=%v next_run_at=%s", initialNextRun, reloadedSched.LastRunAt, reloadedSched.NextRunAt)
	}
}

func TestApprovePaymentProofRejectsUnreadyDocument(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	_ = queuetest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Proof Ready Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Proof Reviewer", role: enums.RoleAdmin, family: &fam})
	member, mem := createUser(t, client, userOpts{name: "Proof Submitter", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	today := date.Of(now)
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	proof := models.PaymentProof{
		FamilyID:           fam.ID,
		FamilyMembershipID: mem.ID,
		SubmittedBy:        member.ID,
		TargetType:         "contribution",
		Amount:             5000,
		PaidAt:             today,
		Method:             enums.PaymentMethodBankTransfer,
		Disk:               "local",
		Path:               "payment-proofs/unready.pdf",
		Filename:           "unready.pdf",
		MimeType:           "application/pdf",
		Size:               128,
		SHA256:             "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		IdempotencyKey:     uuid.New().String(),
		Ready:              false,
		Status:             enums.PaymentProofStatusPending,
	}
	if err := model.Create(ctx, &proof); err != nil {
		t.Fatalf("create unready proof: %v", err)
	}

	approveURL := "/f/" + fam.Slug + "/payment-proofs/" + strconv.FormatInt(proof.ID, 10) + "/approve"
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/payment-proofs").
		Post(approveURL, url.Values{}).
		AssertRedirectBackWithErrors("proof")

	reloadedProof, err := model.Find[models.PaymentProof](ctx, proof.ID)
	if err != nil {
		t.Fatalf("reload proof: %v", err)
	}
	if reloadedProof.Status != enums.PaymentProofStatusPending || reloadedProof.PaymentBatchID != nil || reloadedProof.ReviewedBy != nil {
		t.Fatalf("expected unready proof to stay pending with no batch/reviewer, got status=%s batch=%v reviewer=%v", reloadedProof.Status, reloadedProof.PaymentBatchID, reloadedProof.ReviewedBy)
	}
	batchCount, err := model.Query[models.PaymentBatch]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || batchCount != 0 {
		t.Fatalf("expected 0 payment batches for unready proof, got %d (err=%v)", batchCount, err)
	}

	if err := model.Update(ctx, &proof, db.Values{"ready": true}); err != nil {
		t.Fatalf("mark proof ready: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/payment-proofs").
		Post(approveURL, url.Values{}).
		AssertRedirectBackWithoutErrors()

	reloadedProof, err = model.Find[models.PaymentProof](ctx, proof.ID)
	if err != nil {
		t.Fatalf("reload approved proof: %v", err)
	}
	if reloadedProof.Status != enums.PaymentProofStatusApproved || reloadedProof.PaymentBatchID == nil {
		t.Fatalf("expected ready proof to be approved with payment_batch_id, got status=%s batch=%v", reloadedProof.Status, reloadedProof.PaymentBatchID)
	}
	batchCount, err = model.Query[models.PaymentBatch]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || batchCount != 1 {
		t.Fatalf("expected 1 payment batch after approving ready proof, got %d (err=%v)", batchCount, err)
	}
}

func TestMonthlyAndAnnualReportsExposeSelectedBranchIDForExports(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Branch Reports Family", planID: &plan.ID})
	if err := model.Update(ctx, &fam, db.Values{"branches_enabled": true}); err != nil {
		t.Fatalf("enable branches: %v", err)
	}

	branchA := models.FamilyBranch{FamilyID: fam.ID, Name: "Head Office", Slug: "head-office", IsHeadOffice: true}
	branchB := models.FamilyBranch{FamilyID: fam.ID, Name: "Lekki Branch", Slug: "lekki-branch", IsHeadOffice: false}
	if err := model.Create(ctx, &branchA); err != nil {
		t.Fatalf("create branchA: %v", err)
	}
	if err := model.Create(ctx, &branchB); err != nil {
		t.Fatalf("create branchB: %v", err)
	}

	admin, _ := createUser(t, client, userOpts{name: "Branch Report Admin", role: enums.RoleAdmin, family: &fam})
	memberA, memA := createUser(t, client, userOpts{name: "Alpha Branch Member", role: enums.RoleMember, family: &fam})
	memberB, memB := createUser(t, client, userOpts{name: "Beta Branch Member", role: enums.RoleMember, family: &fam})
	if err := model.Update(ctx, memA, db.Values{"primary_branch_id": branchA.ID}); err != nil {
		t.Fatalf("assign memA branch: %v", err)
	}
	if err := model.Update(ctx, memB, db.Values{"primary_branch_id": branchB.ID}); err != nil {
		t.Fatalf("assign memB branch: %v", err)
	}

	cA := createContribution(t, client, fam, memberA, 2026, 3, 4000)
	cB := createContribution(t, client, fam, memberB, 2026, 3, 9000)
	if err := model.Update(ctx, &cA, db.Values{"branch_id": branchA.ID}); err != nil {
		t.Fatalf("set cA branch: %v", err)
	}
	if err := model.Update(ctx, &cB, db.Values{"branch_id": branchB.ID}); err != nil {
		t.Fatalf("set cB branch: %v", err)
	}

	bIDStr := strconv.FormatInt(branchB.ID, 10)
	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/monthly?year=2026&month=3&branch_id=" + bIDStr).
		AssertOK().
		AssertInertia("Reports/Monthly").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("selected_branch_id", float64(branchB.ID)).
				Scope("summary", func(s *webtest.JSON) {
					s.Equals("total_expected", float64(9000)).Etc()
				}).
				Etc()
		})

	client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/annual?year=2026&branch_id=" + bIDStr).
		AssertOK().
		AssertInertia("Reports/Annual").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("selected_branch_id", float64(branchB.ID)).
				Scope("total", func(tot *webtest.JSON) {
					tot.Equals("expected", float64(9000)).Etc()
				}).
				Etc()
		})

	exportRes := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/export?type=contribution_register&format=csv&year=2026&month=3&branch_id=" + bIDStr).
		AssertOK()
	if !strings.Contains(exportRes.Body, "Beta Branch Member") || strings.Contains(exportRes.Body, "Alpha Branch Member") {
		t.Fatalf("expected branch-scoped CSV to include only Beta Branch Member, got:\n%s", exportRes.Body)
	}
}

func TestCampaignStorePaymentRespectsIdempotencyKeyAndRejectsMalformedKey(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	_ = queuetest.New(client)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Campaign Idem Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Camp Admin", role: enums.RoleAdmin, family: &fam})
	member, mem := createUser(t, client, userOpts{name: "Camp Member", role: enums.RoleMember, family: &fam})

	startsOn, _ := date.Parse("2026-03-01")
	dueDate, _ := date.Parse("2026-03-31")
	target := int64(10000)
	camp := models.Campaign{
		FamilyID:            fam.ID,
		Name:                "Idempotent Campaign",
		Status:              enums.CampaignStatusActive,
		ScheduleType:        enums.CampaignScheduleTypeOneTime,
		AssignmentScope:     enums.CampaignAssignmentScopeAllMembers,
		TargetAmount:        &target,
		AmountPerObligation: 10000,
		StartsOn:            startsOn,
		DueDate:             dueDate,
		CreatedBy:           &admin.ID,
		IdempotencyKey:      uuid.New().String(),
	}
	if err := model.Create(ctx, &camp); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	ob := models.CampaignObligation{
		FamilyID:           fam.ID,
		CampaignID:         camp.ID,
		FamilyMembershipID: &mem.ID,
		SubjectType:        "family_membership",
		SubjectName:        member.Name,
		ExpectedAmount:     10000,
		DueDate:            dueDate,
		InstallmentNumber:  1,
	}
	if err := model.Create(ctx, &ob); err != nil {
		t.Fatalf("create obligation: %v", err)
	}

	payURL := "/f/" + fam.Slug + "/campaigns/obligations/" + strconv.FormatInt(ob.ID, 10) + "/payments"
	fromURL := "/f/" + fam.Slug + "/campaigns/" + strconv.FormatInt(camp.ID, 10)

	// Malformed idempotency key is rejected.
	client.ActingAs(&admin).
		From(fromURL).
		Post(payURL, url.Values{
			"amount":          {"4000"},
			"paid_at":         {"2026-03-10"},
			"method":          {string(enums.PaymentMethodBankTransfer)},
			"idempotency_key": {"not-a-uuid"},
		}).
		AssertRedirectBackWithErrors("idempotency_key")

	batchCount, err := model.Query[models.PaymentBatch]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || batchCount != 0 {
		t.Fatalf("expected 0 batches after malformed idempotency key, got %d (err=%v)", batchCount, err)
	}

	// First partial payment with key1 creates 1 batch and 1 allocation.
	key1 := uuid.New().String()
	client.ActingAs(&admin).
		From(fromURL).
		Post(payURL, url.Values{
			"amount":          {"4000"},
			"paid_at":         {"2026-03-10"},
			"method":          {string(enums.PaymentMethodBankTransfer)},
			"idempotency_key": {key1},
		}).
		AssertRedirectBackWithoutErrors()

	// Retrying with key1 is a no-op (does not double-record).
	client.ActingAs(&admin).
		From(fromURL).
		Post(payURL, url.Values{
			"amount":          {"4000"},
			"paid_at":         {"2026-03-10"},
			"method":          {string(enums.PaymentMethodBankTransfer)},
			"idempotency_key": {key1},
		}).
		AssertRedirectBackWithoutErrors()

	batchCount, err = model.Query[models.PaymentBatch]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || batchCount != 1 {
		t.Fatalf("expected 1 batch after retrying key1, got %d (err=%v)", batchCount, err)
	}
	allocSum, err := db.Table("campaign_payment_allocations").
		WhereEq("campaign_obligation_id", ob.ID).
		Sum[int64](ctx, "amount")
	if err != nil || allocSum != 4000 {
		t.Fatalf("expected allocation sum 4000 after retrying key1, got %d (err=%v)", allocSum, err)
	}

	// Second partial payment with rotated key2 creates a second batch and allocation.
	key2 := uuid.New().String()
	client.ActingAs(&admin).
		From(fromURL).
		Post(payURL, url.Values{
			"amount":          {"3000"},
			"paid_at":         {"2026-03-12"},
			"method":          {string(enums.PaymentMethodBankTransfer)},
			"idempotency_key": {key2},
		}).
		AssertRedirectBackWithoutErrors()

	batchCount, err = model.Query[models.PaymentBatch]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || batchCount != 2 {
		t.Fatalf("expected 2 batches after key2 payment, got %d (err=%v)", batchCount, err)
	}
	allocSum, err = db.Table("campaign_payment_allocations").
		WhereEq("campaign_obligation_id", ob.ID).
		Sum[int64](ctx, "amount")
	if err != nil || allocSum != 7000 {
		t.Fatalf("expected allocation sum 7000 after key2 payment, got %d (err=%v)", allocSum, err)
	}
}

func TestGovernanceUpdateSupportsPersonalVisibilityAndPreservesOmittedApprovals(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Governance Family", planID: &plan.ID})
	owner, _ := createUser(t, client, userOpts{name: "Gov Owner", role: enums.RoleAdmin, family: &fam})
	coAdmin, _ := createUser(t, client, userOpts{name: "Gov CoAdmin", role: enums.RoleAdmin, family: &fam})
	_, _ = createUser(t, client, userOpts{name: "Gov Officer", role: enums.RoleFinancialSecretary, family: &fam})

	initialSettings := db.JSON[map[string]any]{V: map[string]any{
		"enabled":   true,
		"threshold": int64(5000),
		"approvers": int64(1),
	}}
	if err := model.Update(ctx, &fam, db.Values{
		"created_by":                  owner.ID,
		"member_financial_visibility": "summary",
		"expense_approval_settings":   initialSettings,
	}); err != nil {
		t.Fatalf("seed family governance: %v", err)
	}

	govURL := "/f/" + fam.Slug + "/financial-governance"
	fromURL := "/f/" + fam.Slug + "/family/settings"

	// Non-owner admin updates visibility with omitted approval fields; stored approval rules remain intact.
	client.ActingAs(&coAdmin).
		From(fromURL).
		PutJSON(govURL, map[string]any{
			"member_financial_visibility": "personal",
		}).
		AssertRedirectBackWithoutErrors()

	reloaded, err := model.Find[models.Family](ctx, fam.ID)
	if err != nil {
		t.Fatalf("reload family: %v", err)
	}
	if reloaded.MemberFinancialVisibility != "personal" {
		t.Fatalf("expected visibility=personal, got %q", reloaded.MemberFinancialVisibility)
	}
	if reloaded.ExpenseApprovalSettings == nil || reloaded.ExpenseApprovalSettings.V["enabled"] != true {
		t.Fatalf("expected approval settings preserved as enabled=true, got %+v", reloaded.ExpenseApprovalSettings)
	}
	if reloaded.ExpenseApprovalSettings.V["threshold"] != float64(5000) && reloaded.ExpenseApprovalSettings.V["threshold"] != int64(5000) {
		t.Fatalf("expected threshold=5000 preserved, got %#v", reloaded.ExpenseApprovalSettings.V["threshold"])
	}
	if reloaded.ExpenseApprovalSettings.V["approvers"] != float64(1) && reloaded.ExpenseApprovalSettings.V["approvers"] != int64(1) {
		t.Fatalf("expected approvers=1 preserved, got %#v", reloaded.ExpenseApprovalSettings.V["approvers"])
	}

	// Non-owner admin still cannot modify approval rules.
	client.ActingAs(&coAdmin).
		From(fromURL).
		PutJSON(govURL, map[string]any{
			"member_financial_visibility": "summary",
			"enabled":                     false,
			"threshold":                   5000,
			"approvers":                   1,
		}).
		AssertForbidden()

	// Owner can explicitly disable approvals while keeping personal visibility.
	client.ActingAs(&owner).
		From(fromURL).
		PutJSON(govURL, map[string]any{
			"member_financial_visibility": "personal",
			"enabled":                     false,
			"threshold":                   5000,
			"approvers":                   1,
		}).
		AssertRedirectBackWithoutErrors()

	reloaded, err = model.Find[models.Family](ctx, fam.ID)
	if err != nil {
		t.Fatalf("reload family after owner disable: %v", err)
	}
	if reloaded.MemberFinancialVisibility != "personal" {
		t.Fatalf("expected visibility=personal after owner update, got %q", reloaded.MemberFinancialVisibility)
	}
	if reloaded.ExpenseApprovalSettings == nil || reloaded.ExpenseApprovalSettings.V["enabled"] != false {
		t.Fatalf("expected enabled=false after owner update, got %+v", reloaded.ExpenseApprovalSettings)
	}
}

func TestOnboardingLinksUseRegisteredFamilySettingsAndInvitationsPaths(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Onboarding Path Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Onboard Admin", role: enums.RoleAdmin, family: &fam})

	guide, err := finance.OnboardingForFamily(ctx, &fam)
	if err != nil {
		t.Fatalf("OnboardingForFamily: %v", err)
	}

	wantURLs := map[string]string{
		"workspace": "/f/" + fam.Slug + "/family/settings",
		"rules":     "/f/" + fam.Slug + "/family/settings#contribution-categories",
		"members":   "/f/" + fam.Slug + "/family/invitations?invite=1",
		"reminders": "/f/" + fam.Slug + "/family/settings#reminder-settings",
	}
	gotURLs := map[string]string{}
	for _, step := range guide.Steps {
		gotURLs[step.Key] = step.URL
	}
	for key, want := range wantURLs {
		if gotURLs[key] != want {
			t.Fatalf("onboarding step %q URL = %q, want %q", key, gotURLs[key], want)
		}
	}

	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/family/settings").AssertOK()
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/family/invitations?invite=1").AssertOK()
}

func TestFamilyArchiveExportIncludesUnbatchedAndReversedPayments(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Archive Payments Family", planID: &plan.ID})
	admin, mem := createUser(t, client, userOpts{name: "Archive Admin", role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{name: "Archive Member", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	today := date.Of(now)
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 5000)

	unbatched := models.Payment{
		ContributionID: contrib.ID,
		PaymentBatchID: nil,
		Amount:         1500,
		PaidAt:         today,
		RecordedBy:     &admin.ID,
	}
	if err := model.Create(ctx, &unbatched); err != nil {
		t.Fatalf("create unbatched payment: %v", err)
	}

	batch := models.PaymentBatch{
		FamilyID:           fam.ID,
		FamilyMembershipID: &mem.ID,
		MemberName:         member.Name,
		TotalAmount:        2500,
		PaidAt:             today,
		Method:             enums.PaymentMethodCash,
		Source:             enums.PaymentSourceManual,
		RecordedBy:         &admin.ID,
		ReceiptNumber:      1,
		IdempotencyKey:     uuid.New().String(),
	}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatalf("create payment batch: %v", err)
	}
	batched := models.Payment{
		ContributionID: contrib.ID,
		PaymentBatchID: &batch.ID,
		Amount:         2500,
		PaidAt:         today,
		RecordedBy:     &admin.ID,
	}
	if err := model.Create(ctx, &batched); err != nil {
		t.Fatalf("create batched payment: %v", err)
	}
	rev := models.FinancialReversal{
		FamilyID:       fam.ID,
		ReversibleType: models.PaymentBatchMorphType,
		ReversibleID:   batch.ID,
		Reason:         "Reversed for archive export test",
		ReversedBy:     &admin.ID,
	}
	if err := model.Create(ctx, &rev); err != nil {
		t.Fatalf("create reversal: %v", err)
	}

	res := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/family/archive/export").
		AssertOK()

	var exported struct {
		Family struct {
			Contributions []struct {
				ID          int64 `json:"id"`
				AllPayments []struct {
					ID             int64  `json:"id"`
					PaymentBatchID *int64 `json:"payment_batch_id"`
					Amount         int64  `json:"amount"`
				} `json:"all_payments"`
			} `json:"contributions"`
		} `json:"family"`
	}
	if err := json.Unmarshal([]byte(res.Body), &exported); err != nil {
		t.Fatalf("decode archive export: %v", err)
	}

	var foundUnbatched, foundReversed bool
	for _, c := range exported.Family.Contributions {
		if c.ID != contrib.ID {
			continue
		}
		for _, p := range c.AllPayments {
			if p.ID == unbatched.ID && p.PaymentBatchID == nil && p.Amount == 1500 {
				foundUnbatched = true
			}
			if p.ID == batched.ID && p.PaymentBatchID != nil && *p.PaymentBatchID == batch.ID && p.Amount == 2500 {
				foundReversed = true
			}
		}
	}
	if !foundUnbatched || !foundReversed {
		t.Fatalf("expected both unbatched (1500) and reversed batched (2500) payments in archive export, got unbatched=%v reversed=%v", foundUnbatched, foundReversed)
	}
}

func TestScheduleStoreRejectsEmptyAuthorizedBranchScope(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Schedule Scope Family", planID: &plan.ID})
	if err := model.Update(ctx, &fam, db.Values{"branches_enabled": true}); err != nil {
		t.Fatalf("enable branches: %v", err)
	}
	headBranch := models.FamilyBranch{FamilyID: fam.ID, Name: "Head Office", Slug: "head-office", IsHeadOffice: true}
	if err := model.Create(ctx, &headBranch); err != nil {
		t.Fatalf("create head branch: %v", err)
	}

	customRole := models.FamilyRole{
		FamilyID:    fam.ID,
		Name:        "Branch Reporter",
		Slug:        "branch-reporter",
		IsSystem:    false,
		AllBranches: boolPtr(false),
		Permissions: db.JSON[[]string]{V: []string{
			string(enums.FamilyPermissionReportsView),
			string(enums.FamilyPermissionSchedulesManage),
		}},
	}
	if err := model.Create(ctx, &customRole); err != nil {
		t.Fatalf("create custom role: %v", err)
	}

	unassigned, unassignedMem := createUser(t, client, userOpts{name: "Unassigned Reporter", role: enums.RoleFinancialSecretary, family: &fam})
	if err := model.Update(ctx, unassignedMem, db.Values{
		"family_role_id":    customRole.ID,
		"primary_branch_id": nil,
	}); err != nil {
		t.Fatalf("assign custom role: %v", err)
	}
	admin, _ := createUser(t, client, userOpts{name: "Schedule Scope Admin", role: enums.RoleAdmin, family: &fam})

	schedURL := "/f/" + fam.Slug + "/reports/schedules"
	fromURL := "/f/" + fam.Slug + "/reports"
	basePayload := func(name string, filters map[string]any) map[string]any {
		return map[string]any{
			"name":        name,
			"report_type": "contribution_register",
			"format":      "csv",
			"frequency":   "monthly",
			"timezone":    "UTC",
			"next_run_at": time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02T15:04"),
			"channels":    []string{"email"},
			"recipients":  []string{"ops@familyfund.test"},
			"filters":     filters,
		}
	}

	// Unassigned restricted officer with no branch_id is denied.
	client.ActingAs(&unassigned).
		From(fromURL).
		PostJSON(schedURL, basePayload("Unassigned No Branch", map[string]any{})).
		AssertForbidden()

	// Unassigned restricted officer smuggling filters.branch_id is also denied.
	client.ActingAs(&unassigned).
		From(fromURL).
		PostJSON(schedURL, basePayload("Unassigned Smuggled Filter", map[string]any{"branch_id": headBranch.ID})).
		AssertForbidden()

	cnt, err := model.Query[models.ReportSchedule]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || cnt != 0 {
		t.Fatalf("expected 0 schedules for unassigned reporter, got %d (err=%v)", cnt, err)
	}

	// Once assigned to headBranch, the restricted officer creates a schedule scoped to headBranch.
	if err := model.Update(ctx, unassignedMem, db.Values{"primary_branch_id": headBranch.ID}); err != nil {
		t.Fatalf("assign primary_branch_id: %v", err)
	}
	client.ActingAs(&unassigned).
		From(fromURL).
		PostJSON(schedURL, basePayload("Assigned Reporter Schedule", map[string]any{})).
		AssertRedirectBackWithoutErrors()

	assignedSched, err := model.Query[models.ReportSchedule]().
		WhereEq("family_id", fam.ID).
		WhereEq("name", "Assigned Reporter Schedule").
		First(ctx)
	if err != nil {
		t.Fatalf("find assigned schedule: %v", err)
	}
	if assignedSched.BranchID == nil || *assignedSched.BranchID != headBranch.ID {
		t.Fatalf("expected assigned schedule branch_id=%d, got %v", headBranch.ID, assignedSched.BranchID)
	}

	// Unrestricted admin can still create a family-wide schedule (nil branch_id).
	client.ActingAs(&admin).
		From(fromURL).
		PostJSON(schedURL, basePayload("Admin Family Wide Schedule", map[string]any{})).
		AssertRedirectBackWithoutErrors()

	adminSched, err := model.Query[models.ReportSchedule]().
		WhereEq("family_id", fam.ID).
		WhereEq("name", "Admin Family Wide Schedule").
		First(ctx)
	if err != nil {
		t.Fatalf("find admin schedule: %v", err)
	}
	if adminSched.BranchID != nil {
		t.Fatalf("expected admin family-wide schedule branch_id=nil, got %v", *adminSched.BranchID)
	}
}

func TestScheduleStoreRequiresOwnedMemberForMemberStatement(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Member Stmt Sched A", planID: &plan.ID})
	otherFam := createFamily(t, client, familyOpts{name: "Member Stmt Sched B", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Sched Admin", role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{name: "Owned Member", role: enums.RoleMember, family: &fam})
	otherMember, _ := createUser(t, client, userOpts{name: "Foreign Member", role: enums.RoleMember, family: &otherFam})

	schedURL := "/f/" + fam.Slug + "/reports/schedules"
	fromURL := "/f/" + fam.Slug + "/reports"
	payload := func(name string, filters map[string]any) map[string]any {
		return map[string]any{
			"name":        name,
			"report_type": "member_statement",
			"format":      "csv",
			"frequency":   "monthly",
			"timezone":    "UTC",
			"next_run_at": time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02T15:04"),
			"channels":    []string{"email"},
			"recipients":  []string{"member@familyfund.test"},
			"filters":     filters,
		}
	}

	// Missing member_id is rejected.
	missingRes := client.ActingAs(&admin).
		From(fromURL).
		PostJSON(schedURL, payload("Missing Member", map[string]any{})).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(missingRes.Body, `"member_id"`) {
		t.Fatalf("expected member_id validation error, got: %s", missingRes.Body)
	}

	// Member belonging to another family is rejected.
	foreignRes := client.ActingAs(&admin).
		From(fromURL).
		PostJSON(schedURL, payload("Foreign Member Stmt", map[string]any{"member_id": otherMember.ID})).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(foreignRes.Body, `"member_id"`) {
		t.Fatalf("expected member_id validation error for foreign member, got: %s", foreignRes.Body)
	}

	cnt, err := model.Query[models.ReportSchedule]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || cnt != 0 {
		t.Fatalf("expected 0 schedules after invalid member_id, got %d (err=%v)", cnt, err)
	}

	// Active member belonging to the same family succeeds and persists member_id in filters.
	client.ActingAs(&admin).
		From(fromURL).
		PostJSON(schedURL, payload("Valid Member Stmt", map[string]any{"member_id": member.ID})).
		AssertRedirectBackWithoutErrors()

	saved, err := model.Query[models.ReportSchedule]().
		WhereEq("family_id", fam.ID).
		WhereEq("name", "Valid Member Stmt").
		First(ctx)
	if err != nil {
		t.Fatalf("find saved member statement schedule: %v", err)
	}
	gotMemberID := saved.Filters.V["member_id"]
	if gotMemberID != float64(member.ID) && gotMemberID != int64(member.ID) {
		t.Fatalf("expected filters.member_id=%d, got %#v", member.ID, gotMemberID)
	}
}

func TestContributionRegisterCSVExportRespectsSearchAndMinOutstandingFilters(t *testing.T) {
	client := newDefaultClient(t)

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Filtered CSV Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Export Admin", role: enums.RoleAdmin, family: &fam})
	high, _ := createUser(t, client, userOpts{name: "Adaeze High", role: enums.RoleMember, family: &fam})
	low, _ := createUser(t, client, userOpts{name: "Bola Low", role: enums.RoleMember, family: &fam})

	createContribution(t, client, fam, high, 2026, 3, 10000)
	createContribution(t, client, fam, low, 2026, 3, 2000)

	searchRes := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/export?type=contribution_register&format=csv&year=2026&month=3&search=Adaeze").
		AssertOK()
	if !strings.Contains(searchRes.Body, "Adaeze High") || strings.Contains(searchRes.Body, "Bola Low") {
		t.Fatalf("expected search CSV to include only Adaeze High, got:\n%s", searchRes.Body)
	}

	minRes := client.ActingAs(&admin).
		Get("/f/" + fam.Slug + "/reports/export?type=contribution_register&format=csv&year=2026&month=3&min_outstanding=5000").
		AssertOK()
	if !strings.Contains(minRes.Body, "Adaeze High") || strings.Contains(minRes.Body, "Bola Low") {
		t.Fatalf("expected min_outstanding CSV to include only Adaeze High, got:\n%s", minRes.Body)
	}
}

func TestContributionReviewExcludesUncategorizedAndZeroObligationMembers(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Review Eligibility Family", planID: &plan.ID})

	employedCat := models.FamilyCategory{FamilyID: fam.ID, Name: "Employed Review", Slug: "employed-review", MonthlyAmount: 5000, SortOrder: 10}
	exemptCat := models.FamilyCategory{FamilyID: fam.ID, Name: "Exempt Review", Slug: "exempt-review", MonthlyAmount: 0, SortOrder: 20}
	if err := model.Create(ctx, &employedCat); err != nil {
		t.Fatalf("create employedCat: %v", err)
	}
	if err := model.Create(ctx, &exemptCat); err != nil {
		t.Fatalf("create exemptCat: %v", err)
	}

	contributing, contributingMem := createUser(t, client, userOpts{name: "Contributing Member", role: enums.RoleMember, family: &fam})
	_, uncategorizedMem := createUser(t, client, userOpts{name: "Uncategorized Member", role: enums.RoleMember, family: &fam})
	_, exemptMem := createUser(t, client, userOpts{name: "Exempt Member", role: enums.RoleMember, family: &fam})

	if err := model.Update(ctx, contributingMem, db.Values{"family_category_id": employedCat.ID, "category": nil}); err != nil {
		t.Fatalf("assign contributing category: %v", err)
	}
	if err := model.Update(ctx, uncategorizedMem, db.Values{"family_category_id": nil, "category": nil}); err != nil {
		t.Fatalf("clear uncategorized category: %v", err)
	}
	if err := model.Update(ctx, exemptMem, db.Values{"family_category_id": exemptCat.ID, "category": nil}); err != nil {
		t.Fatalf("assign exempt category: %v", err)
	}

	res, err := finance.BuildContributionReview(ctx, &fam, finance.ContributionReviewFilters{Year: 2026, Month: 3})
	if err != nil {
		t.Fatalf("BuildContributionReview: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0].UserID != contributing.ID || res.Rows[0].ExpectedAmount != 5000 {
		t.Fatalf("expected only contributing member (5000), got %+v", res.Rows)
	}
	if res.Summary.MemberCount != 1 || res.Summary.TotalExpected != 5000 || res.Summary.StatusCounts["unpaid"] != 1 {
		t.Fatalf("unexpected review summary: %+v", res.Summary)
	}
}

func TestScheduleStoreRequiresSchedulesManageAndFutureRunTime(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()

	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Schedule Auth Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Sched Auth Admin", role: enums.RoleAdmin, family: &fam})

	readOnlyRole := models.FamilyRole{
		FamilyID:    fam.ID,
		Name:        "Read Only Reporter",
		Slug:        "read-only-reporter",
		IsSystem:    false,
		AllBranches: boolPtr(true),
		Permissions: db.JSON[[]string]{V: []string{string(enums.FamilyPermissionReportsView)}},
	}
	if err := model.Create(ctx, &readOnlyRole); err != nil {
		t.Fatalf("create readOnlyRole: %v", err)
	}
	readOnly, readOnlyMem := createUser(t, client, userOpts{name: "Read Only User", role: enums.RoleFinancialSecretary, family: &fam})
	if err := model.Update(ctx, readOnlyMem, db.Values{"family_role_id": readOnlyRole.ID}); err != nil {
		t.Fatalf("assign readOnlyRole: %v", err)
	}

	futureRun := time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02T15:04")
	pastRun := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02T15:04")
	schedURL := "/f/" + fam.Slug + "/reports/schedules"
	fromURL := "/f/" + fam.Slug + "/reports"
	payload := func(name, nextRun string) map[string]any {
		return map[string]any{
			"name":        name,
			"report_type": "contribution_register",
			"format":      "csv",
			"frequency":   "monthly",
			"timezone":    "UTC",
			"next_run_at": nextRun,
			"channels":    []string{"email"},
			"recipients":  []string{"ops@familyfund.test"},
			"filters":     map[string]any{},
		}
	}

	// Read-only reports.view role without schedules.manage cannot create a schedule.
	client.ActingAs(&readOnly).
		From(fromURL).
		PostJSON(schedURL, payload("Unauthorized Schedule", futureRun)).
		AssertForbidden()

	// Past next_run_at is rejected.
	pastRes := client.ActingAs(&admin).
		From(fromURL).
		PostJSON(schedURL, payload("Past Schedule", pastRun)).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(pastRes.Body, `"next_run_at"`) {
		t.Fatalf("expected next_run_at validation error for past timestamp, got: %s", pastRes.Body)
	}

	cnt, err := model.Query[models.ReportSchedule]().WhereEq("family_id", fam.ID).Count(ctx)
	if err != nil || cnt != 0 {
		t.Fatalf("expected 0 schedules after rejected requests, got %d (err=%v)", cnt, err)
	}

	// Authorized admin with a future run time succeeds.
	client.ActingAs(&admin).
		From(fromURL).
		PostJSON(schedURL, payload("Valid Future Schedule", futureRun)).
		AssertRedirectBackWithoutErrors()

	saved, err := model.Query[models.ReportSchedule]().
		WhereEq("family_id", fam.ID).
		WhereEq("name", "Valid Future Schedule").
		First(ctx)
	if err != nil {
		t.Fatalf("find saved schedule: %v", err)
	}

	// Read-only reports.view role cannot delete the schedule either.
	client.ActingAs(&readOnly).
		Delete(schedURL + "/" + strconv.FormatInt(saved.ID, 10)).
		AssertForbidden()
}
