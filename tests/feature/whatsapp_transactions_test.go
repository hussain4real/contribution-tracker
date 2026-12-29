package feature_test

import (
	"fmt"
	"regexp"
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
	"app/whatsapp/assistant"
)

func (f assistantFixture) transactionSettings(t *testing.T, action string) map[string]any {
	t.Helper()
	state := f.client.ActingAs(&f.user).GetJSON(waSettings).AssertOK().JSON[assistant.Status]()
	return map[string]any{"userId": f.user.ID, "linkId": state.LinkID, "familyId": state.FamilyID, "action": action}
}

func (f assistantFixture) transactions(t *testing.T, action string) {
	t.Helper()
	input := f.transactionSettings(t, action)
	f.client.ActingAs(&f.user).PutJSON(waSettings, input).AssertOK().AssertHeaderContains("Cache-Control", "no-store").AssertJSONPath("transactionsEnabled", action == "enable")
}

func confirmAction(t *testing.T, reply string) string {
	t.Helper()
	cmd := regexp.MustCompile(`CONFIRM TX-[A-Z2-7]{8}`).FindString(reply)
	if cmd == "" {
		t.Fatalf("missing confirmation in %q", reply)
	}
	return cmd
}

func (f assistantFixture) payer(t *testing.T) (models.User, *models.FamilyMembership) {
	t.Helper()
	cat := createCategory(t, f.client, f.family, "Standard", 4000)
	ada, member := createUser(t, f.client, userOpts{family: &f.family, category: &cat, name: "Ada Okafor"})
	createContribution(t, f.client, f.family, ada, 2026, 3, 4000)
	return ada, member
}

