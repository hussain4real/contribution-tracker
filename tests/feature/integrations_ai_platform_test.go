package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/agents"
	"app/enums"
	"app/features"
	"app/jobs"
	"app/models"
	"app/paystack"
	"app/services"
	"app/tests"
	"app/whatsapp"
)

func TestPaystackHostedCheckoutUsesRestrictedKey(t *testing.T) {
	const key = "rk_test_hosted_checkout"
	const signing = "whsec_test_hosted_checkout"
	client := tests.New(t, laraveltest.Env(map[string]string{
		"PAYSTACK_BASE_URL":               "https://paystack.test",
		"PAYSTACK_RESTRICTED_KEY":         key,
		"PAYSTACK_WEBHOOK_SIGNING_SECRET": signing,
	}))
	api := httpclienttest.New(client).Respond("paystack.test/transaction/initialize", httpclienttest.JSON(map[string]any{
		"data": map[string]string{"access_code": "checkout", "authorization_url": "https://paystack.test/pay"},
	}))
	plan := createOrganizationPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	if err := model.Update(client.Context(), &family, db.Values{
		"bank_code": "058", "account_number": "0123456789", "paystack_subaccount_code": "ACCT_test",
	}); err != nil {
		t.Fatal(err)
	}
	member, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleMember})
	now := client.Now().UTC()
	contribution := createContribution(t, client, family, member, now.Year(), int(now.Month()), 5000)
	path := "/f/" + family.Slug
	client.ActingAs(&member).Get(path+"/pay").AssertOK().AssertInertia("Pay/Index").
		AssertProp("has_paystack", true).AssertPropMissing("paystack_public_key").AssertDontSee(key).AssertDontSee(signing)
	client.ActingAs(&member).Get(path + "/subscription").AssertOK().AssertInertia("Subscription/Index").
		AssertPropMissing("paystack_public_key").AssertDontSee(key).AssertDontSee(signing)
	estimate := paystack.NewFeeCalculator().EstimateForContributionAmount(5000)
	client.ActingAs(&member).PostJSON(path+"/pay/initiate", map[string]any{
		"contribution_ids":                  []int64{contribution.ID},
		"expected_contribution_amount_kobo": estimate.ContributionAmountKobo,
		"expected_gross_amount_kobo":        estimate.GrossAmountKobo,
	}).AssertOK().AssertJSONPath("authorization_url", "https://paystack.test/pay").AssertDontSee(key).AssertDontSee(signing)
	api.AssertSentCount(1)
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasHeader("Authorization", "Bearer "+key) && req.Data()["subaccount"] == "ACCT_test"
	})
}

func TestPaystackRejectsUnsignedAndLegacyWebhooks(t *testing.T) {
	const secret = "whsec_test_only"
	client := tests.New(t, laraveltest.Env(map[string]string{"PAYSTACK_WEBHOOK_SIGNING_SECRET": secret}))
	queued := queuetest.New(client)
	payload := []byte(`{"event":"charge.success","data":{"reference":"test"}}`)
	client.PostBody("/webhooks/paystack", "application/json", payload).AssertForbidden()
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(payload)
	client.WithHeader("X-Paystack-Signature", hex.EncodeToString(mac.Sum(nil))).
		PostBody("/webhooks/paystack", "application/json", payload).AssertForbidden()
	client.WithHeader("Paystack-Signature", "invalid").
		PostBody("/webhooks/paystack", "application/json", payload).AssertForbidden()
	queued.AssertNothingPushed()
}

