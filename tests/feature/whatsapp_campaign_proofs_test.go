package feature_test

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/processtest"
	"go.laravel.com/webtest"

	"app/agents"
	"app/models"
	"app/plans"
)

func (f assistantFixture) sharedInstallment(t *testing.T) models.CampaignObligation {
	t.Helper()
	ctx := f.client.Context()
	house := models.Household{FamilyID: f.family.ID, Name: "Private household"}
	if err := model.Create(ctx, &house); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.HouseholdMembership{FamilyID: f.family.ID, FamilyMembershipID: f.member.ID, HouseholdID: house.ID}); err != nil {
		t.Fatal(err)
	}
	return f.campaignDue(t, "Reunion", nil, &house, 7500)
}

func TestWhatsAppCampaignProofUsesExistingOfficerReview(t *testing.T) {
	f := newAssistantFixture(t)
	c, ctx := f.client, f.client.Context()
	item := f.campaignDue(t, "Education", f.member, nil, 7000)
	f.connect(t)
	f.mockReceipt(receiptMetadata(), httpclienttest.Status(200).WithBody([]byte(proofBytes)))
	caption := fmt.Sprintf("PROOF CAMPAIGN #%d 3500 2026-03-28", item.ID)
	preview := f.receiptMedia(t, "document", "application/pdf", caption, "")
	requireWhatsAppText(t, preview, "Your campaign proof", "Education", "Personal", "Installment 1", "NGN 7,000.00", "NGN 3,500.00", "28 Mar 2026", "officers")
	f.api.AssertSentCount(2)
	c.AssertDatabaseCount("payment_proofs", 0)
	confirm := confirmAction(t, preview)
	requireWhatsAppText(t, f.send(t, "STATUS"), "No online payments")
	requireWhatsAppText(t, f.send(t, confirm), "submitted", "campaign balance", "Awaiting officer review", "/f/first-family/payment-proofs")
	requireWhatsAppText(t, f.send(t, confirm), "No matching confirmation")
	proof, err := model.Query[models.PaymentProof]().First(ctx)
	if err != nil || !proof.Ready || proof.Status != "pending" || proof.FamilyID != f.family.ID ||
		proof.SubmittedBy != f.user.ID || proof.FamilyMembershipID != f.member.ID || proof.TargetType != "campaign_obligation" ||
		proof.CampaignObligationID == nil || *proof.CampaignObligationID != item.ID || proof.Amount != 3500 {
		t.Fatal("wrong campaign proof", err)
	}
	c.AssertDatabaseCount("payment_proofs", 1).AssertDatabaseCount("payment_batches", 0).AssertDatabaseCount("campaign_payment_allocations", 0)
	check := fmt.Sprintf("PROOF #%d", proof.ID)
	for _, cmd := range []string{"PROOFS", "CAMPAIGN PROOFS", check, "Was my campaign proof approved?"} {
		got := f.send(t, cmd)
		requireWhatsAppText(t, got, "Pending Review", "Education", "3,500.00", fmt.Sprintf("Item #%d", item.ID))
		if strings.Contains(got, "Private member") || strings.Contains(got, "/download") || strings.Contains(got, "TX-") {
			t.Fatal(got)
		}
	}
	c.ActingAs(&f.user).Get("/f/first-family/payment-proofs").AssertOK().AssertInertia("Payments/Proofs").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("campaign_obligations", 1).First("campaign_obligations", func(row *webtest.JSON) {
			row.Equals("label", fmt.Sprintf("Education · Item #%d · Installment 1 — Private member name", item.ID)).Etc()
		}).Count("proofs", 1).First("proofs", func(row *webtest.JSON) {
			row.Equals("id", int(proof.ID)).Equals("target_label", fmt.Sprintf("Education · Item #%d · Installment 1", item.ID)).Etc()
		}).Etc()
	})
	officer := f.secondOfficer(t)
	requireWhatsAppText(t, officer.secondSend(t, check), "Proof unavailable")
	requireWhatsAppText(t, officer.secondSend(t, fmt.Sprintf("APPROVE PROOF %d", proof.ID)), "isn’t available")
	path := fmt.Sprintf("/f/first-family/payment-proofs/%d", proof.ID)
	c.ActingAs(&officer.user).Get(path + "/download").AssertOK()
	c.ActingAs(&officer.user).From("/f/first-family/payment-proofs").Post(path+"/approve", url.Values{}).AssertRedirectBackWithoutErrors()
	c.AssertDatabaseCount("payment_batches", 1).AssertDatabaseCount("payments", 0)
	c.AssertDatabaseHas("campaign_payment_allocations", db.Values{"campaign_obligation_id": item.ID, "amount": 3500})
	requireWhatsAppText(t, f.send(t, check), "Approved", "Education", "PAYMENTS")
	requireWhatsAppText(t, f.send(t, "CAMPAIGNS"), "Education", "3,500.00")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppCampaignProofChecksSharedBalanceAndCurrentHousehold(t *testing.T) {
	f := newAssistantFixture(t)
	c, ctx := f.client, f.client.Context()
	item := f.sharedInstallment(t)
	f.connect(t)
	f.mockReceipt(receiptMetadata(), httpclienttest.Status(200).WithBody([]byte(proofBytes)))
	cmd := fmt.Sprintf("PROOF CAMPAIGN #%d 4000", item.ID)
	requireWhatsAppText(t, f.send(t, cmd), "Reunion", "Household", "Send the receipt")
	preview := f.receiptMedia(t, "document", "application/pdf", "", "")
	requireWhatsAppText(t, preview, "Reunion", "Household", "4,000.00")
	if strings.Contains(preview, "Private household") {
		t.Fatal(preview)
	}
	f.campaignPaid(t, item, 1000, false)
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "review again")
	c.AssertDatabaseCount("payment_proofs", 0)
	next := f.receiptMedia(t, "document", "application/pdf", cmd, "")
	requireWhatsAppText(t, next, "6,500.00")
	if _, err := db.Table("household_memberships").WhereEq("family_membership_id", f.member.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	body := f.send(t, confirmAction(t, next))
	if strings.Contains(body, "Reunion") || strings.Contains(body, "submitted*") {
		t.Fatal(body)
	}
	c.AssertDatabaseCount("payment_proofs", 0).AssertDatabaseCount("payment_batches", 1)
}

