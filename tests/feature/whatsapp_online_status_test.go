package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/agents"
	"app/enums"
	"app/models"
	"app/plans"
)

func (f assistantFixture) onlineAttempt(t *testing.T, kind enums.TransactionType, status enums.TransactionStatus, amount int64) models.PaystackTransaction {
	t.Helper()
	reason := "Private provider response"
	tx := models.PaystackTransaction{
		FamilyID: f.family.ID, UserID: f.user.ID, Reference: nextSeq("secret-ref"),
		Type: kind, Status: status, Amount: amount, FailureReason: &reason,
	}
	if err := model.Create(f.client.Context(), &tx); err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f assistantFixture) postAttempt(t *testing.T, tx *models.PaystackTransaction, payer *models.FamilyMembership, number int64) models.PaymentBatch {
	t.Helper()
	now, ctx := f.client.Now(), f.client.Context()
	batch := models.PaymentBatch{
		FamilyID: payer.FamilyID, FamilyMembershipID: &payer.ID, MemberName: "Private payer", TotalAmount: tx.Amount,
		PaidAt: date.Of(now), Method: enums.PaymentMethodPaystack, Source: enums.PaymentSourcePaystack,
		Reference: &tx.Reference, ReceiptNumber: number, IdempotencyKey: nextSeq("online"),
	}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, tx, db.Values{"payment_batch_id": batch.ID, "allocated_at": now, "status": "allocated"}); err != nil {
		t.Fatal(err)
	}
	return batch
}

func TestWhatsAppOnlineStatusFindsMatchingReceiptWithoutCharging(t *testing.T) {
	f := newAssistantFixture(t)
	f.onlinePayments(t)
	f.connect(t)
	f.api.PreventStrayRequests()
	requireWhatsAppText(t, f.send(t, "STATUS"), "No online payments")
	tx := f.onlineAttempt(t, "campaign", "initiated", 2350)
	batch := f.postAttempt(t, &tx, f.member, 227)
	latest := f.onlineAttempt(t, "contribution", "pending", 7200)
	id := fmt.Sprintf("STATUS #%d", tx.ID)
	url := fmt.Sprintf("https://familyfund.test/f/first-family/payment-batches/%d/receipt", batch.ID)
	list := f.send(t, "payment status")
	requireWhatsAppText(t, list, "Your online payments", "Campaign", "Recorded", "NGN 2,350.00", "Contribution", "Pending", "NGN 7,200.00")
	f.onlineAttempt(t, "autopay", "failed", 4500)
	for _, command := range []string{"show me the second receipt", id, "the receipt"} {
		reply := f.send(t, command)
		requireWhatsAppText(t, reply, "Receipt #227", "Recorded", url)
		if strings.Contains(reply, "7,200") || strings.Contains(reply, tx.Reference) || strings.Contains(reply, "Private") {
			t.Fatal(reply)
		}
	}
	requireWhatsAppText(t, f.send(t, "Did my payment go through?"), "Autopay", "Failed", "4,500.00")
	pending := f.send(t, fmt.Sprintf("status #%d", latest.ID))
	requireWhatsAppText(t, pending, "Pending", "7,200.00")
	for _, body := range []string{pending, f.send(t, "send me the receipt"), f.send(t, "get the receipt"), list} {
		if strings.Contains(body, "/receipt") || strings.Contains(body, "secret-ref") || strings.Contains(body, "Private") || strings.Contains(body, "TX-") {
			t.Fatal(body)
		}
	}
	f.ai.AssertNothingPrompted()
	f.client.AssertDatabaseCount("payment_batches", 1).AssertDatabaseCount("paystack_transactions", 3)
	f.client.AssertDatabaseHas("paystack_transactions", db.Values{"id": latest.ID, "status": "pending"})
}

func TestWhatsAppOnlineStatusIsPersonalForOfficersAndHidesUnrelatedCharges(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	c, ctx := f.client, f.client.Context()
	other, payer := f.payer(t)
	another := createFamily(t, c, familyOpts{name: "Second Family", slug: "second", planID: f.family.PlatformPlanID})
	for _, edits := range []db.Values{{"user_id": other.ID}, {"family_id": another.ID}, {"type": "subscription"}, {"type": "refund"}} {
		tx := f.onlineAttempt(t, "contribution", "failed", 81991)
		if err := model.Update(ctx, &tx, edits); err != nil {
			t.Fatal(err)
		}
		body := f.send(t, fmt.Sprintf("STATUS #%d", tx.ID))
		requireWhatsAppText(t, body, "Payment unavailable")
		if strings.Contains(body, "81,991") || strings.Contains(body, "Private") {
			t.Fatal(body)
		}
	}
	requireWhatsAppText(t, f.send(t, "STATUS"), "No online payments")
	tx := f.onlineAttempt(t, "contribution", "success", 8900)
	f.postAttempt(t, &tx, payer, 344)
	for _, cmd := range []string{"STATUS", "Did my online payment go through?"} {
		body := f.send(t, cmd)
		requireWhatsAppText(t, body, "Needs review")
		if strings.Contains(body, "344") || strings.Contains(body, "/receipt") || strings.Contains(body, "Recorded") {
			t.Fatal(body)
		}
	}
	plan := createPlan(t, c, "no-online-status", "No checkout", 500000, nil, []string{plans.AiAssistant, plans.WhatsappMessaging})
	if err := model.Update(ctx, &f.family, db.Values{"platform_plan_override_id": plan.ID}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "STATUS"), "Access restricted")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppOnlineStatusRequiresEffectiveAllocation(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	for _, tc := range []struct {
		status enums.TransactionStatus
		label  string
	}{
		{"initiated", "Pending"}, {"pending", "Pending"}, {"verified", "Verified"}, {"failed", "Failed"},
		{"abandoned", "Abandoned"}, {"success", "Needs review"}, {"allocated", "Needs review"}, {"reversed", "Reversed"},
	} {
		tx := f.onlineAttempt(t, "contribution", tc.status, 2100)
		body := f.send(t, fmt.Sprintf("STATUS #%d", tx.ID))
		requireWhatsAppText(t, body, tc.label)
		if strings.Contains(body, "/receipt") || strings.Contains(body, "Recorded") || strings.Contains(body, "Private") {
			t.Fatal(body)
		}
	}
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppOnlineStatusRechecksReceiptAfterFailedReply(t *testing.T) {
	sent := httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "connected"}}})
	f := newAssistantFixture(t, sent, httpclienttest.Status(503))
	f.connect(t)
	ctx := f.client.Context()
	tx := f.onlineAttempt(t, "contribution", "initiated", 3500)
	batch := f.postAttempt(t, &tx, f.member, 882)
	job := f.queuedMessage(t, fmt.Sprintf("STATUS #%d", tx.ID))
	if err := job.Handle(ctx); err == nil {
		t.Fatal("expected an unsuccessful first reply")
	}
	if err := model.Create(ctx, &models.FinancialReversal{FamilyID: f.family.ID, ReversibleType: models.PaymentBatchMorphType, ReversibleID: batch.ID, Reason: "private"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := job.Handle(ctx); err != nil {
			t.Fatal(err)
		}
	}
	f.api.AssertSentCount(3)
	got := f.api.Recorded()[2].Request.Data()["text"].(map[string]any)["body"].(string)
	requireWhatsAppText(t, got, "Reversed")
	if strings.Contains(got, "/receipt") || strings.Contains(got, "882") {
		t.Fatal(got)
	}
}

