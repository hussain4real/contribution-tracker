package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/agents"
	"app/enums"
	"app/models"
	"app/paystack"
	"app/plans"
	"app/services"
)

const selfPayURL = "https://familyfund.test/f/first-family/pay"

func (f *assistantFixture) onlinePayments(t *testing.T) {
	t.Helper()
	ctx := f.client.Context()
	if err := model.Update(ctx, &f.family, db.Values{"bank_code": "001", "account_number": "9990001112"}); err != nil {
		t.Fatal(err)
	}
	services.From(ctx).Paystack = paystack.NewClient(paystack.Config{BaseURL: "https://paystack.test", RestrictedKey: "rk_test_only"})
}

func (f assistantFixture) campaignDue(t *testing.T, title string, member *models.FamilyMembership, household *models.Household, amount int64) models.CampaignObligation {
	t.Helper()
	ctx := f.client.Context()
	day := date.Date{Year: 2026, Month: time.April, Day: 23}
	campaign := models.Campaign{FamilyID: f.family.ID, Name: title, Status: enums.CampaignStatusActive, ScheduleType: enums.CampaignScheduleTypeOneTime,
		AssignmentScope: enums.CampaignAssignmentScopeAllMembers, AmountPerObligation: amount, StartsOn: day, DueDate: day, IdempotencyKey: nextSeq("campaign")}
	if household != nil {
		campaign.AssignmentScope = enums.CampaignAssignmentScopeHouseholds
	}
	if err := model.Create(ctx, &campaign); err != nil {
		t.Fatal(err)
	}
	ob := models.CampaignObligation{FamilyID: f.family.ID, CampaignID: campaign.ID, InstallmentNumber: 1, ExpectedAmount: amount, DueDate: day, MaterializationKey: nextSeq("item")}
	if household != nil {
		ob.SubjectType, ob.SubjectName, ob.HouseholdID = "household", household.Name, &household.ID
	} else {
		ob.SubjectType, ob.SubjectName, ob.FamilyMembershipID = "member", "Private member name", &member.ID
	}
	if err := model.Create(ctx, &ob); err != nil {
		t.Fatal(err)
	}
	return ob
}

