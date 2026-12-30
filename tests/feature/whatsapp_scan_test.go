package feature_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"
	"go.laravel.com/storage"

	"app/enums"
	"app/models"
)

const scanText = "Transfer successful\nAmount: NGN 3,500.00\nFee: NGN 25.00\nDate: 28 March 2026\nReference: 95724387189\n"

func receiptTSV(text string) string {
	var out strings.Builder
	for i, line := range strings.Split(text, "\n") {
		fmt.Fprintf(&out, "4\t1\t1\t1\t%d\t0\t0\t0\t0\t0\t-1\t\n", i+1)
		for word, value := range strings.Fields(line) {
			fmt.Fprintf(&out, "5\t1\t1\t1\t%d\t%d\t0\t0\t0\t0\t96.4\t%s\n", i+1, word+1, value)
		}
	}
	return out.String()
}

func scanImage(t *testing.T, mime string) []byte {
	t.Helper()
	var b bytes.Buffer
	picture := image.NewGray(image.Rect(0, 0, 300, 400))
	if mime == "image/jpeg" {
		if err := jpeg.Encode(&b, picture, nil); err != nil {
			t.Fatal(err)
		}
	} else if err := png.Encode(&b, picture); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (f assistantFixture) scanPhoto(t *testing.T, mime string, data []byte) string {
	t.Helper()
	meta := receiptMetadata()
	meta["mime_type"], meta["sha256"], meta["file_size"] = mime, fmt.Sprintf("%x", sha256.Sum256(data)), len(data)
	f.mockReceipt(meta, httpclienttest.Status(200).WithBody(data))
	return f.receiptMedia(t, "image", mime, "SCAN", "")
}

func scanPermission(t *testing.T, prompt string) string {
	t.Helper()
	action := regexp.MustCompile("READ SC-[A-Z2-7]{8}").FindString(prompt)
	if action == "" || strings.Contains(prompt, "CONFIRM TX-") {
		t.Fatal("expected a dedicated scan request", prompt)
	}
	return action
}

func TestWhatsAppScanRequiresSeparateConsentAndProofConfirmation(t *testing.T) {
	for _, mime := range []string{"image/png", "image/jpeg"} {
		t.Run(mime, func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			c.TravelTo(time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC))
			f.connect(t)
			scanner := processtest.New(c).Respond("tesseract *", processtest.Result{Output: receiptTSV(scanText)}).PreventStrayProcesses()
			photo := scanImage(t, mime)
			prompt := f.scanPhoto(t, mime, photo)
			requireWhatsAppText(t, prompt, "Read this receipt", "FamilyFund", "CANCEL")
			read := scanPermission(t, prompt)
			scanner.AssertNothingRan()
			f.api.AssertSentCount(2)
			requireWhatsAppText(t, f.send(t, "CONFIRM "+strings.TrimPrefix(read, "READ ")), "Check the details")
			f.api.AssertSentCount(3)
			preview := f.send(t, read)
			requireWhatsAppText(t, preview, "Your contribution proof", "NGN 3,500.00", "28 Mar 2026", "Bank Transfer", "Check the scanned", "officers")
			if strings.Contains(preview, "95724387189") || strings.Contains(preview, "25.00") {
				t.Fatal("unexpected receipt details")
			}
			cmd := confirmAction(t, preview)
			scanner.AssertRanWhere(func(cmd *process.Command) bool {
				return cmd.Program == "tesseract" && !cmd.InheritEnv && strings.HasPrefix(cmd.Input, "P5\n") && cmd.Timeout > 0 && cmd.Timeout <= 15*time.Second
			})
			c.AssertDatabaseCount("payment_proofs", 0).AssertDatabaseCount("payment_batches", 0)
			for range storage.Use("local").AllFiles(c.Context(), "payment-proofs") {
				t.Fatal("saved before confirmation")
			}
			requireWhatsAppText(t, f.send(t, read), "No matching scan")
			requireWhatsAppText(t, f.send(t, cmd), "submitted", "Awaiting officer review")
			requireWhatsAppText(t, f.send(t, cmd), "No matching confirmation")
			scanner.AssertRanTimes("tesseract stdin stdout -l eng --psm 6 tsv", 1)
			c.AssertDatabaseCount("payment_proofs", 1).AssertDatabaseCount("payment_batches", 0)
			row, err := model.Query[models.PaymentProof]().First(c.Context())
			if err != nil || row.Amount != 3500 || row.PaidAt.String() != "2026-03-28" || row.Method != "bank_transfer" || row.Status != "pending" || row.SubmittedBy != f.user.ID || row.FamilyMembershipID != f.member.ID || row.FamilyID != f.family.ID || row.Reference != nil || row.Notes != nil {
				t.Fatal("incorrect proof", err)
			}
			data, err := storage.Use("local").Get(c.Context(), row.Path)
			if err != nil || !bytes.Equal(data, photo) {
				t.Fatal("wrong proof file", err)
			}
			c.AssertDatabaseMissing("whatsapp_messages", db.Values{"type": "image"})
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppScanWillNotReadOtherExpiredOrUnrequestedFiles(t *testing.T) {
	for _, scenario := range []string{"wrong code", "caption", "voice", "cancel", "expired", "replaced", "family switch", "unlinked", "PDF", "uncaptioned"} {
		t.Run(scenario, func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			f.connect(t)
			scanner := processtest.New(c).PreventStrayProcesses()
			if scenario == "PDF" {
				requireWhatsAppText(t, f.receiptMedia(t, "document", "application/pdf", "SCAN", ""), "For PDFs", "PROOF 4000")
			} else if scenario == "uncaptioned" {
				requireWhatsAppText(t, f.receiptMedia(t, "image", "image/png", "", ""), "Attach your payment proof")
			} else {
				read := scanPermission(t, f.receiptMedia(t, "image", "image/png", "SCAN", ""))
				switch scenario {
				case "wrong code":
					if read == "READ SC-AAAAAAAA" {
						read = "READ SC-BBBBBBBB"
					} else {
						read = "READ SC-AAAAAAAA"
					}
				case "caption":
					requireWhatsAppText(t, f.receiptMedia(t, "image", "image/png", read, ""), "Check the details")
					read = ""
				case "voice":
					f.mockAudio(voiceNote)
					aitest.FakeTranscriptions(c).Respond(read).PreventStray()
					requireWhatsAppText(t, f.incoming(t, waPhone, "456", f.note()), "Please type that action")
					read = ""
				case "cancel":
					requireWhatsAppText(t, f.send(t, "CANCEL"), "Draft cleared")
				case "expired":
					c.Travel(10 * time.Minute)
				case "replaced":
					requireWhatsAppText(t, f.receiptMedia(t, "image", "image/png", "PROOF 200", ""), "Your contribution proof")
				case "family switch":
					other := createFamily(t, c, familyOpts{name: "Next Family", slug: "next", planID: f.family.PlatformPlanID})
					addMembership(t, c, &other, &f.user, enums.RoleMember, nil)
					requireWhatsAppText(t, f.send(t, "SWITCH next"), "Family switched")
				case "unlinked":
					requireWhatsAppText(t, f.send(t, "UNLINK"), "disconnected")
					if got := f.send(t, read); got != "" {
						t.Fatal(got)
					}
					c.AssertDatabaseMissing("whatsapp_messages", db.Values{"body": read})
					read = ""
				}
				if read != "" {
					requireWhatsAppText(t, f.send(t, read), "No matching scan")
				}
			}
			for _, call := range f.api.Recorded() {
				if call.Request.Method == "GET" && strings.Contains(call.Request.URL, "/987?") {
					t.Fatal("receipt requested without current permission")
				}
			}
			scanner.AssertNothingRan()
			c.AssertDatabaseCount("payment_proofs", 0).AssertDatabaseCount("payment_batches", 0)
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppScanRejectsUncertainAmountsAndDates(t *testing.T) {
	for name, result := range map[string]processtest.Result{
		"misread naira sign": {Output: receiptTSV(strings.Replace(scanText, "NGN 3,500.00", "83,500.00", 1))},
		"transfer fee":       {Output: receiptTSV(strings.Replace(scanText, "Transfer successful", "Transfer fee\nStatus successful", 1))},
		"future date":        {Output: receiptTSV(strings.Replace(scanText, "28 March 2026", "28 March 2027", 1))},
		"fee alone":          {Output: receiptTSV("Successful transfer\nFee\nNGN 20.00\nDate 2026-03-28")},
		"balance alone":      {Output: receiptTSV("Successful transfer\nAvailable balance NGN 1,000.00\nDate 2026-03-28")},
		"uncertain digit":    {Output: strings.Replace(receiptTSV(scanText), "96.4\t3,500.00", "45.3\t3,500.00", 1)},
		"not a transfer":     {Output: receiptTSV(strings.Replace(scanText, "Transfer successful", "Status: Successful", 1))},
		"pending":            {Output: receiptTSV(scanText + "Status: Pending\n")},
		"failed":             {Output: receiptTSV(strings.Replace(scanText, "successful", "failed", 1))},
		"fractional":         {Output: receiptTSV(strings.Replace(scanText, "3,500.00", "3,500.17", 1))},
		"wrong currency":     {Output: receiptTSV(strings.Replace(scanText, "NGN", "USD", 1))},
		"ambiguous amounts":  {Output: receiptTSV(scanText + "Amount NGN 2,500\n")},
		"two dates":          {Output: receiptTSV(scanText + "Date 28 April 2026\n")},
		"ambiguous date":     {Output: receiptTSV(strings.Replace(scanText, "28 March 2026", "03/04/2026", 1))},
		"impossible date":    {Output: receiptTSV(strings.Replace(scanText, "28 March 2026", "31 February 2026", 1))},
		"unavailable":        {ExitCode: 1, ErrorOutput: "private provider diagnostics"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAssistantFixture(t)
			c := f.client
			c.TravelTo(time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC))
			f.connect(t)
			processtest.New(c).Respond("tesseract *", result).PreventStrayProcesses()
			read := scanPermission(t, f.scanPhoto(t, "image/png", scanImage(t, "image/png")))
			body := f.send(t, read)
			requireWhatsAppText(t, body, "Please enter the details", "PROOF 4000")
			if strings.Contains(body, "TX-") || strings.Contains(body, "diagnostics") {
				t.Fatal("unsafe fallback")
			}
			c.AssertDatabaseCount("payment_proofs", 0).AssertDatabaseHas("whatsapp_assistant_links", db.Values{"pending_transaction": nil})
			f.ai.AssertNothingPrompted()
		})
	}
}

func TestWhatsAppScanRetryDoesNotReadTheReceiptAgain(t *testing.T) {
	sent := func(id string) httpclienttest.Answer {
		return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": id}}})
	}
	f := newAssistantFixture(t, sent("linked"), sent("asked"), httpclienttest.Status(503))
	c := f.client
	c.TravelTo(time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC))
	f.connect(t)
	scanner := processtest.New(c).Respond("tesseract *", processtest.Result{Output: receiptTSV(scanText)}).PreventStrayProcesses()
	read := scanPermission(t, f.scanPhoto(t, "image/png", scanImage(t, "image/png")))
	job := f.queuedMessage(t, read)
	if err := job.Handle(c.Context()); err == nil {
		t.Fatal("expected private reply failure")
	}
	for range 2 {
		if err := job.Handle(c.Context()); err != nil {
			t.Fatal(err)
		}
	}
	scanner.AssertRanTimes("tesseract stdin stdout -l eng --psm 6 tsv", 1)
	f.api.AssertSentCount(6)
	calls := f.api.Recorded()
	if confirmAction(t, fmt.Sprint(calls[4].Request.Data())) != confirmAction(t, fmt.Sprint(calls[5].Request.Data())) {
		t.Fatal("confirmation changed on retry")
	}
	c.AssertDatabaseCount("payment_proofs", 0)
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppScanRequiresTheSameImageAtSubmission(t *testing.T) {
	f := newAssistantFixture(t)
	c := f.client
	c.TravelTo(time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC))
	f.connect(t)
	processtest.New(c).Respond("tesseract *", processtest.Result{Output: receiptTSV("Bank transfer\nStatus: Successful\nTransaction Amount:\n₦3,500\nPayment Date:\n2026-03-28 11:23")}).PreventStrayProcesses()
	a := scanImage(t, "image/png")
	b := append(bytes.Clone(a), 1)
	metadata := func(data []byte) httpclienttest.Answer {
		meta := receiptMetadata()
		meta["mime_type"], meta["sha256"], meta["file_size"] = "image/png", fmt.Sprintf("%x", sha256.Sum256(data)), len(data)
		return httpclienttest.JSON(meta)
	}
	f.api.Respond("graph.test/*/987?phone_number_id=456", httpclienttest.NewSequence(metadata(a), metadata(b))).
		Respond("lookaside.fbsbx.com/receipt", httpclienttest.NewSequence(httpclienttest.Status(200).WithBody(a), httpclienttest.Status(200).WithBody(b))).PreventStrayRequests()
	read := scanPermission(t, f.receiptMedia(t, "image", "image/png", "SCAN", ""))
	preview := f.send(t, read)
	requireWhatsAppText(t, preview, "NGN 3,500.00", "28 Mar 2026")
	requireWhatsAppText(t, f.send(t, confirmAction(t, preview)), "Receipt not submitted")
	c.AssertDatabaseCount("payment_proofs", 0).AssertDatabaseCount("payment_batches", 0)
	for range storage.Use("local").AllFiles(c.Context(), "payment-proofs") {
		t.Fatal("changed receipt was stored")
	}
	f.ai.AssertNothingPrompted()
}

func TestWhatsAppScanRejectsOversizedOrDamagedImagesBeforeProcessing(t *testing.T) {
	var wide bytes.Buffer
	if err := png.Encode(&wide, image.NewGray(image.Rect(0, 0, 6001, 10))); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{wide.Bytes(), wide.Bytes()[:30]} {
		f := newAssistantFixture(t)
		f.connect(t)
		scanner := processtest.New(f.client).PreventStrayProcesses()
		read := scanPermission(t, f.scanPhoto(t, "image/png", data))
		requireWhatsAppText(t, f.send(t, read), "Please enter the details")
		scanner.AssertNothingRan()
		f.client.AssertDatabaseCount("payment_proofs", 0)
		f.ai.AssertNothingPrompted()
	}
}
