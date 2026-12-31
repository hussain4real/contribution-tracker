package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/agents"
	"app/models"
)

func TestWhatsAppReviewRecordsSpendingUsingTheStatedDayAndAmount(t *testing.T) {
	f := newAssistantFixture(t)
	f.client.TravelTo(time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_expense", Amount: "1500", Description: "meeting supplies", PaidOn: "yesterday"}))
	preview := f.send(t, "We spent ₦1,500 on meeting supplies yesterday. Could you put that in the books?")
	requireWhatsAppText(t, preview, "Record expense?", "1,500.00", "meeting supplies", "27 Mar 2026")
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("expense_requests", 0)
	cmd := confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, cmd), "recorded")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	f.client.AssertDatabaseCount("expenses", 1).AssertDatabaseHas("expenses", db.Values{"description": "meeting supplies", "amount": 1500, "recorded_by": f.user.ID, "spent_at": "2026-03-27"})
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppReviewKeepsSubmissionInspectionApprovalAndPostingSeparate(t *testing.T) {
	f := newAssistantFixture(t)
	f.approvalPolicy(t, 1)
	f.treasurer(t)
	f.transactions(t, "enable")
	officer := f.secondOfficer(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_expense", Amount: "2,500", Description: "school transport"}))
	preview := f.send(t, "Could you log 2,500 for school transport as an expense?")
	requireWhatsAppText(t, preview, "Submit expense for approval", "school transport")
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "submitted")
	c := f.client
	req, err := model.Query[models.ExpenseRequest]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(req.ID)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "approve_expense"}))
	requireWhatsAppText(t, f.send(t, "Can you approve expense request #"+id+"?"), "Another officer")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "pending_expenses"}))
	requireWhatsAppText(t, officer.secondSend(t, "Which expense requests are waiting for my approval?"), "Expense requests", "school transport", "0/1 approvals")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "review_expense"}))
	read := officer.secondSend(t, "Let me take a look at expense request number "+id)
	requireWhatsAppText(t, read, "Expense request #"+id, "school transport", "2,500.00", "/f/first-family/expense-requests")
	if strings.Contains(read, "CONFIRM") {
		t.Fatal(read)
	}
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": officer.user.ID, "pending_transaction": nil})
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "approve_expense"}))
	approve := officer.secondSend(t, "I'd like to sign off on that one, please")
	requireWhatsAppText(t, approve, "Approve expense #"+id, "Posting the expense is a separate step")
	c.AssertDatabaseCount("expense_approvals", 0).AssertDatabaseCount("expenses", 0)
	cmd := confirmAction(t, approve)
	requireWhatsAppText(t, officer.secondSend(t, cmd), "Approval recorded", "1 of 1")
	requireWhatsAppText(t, officer.secondSend(t, cmd), "No matching confirmation")
	c.AssertDatabaseCount("expense_approvals", 1).AssertDatabaseCount("expenses", 0)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "post_expense"}))
	post := f.send(t, "Please mark expense request #"+id+" as paid")
	requireWhatsAppText(t, post, "Post expense #"+id, "No money will be transferred")
	c.AssertDatabaseCount("expenses", 0)
	requireWhatsAppText(t, f.send(t, confirmAction(t, post)), "posted")
	c.AssertDatabaseCount("expenses", 1).AssertDatabaseHas("expenses", db.Values{"expense_request_id": req.ID, "amount": 2500})
	f.ai.AssertPromptedCount(6)
}

