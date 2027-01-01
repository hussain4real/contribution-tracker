package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/agents"
	"app/enums"
	"app/features"
	"app/jobs"
	"app/models"
	"app/plans"
	"app/tests"
	"app/whatsapp/assistant"
)

const (
	waSettings = "/settings/whatsapp/assistant"
	waPhone    = "15550100123"
	waSecret   = "test-webhook-secret"
)

type assistantFixture struct {
	client *laraveltest.Client
	api    *httpclienttest.Fake
	ai     *aitest.Fake
	user   models.User
	family models.Family
	member *models.FamilyMembership
}

func newAssistantFixture(t *testing.T, replies ...httpclienttest.Answer) assistantFixture {
	t.Helper()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_URL":     "https://familyfund.test",
		"AI_PROVIDER": "openai", "OPENAI_API_KEY": "test-only",
		"WHATSAPP_BASE_URL":        "https://graph.test",
		"WHATSAPP_PHONE_NUMBER_ID": "456", "WHATSAPP_BUSINESS_ACCOUNT_ID": "123",
		"WHATSAPP_ACCESS_TOKEN": "test-only", "WHATSAPP_APP_SECRET": waSecret, "WHATSAPP_DISPLAY_PHONE": "+1 555 0100 111",
	}), laraveltest.FakeDisk("local"))
	ctx := client.Context()
	api := httpclienttest.New(client).Respond("graph.test/*/456/messages", httpclienttest.NewSequence(replies...).WhenEmpty(httpclienttest.AnswerFunc(func(_ *httpclienttest.Request) httpclienttest.Answer {
		return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": nextSeq("outgoing")}}})
	})))
	fake := aitest.New(client).PreventStrayPrompts()
	if err := features.ActivateForEveryone(ctx, features.AiAssistant); err != nil {
		t.Fatal(err)
	}
	plan := createFamilyPlan(t, client)
	family := createFamily(t, client, familyOpts{name: "First Family", slug: "first-family", planID: &plan.ID})
	user, member := createUser(t, client, userOpts{family: &family})
	if err := model.Update(ctx, &user, db.Values{"whatsapp_phone": "+" + waPhone, "whatsapp_verified_at": client.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	return assistantFixture{client: client, api: api, ai: fake, user: user, family: family, member: member}
}

func (f assistantFixture) code(t *testing.T) string {
	t.Helper()
	state := f.client.ActingAs(&f.user).PostJSON(waSettings, map[string]any{"userId": f.user.ID}).
		AssertOK().AssertHeaderContains("Cache-Control", "no-store").JSON[assistant.Status]()
	if len(state.Code) != 6 || state.ExpiresAt == nil || state.Family != f.family.Name || state.Linked {
		t.Fatal("expected a new one-time code")
	}
	return state.Code
}

func (f assistantFixture) inbound(t *testing.T, id, from, phoneID, body string, sentAt time.Time) string {
	t.Helper()
	msg := map[string]any{"id": id, "from": from, "timestamp": strconv.FormatInt(sentAt.Unix(), 10), "type": "text", "text": map[string]string{"body": body}}
	return f.incoming(t, from, phoneID, msg)
}

func (f assistantFixture) postWebhook(t *testing.T, phoneID string, msg map[string]any) {
	t.Helper()
	f.postMessageChange(t, phoneID, map[string]any{"messages": []any{msg}})
}

func (f assistantFixture) postMessageChange(t *testing.T, phoneID string, value map[string]any) {
	t.Helper()
	value["metadata"] = map[string]string{"phone_number_id": phoneID}
	change := map[string]any{"field": "messages", "value": value}
	payload, err := json.Marshal(map[string]any{"object": "whatsapp_business_account", "entry": []any{map[string]any{"id": "123", "changes": []any{change}}}})
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte(waSecret))
	mac.Write(payload)
	f.client.WithHeader("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil))).PostBody("/webhooks/whatsapp", "application/json", payload).AssertOK()
}

func (f assistantFixture) incoming(t *testing.T, from, phoneID string, msg map[string]any) string {
	t.Helper()
	before := len(f.api.Recorded())
	f.postWebhook(t, phoneID, msg)
	var data map[string]any
	for _, call := range f.api.Recorded()[before:] {
		if call.Request.Method != "POST" || !strings.HasSuffix(call.Request.URL, "/messages") {
			continue
		}
		out := call.Request.Data()
		if out["type"] == "template" && out["template"].(map[string]any)["name"] == "payment_receipt" {
			continue
		}
		if data != nil {
			t.Fatal("more than one reply to a single message")
		}
		data = out
	}
	if data == nil {
		return ""
	}
	if data["to"] != from || data["type"] != "text" {
		t.Fatal("wrong recipient or message type")
	}
	text := data["text"].(map[string]any)
	return text["body"].(string)
}

func (f assistantFixture) send(t *testing.T, body string) string {
	t.Helper()
	return f.inbound(t, nextSeq("incoming"), waPhone, "456", body, f.client.Now())
}

func (f assistantFixture) queuedMessage(t *testing.T, body string) jobs.ProcessWhatsAppWebhook {
	t.Helper()
	queued := queuetest.New(f.client)
	f.inbound(t, "retry-me", waPhone, "456", body, f.client.Now())
	var job jobs.ProcessWhatsAppWebhook
	queued.AssertPushed(func(pushed queuetest.Job[jobs.ProcessWhatsAppWebhook]) bool {
		job = pushed.Job
		return job.EncryptedPayload != "" && len(job.Payload) == 0
	})
	return job
}

func TestWhatsAppAssistantRetriesOnlyUnfinishedReplies(t *testing.T) {
	for _, command := range []string{"LINK", "BALANCE", "HUMAN", "UNLINK", "What do I owe?"} {
		t.Run(command, func(t *testing.T) {
			sent := httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "connected"}}})
			f := newAssistantFixture(t, sent, httpclienttest.Status(503))
			ctx := f.client.Context()
			body := command
			if command == "LINK" {
				code := f.code(t)
				body = "LINK 999999"
				if code == "999999" {
					body = "LINK 000000"
				}
				f.send(t, "HELP")
			} else {
				f.connect(t)
			}
			if command == "What do I owe?" {
				f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "balance"}))
			}
			job := f.queuedMessage(t, body)
			if err := job.Handle(ctx); err == nil {
				t.Fatal("a failed private reply must return a retryable error")
			}
			row, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", "retry-me").First(ctx)
			if err != nil || row.PendingReply == nil || strings.Contains(*row.PendingReply, body) {
				t.Fatal("expected encrypted pending delivery", err)
			}
			for range 2 {
				if err := job.Handle(ctx); err != nil {
					t.Fatal(err)
				}
			}
			f.api.AssertSentCount(3)
			if command == "What do I owe?" {
				f.ai.AssertPromptedCount(1)
			}
			f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": "retry-me", "pending_assistant_reply": nil})
			if command == "LINK" {
				f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": f.user.ID, "attempts": 1})
			}
			if command == "HUMAN" {
				count, err := db.Table("whatsapp_messages").WhereEq("type", "text").WhereEq("direction", "inbound").Count(ctx)
				if err != nil || count != 1 {
					t.Fatal("expected one contact request", count, err)
				}
			}
		})
	}
}