func (f assistantFixture) campaignPaid(t *testing.T, ob models.CampaignObligation, amount int64, reverse bool) {
	t.Helper()
	ctx := f.client.Context()
	batch := models.PaymentBatch{FamilyID: f.family.ID, FamilyMembershipID: &f.member.ID, MemberName: "Member", TotalAmount: amount, PaidAt: ob.DueDate, Method: enums.PaymentMethodBankTransfer, Source: enums.PaymentSourceManual, ReceiptNumber: amount, IdempotencyKey: uuid.New().String()}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.CampaignPaymentAllocation{FamilyID: f.family.ID, CampaignID: ob.CampaignID, CampaignObligationID: ob.ID, PaymentBatchID: batch.ID, Amount: amount, PaidAt: ob.DueDate}); err != nil {
		t.Fatal(err)
	}
	if reverse {
		if err := model.Create(ctx, &models.FinancialReversal{FamilyID: f.family.ID, ReversibleType: models.PaymentBatchMorphType, ReversibleID: batch.ID, Reason: "fixture"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWhatsAppSelfPayOnlyLinksEligiblePersonalContributions(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC))
	f.onlinePayments(t)
	f.connect(t)
	march := createContribution(t, c, f.family, f.user, 2026, 3, 4000)
	f.payment(t, f.member, march, 500, 1)
	f.payment(t, f.member, createContribution(t, c, f.family, f.user, 2026, 2, 1500), 1500, 2)
	other, _ := createUser(t, c, userOpts{family: &f.family})
	createContribution(t, c, f.family, other, 2026, 3, 90000)
	createContribution(t, c, f.family, f.user, 2026, 10, 4000)
	target := fmt.Sprintf("%s?contribution=%d", selfPayURL, march.ID)
	for _, cmd := range []string{"PAY 2026-03", "BALANCE", "DUES", "How do I pay?", "Payment link"} {
		got := f.send(t, cmd)
		requireWhatsAppText(t, got, target, "March 2026", "NGN 3,500.00")
		if strings.Contains(got, "90,000") || strings.Contains(got, "9990001112") || strings.Contains(got, "TX-") {
			t.Fatal(got)
		}
	}
	for _, cmd := range []string{"PAY February 2026", "pay October 2026", "PAY 2026-13", "PAY 4000 Ada", "PAY 4000"} {
		if got := f.send(t, cmd); got == "" || strings.Contains(got, selfPayURL) || strings.Contains(got, "TX-") {
			t.Fatalf("%s: %s", cmd, got)
		}
	}
	c.AssertDatabaseCount("paystack_transactions", 0).AssertDatabaseCount("payment_batches", 2)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppSelfPayCampaignsMatchSignedInBalances(t *testing.T) {
	f := newAssistantFixture(t)
	c, ctx := f.client, f.client.Context()
	f.onlinePayments(t)
	f.treasurer(t)
	personal := f.campaignDue(t, "Education", f.member, nil, 10000)
	if err := model.Update(ctx, &personal, db.Values{"subject_type": "family_membership"}); err != nil {
		t.Fatal(err)
	}
	f.campaignPaid(t, personal, 2000, false)
	f.campaignPaid(t, personal, 500, true)
	if err := model.Create(ctx, &models.CampaignObligationWaiver{FamilyID: f.family.ID, CampaignObligationID: personal.ID, Amount: 1000, Reason: "Private waiver reason", RequestID: uuid.New()}); err != nil {
		t.Fatal(err)
	}
	house := models.Household{FamilyID: f.family.ID, Name: "Private household name"}
	if err := model.Create(ctx, &house); err != nil {
		t.Fatal(err)
	}
	hm := models.HouseholdMembership{FamilyID: f.family.ID, FamilyMembershipID: f.member.ID, HouseholdID: house.ID}
	if err := model.Create(ctx, &hm); err != nil {
		t.Fatal(err)
	}
	shared := f.campaignDue(t, "Reunion", nil, &house, 5555)
	_, other := createUser(t, c, userOpts{family: &f.family})
	outside := f.campaignDue(t, "Other member", other, nil, 8833)
	closed := f.campaignDue(t, "Closed project", f.member, nil, 9411)
	if _, err := db.Table("campaigns").WhereEq("id", closed.CampaignID).Update(ctx, db.Values{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	paid := f.campaignDue(t, "Settled project", f.member, nil, 700)
	f.campaignPaid(t, paid, 700, false)
	one, two := fmt.Sprintf("%s?obligation=%d", selfPayURL, personal.ID), fmt.Sprintf("%s?obligation=%d", selfPayURL, shared.ID)
	reply := f.send(t, "CAMPAIGNS")
	requireWhatsAppText(t, reply, "Education", "Reunion", "Household", "NGN 7,000.00", "NGN 5,555.00", "23 Apr 2026", one, two)
	for _, forbidden := range []string{"Other member", "Closed project", "Settled project", "Private", "8,833", "9990001112"} {
		if strings.Contains(reply, forbidden) {
			t.Fatal(reply)
		}
	}
	requireWhatsAppText(t, f.send(t, "pay the second one"), "Reunion", two)
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("CAMPAIGN #%d", personal.ID)), one, "NGN 2,000.00", "NGN 1,000.00", "NGN 7,000.00")
	for _, id := range []int64{outside.ID, closed.ID, paid.ID, 99999} {
		got := f.send(t, fmt.Sprintf("PAY CAMPAIGN #%d", id))
		requireWhatsAppText(t, got, "unavailable")
		if strings.Contains(got, selfPayURL) {
			t.Fatal(got)
		}
	}
	c.ActingAs(&f.user).Get(fmt.Sprintf("/f/first-family/pay?obligation=%d", shared.ID)).AssertOK().AssertInertia("Pay/Index").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("pending_campaign_obligations", 2).First("pending_campaign_obligations", func(row *webtest.JSON) {
			row.Equals("id", int(personal.ID)).Equals("paid_amount", 2000).Equals("waived_amount", 1000).Equals("remaining_amount", 7000).Etc()
		}).Etc()
	})
	if err := model.Update(ctx, &house, db.Values{"archived_at": c.Now()}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("CAMPAIGN #%d", shared.ID)), "unavailable")
	if err := model.Update(ctx, &house, db.Values{"archived_at": nil}); err != nil {
		t.Fatal(err)
	}
	if err := model.Delete(ctx, &hm); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("CAMPAIGN #%d", shared.ID)), "unavailable")
	c.AssertDatabaseCount("paystack_transactions", 0).AssertDatabaseCount("payment_batches", 3)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppSelfPayLinksForMultipleMonthsAndContext(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 8, 31, 15, 0, 0, 0, time.UTC))
	f.onlinePayments(t)
	f.connect(t)
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("canPayOnline", true).AssertJSONPath("canViewCampaigns", true)
	createContribution(t, c, f.family, f.user, 2026, 8, 1000)
	feb := createContribution(t, c, f.family, f.user, 2027, 2, 2000)
	createContribution(t, c, f.family, f.user, 2027, 3, 4000)
	reply := f.send(t, "/pay")
	requireWhatsAppText(t, reply, "NGN 7,000.00", "NGN 3,000.00 available", selfPayURL+"?contribution=choose")
	one := fmt.Sprintf("%s?contribution=%d", selfPayURL, feb.ID)
	requireWhatsAppText(t, f.send(t, "PAY February 2027"), one)
	requireWhatsAppText(t, f.send(t, "Payment link for February 2027"), one)
	requireWhatsAppText(t, f.send(t, "Pay it"), one)
	requireWhatsAppText(t, f.send(t, "What about March?"), "six months in advance")
	requireWhatsAppText(t, f.send(t, "What about February?"), one)
	c.Travel(5 * time.Minute)
	requireWhatsAppText(t, f.send(t, "Pay it"), "What would you like to pay?")
	c.AssertDatabaseCount("paystack_transactions", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppSelfPayCampaignReferencesExpireAndNeverRetarget(t *testing.T) {
	f := newAssistantFixture(t)
	f.onlinePayments(t)
	f.connect(t)
	first := f.campaignDue(t, "School", f.member, nil, 1000)
	for i := 2; i <= 5; i++ {
		f.campaignDue(t, fmt.Sprintf("Series %d", i), f.member, nil, 2000)
	}
	last := f.campaignDue(t, "https://untrusted.test *Pay now*", f.member, nil, 3000)
	reply := f.send(t, "CAMPAIGNS")
	requireWhatsAppText(t, reply, "CAMPAIGNS 2", "NGN 12,000.00", "Series 5")
	if strings.Count(reply, selfPayURL) != 5 || strings.Contains(reply, "untrusted") {
		t.Fatal(reply)
	}
	f.campaignPaid(t, first, 1000, false)
	requireWhatsAppText(t, f.send(t, "Pay the first one"), "unavailable")
	f.campaignDue(t, "Endowment", f.member, nil, 2000)
	reply = f.send(t, "CAMPAIGNS")
	requireWhatsAppText(t, reply, fmt.Sprintf("%s?obligation=%d", selfPayURL, last.ID))
	if strings.Contains(reply, "untrusted") || strings.Contains(reply, "Pay now") {
		t.Fatal(reply)
	}
	requireWhatsAppText(t, f.send(t, "/campaigns 2"), "Endowment")
	requireWhatsAppText(t, f.send(t, "Pay that one"), "Endowment", "Expected")
	f.client.Travel(5 * time.Minute)
	requireWhatsAppText(t, f.send(t, "Pay the first one"), "What would you like to pay?")
	requireWhatsAppText(t, f.send(t, "CAMPAIGNS 3000"), "No more")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppSelfPayPlanBankAndPermissionChanges(t *testing.T) {
	f := newAssistantFixture(t)
	c, ctx := f.client, f.client.Context()
	f.connect(t)
	createContribution(t, c, f.family, f.user, 2026, 1, 1000)
	f.campaignDue(t, "Library", f.member, nil, 2000)
	for _, cmd := range []string{"PAY", "CAMPAIGNS"} {
		got := f.send(t, cmd)
		requireWhatsAppText(t, got, "Online payments are unavailable")
		if strings.Contains(got, selfPayURL) {
			t.Fatal(got)
		}
	}
	f.onlinePayments(t)
	if err := model.Update(ctx, &f.family, db.Values{"bank_code": nil}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "PAY"), "Online payments are unavailable")
	f.onlinePayments(t)
	services.From(ctx).Paystack = paystack.NewClient(paystack.Config{})
	requireWhatsAppText(t, f.send(t, "CAMPAIGNS"), "Library", "Online payments are unavailable")
	f.onlinePayments(t)
	plan := createPlan(t, c, "wa-no-pay", "Read only", 500000, nil, []string{plans.AiAssistant, plans.WhatsappMessaging})
	if err := model.Update(ctx, &f.family, db.Values{"platform_plan_override_id": plan.ID}); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&f.user).GetJSON(waSettings).AssertOK().AssertJSONPath("canPayOnline", false).AssertJSONPath("canViewCampaigns", false)
	requireWhatsAppText(t, f.send(t, "PAY"), "Online payments are unavailable")
	got := f.send(t, "CAMPAIGNS")
	requireWhatsAppText(t, got, "Campaigns unavailable")
	if strings.Contains(got, "Library") || strings.Contains(got, selfPayURL) {
		t.Fatal(got)
	}
	c.AssertDatabaseCount("paystack_transactions", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppSelfPayRechecksEligibilityBeforeSendingAndOnRetry(t *testing.T) {
	t.Run("permissions change during classification", func(t *testing.T) {
		f := newAssistantFixture(t)
		f.onlinePayments(t)
		f.connect(t)
		f.campaignDue(t, "Clinic", f.member, nil, 2000)
		f.ai.RespondFunc(func(_ aitest.RecordedRequest) (aitest.Reply, error) {
			err := model.Update(f.client.Context(), &f.family, db.Values{"bank_code": nil})
			return aitest.Structured(agents.WhatsAppQuestion{Intent: "campaigns"}), err
		})
		if reply := f.send(t, "Is there a family project I still owe on?"); reply != "" {
			t.Fatal(reply)
		}
		f.ai.AssertPromptedCount(1)
		f.api.AssertSentCount(1)
	})
	t.Run("installment settled before retry", func(t *testing.T) {
		sent := httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "connected"}}})
		f := newAssistantFixture(t, sent, httpclienttest.Status(503))
		f.onlinePayments(t)
		f.connect(t)
		item := f.campaignDue(t, "Library", f.member, nil, 2000)
		job := f.queuedMessage(t, fmt.Sprintf("CAMPAIGN #%d", item.ID))
		ctx := f.client.Context()
		if err := job.Handle(ctx); err == nil {
			t.Fatal("expected retryable reply failure")
		}
		f.campaignPaid(t, item, 2000, false)
		for range 2 {
			if err := job.Handle(ctx); err != nil {
				t.Fatal(err)
			}
		}
		f.api.AssertSentCount(3)
		got := f.api.Recorded()[2].Request.Data()["text"].(map[string]any)["body"].(string)
		requireWhatsAppText(t, got, "unavailable")
		if strings.Contains(got, selfPayURL) || strings.Contains(got, "Library") {
			t.Fatal(got)
		}
		f.client.AssertDatabaseCount("paystack_transactions", 0).AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": "retry-me", "body": nil, "pending_assistant_reply": nil})
	})
}