func TestWhatsAppCampaignProofRefusesUnownedClosedAndExcessAmounts(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	c, ctx := f.client, f.client.Context()
	_, other := f.payer(t)
	foreign := f.campaignDue(t, "Someone else", other, nil, 22345)
	closed := f.campaignDue(t, "Closed fund", f.member, nil, 18000)
	own := f.campaignDue(t, "Education", f.member, nil, 4000)
	if _, err := db.Table("campaigns").WhereEq("id", closed.CampaignID).Update(ctx, db.Values{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	f.campaignPaid(t, own, 500, false)
	for _, id := range []int64{foreign.ID, closed.ID} {
		got := f.receiptMedia(t, "document", "application/pdf", fmt.Sprintf("PROOF CAMPAIGN #%d 1000", id), "")
		requireWhatsAppText(t, got, "Installment unavailable")
		if strings.Contains(got, "Someone else") || strings.Contains(got, "Closed fund") || strings.Contains(got, "TX-") {
			t.Fatal(got)
		}
	}
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("PROOF CAMPAIGN #%d 3501", own.ID)), "remaining", "3,500.00")
	for _, cmd := range []string{"PROOF CAMPAIGN #0 1000", "PROOF CAMPAIGN 42 1000", "PROOF CAMPAIGN #1", "PROOF CAMPAIGN #1 1.50", "PROOF CAMPAIGN #1 15 CASH", "PROOF CAMPAIGN #1 15 extra"} {
		got := f.receiptMedia(t, "document", "application/pdf", cmd, "")
		if got == "" || strings.Contains(got, "Your contribution proof") || strings.Contains(got, "TX-") {
			t.Fatal(cmd, got)
		}
	}
	c.AssertDatabaseCount("payment_proofs", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": f.user.ID, "pending_transaction": nil})
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppCampaignProofScanKeepsTargetThroughConsent(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC))
	item := f.sharedInstallment(t)
	f.connect(t)
	scanner := processtest.New(c).Respond("tesseract *", processtest.Result{Output: receiptTSV(scanText)}).PreventStrayProcesses()
	photo := scanImage(t, "image/png")
	meta := receiptMetadata()
	meta["mime_type"], meta["sha256"], meta["file_size"] = "image/png", fmt.Sprintf("%x", sha256.Sum256(photo)), len(photo)
	f.mockReceipt(meta, httpclienttest.Status(200).WithBody(photo))
	prompt := f.receiptMedia(t, "image", "image/png", fmt.Sprintf("SCAN CAMPAIGN #%d", item.ID), "")
	requireWhatsAppText(t, prompt, "Reunion", "Household")
	scanner.AssertNothingRan()
	preview := f.send(t, scanPermission(t, prompt))
	requireWhatsAppText(t, preview, "Your campaign proof", "Reunion", "3,500.00", "28 Mar 2026", "Check the scanned", fmt.Sprintf("PROOF CAMPAIGN #%d", item.ID))
	c.AssertDatabaseCount("payment_proofs", 0)
	cmd := confirmAction(t, preview)
	job := f.queuedMessage(t, cmd)
	for range 2 {
		c.Attempt(job).AssertSucceeded()
	}
	c.AssertDatabaseCount("payment_proofs", 1).AssertDatabaseHas("payment_proofs", db.Values{
		"target_type": "campaign_obligation", "campaign_obligation_id": item.ID, "amount": 3500, "status": "pending",
	})
	c.AssertDatabaseCount("payment_batches", 0)
	scanner.AssertRanTimes("tesseract stdin stdout -l eng --psm 6 tsv", 1)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppCampaignProofTrackingRequiresCurrentAccess(t *testing.T) {
	f := newAssistantFixture(t)
	c, ctx := f.client, f.client.Context()
	item := f.sharedInstallment(t)
	f.connect(t)
	row := f.submittedProof(t, 2000, "rejected")
	if err := model.Update(ctx, &row, db.Values{"campaign_obligation_id": item.ID, "target_type": "campaign_obligation", "rejection_reason": "Unclear amount"}); err != nil {
		t.Fatal(err)
	}
	other := f.submittedProof(t, 4000, "pending")
	requireWhatsAppText(t, f.send(t, "PROOFS"), "Contribution", "Reunion", "Pending Review", "Rejected")
	body := f.send(t, "CAMPAIGN PROOFS")
	requireWhatsAppText(t, body, "Reunion", "Rejected")
	if strings.Contains(body, "Pending Review") || strings.Contains(body, "4,000") {
		t.Fatal(body)
	}
	requireWhatsAppText(t, f.send(t, "Why was it rejected?"), "Unclear amount")
	if _, err := db.Table("campaigns").WhereEq("id", item.CampaignID).Update(ctx, db.Values{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("CAMPAIGN PROOF #%d", row.ID)), "Reunion", "Rejected", "Unclear amount")
	if _, err := db.Table("households").WhereEq("id", *item.HouseholdID).Update(ctx, db.Values{"archived_at": c.Now()}); err != nil {
		t.Fatal(err)
	}
	check := fmt.Sprintf("PROOF #%d", row.ID)
	requireWhatsAppText(t, f.send(t, check), "Proof unavailable")
	plan := createPlan(t, c, "no-wa-campaigns", "Contributions", 500000, nil, []string{plans.AiAssistant, plans.WhatsappMessaging, plans.PaymentProofs})
	if err := model.Update(ctx, &f.family, db.Values{"platform_plan_override_id": plan.ID}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, "CAMPAIGN PROOFS"), "Access restricted")
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("PROOF #%d", other.ID)), "4,000.00")
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppCampaignProofCannotBeInferredAsAContribution(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "submit_proof", Amount: "4000"}))
	body := f.send(t, "I transferred 4000 to the campaign")
	requireWhatsAppText(t, body, "PROOF CAMPAIGN")
	f.client.AssertDatabaseHas("whatsapp_assistant_links", db.Values{"user_id": f.user.ID, "pending_transaction": nil})
}