func TestWhatsAppTransactionConsentBelongsToLinkedOfficer(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.connect(t)
	input := f.transactionSettings(t, "enable")
	c.ActingAs(&f.user).PutJSON(waSettings, input).AssertForbidden()
	requireWhatsAppText(t, f.send(t, "EXPENSE 500 Office"), "Access restricted")
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleFinancialSecretary}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "EXPENSE 500 Office"), "Enable transactions", "/settings/profile")
	other, _ := createUser(t, c, userOpts{family: &f.family, role: enums.RoleAdmin})
	c.ActingAs(&other).PutJSON(waSettings, input).AssertForbidden()
	input["familyId"] = f.family.ID + 1
	c.ActingAs(&f.user).PutJSON(waSettings, input).AssertForbidden()
	c.AssertDatabaseCount("whatsapp_transaction_grants", 0)
	f.transactions(t, "enable")
	f.transactions(t, "enable")
	c.AssertDatabaseCount("whatsapp_transaction_grants", 1)
	cmd := confirmAction(t, f.send(t, "EXPENSE 500 Office"))
	f.transactions(t, "disable")
	f.transactions(t, "enable")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	cmd = confirmAction(t, f.send(t, "EXPENSE 500 Office"))
	if err := model.Update(c.Context(), f.member, db.Values{"role": enums.RoleMember}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("canTransact", false)
	f.transactions(t, "disable")
	c.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("whatsapp_transaction_grants", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTransactionPaymentIsReviewedAndRecordedOnce(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	ada, member := f.payer(t)
	createContribution(t, c, f.family, ada, 2026, 2, 2000)
	preview := f.send(t, "PAYMENT ₦5,000 2026-03-27 CASH Ada Okafor")
	requireWhatsAppText(t, preview, "Record contribution payment", "Ada Okafor", "NGN 5,000.00", "27 Mar 2026", "Cash", "February 2026", "2,000.00", "March 2026", "3,000.00", "within 10 minutes")
	cmd := confirmAction(t, preview)
	link, err := model.Query[models.WhatsAppAssistantLink]().First(c.Context())
	if err != nil || link.PendingTransaction == nil || strings.Contains(*link.PendingTransaction, "Okafor") || strings.Contains(*link.PendingTransaction, cmd[8:]) {
		t.Fatal("preview must be encrypted", err)
	}
	requireWhatsAppText(t, f.send(t, "CONFIRM"), "No matching confirmation")
	c.AssertDatabaseCount("payment_batches", 0)
	requireWhatsAppText(t, f.inbound(t, "one-payment", waPhone, "456", cmd, c.Now()), "Payment recorded", "Receipt #", "Ada Okafor", "5,000.00")
	if got := f.inbound(t, "one-payment", waPhone, "456", cmd, c.Now()); got != "" {
		t.Fatal("duplicate webhook returned a second response")
	}
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	c.AssertDatabaseCount("payment_batches", 1).AssertDatabaseCount("payments", 2).
		AssertDatabaseHas("payment_batches", db.Values{"family_id": f.family.ID, "family_membership_id": member.ID, "total_amount": 5000, "recorded_by": f.user.ID, "method": "cash"}).
		AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil, "transaction_expires_at": nil})
	requireWhatsAppText(t, f.send(t, "PAYMENT 5000 2026-03-27 CASH Ada Okafor"), "Possible duplicate")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTransactionRechecksPaymentAllocationsAndMemberNames(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	f.treasurer(t)
	f.transactions(t, "enable")
	ada, _ := f.payer(t)
	createUser(t, c, userOpts{family: &f.family, name: "Ada Ibrahim"})
	requireWhatsAppText(t, f.send(t, "PAYMENT 4000 Ada"), "More than one match")
	cmd := confirmAction(t, f.send(t, "PAYMENT 4000 Ada Okafor"))
	createContribution(t, c, f.family, ada, 2026, 2, 2000)
	requireWhatsAppText(t, f.send(t, cmd), "Please review again")
	c.AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppTransactionLatestOnlyCancelExpiryAndUnlink(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.treasurer(t)
	f.transactions(t, "enable")
	first := confirmAction(t, f.send(t, "EXPENSE 1500 Fuel"))
	second := confirmAction(t, f.send(t, "EXPENSE 500 Transport"))
	requireWhatsAppText(t, f.send(t, first), "No matching confirmation")
	requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
	requireWhatsAppText(t, f.send(t, second), "No matching confirmation")
	expired := confirmAction(t, f.send(t, "EXPENSE 1500 Fuel"))
	c.Travel(10 * time.Minute)
	requireWhatsAppText(t, f.send(t, expired), "No matching confirmation")
	confirmAction(t, f.send(t, "EXPENSE 500 Fuel"))
	c.Travel(11 * time.Minute)
	if err := assistant.PruneDrafts(c.Context()); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil, "transaction_expires_at": nil})
	confirmAction(t, f.send(t, "EXPENSE 1500 Fuel"))
	f.send(t, "UNLINK")
	c.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("whatsapp_transaction_grants", 0)
}

func TestWhatsAppTransactionRetryOnlyDeliversResult(t *testing.T) {
	sent := func(id string) httpclienttest.Answer {
		return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": id}}})
	}
	f := newAssistantFixture(t, sent("linked"), sent("preview"), httpclienttest.Status(503))
	c := f.client
	f.treasurer(t)
	f.transactions(t, "enable")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "record_expense", Description: "Transport", Amount: "1,500"}))
	cmd := confirmAction(t, f.send(t, "Record a ₦1,500 expense for Transport"))
	job := f.queuedMessage(t, cmd)
	if err := job.Handle(c.Context()); err == nil {
		t.Fatal("expected a failed result delivery")
	}
	c.AssertDatabaseCount("expenses", 1)
	for range 2 {
		if err := job.Handle(c.Context()); err != nil {
			t.Fatal(err)
		}
	}
	f.api.AssertSentCount(4)
	for _, reply := range f.api.Recorded()[2:] {
		requireWhatsAppText(t, fmt.Sprint(reply.Request.Data()), "Expense #", "recorded", "Transport")
	}
	c.AssertDatabaseCount("expenses", 1).AssertDatabaseHas("expenses", db.Values{"recorded_by": f.user.ID, "amount": 1500, "description": "Transport"})
	f.ai.AssertPromptedCount(1)
}