func TestPaystackAcknowledgesTimestampedWebhookAfterQueuing(t *testing.T) {
	const secret = "whsec_test_only"
	client := tests.New(t, laraveltest.Env(map[string]string{"PAYSTACK_WEBHOOK_SIGNING_SECRET": secret}))
	queued := queuetest.New(client)
	payload := []byte(`{"event":"charge.success","data":{"reference":"test"}}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	signature := "t=" + timestamp + ",v1=whk_test:" + hex.EncodeToString(mac.Sum(nil))
	client.WithHeader("Paystack-Signature", signature).
		PostBody("/webhooks/paystack", "application/json", payload).
		AssertOK()
	queued.AssertPushed(func(job queuetest.Job[jobs.ProcessPaystackWebhook]) bool {
		return job.Job.Payload["event"] == "charge.success"
	})
}

func TestWhatsAppWebhookVerifyAndSignatureCheck(t *testing.T) {
	const verifyToken = "wa_verify_token_test"
	const appSecret = "wa_app_secret_test"
	client := newDefaultClient(t)
	services.From(client.Context()).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		WebhookVerifyToken: verifyToken,
		AppSecret:          appSecret,
	})
	queued := queuetest.New(client)

	// Verify challenge succeeds with matching token and fails otherwise.
	client.Get("/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=" + verifyToken + "&hub.challenge=12345").
		AssertOK().
		AssertSee("12345")

	client.Get("/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=12345").
		AssertForbidden()

	// Signed inbound webhook.
	payload := []byte(`{"object":"whatsapp_business_account","entry":[]}`)
	client.WithHeader("X-Hub-Signature-256", "sha256=invalid").
		PostBody("/webhooks/whatsapp", "application/json", payload).
		AssertForbidden()
	queued.AssertNothingPushed()

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	client.WithHeader("X-Hub-Signature-256", sig).
		PostBody("/webhooks/whatsapp", "application/json", payload).
		AssertOK()

	queued.AssertPushed(func(job queuetest.Job[jobs.ProcessWhatsAppWebhook]) bool {
		return job.Job.EncryptedPayload != "" && len(job.Job.Payload) == 0
	})
}

func TestWhatsAppInboxRoleGate(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	finSec, _ := createUser(t, client, userOpts{role: enums.RoleFinancialSecretary, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/inbox/whatsapp").AssertOK().AssertInertia("Inbox/Index")
	client.ActingAs(&finSec).Get("/f/" + fam.Slug + "/inbox/whatsapp").AssertOK().AssertInertia("Inbox/Index")
	client.ActingAs(&member).Get("/f/" + fam.Slug + "/inbox/whatsapp").AssertForbidden()
}

func TestAIAssistantGatingStreamingRenameDeleteAndTranscribe(t *testing.T) {
	client := testsNewWithEnv(t, map[string]string{
		"OPENAI_API_KEY": "test-openai-key",
	})
	plan := createFamilyPlan(t, client)
	freePlan := createFreePlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	freeFam := createFamily(t, client, familyOpts{planID: &freePlan.ID})
	admin, membership := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	freeAdmin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &freeFam})

	// Feature flag OFF -> 404.
	if err := features.DeactivateForEveryone(client.Context(), features.AiAssistant); err != nil {
		t.Fatalf("deactivate flag: %v", err)
	}
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/ai").AssertNotFound()

	// Feature flag ON, Free plan (no ai_assistant entitlement) -> blocked.
	if err := features.ActivateForEveryone(client.Context(), features.AiAssistant); err != nil {
		t.Fatalf("activate flag: %v", err)
	}
	client.ActingAs(&freeAdmin).GetJSON("/f/" + freeFam.Slug + "/ai").AssertForbidden()

	// Feature flag ON + Family plan -> 200 Ai/Chat.
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/ai").AssertOK().AssertInertia("Ai/Chat")

	// Streaming chat via aitest fake.
	aiFake := aitest.New(client).PreventStrayPrompts()
	aiFake.Respond(aitest.Text("Your family fund balance is NGN 50,000."))
	streamRes := client.ActingAs(&admin).PostJSON("/f/"+fam.Slug+"/ai/chat", map[string]any{
		"message": "What is our family balance?",
	})
	streamRes.AssertOK()
	if !strings.Contains(streamRes.Body, "50,000") {
		t.Errorf("expected streamed AI response to contain balance, got: %s", streamRes.Body)
	}

	// Create a conversation owned by the membership, then rename and delete it.
	owner := agents.OwnerForMembership(membership)
	convID := uuid.New().String()
	now := time.Now().UTC()
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         convID,
		"user_id":    owner.UserID,
		"agent":      "family-assistant",
		"title":      "Initial Title",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/ai").
		Patch("/f/"+fam.Slug+"/ai/conversations/"+convID, url.Values{
			"title": {"Renamed Budget Thread"},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertDatabaseHas("agent_conversations", db.Values{
		"id":    convID,
		"title": "Renamed Budget Thread",
	})

	client.ActingAs(&admin).
		From("/f/" + fam.Slug + "/ai").
		Delete("/f/" + fam.Slug + "/ai/conversations/" + convID).
		AssertRedirectBackWithoutErrors()

	client.AssertDatabaseMissing("agent_conversations", db.Values{
		"id": convID,
	})

	// Transcription endpoint with aitest.FakeTranscriptions.
	txFake := aitest.FakeTranscriptions(client).PreventStray()
	txFake.Respond("Record 4000 payment for Ada.")
	wav := append([]byte("RIFF\x24\x08\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x44\xac\x00\x00\x88\x58\x01\x00\x02\x00\x10\x00data\x00\x08\x00\x00"), make([]byte, 2048)...)
	txRes := client.ActingAs(&admin).Upload("/f/"+fam.Slug+"/ai/transcribe", url.Values{
		"client_mime_type": {"audio/wav"},
		"audio_level":      {"0.5"},
	}, webtest.File{
		Field:   "audio",
		Name:    "note.wav",
		Content: wav,
	})
	txRes.AssertOK().AssertJSON(map[string]any{"text": "Record 4000 payment for Ada."})
}

func TestPlatformSuperAdminPagesAndImpersonation(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Target Family", slug: "target-family", planID: &plan.ID})
	superAdmin, _ := createUser(t, client, userOpts{
		name:       "Platform Boss",
		email:      "boss@platform.test",
		superAdmin: true,
	})
	member, _ := createUser(t, client, userOpts{
		name:   "Target User",
		email:  "target@family.test",
		role:   enums.RoleAdmin,
		family: &fam,
	})

	// Seed a WhatsApp message so the list renders with data.
	waMsg := models.WhatsAppMessage{
		Direction: models.WhatsAppDirectionInbound,
		From:      strPtr("2348012345678"),
		Type:      "text",
		Body:      strPtr("Hello"),
		Status:    "received",
		FamilyID:  &fam.ID,
		UserID:    &member.ID,
	}
	if err := model.Create(client.Context(), &waMsg); err != nil {
		t.Fatalf("create whatsapp message: %v", err)
	}

	// Guest redirects to /login.
	client.NewBrowser().WithoutRedirects().Get("/platform").AssertRedirect("/login")

	// Non-super-admin gets 403.
	client.NewBrowser().ActingAs(&member).Get("/platform").AssertForbidden()

	// Super-admin loads all /platform pages.
	adminBrowser := client.NewBrowser().ActingAs(&superAdmin)
	pages := []struct {
		path      string
		component string
	}{
		{"/platform", "Platform/Dashboard"},
		{"/platform/users", "Platform/Users/Index"},
		{"/platform/families", "Platform/Families/Index"},
		{"/platform/plans", "Platform/Plans/Index"},
		{"/platform/whatsapp", "Platform/WhatsApp/Index"},
		{"/platform/ai-usage", "Platform/AiUsage"},
		{"/platform/feature-flags", "Platform/FeatureFlags"},
	}
	for _, p := range pages {
		t.Run(p.path, func(t *testing.T) {
			adminBrowser.Get(p.path).AssertOK().AssertInertia(p.component)
		})
	}

	// Impersonate target user -> lands on /f/{slug}/dashboard -> stop-impersonating -> /platform.
	impBrowser := client.NewBrowser()
	impBrowser.Post("/login", url.Values{
		"email":    {superAdmin.Email},
		"password": {"password"},
	}).AssertAuthenticatedAs(&superAdmin)

	impBrowser.Post("/platform/users/"+int64ToStr(member.ID)+"/impersonate", nil).
		AssertRedirect("/f/" + fam.Slug + "/dashboard").
		AssertOK().
		AssertAuthenticatedAs(&member)

	impBrowser.Post("/platform/stop-impersonating", nil).
		AssertRedirect("/platform").
		AssertOK().
		AssertAuthenticatedAs(&superAdmin)
}

func testsNewWithEnv(t *testing.T, overrides map[string]string) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(overrides))
}

func int64ToStr(v int64) string {
	return strconv.FormatInt(v, 10)
}
