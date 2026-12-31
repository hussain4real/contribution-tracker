package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/agents"
	"app/enums"
)

func TestWhatsAppLanguageRecognizesEverydayQuestionsIncludingCommandPrefixes(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC))
	f.treasurer(t)
	contribution := createContribution(t, c, f.family, f.user, 2026, 3, 8300)
	f.payment(t, f.member, contribution, 3100, 47)
	f.submittedProof(t, 2820, "rejected")
	for _, tc := range []struct {
		text     string
		want     string
		question agents.WhatsAppQuestion
	}{
		{"Am I all caught up with my contributions?", "NGN 5,200.00", agents.WhatsAppQuestion{Intent: "balance"}},
		{"Abeg, which months I never settle?", "Unpaid months", agents.WhatsAppQuestion{Intent: "dues"}},
		{"Payment history please", "Your recent payments", agents.WhatsAppQuestion{Intent: "payments"}},
		{"Payment history for 2026 please 🙏", "Your recent payments", agents.WhatsAppQuestion{Intent: "payments", Year: 2026}},
		{"Could you pull up the slip for my last transfer?", "Receipt #47", agents.WhatsAppQuestion{Intent: "receipt"}},
		{"Fund balance as it stands right now?", "Fund balance", agents.WhatsAppQuestion{Intent: "fund"}},
		{"Which of my proofs did they turn down?", "2,820.00", agents.WhatsAppQuestion{Intent: "rejected_proof"}},
		{"Summary of what we collected this month please", "March 2026", agents.WhatsAppQuestion{Intent: "summary", Year: 2026, Month: 3}},
	} {
		f.ai.Respond(aitest.Structured(tc.question))
		requireWhatsAppText(t, f.send(t, tc.text), tc.want)
	}
	f.ai.AssertPromptedCount(8)
	c.AssertDatabaseCount("payments", 1).AssertDatabaseCount("payment_proofs", 1).
		AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppLanguageFollowUpUsesCurrentPermissionsAndNoPreviousPersonalData(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	c := f.client
	ada, _ := createUser(t, c, userOpts{family: &f.family, name: "Ada Okafor"})
	createContribution(t, c, f.family, ada, 2026, 2, 6731)
	createContribution(t, c, f.family, ada, 2026, 3, 3456)
	requireWhatsAppText(t, f.send(t, "MEMBER Ada Okafor 2026-03"), "NGN 3,456.00")
	const text = "Did she clear the month before that too?"
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "follow_up", Year: 2026, Month: 2}))
	requireWhatsAppText(t, f.send(t, text), "Ada Okafor", "February 2026", "NGN 6,731.00")
	f.ai.AssertPrompted(func(req aitest.RecordedRequest) bool {
		instruction := req.Request.Instructions
		return req.LastUserText() == text && len(req.Request.Messages) == 1 && len(req.Request.Tools) == 0 &&
			strings.Contains(instruction, "member") && strings.Contains(instruction, "March 2026") &&
			!strings.Contains(instruction, "Okafor") && !strings.Contains(instruction, "3,456") &&
			!strings.Contains(instruction, f.family.Name) && !strings.Contains(instruction, waPhone)
	})
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleMember}); err != nil {
		t.Fatal(err)
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "follow_up", Year: 2026, Month: 3}))
	got := f.send(t, "And her next one, any luck?")
	if strings.Contains(got, "Ada") || strings.Contains(got, "NGN") {
		t.Fatal(got)
	}
	f.ai.AssertPromptedCount(2)
}

func TestWhatsAppLanguageExpiredOrAmbiguousFollowUpAsksForClarification(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	createContribution(t, f.client, f.family, f.user, 2026, 3, 2100)
	requireWhatsAppText(t, f.send(t, "BALANCE"), "2,100.00")
	f.client.Travel(5 * time.Minute)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "follow_up", Year: 2026, Month: 3}))
	requireWhatsAppText(t, f.send(t, "Could we revisit the previous month?"), "Which records")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "clarify"}))
	got := f.send(t, "Please check for me")
	requireWhatsAppText(t, got, "What would you like to check", "owe")
	if strings.Contains(got, "*BALANCE*") || strings.Contains(got, "NGN") {
		t.Fatal(got)
	}
	f.ai.AssertPromptedCount(2)
}

