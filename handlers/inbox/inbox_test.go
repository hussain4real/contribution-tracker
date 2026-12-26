package inbox_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/bootstrap"
	"app/enums"
	"app/handlers/inbox"
	"app/models"
	"app/plans"
)

type inboxFixture struct {
	client    *laraveltest.Client
	admin     models.User
	secretary models.User
	member    models.User
	family    models.Family
}

func setupInboxFixture(t *testing.T, waBaseURL string) inboxFixture {
	t.Helper()
	opts := bootstrap.Options()
	opts.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/inbox/whatsapp", inbox.Index)
		route.Get("/inbox/whatsapp/{phone}", inbox.Show)
		route.Post("/inbox/whatsapp/{phone}/reply", inbox.Reply)
	}

	env := map[string]string{
		"APP_ENV":                  "testing",
		"APP_DEBUG":                "true",
		"BCRYPT_ROUNDS":            "4",
		"BROADCAST_CONNECTION":     "discard",
		"CACHE_STORE":              "memory",
		"DATABASE_URL":             "sqlite::memory:",
		"DB_CONNECTION":            "",
		"FEATURE_STORE":            "memory",
		"INERTIA_SSR":              "false",
		"MAIL_MAILER":              "log",
		"OTEL_SDK_DISABLED":        "true",
		"QUEUE_CONNECTION":         "sync",
		"SEARCH_ENGINE":            "database",
		"SESSION_DRIVER":           "memory",
		"WORKFLOW_STORE":           "memory",
		"WHATSAPP_PHONE_NUMBER_ID": "123456789",
		"WHATSAPP_ACCESS_TOKEN":    "test-token",
	}
	if waBaseURL != "" {
		t.Setenv("WHATSAPP_BASE_URL", waBaseURL)
		t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "123456789")
		t.Setenv("WHATSAPP_ACCESS_TOKEN", "test-token")
		env["WHATSAPP_BASE_URL"] = waBaseURL
	}

	client := laraveltest.New(t, opts,
		laraveltest.Env(env),
		laraveltest.RefreshDatabase,
	)
	ctx := client.Context()

	isActive := true
	plan := models.PlatformPlan{
		Name:     "Family",
		Slug:     plans.Family,
		Price:    500000,
		IsActive: &isActive,
		Features: &db.JSON[[]string]{V: plans.FamilyFeatures()},
	}
	if err := model.Create(ctx, &plan); err != nil {
		t.Fatalf("create plan: %v", err)
	}

	fam := models.Family{
		Name:               "Okafor Family",
		Slug:               "okafor",
		Currency:           "NGN",
		DueDay:             28,
		SubscriptionStatus: "active",
		PlatformPlanID:     &plan.ID,
	}
	if err := model.Create(ctx, &fam); err != nil {
		t.Fatalf("create family: %v", err)
	}

	mkUser := func(name, email string, role enums.Role) models.User {
		u := models.User{
			Name:            name,
			Email:           email,
			Password:        "password",
			Role:            role,
			FamilyID:        &fam.ID,
			CurrentFamilyID: &fam.ID,
		}
		if err := model.Create(ctx, &u); err != nil {
			t.Fatalf("create user %s: %v", email, err)
		}
		m := models.FamilyMembership{
			FamilyID: fam.ID,
			UserID:   u.ID,
			Role:     role,
		}
		if err := model.Create(ctx, &m); err != nil {
			t.Fatalf("create membership %s: %v", email, err)
		}
		return u
	}

	return inboxFixture{
		client:    client,
		admin:     mkUser("Admin User", "admin@example.com", enums.RoleAdmin),
		secretary: mkUser("Secretary User", "sec@example.com", enums.RoleFinancialSecretary),
		member:    mkUser("Member User", "member@example.com", enums.RoleMember),
		family:    fam,
	}
}

func seedMessage(t *testing.T, fx inboxFixture, dir models.WhatsAppDirection, from, to, body, status string, userID *int64, createdAt time.Time) {
	t.Helper()
	msg := models.WhatsAppMessage{
		Direction: dir,
		From:      &from,
		To:        &to,
		Type:      "text",
		Body:      &body,
		Status:    status,
		FamilyID:  &fx.family.ID,
		UserID:    userID,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}
	if err := model.Create(fx.client.Context(), &msg); err != nil {
		t.Fatalf("seed message: %v", err)
	}
}