func TestWhatsAppReviewChecksProofBeforeApprovalAndKeepsTheFileLocal(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC))
	cat := createCategory(t, c, f.family, "Monthly", 4000)
	if err := model.Update(c.Context(), f.member, db.Values{"family_category_id": cat.ID}); err != nil {
		t.Fatal(err)
	}
	createContribution(t, c, f.family, f.user, 2026, 3, 4000)
	proof := f.submittedProof(t, 4000, "pending")
	id := fmt.Sprint(proof.ID)
	officer := f.secondOfficer(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "pending_proofs"}))
	requireWhatsAppText(t, officer.secondSend(t, "Are there any payment proofs waiting for review?"), "Payment proofs", f.user.Name, "4,000.00")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "review_proof"}))
	read := officer.secondSend(t, "Can I see payment proof #"+id+"?")
	requireWhatsAppText(t, read, "Payment proof #"+id, f.user.Name, "4,000.00", "/f/first-family/payment-proofs/"+id+"/download")
	if strings.Contains(read, "CONFIRM") || strings.Contains(read, proof.Path) {
		t.Fatal(read)
	}
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": officer.user.ID, "pending_transaction": nil})
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "approve_proof"}))
	approve := officer.secondSend(t, "Please approve it")
	requireWhatsAppText(t, approve, "Approve proof #"+id, "March 2026", "Sign in and check")
	c.AssertDatabaseCount("payment_batches", 0).AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "pending"})
	cmd := confirmAction(t, approve)
	requireWhatsAppText(t, officer.secondSend(t, cmd), "approved", "Receipt #")
	requireWhatsAppText(t, officer.secondSend(t, cmd), "No matching confirmation")
	c.AssertDatabaseCount("payment_batches", 1).AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "approved", "reviewed_by": officer.user.ID})
	f.ai.AssertPromptedCount(3)
	f.ai.AssertPrompted(func(r aitest.RecordedRequest) bool {
		return strings.Contains(r.LastUserText(), "[item]") && !strings.Contains(r.LastUserText(), id) && len(r.Request.Tools) == 0 && len(r.Request.Messages) == 1
	})
}

func TestWhatsAppReviewUsesTheOfficersRejectionReason(t *testing.T) {
	f := newAssistantFixture(t)
	proof := f.submittedProof(t, 1234, "pending")
	id := fmt.Sprint(proof.ID)
	officer := f.secondOfficer(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "reject_proof"}))
	requireWhatsAppText(t, officer.secondSend(t, "Can you decline payment proof #"+id+"?"), "reason")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "reject_proof"}))
	read := officer.secondSend(t, "Please decline payment proof #"+id+" because the amount does not match")
	requireWhatsAppText(t, read, "Reject proof #"+id, "Reason · the amount does not match")
	f.client.AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "pending"})
	requireWhatsAppText(t, officer.secondSend(t, confirmAction(t, read)), "rejected", "No payment recorded")
	f.client.AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "rejected", "rejection_reason": "the amount does not match"}).AssertDatabaseCount("payment_batches", 0)
	f.ai.AssertPrompted(func(r aitest.RecordedRequest) bool {
		return strings.Contains(r.LastUserText(), "[reason]") && !strings.Contains(r.LastUserText(), "does not match")
	})
}

func TestWhatsAppReviewDoesNotGuessAnItemFromAListOrAnOldConversation(t *testing.T) {
	for _, scenario := range []string{"list", "expired", "another question", "permission renewed"} {
		t.Run(scenario, func(t *testing.T) {
			f := newAssistantFixture(t)
			proof := f.submittedProof(t, 1425, "pending")
			officer := f.secondOfficer(t)
			if scenario == "list" {
				requireWhatsAppText(t, officer.secondSend(t, "PENDING"), "Payment proofs")
			} else {
				f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "review_proof"}))
				requireWhatsAppText(t, officer.secondSend(t, fmt.Sprintf("Show me payment proof #%d", proof.ID)), "Payment proof #")
				switch scenario {
				case "expired":
					f.client.Travel(5 * time.Minute)
				case "another question":
					officer.secondSend(t, "BALANCE")
				case "permission renewed":
					officer.transactions(t, "disable")
					officer.transactions(t, "enable")
				}
			}
			f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "approve_proof"}))
			requireWhatsAppText(t, officer.secondSend(t, "Please approve it"), "Which item")
			f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": officer.user.ID, "pending_transaction": nil}).
				AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "pending"}).AssertDatabaseCount("payment_batches", 0)
		})
	}
}

