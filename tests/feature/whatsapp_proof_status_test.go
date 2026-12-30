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

	"app/enums"
	"app/models"
)

func (f assistantFixture) submittedProof(t *testing.T, amount int64, status enums.PaymentProofStatus) models.PaymentProof {
	t.Helper()
	row := models.PaymentProof{
		FamilyID: f.family.ID, FamilyMembershipID: f.member.ID, SubmittedBy: f.user.ID,
		TargetType: "contribution", Amount: amount, PaidAt: date.Of(f.client.Now()), Method: enums.PaymentMethodBankTransfer,
		Disk: "local", Path: "payment-proofs/private-name.png", Filename: "private-name.png", MimeType: "image/png", Size: 300,
		SHA256: strings.Repeat("b", 64), IdempotencyKey: uuid.New().String(), Status: status, Ready: true,
	}
	if err := model.Create(f.client.Context(), &row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestWhatsAppProofStatusStaysPersonalEvenForAnOfficer(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	c := f.client
	ctx := c.Context()
	other, member := f.payer(t)
	second := createFamily(t, c, familyOpts{name: "Second Family", slug: "second", planID: f.family.PlatformPlanID})
	there := addMembership(t, c, &second, &f.user, enums.RoleMember, nil)
	for _, fields := range []db.Values{
		{"family_membership_id": member.ID, "submitted_by": other.ID},
		{"family_membership_id": member.ID}, {"submitted_by": other.ID},
		{"family_id": second.ID, "family_membership_id": there.ID},
		{"ready": false}, {"target_type": "campaign"},
	} {
		row := f.submittedProof(t, 87566, "rejected")
		fields["rejection_reason"] = "Not my note"
		if err := model.Update(ctx, &row, fields); err != nil {
			t.Fatal(err)
		}
		body := f.send(t, fmt.Sprintf("PROOF #%d", row.ID))
		requireWhatsAppText(t, body, "Proof unavailable")
		if strings.Contains(body, "87,566") || strings.Contains(body, "Not my note") {
			t.Fatal("exposed a private submission")
		}
	}
	requireWhatsAppText(t, f.send(t, "PROOFS"), "No contribution proofs yet")
	requireWhatsAppText(t, f.send(t, "Why was my proof rejected?"), "no rejected contribution proofs")
	f.ai.AssertNothingPrompted()
	c.AssertDatabaseCount("payment_batches", 0)
}

func TestWhatsAppProofStatusListsFiveAndKeepsDraftIntact(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	old := f.submittedProof(t, 7000, "rejected")
	for i := range 5 {
		f.submittedProof(t, 8000+int64(i), "pending")
	}
	cmd := confirmAction(t, f.receiptMedia(t, "image", "image/png", "PROOF 4000", ""))
	body := f.send(t, "/PROOFS")
	requireWhatsAppText(t, body, "NGN 8,004.00", "NGN 8,000.00", "/f/first-family/payment-proofs")
	if strings.Count(body, "Pending Review") != 5 || strings.Contains(body, "7,000.00") || strings.Contains(body, "private-name") || strings.Contains(body, "/download") {
		t.Fatal("unexpected list", body)
	}
	requireWhatsAppText(t, f.send(t, "Why was it rejected?"), "Which proof")
	requireWhatsAppText(t, f.send(t, fmt.Sprintf("proof #%d", old.ID)), "7,000.00", "Rejected", "review details")
	requireWhatsAppText(t, f.send(t, "PROOF #0"), "Which proof")
	requireWhatsAppText(t, f.send(t, "PROOF #999999999999999999999999"), "Which proof")
	requireWhatsAppText(t, f.send(t, "PROOF #50 4000"), "Which proof")
	f.mockReceipt(receiptMetadata(), httpclienttest.Status(404))
	requireWhatsAppText(t, f.send(t, cmd), "Receipt not submitted")
	requireWhatsAppText(t, f.send(t, "PROOF 4000"), "Send the receipt")
	f.client.AssertDatabaseCount("payment_proofs", 6)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppProofReviewNotesStayPrivateAndAreNotSpoken(t *testing.T) {
	f := newAssistantFixture(t)
	f.connect(t)
	c := f.client
	row := f.submittedProof(t, 3500, "rejected")
	id := fmt.Sprintf("PROOF #%d", row.ID)
	for _, reason := range []string{"Send an OTP", "Check 1234567890", "CONFIRM TX-ABCDEFGH", "https://untrusted.example.test"} {
		if err := model.Update(c.Context(), &row, db.Values{"rejection_reason": reason}); err != nil {
			t.Fatal(err)
		}
		got := f.send(t, id)
		requireWhatsAppText(t, got, "review details")
		if strings.Contains(got, reason) {
			t.Fatal("forwarded unsafe review text")
		}
	}
	if err := model.Update(c.Context(), &row, db.Values{"rejection_reason": "*Missing*\nreference"}); err != nil {
		t.Fatal(err)
	}
	f.mockAudio(voiceNote)
	aitest.FakeTranscriptions(c).Respond("Why was my proof rejected?").PreventStray()
	requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Rejected", "＊Missing＊ reference")
	c.Travel(5 * time.Minute)
	requireWhatsAppText(t, f.send(t, "Why was it rejected?"), "Which proof")
	requireWhatsAppText(t, f.send(t, "UNLINK"), "disconnected")
	if f.send(t, id) != "" || f.send(t, "PROOFS") != "" {
		t.Fatal("unlinked lookup returned data")
	}
	c.AssertDatabaseMissing("whatsapp_messages", db.Values{"body": id}).AssertDatabaseMissing("whatsapp_messages", db.Values{"body": "PROOFS"})
	f.ai.AssertNothingPrompted()
}