func TestWhatsAppCampaignProofRechecksOwnershipBeforeRetryingReceipt(t *testing.T) {
	sent := func(id string) httpclienttest.Answer {
		return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": id}}})
	}
	f := newAssistantFixture(t, sent("linked"), sent("preview"), httpclienttest.Status(503))
	c, ctx := f.client, f.client.Context()
	item := f.sharedInstallment(t)
	f.connect(t)
	f.mockReceipt(receiptMetadata(), httpclienttest.Status(200).WithBody([]byte(proofBytes)))
	preview := f.receiptMedia(t, "document", "application/pdf", fmt.Sprintf("PROOF CAMPAIGN #%d 3000", item.ID), "")
	job := f.queuedMessage(t, confirmAction(t, preview))
	if err := job.Handle(ctx); err == nil {
		t.Fatal("expected a failed submission notice")
	}
	c.AssertDatabaseCount("payment_proofs", 1)
	f.api.AssertSentCount(5)
	if _, err := db.Table("household_memberships").WhereEq("family_membership_id", f.member.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	c.Attempt(job).AssertSucceeded()
	f.api.AssertSentCount(5)
	c.AssertDatabaseCount("payment_proofs", 1).AssertDatabaseCount("payment_batches", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppCampaignProofRechecksBeforeReadingPhoto(t *testing.T) {
	f := newAssistantFixture(t)
	c, ctx := f.client, f.client.Context()
	item := f.sharedInstallment(t)
	f.connect(t)
	scanner := processtest.New(c).PreventStrayProcesses()
	f.api.PreventStrayRequests()
	read := scanPermission(t, f.receiptMedia(t, "image", "image/png", fmt.Sprintf("SCAN CAMPAIGN #%d", item.ID), ""))
	if _, err := db.Table("campaigns").WhereEq("id", item.CampaignID).Update(ctx, db.Values{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	requireWhatsAppText(t, f.send(t, read), "No matching scan")
	f.api.AssertSentCount(3)
	scanner.AssertNothingRan()
	c.AssertDatabaseCount("payment_proofs", 0)
}