func TestWhatsAppSelfPayQuestionsArePrivateAndCannotOverwriteOfficerDrafts(t *testing.T) {
	f := newAssistantFixture(t)
	for _, cmd := range []string{"PAY", "PAY March", "Payment link", "CAMPAIGNS", "PAY CAMPAIGN #123456", "CAMPAIGN #12"} {
		id := nextSeq("private")
		f.inbound(t, id, waPhone, "456", cmd, f.client.Now())
		f.client.AssertDatabaseHas("whatsapp_messages", db.Values{"wa_message_id": id, "type": models.WhatsAppPrivate, "body": nil, "payload": nil})
	}
	f.api.AssertNothingSent()
	f.onlinePayments(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	ada, _ := f.payer(t)
	createContribution(t, f.client, f.family, ada, 2026, 1, 1500)
	createContribution(t, f.client, f.family, f.user, 2026, 2, 2000)
	preview := f.send(t, "PAYMENT 1500 Ada Okafor")
	requireWhatsAppText(t, preview, "Record contribution payment")
	command := confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, "PAY"), selfPayURL, "NGN 2,000.00")
	requireWhatsAppText(t, f.send(t, "CAMPAIGNS"), "No outstanding")
	requireWhatsAppText(t, f.send(t, "PAY otp 333333"), "Protect your privacy")
	requireWhatsAppText(t, f.send(t, "PAYMENTS"), "No payments found")
	f.client.AssertDatabaseCount("paystack_transactions", 0).AssertDatabaseCount("payment_batches", 0)
	requireWhatsAppText(t, f.send(t, command), "Payment recorded")
	f.client.AssertDatabaseCount("payment_batches", 1)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppSelfPayUnderstandsVoiceAndConstrainedAI(t *testing.T) {
	f := newAssistantFixture(t)
	f.onlinePayments(t)
	f.connect(t)
	f.campaignDue(t, "Education", f.member, nil, 1234)
	createContribution(t, f.client, f.family, f.user, 2026, 1, 2000)
	f.mockAudio(voiceNote)
	aitest.FakeTranscriptions(f.client).Respond("How do I pay?").Respond("What are my campaign balances?").PreventStray()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), selfPayURL+"?contribution=")
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Education", selfPayURL+"?obligation=")
	f.ai.AssertNothingPrompted()
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "pay", Year: 2026, Month: 1}))
	requireWhatsAppText(t, f.send(t, "Can I settle my January 2026 dues online?"), selfPayURL+"?contribution=")
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "campaigns"}))
	requireWhatsAppText(t, f.send(t, "Which projects am I still owing on?"), "Education", selfPayURL+"?obligation=")
	for _, q := range []agents.WhatsAppQuestion{{Intent: "campaigns", Receipt: 1}, {Intent: "pay", Amount: "2000"}, {Intent: "campaigns", Member: "Ada"}, {Intent: "pay", Month: 99, Year: 2026}} {
		f.ai.Respond(aitest.Structured(q))
		if got := f.send(t, "Please send a checkout link"); strings.Contains(got, selfPayURL) || strings.Contains(got, "TX-") {
			t.Fatal(got)
		}
	}
	f.client.AssertDatabaseCount("paystack_transactions", 0).AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppSelfPayLinksRequireWebAuthenticationAndExplicitCheckout(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	f.onlinePayments(t)
	f.connect(t)
	own := f.campaignDue(t, "Education", f.member, nil, 4000)
	other, member := createUser(t, c, userOpts{family: &f.family})
	outside := f.campaignDue(t, "Other project", member, nil, 4000)
	contribution := createContribution(t, c, f.family, other, 2026, 2, 4000)
	path := "/f/first-family/pay"
	item := fmt.Sprintf("%s?obligation=%d", path, own.ID)
	requireWhatsAppText(t, f.send(t, "CAMPAIGNS"), "https://familyfund.test"+item)
	c.NewBrowser().WithoutRedirects().Get(item).AssertRedirect("/login")
	c.NewBrowser().ActingAs(&other).Get(item).AssertOK().AssertInertia("Pay/Index").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("pending_campaign_obligations", 1).First("pending_campaign_obligations", func(row *webtest.JSON) {
			row.Equals("id", int(outside.ID)).Etc()
		}).Etc()
	})
	c.ActingAs(&f.user).Get(item).AssertOK().AssertProp("has_paystack", true)
	c.AssertDatabaseCount("paystack_transactions", 0)
	quote := func(id, amount int64) map[string]any {
		fee := paystack.NewFeeCalculator().EstimateForContributionAmount(amount)
		return map[string]any{"campaign_obligation_id": id, "expected_contribution_amount_kobo": fee.ContributionAmountKobo, "expected_gross_amount_kobo": fee.GrossAmountKobo}
	}
	initiate := path + "/initiate"
	c.ActingAs(&f.user).PostJSON(initiate, quote(outside.ID, 4000)).AssertForbidden()
	otherDues := quote(0, 4000)
	delete(otherDues, "campaign_obligation_id")
	otherDues["contribution_ids"] = []int64{contribution.ID}
	c.ActingAs(&f.user).PostJSON(initiate, otherDues).AssertUnprocessable()
	f.campaignPaid(t, own, 1000, false)
	c.ActingAs(&f.user).PostJSON(initiate, quote(own.ID, 4000)).AssertUnprocessable()
	c.AssertDatabaseCount("paystack_transactions", 0)
	f.api.Respond("paystack.test/transaction/initialize", httpclienttest.JSON(map[string]any{
		"data": map[string]string{"access_code": "checkout", "authorization_url": "https://paystack.test/pay"},
	}))
	c.ActingAs(&f.user).PostJSON(initiate, quote(own.ID, 3000)).AssertOK().AssertJSONPath("authorization_url", "https://paystack.test/pay")
	c.AssertDatabaseHas("paystack_transactions", db.Values{"user_id": f.user.ID, "family_id": f.family.ID, "amount": 3000, "type": string(enums.TransactionTypeCampaign)})
	c.AssertDatabaseCount("payment_batches", 1)
	f.api.AssertSentCount(3)
}
