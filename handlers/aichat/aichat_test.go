package aichat_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/agents"
	"app/bootstrap"
	"app/enums"
	"app/familymw"
	"app/features"
	"app/handlers/aichat"
	"app/models"
	"app/plans"
)

type chatFixture struct {
	client     *laraveltest.Client
	admin      models.User
	otherUser  models.User
	family     models.Family
	membership models.FamilyMembership
	otherMem   models.FamilyMembership
}

func setupFixture(t *testing.T, withQuotaPlan bool) chatFixture {
	t.Helper()
	opts := bootstrap.Options()
	opts.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/ai", aichat.Index)
		route.Post("/ai/chat", aichat.Stream)
		route.Post("/ai/conversations/{conversation}/approve", aichat.Approve)
		route.Post("/ai/transcribe", aichat.Transcribe)
		route.Patch("/ai/conversations/{conversation}", aichat.Rename)
		route.Delete("/ai/conversations/{conversation}", aichat.Destroy)
	}
	// Preserve session + inertia middleware from bootstrap.Options().
	client := laraveltest.New(t, opts,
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
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"WORKFLOW_STORE":       "memory",
			"OPENAI_API_KEY":       "test-key",
		}),
		laraveltest.RefreshDatabase,
	)
	_ = auth.Session[models.User]{}
	_ = inertia.Middleware{Share: familymw.ShareInertiaProps}
	ctx := client.Context()

	var planID *int64
	if withQuotaPlan {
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
		planID = &plan.ID
	}

	fam := models.Family{
		Name:               "Adeyemi Family",
		Slug:               "adeyemi",
		Currency:           "NGN",
		DueDay:             28,
		SubscriptionStatus: "active",
		PlatformPlanID:     planID,
	}
	if err := model.Create(ctx, &fam); err != nil {
		t.Fatalf("create family: %v", err)
	}

	admin := models.User{
		Name:            "Ada Admin",
		Email:           "ada@example.com",
		Password:        "password",
		Role:            enums.RoleAdmin,
		FamilyID:        &fam.ID,
		CurrentFamilyID: &fam.ID,
	}
	if err := model.Create(ctx, &admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	mem := models.FamilyMembership{
		FamilyID: fam.ID,
		UserID:   admin.ID,
		Role:     enums.RoleAdmin,
	}
	if err := model.Create(ctx, &mem); err != nil {
		t.Fatalf("create admin membership: %v", err)
	}

	other := models.User{
		Name:            "Bola Member",
		Email:           "bola@example.com",
		Password:        "password",
		Role:            enums.RoleMember,
		FamilyID:        &fam.ID,
		CurrentFamilyID: &fam.ID,
	}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatalf("create other user: %v", err)
	}
	otherMem := models.FamilyMembership{
		FamilyID: fam.ID,
		UserID:   other.ID,
		Role:     enums.RoleMember,
	}
	if err := model.Create(ctx, &otherMem); err != nil {
		t.Fatalf("create other membership: %v", err)
	}

	if err := feature.For(feature.Global{}).Activate(ctx, features.AiAssistant); err != nil {
		t.Fatalf("activate ai assistant: %v", err)
	}

	return chatFixture{
		client:     client,
		admin:      admin,
		otherUser:  other,
		family:     fam,
		membership: mem,
		otherMem:   otherMem,
	}
}