func TestWhatsAppAssistantDropsFailedReplyWhenDisconnectedBeforeRetry(t *testing.T) {
	f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(503))
	f.connect(t)
	ctx := f.client.Context()
	job := f.queuedMessage(t, "BALANCE")
	if err := job.Handle(ctx); err == nil {
		t.Fatal("expected the temporary send failure")
	}
	if err := assistant.Disconnect(ctx, f.user.ID); err != nil {
		t.Fatal(err)
	}
	if err := job.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	f.api.AssertSentCount(2)
	f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": "retry-me", "pending_assistant_reply": nil, "body": nil})
}

func TestWhatsAppAssistantKeepsDelayedQuestionsOutOfTheInboxAfterDisconnect(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	c := f.client
	ctx := c.Context()
	job := f.queuedMessage(t, "How much is left on my March contribution?")
	c.Travel(time.Minute)
	c.ActingAs(&f.user).DeleteJSON(waSettings, map[string]any{"userId": f.user.ID}).AssertOK()
	if err := job.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseMissing("whatsapp_messages", db.Values{"wa_message_id": "retry-me", "type": "text"})
	f.ai.AssertNothingPrompted()
	f.api.AssertSentCount(1)
}

func TestWhatsAppAssistantNewMessagesAfterDisconnectGoToInbox(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.send(t, "UNLINK")
	f.client.Travel(2 * time.Second)
	f.send(t, "Please ask an officer to contact me")
	f.client.AssertDatabaseHas("whatsapp_messages", db.Values{
		"body": "Please ask an officer to contact me", "family_id": f.family.ID, "user_id": f.user.ID,
	})
	f.api.AssertSentCount(2)
}

