package feature_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/agents"
	"app/enums"
	"app/models"
)

const proofBytes = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n"

func (f assistantFixture) receiptMedia(t *testing.T, kind, mime, caption, digest string) string {
	t.Helper()
	return f.incoming(t, waPhone, "456", map[string]any{
		"id": nextSeq("attachment"), "from": waPhone, "timestamp": strconv.FormatInt(f.client.Now().Unix(), 10), "type": kind,
		kind: map[string]any{"caption": caption, "id": "987", "mime_type": mime, "sha256": digest, "filename": "sensitive-name.pdf"},
	})
}

func (f assistantFixture) mockReceipt(metadata map[string]any, data httpclienttest.Answer) {
	f.api.Respond("graph.test/*/987?phone_number_id=456", httpclienttest.JSON(metadata)).
		Respond("lookaside.fbsbx.com/receipt", data).PreventStrayRequests()
}

func receiptMetadata() map[string]any {
	return map[string]any{"url": "https://lookaside.fbsbx.com/receipt", "id": "987", "mime_type": "application/pdf", "file_size": len(proofBytes), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(proofBytes)))}
}

func TestWhatsAppTransactionProofIsPrivateAndRequiresIndependentApproval(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	ctx := c.Context()
	c.TravelTo(time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC))
	cat := createCategory(t, c, f.family, "Monthly", 4000)
	if err := model.Update(ctx, f.member, db.Values{"family_category_id": cat.ID}); err != nil {
		t.Fatal(err)
	}
	createContribution(t, c, f.family, f.user, 2026, 3, 4000)
	f.connect(t)
	f.mockReceipt(receiptMetadata(), httpclienttest.Status(200).WithBody([]byte(proofBytes)))
	sum := sha256.Sum256([]byte(proofBytes))
	digest := base64.StdEncoding.EncodeToString(sum[:])
	preview := f.receiptMedia(t, "document", "application/pdf", "PROOF 4000 2026-03-28", digest)
	requireWhatsAppText(t, preview, "Your contribution proof", "NGN 4,000.00", "28 Mar 2026", "officers")
	f.api.AssertSentCount(2)
	c.AssertDatabaseCount("payment_proofs", 0)
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "submitted", "Awaiting officer review", "/f/first-family/payment-proofs")
	f.api.AssertSentCount(5)
	for _, record := range f.api.Recorded()[2:4] {
		if record.Request.Method != "GET" || !record.Request.HasHeader("Authorization", "Bearer test-only") {
			t.Fatal("expected authenticated media download")
		}
	}
	row, err := model.Query[models.PaymentProof]().First(ctx)
	if err != nil || !row.Ready || row.Status != enums.PaymentProofStatusPending || row.SubmittedBy != f.user.ID || row.FamilyMembershipID != f.member.ID || row.Filename != "receipt.pdf" || row.Amount != 4000 {
		t.Fatal("wrong proof", err)
	}
	data, err := storage.Use("local").Get(ctx, row.Path)
	if err != nil || string(data) != proofBytes {
		t.Fatal("private receipt was not stored", err)
	}
	c.AssertDatabaseCount("payment_batches", 0)
	id := fmt.Sprint(row.ID)
	requireWhatsAppText(t, f.send(t, "PROOFS"), "Proof #"+id, "Pending Review", "NGN 4,000.00", "28 Mar 2026")
	requireWhatsAppText(t, f.send(t, "APPROVE PROOF "+id), "Access restricted")
	officer := f.secondOfficer(t)
	requireWhatsAppText(t, officer.secondSend(t, "PROOF #"+id), "Proof unavailable")
	requireWhatsAppText(t, officer.secondSend(t, "PENDING"), "Payment proofs", f.user.Name, "4,000.00", "APPROVE PROOF "+id)
	approve := officer.secondSend(t, "APPROVE PROOF "+id)
	path := "/f/first-family/payment-proofs/" + id + "/download"
	requireWhatsAppText(t, approve, "Approve proof #"+id, "March 2026", path)
	c.ActingAs(&officer.user).Get(path).AssertOK()
	stranger, _ := createUser(t, c, userOpts{family: &f.family})
	c.ActingAs(&stranger).Get(path).AssertForbidden()
	c.AssertDatabaseCount("payment_batches", 0)
	requireWhatsAppText(t, officer.secondSend(t, confirmAction(t, approve)), "approved", "Receipt #")
	receipts := 0
	for _, call := range f.api.Recorded() {
		if call.Request.Method != "POST" {
			continue
		}
		out := call.Request.Data()
		if out["type"] == "template" {
			receipts++
			if out["to"] != waPhone || out["template"].(map[string]any)["name"] != "payment_receipt" {
				t.Fatal("receipt went to the wrong member")
			}
		}
	}
	if receipts != 1 {
		t.Fatalf("expected one receipt, got %d", receipts)
	}
	c.AssertDatabaseCount("payment_batches", 1).AssertDatabaseHas("payment_proofs", db.Values{"id": row.ID, "status": "approved", "reviewed_by": officer.user.ID})
	requireWhatsAppText(t, f.send(t, "Was my proof approved?"), "Proof #"+id, "Approved", "PAYMENTS")
	requireWhatsAppText(t, officer.secondSend(t, "PENDING"), "Nothing pending")
	requireWhatsAppText(t, officer.secondSend(t, "APPROVE PROOF "+id), "isn’t available")
	again := f.receiptMedia(t, "document", "application/pdf", "PROOF 4000", digest)
	requireWhatsAppText(t, f.send(t, confirmAction(t, again)), "already submitted")
	c.AssertDatabaseCount("payment_proofs", 1)
	for path, err := range storage.Use("local").AllFiles(ctx, "payment-proofs") {
		if err != nil || path != row.Path {
			t.Fatal("extra receipt file", err)
		}
	}
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTransactionProofInTwoMessagesAndRejection(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	f.mockReceipt(receiptMetadata(), httpclienttest.Status(200).WithBody([]byte(proofBytes)))
	f.ai.Respond(aitest.Structured(agents.WhatsAppQuestion{Intent: "submit_proof", Amount: "8,000"}))
	requireWhatsAppText(t, f.send(t, "I just transferred ₦8,000"), "Send the receipt")
	preview := f.receiptMedia(t, "document", "application/pdf", "", "")
	requireWhatsAppText(t, preview, "8,000.00", "Share the attached receipt")
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "submitted")
	row, err := model.Query[models.PaymentProof]().First(f.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(row.ID)
	requireWhatsAppText(t, f.send(t, "PENDING"), "Nothing pending")
	requireWhatsAppText(t, f.send(t, "APPROVE PROOF "+id), "isn’t available")
	officer := f.secondOfficer(t)
	reject := officer.secondSend(t, "REJECT PROOF "+id+" Missing reference")
	requireWhatsAppText(t, reject, "Reject proof", "Missing reference")
	requireWhatsAppText(t, f.send(t, "PROOF #"+id), "Pending Review", "Awaiting officer review")
	requireWhatsAppText(t, officer.secondSend(t, confirmAction(t, reject)), "rejected")
	requireWhatsAppText(t, f.send(t, "Why was it rejected?"), "Proof #"+id, "Rejected", "Missing reference", "No payment was recorded")
	requireWhatsAppText(t, f.send(t, "Why was my proof rejected?"), "Proof #"+id, "Missing reference")
	f.client.AssertDatabaseCount("payment_batches", 0).AssertDatabaseHas("payment_proofs", db.Values{"id": row.ID, "status": "rejected", "rejection_reason": "Missing reference"})
	f.ai.AssertPromptedCount(1)
}