const secondPhone = "15550100983"

func (f assistantFixture) secondOfficer(t *testing.T) assistantFixture {
	t.Helper()
	c := f.client
	user, officer := createUser(t, c, userOpts{family: &f.family, role: enums.RoleAdmin, name: "Jo Officer"})
	now := c.Now().UTC()
	if err := model.Update(c.Context(), &user, db.Values{"whatsapp_phone": "+" + secondPhone, "whatsapp_verified_at": now}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(c.Context(), &models.WhatsAppAssistantLink{UserID: user.ID, FamilyID: f.family.ID, Phone: secondPhone, VerifiedAt: now, LinkedAt: &now}); err != nil {
		t.Fatal(err)
	}
	f.user = user
	f.member = officer
	f.transactions(t, "enable")
	return f
}

func (f assistantFixture) secondSend(t *testing.T, body string) string {
	t.Helper()
	return f.inbound(t, nextSeq("other"), secondPhone, "456", body, f.client.Now())
}

func (f assistantFixture) approvalPolicy(t *testing.T, count int) {
	t.Helper()
	plan := createOrganizationPlan(t, f.client)
	if err := model.Update(f.client.Context(), &f.family, db.Values{"platform_plan_id": plan.ID, "expense_approval_settings": db.JSON[map[string]any]{V: map[string]any{"enabled": true, "threshold": 2000, "approvers": count}}}); err != nil {
		t.Fatal(err)
	}
}

func TestWhatsAppTransactionExpensesRequireIndependentDecisionsAndSeparatePosting(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.approvalPolicy(t, 1)
	f.treasurer(t)
	f.transactions(t, "enable")
	officer := f.secondOfficer(t)
	preview := f.send(t, "EXPENSE 2000 Logistics")
	requireWhatsAppText(t, preview, "Submit expense for approval", "Independent approvals required · *1*")
	c.AssertDatabaseCount("expense_requests", 0)
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "Expense request #", "submitted")
	req, err := model.Query[models.ExpenseRequest]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(req.ID)
	requireWhatsAppText(t, f.send(t, "APPROVE EXPENSE "+id), "Another officer")
	requireWhatsAppText(t, f.send(t, "POST EXPENSE "+id), "More approvals needed")
	requireWhatsAppText(t, officer.secondSend(t, "PENDING"), "Logistics", "APPROVE EXPENSE "+id, "0/1 approvals")
	approval := officer.secondSend(t, "APPROVE EXPENSE "+id)
	requireWhatsAppText(t, approval, "Approve expense #"+id, "/f/first-family/expense-requests")
	c.AssertDatabaseCount("expense_approvals", 0)
	requireWhatsAppText(t, officer.secondSend(t, confirmAction(t, approval)), "Approval recorded", "1 of 1")
	requireWhatsAppText(t, officer.secondSend(t, "REJECT EXPENSE "+id+" Bad invoice"), "already reviewed")
	c.AssertDatabaseCount("expenses", 0).AssertDatabaseHas("expense_approvals", db.Values{"user_id": officer.user.ID, "decision": "approved"})
	requireWhatsAppText(t, f.send(t, "PENDING"), "POST EXPENSE "+id)
	post := f.send(t, "POST EXPENSE "+id)
	requireWhatsAppText(t, post, "Post expense", "No money will be transferred")
	c.AssertDatabaseCount("expenses", 0)
	requireWhatsAppText(t, f.send(t, confirmAction(t, post)), "posted")
	c.AssertDatabaseCount("expenses", 1).AssertDatabaseHas("expenses", db.Values{"expense_request_id": req.ID, "amount": 2000}).
		AssertDatabaseHas("expense_requests", db.Values{"id": req.ID, "status": "paid"})
	requireWhatsAppText(t, f.send(t, "PENDING"), "Nothing pending")
}