func TestInboxRoleGateAndThreadGrouping(t *testing.T) {
	fx := setupInboxFixture(t, "")
	now := time.Now().UTC()

	seedMessage(t, fx, models.WhatsAppDirectionInbound, "2348011111111", "123456789", "Hi there", "received", &fx.member.ID, now.Add(-10*time.Minute))
	seedMessage(t, fx, models.WhatsAppDirectionOutbound, "123456789", "2348011111111", "Hello back!", "sent", &fx.member.ID, now.Add(-5*time.Minute))
	seedMessage(t, fx, models.WhatsAppDirectionInbound, "2348022222222", "123456789", "Question about dues", "received", nil, now.Add(-20*time.Minute))

	// Regular member is forbidden.
	fx.client.ActingAs(&fx.member).
		Get("/inbox/whatsapp").
		AssertStatus(http.StatusForbidden)

	// Financial Secretary can access.
	res := fx.client.ActingAs(&fx.secretary).
		WithHeader("X-Inertia", "true").
		Get("/inbox/whatsapp")
	res.AssertOK()

	var page struct {
		Component string `json:"component"`
		Props     struct {
			Threads []inbox.ThreadSummary `json:"threads"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("unmarshal inertia payload: %v", err)
	}
	if page.Component != "Inbox/Index" {
		t.Fatalf("component = %q, want Inbox/Index", page.Component)
	}
	if len(page.Props.Threads) != 2 {
		t.Fatalf("got %d threads, want 2: %+v", len(page.Props.Threads), page.Props.Threads)
	}
	first := page.Props.Threads[0]
	if first.Phone != "2348011111111" || first.MessageCount != 2 {
		t.Fatalf("unexpected first thread: %+v", first)
	}
	if first.LastBody == nil || *first.LastBody != "Hello back!" {
		t.Fatalf("expected latest body from outbound reply, got %v", first.LastBody)
	}
	if first.MemberName == nil || *first.MemberName != fx.member.Name {
		t.Fatalf("expected member name %q, got %v", fx.member.Name, first.MemberName)
	}
}

func TestShowNormalizesPhoneAndComputesReplyWindow(t *testing.T) {
	fx := setupInboxFixture(t, "")
	now := time.Now().UTC()

	seedMessage(t, fx, models.WhatsAppDirectionInbound, "2348011111111", "123456789", "Recent question", "received", &fx.member.ID, now.Add(-1*time.Hour))
	seedMessage(t, fx, models.WhatsAppDirectionInbound, "2348099999999", "123456789", "Old question", "received", nil, now.Add(-26*time.Hour))

	res := fx.client.ActingAs(&fx.admin).
		WithHeader("X-Inertia", "true").
		Get("/inbox/whatsapp/+234-801-111-1111")
	res.AssertOK()

	var page struct {
		Component string `json:"component"`
		Props     struct {
			Phone    string                `json:"phone"`
			CanReply bool                  `json:"canReply"`
			Messages []inbox.ThreadMessage `json:"messages"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if page.Component != "Inbox/Thread" || page.Props.Phone != "2348011111111" || !page.Props.CanReply || len(page.Props.Messages) != 1 {
		t.Fatalf("unexpected thread props: %+v", page)
	}

	oldRes := fx.client.ActingAs(&fx.admin).
		WithHeader("X-Inertia", "true").
		Get("/inbox/whatsapp/2348099999999")
	oldRes.AssertOK()
	if err := json.Unmarshal([]byte(oldRes.Body), &page); err != nil {
		t.Fatalf("unmarshal old thread: %v", err)
	}
	if page.Props.CanReply {
		t.Fatalf("expected canReply=false for >24h old inbound message")
	}

	fx.client.ActingAs(&fx.admin).
		Get("/inbox/whatsapp/not-a-phone").
		AssertStatus(http.StatusNotFound)
}

func TestReplyEnforcesWindowQuotaAndSendsText(t *testing.T) {
	sentCount := 0
	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentCount++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.test123"}]}`))
	}))
	defer waServer.Close()

	fx := setupInboxFixture(t, waServer.URL)
	now := time.Now().UTC()

	seedMessage(t, fx, models.WhatsAppDirectionInbound, "2348011111111", "123456789", "Need help", "received", &fx.member.ID, now.Add(-1*time.Hour))
	seedMessage(t, fx, models.WhatsAppDirectionInbound, "2348099999999", "123456789", "Too old", "received", nil, now.Add(-25*time.Hour))

	// Valid reply inside 24h window sends through WhatsApp client and persists outbound row.
	res := fx.client.WithoutRedirects().ActingAs(&fx.admin).
		PostJSON("/inbox/whatsapp/2348011111111/reply", map[string]any{"body": "Happy to help!"})
	res.AssertStatus(http.StatusFound)
	res.AssertSessionHas("success", "Reply sent.")
	if sentCount != 1 {
		t.Fatalf("expected 1 WhatsApp API call, got %d", sentCount)
	}
	saved, err := model.Query[models.WhatsAppMessage]().
		WhereEq("family_id", fx.family.ID).
		WhereEq("direction", models.WhatsAppDirectionOutbound).
		WhereEq("to", "2348011111111").
		Exists(fx.client.Context())
	if err != nil || !saved {
		t.Fatalf("expected outbound WhatsApp message to be persisted (err=%v)", err)
	}

	// Reply outside 24h window is rejected without calling WhatsApp API.
	fx.client.WithoutRedirects().ActingAs(&fx.admin).
		PostJSON("/inbox/whatsapp/2348099999999/reply", map[string]any{"body": "Too late"}).
		AssertStatus(http.StatusFound)
	if sentCount != 1 {
		t.Fatalf("expected no additional API call outside 24h window, got %d", sentCount)
	}

	// Member cannot reply.
	fx.client.ActingAs(&fx.member).
		PostJSON("/inbox/whatsapp/2348011111111/reply", map[string]any{"body": "Nope"}).
		AssertStatus(http.StatusForbidden)

	// Exhaust monthly WhatsApp quota (100 for Family plan) and confirm send is blocked.
	for range 99 {
		seedMessage(t, fx, models.WhatsAppDirectionOutbound, "123456789", "2348011111111", "bulk", "sent", &fx.member.ID, now)
	}
	fx.client.WithoutRedirects().ActingAs(&fx.admin).
		PostJSON("/inbox/whatsapp/2348011111111/reply", map[string]any{"body": "Over quota"}).
		AssertStatus(http.StatusFound)
	if sentCount != 1 {
		t.Fatalf("expected no additional API call over quota, got %d", sentCount)
	}
}