func TestWhatsAppTransactionProofRejectsUnsafeOrMismatchedMedia(t *testing.T) {
	for _, scenario := range []string{"wrong ID", "wrong digest", "wrong file", "wrong MIME", "size", "unknown host", "redirect", "wrong webhook digest"} {
		t.Run(scenario, func(t *testing.T) {
			f := newAssistantFixture(t)
			f.connect(t)
			info := receiptMetadata()
			data := httpclienttest.Status(200).WithBody([]byte(proofBytes))
			digest := ""
			switch scenario {
			case "wrong ID":
				info["id"] = "999"
			case "wrong digest":
				info["sha256"] = "incorrect"
			case "wrong file":
				data = httpclienttest.Status(200).WithBody([]byte("<html>"))
			case "wrong MIME":
				info["mime_type"] = "image/png"
			case "size":
				info["file_size"] = 10<<20 + 1
			case "unknown host":
				info["url"] = "https://files.invalid/receipt"
			case "redirect":
				data = httpclienttest.Status(302).WithHeader("Location", "https://files.invalid/redirect")
			case "wrong webhook digest":
				digest = "incorrect"
			}
			f.mockReceipt(info, data)
			cmd := confirmAction(t, f.receiptMedia(t, "document", "application/pdf", "PROOF 4000", digest))
			requireWhatsAppText(t, f.send(t, cmd), "Receipt not submitted")
			f.client.AssertDatabaseCount("payment_proofs", 0)
		})
	}
}

func TestWhatsAppTransactionAttachmentsCannotConfirmOrChangeTheLink(t *testing.T) {
	f := newAssistantFixture(t)
	f.treasurer(t)
	f.transactions(t, "enable")
	cmd := confirmAction(t, f.send(t, "EXPENSE 500 Travel"))
	for _, caption := range []string{cmd, "UNLINK", "EXPENSE 500 Travel"} {
		requireWhatsAppText(t, f.receiptMedia(t, "image", "image/png", caption, ""), "Check the details")
	}
	requireWhatsAppText(t, f.receiptMedia(t, "document", "image/svg+xml", "PROOF 100", ""), "Attach your payment proof")
	f.client.AssertDatabaseCount("expenses", 0).AssertDatabaseCount("whatsapp_assistant_links", 1)
	f.api.AssertSentCount(6)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppTransactionReceiptPhotos(t *testing.T) {
	for _, mime := range []string{"image/jpeg", "image/png"} {
		t.Run(mime, func(t *testing.T) {
			f := newAssistantFixture(t)
			f.connect(t)
			var b bytes.Buffer
			picture := image.NewGray(image.Rect(0, 0, 4, 4))
			if mime == "image/jpeg" {
				if err := jpeg.Encode(&b, picture, nil); err != nil {
					t.Fatal(err)
				}
			} else if err := png.Encode(&b, picture); err != nil {
				t.Fatal(err)
			}
			meta := receiptMetadata()
			meta["mime_type"], meta["sha256"], meta["file_size"] = mime, fmt.Sprintf("%x", sha256.Sum256(b.Bytes())), b.Len()
			f.mockReceipt(meta, httpclienttest.Status(200).WithBody(b.Bytes()))
			preview := f.receiptMedia(t, "image", mime, "PROOF 3000 CASH", "")
			requireWhatsAppText(t, preview, "Cash", "Share the attached receipt")
			requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "submitted")
			f.client.AssertDatabaseHas("payment_proofs", db.Values{"mime_type": mime, "size": b.Len(), "status": "pending", "submitted_by": f.user.ID, "method": "cash"})
			f.ai.AssertNothingPrompted()
		})
	}
}