func TestWhatsAppLanguageGreetsWithQuestionsAndKeepsShortcutsOptional(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	got := f.send(t, "Hello!")
	requireWhatsAppText(t, got, "own words", "What do I owe?", "Did I pay last month?")
	if strings.Contains(got, "*BALANCE*") || strings.Contains(got, "Treasurer tools") {
		t.Fatal(got)
	}
	requireWhatsAppText(t, f.send(t, "HELP"), "own words", "*BALANCE*", "*RECEIPT*")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppLanguageDistinguishesSharedAndPersonalBalances(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	createContribution(t, f.client, f.family, f.user, 2026, 3, 2170)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "which_balance"}))
	question := f.send(t, "How is the balance looking?")
	requireWhatsAppText(t, question, "Which balance", "personally", "family fund")
	if strings.Contains(question, "NGN") {
		t.Fatal(question)
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "fund"}))
	requireWhatsAppText(t, f.send(t, "The amount we have together"), "Fund balance")
	f.ai.AssertPrompted(func(req aitest.RecordedRequest) bool {
		return req.LastUserText() == "The amount we have together" && strings.Contains(req.Request.Instructions, "just asked which balance")
	})
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "balance"}))
	requireWhatsAppText(t, f.send(t, "And how much have I got left to pay?"), "2,170.00")
	f.ai.AssertPromptedCount(3)
}

func TestWhatsAppLanguageStatusAndReviewQuestionsAreReadOnly(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.onlineAttempt(t, "contribution", "pending", 3270)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "latest_online"}))
	requireWhatsAppText(t, f.send(t, "Payment status for my last checkout please"), "Pending", "3,270.00")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "pending"}))
	requireWhatsAppText(t, f.send(t, "Pending approvals for me today?"), "Nothing pending")
	f.submittedProof(t, 3410, "pending")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "latest_proof"}))
	requireWhatsAppText(t, f.send(t, "Has anyone reviewed my proof yet?"), "Pending Review", "3,410.00")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "proofs"}))
	requireWhatsAppText(t, f.send(t, "Have a look at the receipts I uploaded for the campaign"), "No campaign proofs")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "latest_proof"}))
	requireWhatsAppText(t, f.send(t, "Has anyone checked my campaign proof yet?"), "No campaign proofs")
	f.ai.AssertPromptedCount(5)
	f.client.AssertDatabaseCount("paystack_transactions", 1).AssertDatabaseCount("payment_proofs", 1).
		AssertDatabaseCount("payments", 0).AssertDatabaseCount("expenses", 0).
		AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppLanguageProtectsCommandsAndDoesNotActOnAnAmbiguousFollowUp(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	for _, cmd := range []string{"PAYMENT 2000", "PAYMENT NGN 2000", "PAYMENT -500 Ada", "EXPENSE 2020"} {
		requireWhatsAppText(t, f.send(t, cmd), "Check the details")
	}
	requireWhatsAppText(t, f.send(t, "My PIN is 1234. Was I debited?"), "Protect your privacy")
	requireWhatsAppText(t, f.send(t, "STATUS #0"), "Which online payment")
	f.ai.AssertNothingPrompted()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "follow_up", Year: 2026, Month: 3}))
	requireWhatsAppText(t, f.send(t, "Do that again for March please"), "Which records")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "pending", Amount: "1250"}))
	requireWhatsAppText(t, f.send(t, "Anything for me to approve?"), "What would you like to check")
	f.client.AssertDatabaseCount("payments", 0).AssertDatabaseCount("expenses", 0).
		AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
}

func TestWhatsAppLanguageAllowsConversationalVoiceFollowUps(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	createContribution(t, f.client, f.family, f.user, 2026, 3, 3520)
	f.mockAudio(voiceNote)
	aitest.FakeTranscriptions(f.client).Respond("Did I finish paying for March 2026?").PreventStray()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "dues", Year: 2026, Month: 3}))
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "March 2026", "3,520.00")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "follow_up", Year: 2026, Month: 2}))
	requireWhatsAppText(t, f.send(t, "What did it look like the month before that?"), "February 2026", "No contributions scheduled")
	f.ai.AssertPromptedCount(2)
}