func TestWhatsAppTransactionExpenseThresholdChangesAndRejections(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.treasurer(t)
	f.transactions(t, "enable")
	direct := confirmAction(t, f.send(t, "EXPENSE 3000 Office"))
	f.approvalPolicy(t, 2)
	requireWhatsAppText(t, f.send(t, direct), "No matching confirmation")
	requireWhatsAppText(t, f.send(t, confirmAction(t, f.send(t, "EXPENSE 3000 Office"))), "submitted")
	other := f.secondOfficer(t)
	req, err := model.Query[models.ExpenseRequest]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(req.ID)
	requireWhatsAppText(t, other.secondSend(t, "REJECT EXPENSE "+id), "Check the details")
	rejection := other.secondSend(t, "REJECT EXPENSE "+id+" Missing invoice")
	requireWhatsAppText(t, rejection, "Reject expense", "Missing invoice")
	requireWhatsAppText(t, other.secondSend(t, confirmAction(t, rejection)), "rejected")
	requireWhatsAppText(t, f.send(t, "POST EXPENSE "+id), "isn’t available")
	c.AssertDatabaseCount("expenses", 0).AssertDatabaseHas("expense_approvals", db.Values{"user_id": other.user.ID, "decision": "rejected", "reason": "Missing invoice"})
}

func TestWhatsAppTransactionSwitchRequiresSeparateConsentAndDropsDraft(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	second := createFamily(t, c, familyOpts{name: "Second Family", slug: "second", planID: f.family.PlatformPlanID})
	addMembership(t, c, &second, &f.user, enums.RoleAdmin, nil)
	f.treasurer(t)
	f.transactions(t, "enable")
	firstSettings := f.transactionSettings(t, "disable")
	cmd := confirmAction(t, f.send(t, "EXPENSE 1650 Catering"))
	requireWhatsAppText(t, f.send(t, "SWITCH second"), second.Name)
	c.ActingAs(&f.user).PutJSON(waSettings, firstSettings).AssertForbidden()
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("transactionsEnabled", false)
	requireWhatsAppText(t, f.send(t, "EXPENSE 2000 Supplies"), "Enable transactions")
	f.transactions(t, "enable")
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	secondCmd := confirmAction(t, f.send(t, "EXPENSE 2000 Supplies"))
	requireWhatsAppText(t, f.send(t, secondCmd), "recorded")
	c.AssertDatabaseCount("expenses", 1).AssertDatabaseHas("expenses", db.Values{"family_id": second.ID, "amount": 2000})
	requireWhatsAppText(t, f.send(t, "SWITCH first-family"), f.family.Name)
	requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
	c.ActingAs(&f.user).GetJSON(waSettings).AssertJSONPath("transactionsEnabled", true)
	c.AssertDatabaseCount("whatsapp_transaction_grants", 2).AssertDatabaseHas("users", db.Values{"id": f.user.ID, "current_family_id": f.family.ID})
	f.send(t, "UNLINK")
	c.AssertDatabaseCount("whatsapp_transaction_grants", 0)
}