func TestWhatsAppOnlineStatusKeepsCommandsPrivateAndConstrainsAI(t *testing.T) {
	f := newAssistantFixture(t)
	for _, cmd := range []string{"STATUS", "PAYMENT STATUS #123456", "Did my payment go through?", "PROOF CAMPAIGN #42 4000", "SCAN CAMPAIGN #42", "CAMPAIGN PROOFS"} {
		id := nextSeq("private")
		f.inbound(t, id, waPhone, "456", cmd, f.client.Now())
		f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": id, "type": models.WhatsAppPrivate, "body": nil, "payload": nil})
	}
	f.api.AssertNothingSent()
	f.connect(t)
	f.onlineAttempt(t, "contribution", "verified", 1800)
	for _, cmd := range []string{"/status #0", "STATUS #999999999999999999999999", "payment status #not-a-number", "status FAM-provider-reference-123"} {
		requireWhatsAppText(t, f.send(t, cmd), "Which online payment")
	}
	requireWhatsAppText(t, f.send(t, "status OTP 123456"), "Protect your privacy")
	f.ai.AssertNothingPrompted()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "online_status"}))
	requireWhatsAppText(t, f.send(t, "Did that checkout complete successfully?"), "Verified", "1,800.00")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "online_status", Receipt: 10}))
	requireWhatsAppText(t, f.send(t, "Check what happened at checkout"), "What would you like to check")
}

func TestWhatsAppOnlineStatusVoiceAndRecentSelections(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	first := f.onlineAttempt(t, "contribution", "pending", 2010)
	for n := range 5 {
		f.onlineAttempt(t, "contribution", "verified", 3010+int64(n))
	}
	body := f.send(t, "STATUS")
	if strings.Count(body, "Verified") != 5 || strings.Contains(body, "Pending") {
		t.Fatal(body)
	}
	requireWhatsAppText(t, f.send(t, "the fifth one"), "3,010.00")
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("STATUS #%d", first.ID)), "Pending", "2,010.00")
	f.mockAudio(voiceNote)
	aitest.FakeTranscriptions(f.client).Respond("Did my last payment go through?").PreventStray()
	response := f.incoming(t, waPhone, "456", f.note())
	requireWhatsAppText(t, response, "Verified", "3,014.00")
	f.client.Travel(6 * time.Minute)
	requireWhatsAppText(t, f.send(t, "show me the first receipt"), "Which receipt")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppOnlineStatusWithholdsAnUnmatchedReceipt(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	ctx, now := f.client.Context(), f.client.Now()
	for _, mismatch := range []string{"reference", "amount", "source"} {
		tx := f.onlineAttempt(t, "contribution", "initiated", 2000)
		ref := tx.Reference
		batch := models.PaymentBatch{
			FamilyID: f.family.ID, FamilyMembershipID: &f.member.ID, MemberName: "Test payer",
			TotalAmount: tx.Amount, PaidAt: date.Of(now), Method: enums.PaymentMethodPaystack,
			Source: enums.PaymentSourcePaystack, Reference: &ref, ReceiptNumber: 1020 + tx.ID, IdempotencyKey: nextSeq("wrong"),
		}
		switch mismatch {
		case "reference":
			ref = "unrelated"
		case "amount":
			batch.TotalAmount++
		case "source":
			batch.Source = enums.PaymentSourceManual
		}
		if err := model.Create(ctx, &batch); err != nil {
			t.Fatal(err)
		}
		if err := model.Update(ctx, &tx, db.Values{"payment_batch_id": batch.ID, "allocated_at": now, "status": "allocated"}); err != nil {
			t.Fatal(err)
		}
		reply := f.send(t, fmt.Sprintf("STATUS #%d", tx.ID))
		requireWhatsAppText(t, reply, "Needs review")
		if strings.Contains(reply, "/receipt") || strings.Contains(reply, "Recorded") {
			t.Fatal(reply)
		}
	}
	f.ai.AssertNothingPrompted()
}