func TestWhatsAppReviewUsesOnlyAnExplicitSingleDecision(t *testing.T) {
	f := newAssistantFixture(t)
	p := f.submittedProof(t, 3100, "pending")
	id := fmt.Sprint(p.ID)
	officer := f.secondOfficer(t)
	for _, msg := range []string{"Don't approve payment proof #" + id, "Could you approve both proof #" + id + " and proof #99?", "Decline proof #" + id + " and approve it", "If the transfer arrived please approve proof #" + id, "Please approve proof #" + id + " unless the amount changed", "Approve the payment proof #" + id + " or the expense", "Please approve proof #" + id + " as well as #95"} {
		requireWhatsAppText(t, officer.secondSend(t, msg), "Which item")
	}
	f.ai.AssertNothingPrompted()
	for _, tc := range []struct {
		msg string
		q   agents.WhatsAppQuestion
	}{
		{"Can I see payment proof #" + id, agents.WhatsAppQuestion{Intent: "approve_proof"}},
		{"Please approve payment proof #" + id, agents.WhatsAppQuestion{Intent: "approve_expense"}},
		{"Would you decline payment proof #" + id + " because the reference is missing", agents.WhatsAppQuestion{Intent: "reject_proof", Description: "Unrelated reason"}},
		{"Please approve proof #" + id, agents.WhatsAppQuestion{Intent: "approve_proof", Receipt: 94}},
	} {
		f.ai.Respond(aitest.Structured(tc.q))
		requireWhatsAppText(t, officer.secondSend(t, tc.msg), "Which item")
	}
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": officer.user.ID, "pending_transaction": nil}).
		AssertDatabaseHas("payment_proofs", db.Values{"id": p.ID, "status": "pending"}).AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppReviewLimitsTheQueueToTheRequestedResource(t *testing.T) {
	f := newAssistantFixture(t)
	f.approvalPolicy(t, 1)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.submittedProof(t, 1590, "pending")
	requireWhatsAppText(t, f.send(t, confirmAction(t, f.send(t, "EXPENSE 2400 Books"))), "submitted")
	officer := f.secondOfficer(t)
	for _, tc := range []struct{ msg, intent, show, hide string }{
		{"Which proofs do I still need to check?", "pending_proofs", "Payment proofs", "Books"},
		{"Show me open spending requests", "pending_expenses", "Books", "Payment proofs"},
	} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: tc.intent}))
		body := officer.secondSend(t, tc.msg)
		requireWhatsAppText(t, body, tc.show)
		if strings.Contains(body, tc.hide) || strings.Contains(body, "CONFIRM") {
			t.Fatal(body)
		}
	}
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "pending_proofs"}))
	requireWhatsAppText(t, f.send(t, "Show me proofs I can review"), "Nothing pending")
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("expense_approvals", 0)
}

func TestWhatsAppReviewRechecksTheRequestBeforeConfirmingAndRequiresAReason(t *testing.T) {
	f := newAssistantFixture(t)
	f.approvalPolicy(t, 2)
	f.treasurer(t)
	f.transactions(t, "enable")
	requireWhatsAppText(t, f.send(t, confirmAction(t, f.send(t, "EXPENSE 5500 Food"))), "submitted")
	officer := f.secondOfficer(t)
	c := f.client
	req, err := model.Query[models.ExpenseRequest]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(req.ID)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "approve_expense"}))
	cmd := confirmAction(t, officer.secondSend(t, "Approve expense request #"+id))
	if err := model.Update(c.Context(), &req, db.Values{"amount": 6700}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, officer.secondSend(t, cmd), "Please review again")
	c.AssertDatabaseCount("expense_approvals", 0)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "reject_expense"}))
	requireWhatsAppText(t, officer.secondSend(t, "Please reject expense request #"+id), "reason")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "reject_expense"}))
	reject := officer.secondSend(t, "Reject expense request #"+id+" because the invoice is missing")
	requireWhatsAppText(t, reject, "Reject expense #"+id, "6,700.00", "Reason · the invoice is missing")
	requireWhatsAppText(t, officer.secondSend(t, confirmAction(t, reject)), "rejected")
	c.AssertDatabaseHas("expense_approvals", db.Values{"user_id": officer.user.ID, "decision": "rejected", "reason": "the invoice is missing"}).AssertDatabaseCount("expenses", 0)
}