func (f assistantFixture) connect(t *testing.T) {
	t.Helper()
	code := f.code(t)
	reply := f.send(t, "LINK "+code)
	if !strings.HasPrefix(reply, "🏠 *"+f.family.Name+"*\n\n✅ *WhatsApp Assistant connected*") ||
		!strings.Contains(reply, "until you send *UNLINK*") || !strings.Contains(reply, "change your WhatsApp number") ||
		!strings.Contains(reply, "Ask in your own words") || strings.Contains(reply, "• *BALANCE*") || strings.Contains(reply, "30 days") {
		t.Fatalf("link failed: %q", reply)
	}
	f.client.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("linked", true).AssertJSONMissingPath("code").AssertJSONMissingPath("expiresAt")
}

func TestWhatsAppAssistantRequiresOptInAndVerifiedOwnership(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.GetJSON(waSettings).AssertUnauthorized()
	c.PostJSON(waSettings, map[string]any{"userId": f.user.ID}).AssertUnauthorized()
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("linked", false).AssertJSONPath("businessPhone", "15550100111")
	c.ActingAs(&f.user).PostJSON(waSettings, map[string]any{}).AssertUnprocessable()
	c.ActingAs(&f.user).PostJSON(waSettings, map[string]any{"userId": f.user.ID + 1}).AssertForbidden()
	c.ActingAs(&f.user).DeleteJSON(waSettings, map[string]any{"userId": f.user.ID + 1}).AssertForbidden()
	other, _ := createUser(t, c, userOpts{family: &f.family})
	c.ActingAs(&other).PostJSON(waSettings, map[string]any{"userId": other.ID}).AssertUnprocessable()
	if err := model.Update(c.Context(), &other, db.Values{"whatsapp_phone": "+" + waPhone, "whatsapp_verified_at": c.Now()}); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&f.user).PostJSON(waSettings, map[string]any{"userId": f.user.ID}).AssertUnprocessable()
	f.api.AssertNothingSent()
}

func TestWhatsAppAssistantLinkIsSingleUsePrivateAndRevocable(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	if got := f.send(t, "I need a reply from the treasurer"); got != "" {
		t.Fatal("unlinked message was intercepted")
	}
	code := f.code(t)
	link, err := model.Query[models.WhatsAppAssistantLink]().First(ctx)
	if err != nil || link.CodeHash == nil || *link.CodeHash == code {
		t.Fatal("expected a stored hash only", err)
	}
	now := c.Now()
	f.inbound(t, "wrong-sender", "15550100124", "456", "LINK "+code, now)
	f.inbound(t, "wrong-business", waPhone, "987", "LINK "+code, now)
	f.inbound(t, "expired-window", waPhone, "456", "LINK "+code, now.Add(-25*time.Hour))
	f.api.AssertNothingSent()
	if reply := f.inbound(t, "link", waPhone, "456", "LINK "+code, now); !strings.Contains(reply, "✅ *WhatsApp Assistant connected*") {
		t.Fatalf("link response %q", reply)
	}
	f.inbound(t, "link", waPhone, "456", "LINK "+code, now)
	f.api.AssertSentCount(1)
	link, err = model.Query[models.WhatsAppAssistantLink]().First(ctx)
	if err != nil || link.CodeHash != nil || link.LinkedAt == nil || link.ExpiresAt != nil {
		t.Fatal("code not consumed", err)
	}
	if reply := f.send(t, "LINK "+code); !strings.Contains(reply, "already linked") {
		t.Fatal(reply)
	}
	if reply := f.send(t, "HUMAN"); !strings.Contains(reply, "officer") {
		t.Fatal(reply)
	}
	rows, err := model.Query[models.WhatsAppMessage]().OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var shared int
	for _, row := range rows {
		if row.Type == models.WhatsAppPrivate {
			if row.Body != nil || row.Payload != nil || row.UserID != nil || row.To != nil || row.From != nil {
				t.Fatal("private content persisted")
			}
		} else {
			shared++
			if row.FamilyID == nil || *row.FamilyID != f.family.ID || row.Body == nil || (!strings.Contains(*row.Body, "treasurer") && !strings.Contains(*row.Body, "officer")) {
				t.Fatal("unexpected shared message")
			}
		}
	}
	if shared != 2 {
		t.Fatalf("expected normal inbound and handoff only, got %d", shared)
	}
	c.ActingAs(&f.user).DeleteJSON(waSettings, map[string]any{"userId": f.user.ID}).AssertOK().AssertJSONPath("linked", false)
	f.send(t, "LINK "+code)
	f.send(t, "BALANCE")
	f.api.AssertSentCount(3)
	f.ai.AssertNothingPrompted()
}