func TestWhatsAppTransactionBranchAccessAndClosedPeriods(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	c.TravelTo(time.Date(2026, 3, 18, 13, 0, 0, 0, time.UTC))
	f.approvalPolicy(t, 1)
	if err := model.Update(ctx, &f.family, db.Values{"branches_enabled": true}); err != nil {
		t.Fatal(err)
	}
	east := models.FamilyBranch{FamilyID: f.family.ID, Name: "East", Slug: "east"}
	west := models.FamilyBranch{FamilyID: f.family.ID, Name: "West", Slug: "west"}
	for _, b := range []*models.FamilyBranch{&east, &west} {
		if err := model.Create(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	role := models.FamilyRole{FamilyID: f.family.ID, Name: "East officer", Slug: "east-officer", AllBranches: boolPtr(false), Permissions: db.JSON[[]string]{V: []string{"members.view", "reports.view", "reports.cross_branch", "payments.record", "expenses.record", "expenses.approve"}}}
	if err := model.Create(ctx, &role); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, f.member, db.Values{"role": enums.RoleAdmin, "family_role_id": role.ID, "primary_branch_id": east.ID}); err != nil {
		t.Fatal(err)
	}
	f.connect(t)
	f.transactions(t, "enable")
	ada, member := f.payer(t)
	if err := model.Update(ctx, member, db.Values{"primary_branch_id": west.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("contributions").WhereEq("user_id", ada.ID).Update(ctx, db.Values{"branch_id": west.ID}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "PAYMENT 1000 Ada Okafor"), "No matching member")
	requireWhatsAppText(t, f.send(t, "APPROVE EXPENSE 42"), "Access restricted")
	requireWhatsAppText(t, f.send(t, "EXPENSE 2500 New equipment"), "independent approval")
	requireWhatsAppText(t, f.send(t, "PENDING"), "Nothing pending")
	if err := model.Update(ctx, member, db.Values{"primary_branch_id": east.ID}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "PAYMENT 1000 Ada Okafor"), "Access restricted")
	if _, err := db.Table("contributions").WhereEq("user_id", ada.ID).Update(ctx, db.Values{"branch_id": east.ID}); err != nil {
		t.Fatal(err)
	}
	preview := f.send(t, "PAYMENT 1000 Ada Okafor")
	requireWhatsAppText(t, preview, "Branch · East")
	if err := model.Update(ctx, f.member, db.Values{"primary_branch_id": west.ID}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "No matching confirmation")
	expense := f.send(t, "EXPENSE 500 Travel")
	requireWhatsAppText(t, expense, "Branch · West")
	now := c.Now()
	period := models.ReconciliationPeriod{FamilyID: f.family.ID, StartsAt: date.Of(now), EndsAt: date.Of(now), Status: enums.ReconciliationPeriodStatusClosed, ClosedAt: &now, ClosedBy: &f.user.ID}
	if err := model.Create(ctx, &period); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, confirmAction(t, expense)), "Closed period")
	c.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("payment_batches", 0).AssertDatabaseCount("expense_requests", 0)
}

func TestWhatsAppTransactionNaturalRequestsMustMatchTheMessage(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.payer(t)
	question := agents.WhatsAppQuestion{Intent: "record_payment", Member: "Ada Okafor", Amount: "4,000"}
	for _, bad := range []string{
		"Record 1,000 from Ada Okafor",
		"Record 4,000 from Mina",
		"Record 4,000 from Ada Okafors",
		"Record -4,000 from Ada Okafor",
		"Record 4,000k from Ada Okafor",
		"Record 4,000 from Ada Okafor and 500 from Claire",
		"Record USD 4,000 from Ada Okafor",
		"Record 4,000 from Ada Okafor yesterday",
	} {
		f.ai.Respond(aitest.Structured(question))
		requireWhatsAppText(t, f.send(t, bad), "Check the details")
	}
	f.client.Travel(time.Minute)
	f.ai.Respond(aitest.Structured(question))
	cmd := confirmAction(t, f.send(t, "Record a payment of ₦4,000 from Ada Okafor."))
	requireWhatsAppText(t, f.send(t, cmd[8:]), "Check the details")
	requireWhatsAppText(t, f.send(t, "Please "+cmd), "Check the details")
	f.client.AssertDatabaseCount("payments", 0)
	f.ai.AssertPromptedCount(9)
}