func TestWhatsAppReviewWillNotGuessExpenseDetails(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	for _, tc := range []struct{ msg, amount, description, day string }{
		{"Please log 1200 for fuel", "1400", "fuel", ""},
		{"Please add 1200 for fuel", "1200", "food", ""},
		{"Please log 1200 for fuel yesterday", "1200", "fuel", "today"},
		{"Please log 1200 for fuel", "1200", "fuel", "yesterday"},
		{"We spent 1200 on fuel two days ago", "1200", "fuel", ""},
		{"Did we spend 1200 on fuel?", "1200", "fuel", ""},
		{"Don't record 1200 for fuel", "1200", "fuel", ""},
		{"Record 1200 for fuel and 550 for food", "1200", "fuel", ""},
		{"Put USD1200 down as an expense for fuel", "1200", "fuel", ""},
		{"Record an expense for fuel", "", "fuel", ""},
		{"Please log an expense of 1200", "1200", "", ""},
	} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_expense", Amount: tc.amount, Description: tc.description, PaidOn: tc.day}))
		requireWhatsAppText(t, f.send(t, tc.msg), "What did you spend")
	}
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("expense_requests", 0).
		AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": f.user.ID, "pending_transaction": nil})
}

func TestWhatsAppReviewRequiresTypedDecisionsEvenForConversationalVoiceNotes(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.mockAudio(voiceNote)
	transcripts := aitest.FakeTranscriptions(f.client).PreventStray()
	for _, note := range []string{"Could you sign off on expense request 8?", "Decline proof 7 because the reference is missing.", "Mark expense request 2 as paid."} {
		transcripts.Respond(note)
		requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Please type that action")
	}
	f.ai.AssertNothingPrompted()
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("expense_approvals", 0).AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppReviewNeverSubstitutesARecentItemForAQualifiedRequest(t *testing.T) {
	f := newAssistantFixture(t)
	proof := f.submittedProof(t, 2900, "pending")
	officer := f.secondOfficer(t)
	for _, text := range []string{"Please approve that other proof", "Please approve that proof from John", "Please approve this expense request"} {
		f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "review_proof"}))
		requireWhatsAppText(t, officer.secondSend(t, fmt.Sprintf("Show payment proof#%d", proof.ID)), "Payment proof #")
		requireWhatsAppText(t, officer.secondSend(t, text), "Which item")
	}
	requireWhatsAppText(t, officer.secondSend(t, fmt.Sprintf("REJECT PROOF %d and approve proof #9", proof.ID)), "Check the details")
	f.ai.AssertPromptedCount(3)
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": officer.user.ID, "pending_transaction": nil}).
		AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "pending"}).AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppReviewRoutesCampaignDecisionsToFamilyFund(t *testing.T) {
	f := newAssistantFixture(t)
	proof := f.submittedProof(t, 3400, "pending")
	officer := f.secondOfficer(t)
	for _, text := range []string{"Which campaign proofs need my review?", fmt.Sprintf("Approve campaign proof #%d", proof.ID)} {
		body := officer.secondSend(t, text)
		requireWhatsAppText(t, body, "campaign proofs", "/f/first-family/payment-proofs")
		if strings.Contains(body, "CONFIRM") || strings.Contains(body, "3,400.00") {
			t.Fatal(body)
		}
	}
	f.ai.AssertNothingPrompted()
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": officer.user.ID, "pending_transaction": nil}).
		AssertDatabaseHas("payment_proofs", db.Values{"id": proof.ID, "status": "pending"})
}

func TestWhatsAppReviewKeepsUnlinkedOfficerMessagesOutOfTheInbox(t *testing.T) {
	f := newAssistantFixture(t)
	for _, text := range []string{"Please approve expense request #8", "Show me proof#24", "We spent 1800 on chairs. Put that in the books.", "Would you sign off on that one?"} {
		f.send(t, text)
		f.client.AssertDatabaseMissing("whatsapp_messages", db.Values{"body": text})
	}
	ordinary := "I just sent a document, could you review it?"
	f.send(t, ordinary)
	f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"body": ordinary, "family_id": f.family.ID, "user_id": f.user.ID})
	f.ai.AssertNothingPrompted()
}