func (f assistantFixture) payment(t *testing.T, member *models.FamilyMembership, contribution models.Contribution, amount, number int64) models.PaymentBatch {
	t.Helper()
	ctx := f.client.Context()
	paidAt := date.Date{Year: 2026, Month: time.March, Day: 4}
	batch := models.PaymentBatch{FamilyID: member.FamilyID, FamilyMembershipID: &member.ID, MemberName: "Member", TotalAmount: amount, PaidAt: paidAt, Method: enums.PaymentMethodCash, Source: enums.PaymentSourceManual, ReceiptNumber: number, IdempotencyKey: uuid.New().String()}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatal(err)
	}
	payment := models.Payment{ContributionID: contribution.ID, PaymentBatchID: &batch.ID, Amount: amount, PaidAt: paidAt}
	if err := model.Create(ctx, &payment); err != nil {
		t.Fatal(err)
	}
	return batch
}

func TestWhatsAppAssistantAnswersOnlyOwnEffectiveLedger(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.connect(t)
	contribution := createContribution(t, c, f.family, f.user, 2026, 3, 5000)
	batch := f.payment(t, f.member, contribution, 1500, 12)
	reversed := f.payment(t, f.member, contribution, 2500, 13)
	if err := model.Create(c.Context(), &models.FinancialReversal{FamilyID: f.family.ID, ReversibleType: models.PaymentBatchMorphType, ReversibleID: reversed.ID, Reason: "fixture"}); err != nil {
		t.Fatal(err)
	}
	other, otherMember := createUser(t, c, userOpts{family: &f.family})
	f.payment(t, otherMember, createContribution(t, c, f.family, other, 2026, 3, 90000), 80000, 14)
	reply := f.send(t, "BALANCE")
	if !strings.Contains(reply, "💰 *Your contributions*\n\nOutstanding · *NGN 3,500.00*") || !strings.Contains(reply, "Paid · NGN 1,500.00") || !strings.HasSuffix(reply, "\nhttps://familyfund.test/f/first-family/contributions/my") {
		t.Fatalf("balance: %q", reply)
	}
	if got := f.send(t, "DUES"); !strings.Contains(got, "📅 *Unpaid months*\n• March 2026 · *NGN 3,500.00*\n  Due") {
		t.Fatal(got)
	}
	if got := f.send(t, "PAYMENTS"); !strings.Contains(got, "💳 *Your recent payments*") || !strings.Contains(got, "*RECEIPT 12*") || strings.Contains(got, "#13") || strings.Contains(got, "#14") {
		t.Fatal(got)
	}
	for _, command := range []string{"RECEIPT", "RECEIPT #12"} {
		got := f.send(t, command)
		if !strings.HasSuffix(got, fmt.Sprintf("\nhttps://familyfund.test/f/first-family/payment-batches/%d/receipt", batch.ID)) || !strings.Contains(got, "🧾 *Receipt #12*\n\nAmount · *NGN 1,500.00*") {
			t.Fatal(got)
		}
	}
	receiptPath := fmt.Sprintf("/f/first-family/payment-batches/%d/receipt", batch.ID)
	c.ActingAs(&f.user).Get(receiptPath).AssertOK().AssertHeaderContains("Content-Type", "application/pdf")
	c.ActingAs(&other).Get(receiptPath).AssertForbidden()
	for _, command := range []string{"RECEIPT 13", "RECEIPT 14"} {
		if got := f.send(t, command); !strings.Contains(got, "couldn't find") || strings.Contains(got, "/receipt") {
			t.Fatal(got)
		}
	}
	f.ai.AssertNothingPrompted()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "dues", Year: 2026, Month: 3}))
	if got := f.send(t, "Have I paid for March 2026?"); !strings.Contains(got, "💰 *Your contributions in March 2026*") || !strings.Contains(got, "*NGN 3,500.00*") {
		t.Fatal(got)
	}
	f.ai.AssertPromptedCount(1)
	f.ai.AssertPrompted(func(req aitest.RecordedRequest) bool {
		return req.Agent == agents.WhatsAppAssistantName && req.LastUserText() == "Have I paid for March 2026?"
	})
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "chat", Reply: "Are you trying to submit proof of your own payment?"}))
	if got := f.send(t, "Record a payment for me"); !strings.Contains(got, "submit proof") {
		t.Fatal(got)
	}
	if count, err := db.Table("payment_batches").Count(c.Context()); err != nil || count != 3 {
		t.Fatal("ledger changed", count, err)
	}
}