func seedConversation(t *testing.T, ctx context.Context, id, ownerID, title string) {
	t.Helper()
	now := time.Now().UTC()
	if err := db.Table("agent_conversations").Insert(ctx, db.Values{
		"id":         id,
		"user_id":    ownerID,
		"agent":      agents.FamilyAssistantName,
		"title":      title,
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("seed conversation: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
		"id":              id + "-m1",
		"conversation_id": id,
		"user_id":         ownerID,
		"agent":           agents.FamilyAssistantName,
		"role":            string(ai.RoleUser),
		"status":          string(ai.MessageStatusCompleted),
		"content":         "Hello assistant",
		"parts":           `[{"type":"text","text":"Hello assistant"}]`,
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		t.Fatalf("seed message: %v", err)
	}
}

func TestIndexListsScopedConversationsMessagesAndQuota(t *testing.T) {
	fx := setupFixture(t, true)
	ctx := fx.client.Context()

	memOwner := agents.OwnerForMembership(&fx.membership)
	otherOwner := agents.OwnerForMembership(&fx.otherMem)
	legacyOwner := ai.OwnerForUser(&fx.admin)

	seedConversation(t, ctx, "conv-owned", memOwner.UserID, "Owned Chat")
	seedConversation(t, ctx, "conv-legacy", legacyOwner.UserID, "Legacy Chat")
	seedConversation(t, ctx, "conv-other", otherOwner.UserID, "Other Member Chat")

	res := fx.client.ActingAs(&fx.admin).
		WithHeader("X-Inertia", "true").
		Get("/ai?conversation=conv-owned")
	res.AssertOK()

	var page struct {
		Component string         `json:"component"`
		Props     map[string]any `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("unmarshal inertia payload: %v", err)
	}
	if page.Component != "Ai/Chat" {
		t.Fatalf("component = %q, want Ai/Chat", page.Component)
	}

	convs, _ := page.Props["conversations"].([]any)
	if len(convs) != 2 {
		t.Fatalf("got %d conversations, want 2 (owned + legacy), body=%s", len(convs), res.Body)
	}
	msgs, _ := page.Props["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	if got := page.Props["activeConversationId"]; got != "conv-owned" {
		t.Fatalf("activeConversationId = %v, want conv-owned", got)
	}
	if got := page.Props["transcriptionAvailable"]; got != true {
		t.Fatalf("transcriptionAvailable = %v, want true", got)
	}
	if prompts, _ := page.Props["suggestedPrompts"].([]any); len(prompts) == 0 {
		t.Fatalf("expected non-empty suggestedPrompts")
	}
	quota, _ := page.Props["aiQuota"].(map[string]any)
	if quota["limit"] != float64(100) {
		t.Fatalf("aiQuota.limit = %v, want 100", quota["limit"])
	}
}

func TestStreamStreamsSSEAndEnforcesQuotaAndAccess(t *testing.T) {
	fx := setupFixture(t, true)
	ctx := fx.client.Context()

	fake := aitest.New(fx.client).PreventStrayPrompts()
	fake.For(agents.FamilyAssistantName, aitest.Text("Fund balance is healthy."))

	res := fx.client.ActingAs(&fx.admin).
		PostJSON("/ai/chat", map[string]any{"message": "How is our fund balance?"})
	res.AssertOK()
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	if !strings.Contains(res.Body, "Fund balance is healthy.") {
		t.Fatalf("expected streamed text in body, got: %s", res.Body)
	}

	// Exhaust monthly quota (100 for Family plan) and confirm 429.
	now := time.Now().UTC()
	for i := range 100 {
		id := strings.Repeat("a", 50) + time.Duration(i).String()
		if len(id) > 64 {
			id = id[:64]
		}
		if err := db.Table("ai_usage_events").Insert(ctx, db.Values{
			"id":          "evt-" + string(rune('a'+i%26)) + "-" + string(rune('0'+i/26)) + "-" + string(rune('a'+(i*7)%26)),
			"user_id":     fx.admin.ID,
			"family_id":   fx.family.ID,
			"occurred_at": now,
			"kind":        "model",
			"failed":      false,
		}); err != nil {
			t.Fatalf("insert usage event %d: %v", i, err)
		}
	}

	quotaRes := fx.client.ActingAs(&fx.admin).
		PostJSON("/ai/chat", map[string]any{"message": "One more?"})
	quotaRes.AssertStatus(http.StatusTooManyRequests)

	// Disable global feature flag and confirm 403.
	if err := feature.For(feature.Global{}).Deactivate(ctx, features.AiAssistant); err != nil {
		t.Fatalf("deactivate feature: %v", err)
	}
	disabledRes := fx.client.ActingAs(&fx.admin).
		PostJSON("/ai/chat", map[string]any{"message": "Hello?"})
	disabledRes.AssertStatus(http.StatusForbidden)
}

func TestApproveResumesPausedConversation(t *testing.T) {
	fx := setupFixture(t, true)
	ctx := fx.client.Context()

	memOwner := agents.OwnerForMembership(&fx.membership)
	now := time.Now().UTC()
	convID := "conv-approve-1"
	msgID := "msg-approve-1"
	pendingJSON := `{"pending":[{"call_id":"call-1","tool_name":"send_invitation","arguments":{"email":"new@example.com","name":"New Member","role":"member"}}]}`
	if err := db.Table("agent_conversations").Insert(ctx, db.Values{
		"id":            convID,
		"user_id":       memOwner.UserID,
		"agent":         agents.FamilyAssistantName,
		"title":         "Invite flow",
		"pending_state": pendingJSON,
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
		"id":              msgID,
		"conversation_id": convID,
		"user_id":         memOwner.UserID,
		"agent":           agents.FamilyAssistantName,
		"role":            string(ai.RoleAssistant),
		"status":          string(ai.MessageStatusAwaitingApproval),
		"content":         "",
		"parts":           `[]`,
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		t.Fatalf("insert paused message: %v", err)
	}

	fake := aitest.New(fx.client).PreventStrayPrompts()
	fake.For(agents.FamilyAssistantName, aitest.Text("Understood, I declined that action."))

	res := fx.client.ActingAs(&fx.admin).
		PostJSON("/ai/conversations/"+convID+"/approve", map[string]any{
			"approval_message_id": msgID,
			"decisions":           map[string]string{"call-1": "deny"},
		})
	res.AssertOK()
	if got := res.Header.Get("X-Conversation-Id"); got != convID {
		t.Fatalf("X-Conversation-Id = %q, want %q", got, convID)
	}
}

func TestTranscribeReturnsText(t *testing.T) {
	fx := setupFixture(t, true)
	aitest.FakeTranscriptions(fx.client).Respond("How much is in the fund?")

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="audio"; filename="note.wav"`)
	h.Set("Content-Type", "audio/wav")
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatalf("create multipart part: %v", err)
	}
	// Valid minimal WAV header + padding > 4096 bytes.
	wav := make([]byte, 5000)
	copy(wav, []byte("RIFF\x00\x00\x00\x00WAVEfmt "))
	if _, err := part.Write(wav); err != nil {
		t.Fatalf("write audio: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/ai/transcribe", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res := fx.client.ActingAs(&fx.admin).Do(req)
	res.AssertOK()

	var payload struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("unmarshal transcription response: %v (body=%s)", err, res.Body)
	}
	if payload.Text != "How much is in the fund?" {
		t.Fatalf("text = %q, want %q", payload.Text, "How much is in the fund?")
	}
}

func TestRenameAndDestroyAreOwnerScoped(t *testing.T) {
	fx := setupFixture(t, true)
	ctx := fx.client.Context()

	memOwner := agents.OwnerForMembership(&fx.membership)
	otherOwner := agents.OwnerForMembership(&fx.otherMem)

	seedConversation(t, ctx, "conv-mine", memOwner.UserID, "Original Title")
	seedConversation(t, ctx, "conv-theirs", otherOwner.UserID, "Private Title")

	// Cross-user rename returns 404.
	fx.client.ActingAs(&fx.admin).
		PatchJSON("/ai/conversations/conv-theirs", map[string]any{"title": "Hacked"}).
		AssertStatus(http.StatusNotFound)

	// Owner rename succeeds.
	fx.client.WithoutRedirects().ActingAs(&fx.admin).
		PatchJSON("/ai/conversations/conv-mine", map[string]any{"title": "Renamed Chat"}).
		AssertStatus(http.StatusFound)

	conv, err := ai.Conversations().Find(ctx, "conv-mine", memOwner)
	if err != nil {
		t.Fatalf("find renamed conv: %v", err)
	}
	if conv.Title != "Renamed Chat" {
		t.Fatalf("title = %q, want Renamed Chat", conv.Title)
	}

	// Cross-user destroy returns 404.
	fx.client.ActingAs(&fx.admin).
		Delete("/ai/conversations/conv-theirs").
		AssertStatus(http.StatusNotFound)

	// Owner destroy removes conversation and messages.
	fx.client.WithoutRedirects().ActingAs(&fx.admin).
		Delete("/ai/conversations/conv-mine").
		AssertStatus(http.StatusFound)

	exists, _ := db.Table("agent_conversations").WhereEq("id", "conv-mine").Exists(ctx)
	if exists {
		t.Fatalf("expected conversation to be deleted")
	}
	msgExists, _ := db.Table("agent_conversation_messages").WhereEq("conversation_id", "conv-mine").Exists(ctx)
	if msgExists {
		t.Fatalf("expected conversation messages to be deleted")
	}
}