func TestWhatsAppTransactionUnsupportedRequestsStayOutOfTheLedger(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	for _, cmd := range []string{"PAYMENT -600 Ada", "EXPENSE 55.50 Meals", "EXPENSE 0 Transport", "EXPENSE 1,50 Travel", "EXPENSE 1000000000 Travel", "PAYMENT 1000", "PROOF 200 400", "REJECT PROOF -4 error", "EXPENSE 50 PIN 1234", "APPROVE EXPENSE 2 and 3"} {
		requireWhatsAppText(t, f.send(t, cmd), "Check the details")
	}
	f.client.Travel(time.Minute)
	for _, cmd := range []string{"PROOF 400 2026-02-31", "EXPENSE 500 2099-01-01 Transport"} {
		requireWhatsAppText(t, f.send(t, cmd), "Check the amount and date")
	}
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("payment_batches", 0).AssertDatabaseCount("payment_proofs", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTransactionOptInRequiresDirectSignedInProfile(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.PutJSON(waSettings, map[string]any{}).AssertUnauthorized()
	f.treasurer(t)
	input := f.transactionSettings(t, "enable")
	c.ActingAs(&f.user).PutJSON(waSettings, map[string]any{"userId": f.user.ID, "action": "enable"}).AssertUnprocessable()
	c.ActingAs(&f.user).WithSession(map[string]any{"impersonating_from": f.user.ID + 1}).PutJSON(waSettings, input).AssertForbidden()
	c.AssertDatabaseCount("whatsapp_transaction_grants", 0)
}

func TestWhatsAppTransactionRevocationSuppressesUnsentConfirmation(t *testing.T) {
	for _, act := range []string{"disable", "disconnect"} {
		t.Run(act, func(t *testing.T) {
			f := newAssistantFixture(t, httpclienttest.Status(200), httpclienttest.Status(503))
			f.treasurer(t)
			f.transactions(t, "enable")
			job := f.queuedMessage(t, "EXPENSE 1500 First aid")
			ctx := f.client.Context()
			if err := job.Handle(ctx); err == nil {
				t.Fatal("expected a temporary delivery failure")
			}
			if act == "disable" {
				f.transactions(t, "disable")
			} else if err := assistant.Disconnect(ctx, f.user.ID); err != nil {
				t.Fatal(err)
			}
			if err := job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			f.api.AssertSentCount(2)
			f.client.AssertDatabaseCount("whatsapp_transaction_grants", 0).AssertDatabaseCount("expenses", 0).
				AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": "retry-me", "pending_assistant_reply": nil, "body": nil})
		})
	}
}

func TestWhatsAppTransactionCommandsStayPrivateWhileDisconnected(t *testing.T) {
	f := newAssistantFixture(t)
	for i, cmd := range []string{"PAYMENT ₦1,000 Ada Okafor", "EXPENSE 2000 Books", "PROOF 1000", "APPROVE PROOF 43", "REJECT EXPENSE 72 Insufficient evidence", "POST EXPENSE 2", "PENDING", "CONFIRM TX-ABCDEF34", "TX-ABCDEF34", "CANCEL", "TRANSACTIONS"} {
		id := fmt.Sprintf("unlinked-command-%d", i)
		f.inbound(t, id, waPhone, "456", cmd, f.client.Now())
		f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": id, "type": models.WhatsAppPrivate, "body": nil, "payload": nil})
	}
	f.send(t, "Payment is pending. Can you check it?")
	f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"family_id": f.family.ID, "body": "Payment is pending. Can you check it?"})
	f.api.AssertNothingSent()
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTransactionCancelStillWorksWhenReplyQuotaRunsOut(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	confirmAction(t, f.send(t, "EXPENSE 2000 Medical"))
	for range 100 {
		if err := db.Table("whatsapp_messages").Insert(f.client.Context(), db.Values{"family_id": f.family.ID, "direction": "outbound", "status": "delivered", "created_at": f.client.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.send(t, "CANCEL"); got != "" {
		t.Fatal("exceeded reply allowance")
	}
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil, "transaction_expires_at": nil})
}