func TestWhatsAppAssistantStaysLinkedAcrossTimeAndTemporaryLossOfAccess(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	f.connect(t)
	createContribution(t, c, f.family, f.user, 2026, 3, 4200)
	c.Travel(400 * 24 * time.Hour)
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("linked", true).AssertJSONMissingPath("expiresAt")
	c.ActingAs(&f.user).PostJSON(waSettings, map[string]any{"userId": f.user.ID}).AssertOK().AssertJSONPath("linked", true).AssertJSONMissingPath("code")
	if got := f.send(t, "BALANCE"); !strings.Contains(got, "*NGN 4,200.00*") {
		t.Fatal(got)
	}
	if err := features.DeactivateForEveryone(ctx, features.AiAssistant); err != nil {
		t.Fatal(err)
	}
	if got := f.send(t, "BALANCE"); !strings.Contains(got, "paused") || strings.Contains(got, f.family.Name) || strings.Contains(got, "4,200") {
		t.Fatal(got)
	}
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("linked", true).AssertJSONMissingPath("expiresAt")
	if err := features.ActivateForEveryone(ctx, features.AiAssistant); err != nil {
		t.Fatal(err)
	}
	if got := f.send(t, "DUES"); !strings.Contains(got, "*NGN 4,200.00*") {
		t.Fatal(got)
	}
	if got := f.send(t, "UNLINK"); !strings.Contains(got, "🔓 *WhatsApp Assistant disconnected*") {
		t.Fatal(got)
	}
	c.AssertDatabaseCount("whatsapp_assistant_links", 0)
	if got := f.send(t, "BALANCE"); got != "" {
		t.Fatal(got)
	}
}

func TestWhatsAppAssistantOnlyKeepsTheSameVerifiedNumber(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.connect(t)
	verify := func(number string) {
		t.Helper()
		c.Travel(time.Minute)
		c.ActingAs(&f.user).From("/settings/profile").Post("/settings/whatsapp/send-code", url.Values{
			"whatsapp_phone": {"+" + number},
		}).AssertRedirectBackWithoutErrors()
		calls := f.api.Recorded()
		payload := calls[len(calls)-1].Request.Data()
		code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(payload["text"].(map[string]any)["body"].(string))
		if code == "" || payload["to"] != number {
			t.Fatal("expected a verification code for the requested number")
		}
		c.ActingAs(&f.user).From("/settings/profile").Post("/settings/whatsapp/verify", url.Values{"code": {code}}).AssertRedirectBackWithoutErrors()
	}
	verify(waPhone)
	if got := f.send(t, "HELP"); !strings.Contains(got, "💬 *How can I help?*") {
		t.Fatalf("re-verifying the same number broke the connection: %q", got)
	}
	verify("15550100125")
	c.AssertDatabaseCount("whatsapp_assistant_links", 0)
	for _, number := range []string{waPhone, "15550100125"} {
		if got := f.inbound(t, nextSeq("incoming"), number, "456", "BALANCE", c.Now()); got != "" {
			t.Fatal("number change must require a new link")
		}
	}
}

func TestWhatsAppAssistantFormatsPaidAndEmptyStatesWithoutFormattingFamilyInput(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	if err := model.Update(f.client.Context(), &f.family, db.Values{"name": "Cedar*\n_Family_"}); err != nil {
		t.Fatal(err)
	}
	if got := f.send(t, "PAYMENTS"); !strings.HasPrefix(got, "🏠 *Cedar＊ ＿Family＿*\n\n💳 *No payments found*") {
		t.Fatal(got)
	}
	f.payment(t, f.member, createContribution(t, f.client, f.family, f.user, 2026, 3, 5000), 5000, 7)
	if got := f.send(t, "DUES"); !strings.Contains(got, "✅ *Fully paid*") || !strings.Contains(got, "Total paid · *NGN 5,000.00*") {
		t.Fatal(got)
	}
}

func TestWhatsAppAssistantRejectsExpiredAndExhaustedCodes(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	code := f.code(t)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 5 {
		f.send(t, "LINK "+wrong)
	}
	if got := f.send(t, "LINK "+code); !strings.Contains(got, "expired") {
		t.Fatalf("exhausted code was accepted: %s", got)
	}
	fresh := f.code(t)
	c.Travel(11 * time.Minute)
	if got := f.send(t, "LINK "+fresh); !strings.Contains(got, "expired") {
		t.Fatal(got)
	}
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("linked", false).AssertJSONMissingPath("expiresAt")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppAssistantSwitchesOnlyEligibleFamiliesWithoutChangingBrowser(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	second := createFamily(t, c, familyOpts{name: "Second Family", slug: "second", planID: f.family.PlatformPlanID})
	inaccessible := createFamily(t, c, familyOpts{name: "Private Family", slug: "private", planID: f.family.PlatformPlanID})
	suspended := createFamily(t, c, familyOpts{slug: "suspended", planID: f.family.PlatformPlanID, suspended: true})
	addMembership(t, c, &suspended, &f.user, enums.RoleAdmin, nil)
	addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	createContribution(t, c, second, f.user, 2026, 5, 7500)
	f.connect(t)
	if got := f.send(t, "FAMILIES"); !strings.Contains(got, "SWITCH second") || strings.Contains(got, inaccessible.Name) || strings.Contains(got, suspended.Name) {
		t.Fatal(got)
	}
	if got := f.send(t, "SWITCH private"); strings.Contains(got, inaccessible.Name) {
		t.Fatal(got)
	}
	if got := f.send(t, "DUES"); !strings.Contains(got, "No contributions") || strings.Contains(got, "7,500") {
		t.Fatal(got)
	}
	if got := f.send(t, "SWITCH second"); !strings.Contains(got, "Second Family") {
		t.Fatal(got)
	}
	if got := f.send(t, "DUES"); !strings.Contains(got, "7,500") || !strings.Contains(got, "/f/second/contributions/my") {
		t.Fatal(got)
	}
	c.AssertDatabaseHas("users", db.Values{"id": f.user.ID, "current_family_id": f.family.ID})
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("family", "Second Family")
	if got := f.send(t, "UNLINK"); !strings.Contains(got, "disconnected") {
		t.Fatal(got)
	}
	c.AssertDatabaseCount("whatsapp_assistant_links", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppAssistantRechecksAccessOnEveryQuestion(t *testing.T) {
	for _, scenario := range []string{"number removed", "phone changed", "unrelated verification", "duplicate", "member archived", "account archived", "suspended", "plan", "feature disabled", "email unverified"} {
		t.Run(scenario, func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			ctx := c.Context()
			createContribution(t, c, f.family, f.user, 2026, 1, 4200)
			f.connect(t)
			var err error
			switch scenario {
			case "number removed":
				c.ActingAs(&f.user).From("/settings/profile").Delete("/settings/whatsapp").AssertRedirectBackWithoutErrors()
				c.AssertDatabaseCount("whatsapp_assistant_links", 0)
			case "phone changed":
				err = model.Update(ctx, &f.user, db.Values{"whatsapp_phone": "+15550100125"})
			case "unrelated verification":
				err = model.Update(ctx, &f.user, db.Values{"whatsapp_verified_at": c.Now().Add(time.Minute)})
			case "duplicate":
				other, _ := createUser(t, c, userOpts{family: &f.family})
				err = model.Update(ctx, &other, db.Values{"whatsapp_verified_at": c.Now(), "whatsapp_phone": "+" + waPhone})
			case "member archived":
				err = model.Update(ctx, f.member, db.Values{"archived_at": c.Now()})
			case "account archived":
				err = model.Update(ctx, &f.user, db.Values{"archived_at": c.Now()})
			case "suspended":
				err = model.Update(ctx, &f.family, db.Values{"suspended_at": c.Now()})
			case "plan":
				free := createFreePlan(t, c)
				err = model.Update(ctx, &f.family, db.Values{"platform_plan_id": free.ID, "subscription_status": "free"})
			case "feature disabled":
				err = features.DeactivateForEveryone(ctx, features.AiAssistant)
			case "email unverified":
				err = model.Update(ctx, &f.user, db.Values{"email_verified_at": nil})
			}
			if err != nil {
				t.Fatal(err)
			}
			got := f.send(t, "BALANCE")
			if strings.Contains(got, "4,200") || strings.Contains(got, f.family.Name) {
				t.Fatalf("personal information disclosed: %q", got)
			}
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppAssistantDropsPendingReplyAfterDisconnect(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.ai.RespondFunc(func(req aitest.RecordedRequest) (aitest.Reply, error) {
		err := assistant.Disconnect(f.client.Context(), f.user.ID)
		return aitest.Structured(agents.WhatsAppQuestion{Intent: "balance"}), err
	})
	if got := f.send(t, "How much do I owe?"); got != "" {
		t.Fatal(got)
	}
	f.ai.AssertPromptedCount(1)
	f.api.AssertSentCount(1)
}

func TestWhatsAppPlayedVoiceKeepsOneMessageOfQuota(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	id := nextSeq("spoken-reply")
	if err := db.Table("whatsapp_messages").Insert(ctx, db.Values{
		"wa_message_id": id, "family_id": f.family.ID, "direction": "outbound", "type": "private",
		"status": "sent", "created_at": c.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"delivered", "read", "played", "played", "read", "delivered", "sent"} {
		f.postMessageChange(t, "456", map[string]any{
			"statuses": []any{map[string]string{"id": id, "status": status}},
		})
		if used, err := plans.WhatsAppMessagesThisMonth(ctx, f.family.ID); err != nil || used != 1 {
			t.Fatalf("after %s expected one message, got %d: %v", status, used, err)
		}
	}
	c.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": id, "status": "played"})
	f.api.AssertSentCount(0)
}

func TestWhatsAppAssistantHonorsAIAndWhatsAppQuotas(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	f.connect(t)
	for range 100 {
		if err := db.Table("ai_usage_events").Insert(ctx, db.Values{"id": nextSeq("model"), "family_id": f.family.ID, "occurred_at": c.Now(), "kind": "model"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.send(t, "What do I owe?"); !strings.Contains(got, "monthly AI limit") {
		t.Fatal(got)
	}
	if got := f.send(t, "BALANCE"); !strings.Contains(got, "No contributions") {
		t.Fatal(got)
	}
	for range 50 {
		for _, status := range []string{"read", "delivered"} {
			if err := db.Table("whatsapp_messages").Insert(ctx, db.Values{"family_id": f.family.ID, "direction": "outbound", "status": status, "created_at": c.Now()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := f.send(t, "BALANCE"); got != "" {
		t.Fatal(got)
	}
	f.ai.AssertNothingPrompted()
	f.api.AssertSentCount(3)
	second := createFamily(t, c, familyOpts{name: "Second Family", slug: "second", planID: f.family.PlatformPlanID})
	addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	if got := f.send(t, "SWITCH second"); !strings.Contains(got, "This chat now uses Second Family") {
		t.Fatalf("switch from exhausted family failed: %s", got)
	}
	c.AssertDatabaseHas("whatsapp_messages", db.Values{"direction": "outbound", "family_id": second.ID, "status": "sent"})
	if got := f.send(t, "SWITCH first-family"); !strings.Contains(got, "reached its monthly WhatsApp limit") {
		t.Fatalf("switch into exhausted family: %s", got)
	}
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": f.user.ID, "family_id": second.ID})
	f.send(t, "UNLINK")
	c.AssertDatabaseCount("whatsapp_assistant_links", 0)
}

func TestWhatsAppAssistantIncludesOlderPaymentsWithoutInventingReceipts(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.connect(t)
	other, _ := createUser(t, c, userOpts{family: &f.family})
	second := createFamily(t, c, familyOpts{planID: f.family.PlatformPlanID})
	addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	legacy := createContribution(t, c, f.family, f.user, 2026, 2, 1200)
	for _, contribution := range []models.Contribution{
		legacy,
		createContribution(t, c, f.family, other, 2026, 2, 98000),
		createContribution(t, c, second, f.user, 2026, 2, 64000),
	} {
		payment := models.Payment{ContributionID: contribution.ID, Amount: contribution.ExpectedAmount, PaidAt: date.Date{Year: 2026, Month: time.February, Day: 14}}
		if err := model.Create(c.Context(), &payment); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.send(t, "RECEIPT"); !strings.Contains(got, "couldn't find a matching receipt") || strings.Contains(got, "/receipt") {
		t.Fatal(got)
	}
	f.payment(t, f.member, createContribution(t, c, f.family, f.user, 2026, 3, 900), 900, 45)
	got := f.send(t, "PAYMENTS")
	if !strings.Contains(got, "1,200.00* · No digital receipt") || strings.Contains(got, "98,000") || strings.Contains(got, "64,000") || strings.Index(got, "#45") < 0 || strings.Index(got, "#45") > strings.Index(got, "1,200") {
		t.Fatal(got)
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "payments", Year: 2026, Month: 2}))
	if got := f.send(t, "What payments did I make in February 2026?"); !strings.Contains(got, "1,200") || strings.Contains(got, "#45") || strings.Contains(got, "RECEIPT") {
		t.Fatal(got)
	}
}

func TestWhatsAppAssistantProtectsSensitiveTextAndFallsBackToCommands(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	for _, text := range []string{"123456", "Here is my LINK 123456", "My PIN is 1234", "receipt with my OTP 123456"} {
		if got := f.send(t, text); !strings.Contains(got, "privacy") {
			t.Fatal(got)
		}
	}
	f.ai.AssertNothingPrompted()
	f.ai.RespondFunc(func(_ aitest.RecordedRequest) (aitest.Reply, error) {
		return aitest.Reply{}, fmt.Errorf("provider unavailable")
	})
	if got := f.send(t, "What is my balance?"); !strings.Contains(got, "Please try again") {
		t.Fatal(got)
	}
	if got := f.send(t, "/balance"); !strings.Contains(got, "No contributions") {
		t.Fatal(got)
	}
}

func TestWhatsAppAssistantUnavailableWithoutCredentials(t *testing.T) {
	c := tests.New(t)
	f := createFamily(t, c, familyOpts{})
	user, _ := createUser(t, c, userOpts{family: &f})
	c.ActingAs(&user).GetJSON(waSettings).AssertOK().AssertJSONMissingPath("businessPhone").AssertJSONPath("linked", false)
	c.ActingAs(&user).PostJSON(waSettings, map[string]any{"userId": user.ID}).AssertUnprocessable()
	c.ActingAs(&user).PostJSON("/settings/whatsapp/send-code", map[string]string{"whatsapp_phone": "+" + waPhone}).AssertUnprocessable()
	c.AssertDatabaseCount("whatsapp_assistant_links", 0)
}
