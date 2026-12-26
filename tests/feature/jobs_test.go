package feature_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/enums"
	"app/features"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/paystack"
	"app/services"
	"app/whatsapp"
)

func TestGenerateScheduledReportJobPopulatesDataViaBuildReportData(t *testing.T) {
	client, fakePDF := newClientWithFakePDF(t)
	ctx := client.Context()
	emails := mailtest.New(client)

	if jobs.BuildReportData == nil {
		t.Fatal("expected bootstrap.Options to wire jobs.BuildReportData")
	}

	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Schedule Family", planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Schedule Admin", role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{name: "Adaeze Report", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 15000)

	periodStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	periodEnd := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	// PDF scheduled report.
	pdfSchedule := models.ReportSchedule{
		FamilyID:   fam.ID,
		CreatedBy:  &admin.ID,
		Name:       "Monthly PDF Register",
		ReportType: enums.ReportTypeContributionRegister,
		Format:     enums.ReportFormatPdf,
		Filters:    db.JSON[map[string]any]{V: map[string]any{}},
		Channels:   db.JSON[[]string]{V: []string{"email"}},
		Recipients: db.JSON[[]string]{V: []string{"audit@familyfund.test"}},
		Frequency:  enums.ReportScheduleFrequencyMonthly,
		Timezone:   "UTC",
		NextRunAt:  now,
		IsActive:   true,
	}
	if err := model.Create(ctx, &pdfSchedule); err != nil {
		t.Fatalf("create pdf schedule: %v", err)
	}

	client.Attempt(jobs.GenerateScheduledReport{
		ScheduleID:  pdfSchedule.ID,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
	}).AssertSucceeded()

	reqs := fakePDF.Requests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 fake PDF render request, got %d", len(reqs))
	}
	if !strings.Contains(reqs[0].HTML, "Adaeze Report") || !strings.Contains(reqs[0].HTML, "15000") {
		t.Errorf("expected rendered PDF HTML to contain report row data, got snippet: %.500s", reqs[0].HTML)
	}

	client.AssertDatabaseHas("report_deliveries", db.Values{
		"report_schedule_id": pdfSchedule.ID,
		"recipient":          "audit@familyfund.test",
		"status":             string(enums.ReportDeliveryStatusSent),
	})
	emails.AssertSent(func(m mails.ScheduledReportMail, e *mail.Email) bool {
		return m.FamilyName == fam.Name && strings.Contains(e.Subject, fam.Name)
	})

	// CSV scheduled report verifies persisted CSV artifact contains non-empty columns and data rows.
	csvSchedule := models.ReportSchedule{
		FamilyID:   fam.ID,
		CreatedBy:  &admin.ID,
		Name:       "Monthly CSV Register",
		ReportType: enums.ReportTypeContributionRegister,
		Format:     enums.ReportFormatCsv,
		Filters:    db.JSON[map[string]any]{V: map[string]any{}},
		Channels:   db.JSON[[]string]{V: []string{"email"}},
		Recipients: db.JSON[[]string]{V: []string{"csv@familyfund.test"}},
		Frequency:  enums.ReportScheduleFrequencyMonthly,
		Timezone:   "UTC",
		NextRunAt:  now,
		IsActive:   true,
	}
	if err := model.Create(ctx, &csvSchedule); err != nil {
		t.Fatalf("create csv schedule: %v", err)
	}

	client.Attempt(jobs.GenerateScheduledReport{
		ScheduleID:  csvSchedule.ID,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
	}).AssertSucceeded()

	csvDelivery, err := model.Query[models.ReportDelivery]().
		WhereEq("report_schedule_id", csvSchedule.ID).
		First(ctx)
	if err != nil {
		t.Fatalf("find csv delivery: %v", err)
	}
	if csvDelivery.ReportArtifactID == nil {
		t.Fatal("expected csv delivery to reference a report artifact")
	}
	artifact, err := model.Find[models.ReportArtifact](ctx, *csvDelivery.ReportArtifactID)
	if err != nil {
		t.Fatalf("find csv artifact: %v", err)
	}
	csvBytes, err := storage.Use(artifact.Disk).Get(ctx, artifact.Path)
	if err != nil {
		t.Fatalf("read csv artifact: %v", err)
	}
	csvText := string(csvBytes)
	if !strings.Contains(csvText, "Member") || !strings.Contains(csvText, "Adaeze Report") || !strings.Contains(csvText, "15000") {
		t.Errorf("expected CSV artifact to contain headers and row data, got: %q", csvText)
	}
}

func TestSendPaymentReceiptJobLoadsLowercaseRelationsAndDelivers(t *testing.T) {
	client, fakePDF := newClientWithFakePDF(t)
	ctx := client.Context()
	emails := mailtest.New(client)

	var waHits atomic.Int32
	waServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		waHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.receipt.test123"}]}`))
	}))
	defer waServer.Close()

	services.From(ctx).WhatsApp = whatsapp.NewClient(whatsapp.Config{
		BaseURL:       waServer.URL,
		APIVersion:    "v25.0",
		PhoneNumberID: "123456",
		AccessToken:   "wa-test-token",
		PaymentReceipt: whatsapp.TemplateConfig{
			Name:     "payment_receipt",
			Language: "en",
		},
	})

	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Receipt Family", planID: &plan.ID})
	phone := "+2348012345678"
	member, membership := createUser(t, client, userOpts{name: "Kola Receipt", role: enums.RoleMember, family: &fam})
	if err := model.Update(ctx, &member, db.Values{"whatsapp_phone": phone}); err != nil {
		t.Fatalf("set whatsapp_phone: %v", err)
	}

	now := time.Now().UTC()
	contrib := createContribution(t, client, fam, member, now.Year(), int(now.Month()), 9000)
	batch := models.PaymentBatch{
		FamilyID:           fam.ID,
		FamilyMembershipID: &membership.ID,
		MemberName:         member.Name,
		TotalAmount:        9000,
		PaidAt:             date.Of(now),
		Method:             enums.PaymentMethodBankTransfer,
		Source:             enums.PaymentSourceManual,
		ReceiptNumber:      42,
		IdempotencyKey:     nextSeq("receipt-batch"),
	}
	if err := model.Create(ctx, &batch); err != nil {
		t.Fatalf("create payment batch: %v", err)
	}
	payment := models.Payment{
		ContributionID: contrib.ID,
		PaymentBatchID: &batch.ID,
		Amount:         9000,
		PaidAt:         date.Of(now),
	}
	if err := model.Create(ctx, &payment); err != nil {
		t.Fatalf("create payment: %v", err)
	}

	// Mail channel: succeeds only if lowercase "family" and "membership" relations load cleanly.
	client.Attempt(jobs.SendPaymentReceipt{
		PaymentBatchID: batch.ID,
		Channel:        "mail",
	}).AssertSucceeded()

	if len(fakePDF.Requests()) != 1 {
		t.Fatalf("expected 1 receipt PDF render, got %d", len(fakePDF.Requests()))
	}
	emails.AssertSent(func(m mails.PaymentReceiptMail, e *mail.Email) bool {
		return m.Batch.ID == batch.ID && m.FamilyName == fam.Name && len(e.Attachments) == 1
	})
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id": batch.ID,
		"channel":          "mail",
		"status":           "accepted",
	})

	// WhatsApp channel.
	client.Attempt(jobs.SendPaymentReceipt{
		PaymentBatchID: batch.ID,
		Channel:        "whatsapp",
	}).AssertSucceeded()

	if waHits.Load() != 1 {
		t.Fatalf("expected 1 WhatsApp API request, got %d", waHits.Load())
	}
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{
		"payment_batch_id":    batch.ID,
		"channel":             "whatsapp",
		"status":              "accepted",
		"provider_message_id": "wamid.receipt.test123",
	})
}

func TestProcessAutopayChargeRespectsPerUserFlag(t *testing.T) {
	client := testsNewWithEnv(t, map[string]string{
		"FEATURE_STORE": "database",
	})
	ctx := client.Context()

	var chargeCalls atomic.Int32
	var capturedAuthCode string
	psServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/transaction/charge_authorization" {
			chargeCalls.Add(1)
			var body map[string]any
			_ = json.UnmarshalRead(r.Body, &body)
			if code, ok := body["authorization_code"].(string); ok {
				capturedAuthCode = code
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"status":"success"}}`))
	}))
	defer psServer.Close()

	services.From(ctx).Paystack = paystack.NewClient(paystack.Config{
		BaseURL:   psServer.URL,
		PublicKey: "pk_test_123",
		SecretKey: "sk_test_123",
	})

	plan := createGrowthPlan(t, client)
	fam := createFamily(t, client, familyOpts{name: "Autopay Family", planID: &plan.ID})
	if err := model.Update(ctx, &fam, db.Values{
		"bank_name":                "Test Bank",
		"account_name":             "Autopay Family",
		"account_number":           "0123456789",
		"bank_code":                "058",
		"paystack_subaccount_code": "ACCT_test123",
	}); err != nil {
		t.Fatalf("update family bank details: %v", err)
	}

	user, membership := createUser(t, client, userOpts{name: "Autopay Member", role: enums.RoleMember, family: &fam})
	otherUser, _ := createUser(t, client, userOpts{name: "Other Member", role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	createContribution(t, client, fam, user, now.Year(), int(now.Month()), 10000)

	authRec := models.PaystackAuthorization{
		FamilyID:                   fam.ID,
		FamilyMembershipID:         membership.ID,
		UserID:                     user.ID,
		AuthorizationCodeEncrypted: crypt.NewEncrypted("AUTH_reusable_secret"),
		AuthorizationEmail:         user.Email,
		Channel:                    "card",
		Reusable:                   true,
	}
	if err := model.Create(ctx, &authRec); err != nil {
		t.Fatalf("create authorization: %v", err)
	}

	mandate := models.AutopayMandate{
		FamilyID:                fam.ID,
		FamilyMembershipID:      membership.ID,
		UserID:                  user.ID,
		PaystackAuthorizationID: authRec.ID,
		Status:                  enums.AutopayStatusActive,
		AmountPolicy:            enums.AutopayAmountPolicyMonthlyDue,
		MaxChargeAmount:         50000,
		ChargeDayOfMonth:        max(1, min(28, now.Day())),
		ConsentVersion:          "v1",
		ConsentedAt:             now,
	}
	if err := model.Create(ctx, &mandate); err != nil {
		t.Fatalf("create mandate: %v", err)
	}

	// Global OFF + user override OFF -> job exits cleanly without calling Paystack.
	if err := features.DeactivateForEveryone(ctx, features.PaystackAutopay); err != nil {
		t.Fatalf("deactivate autopay flag: %v", err)
	}
	client.Attempt(jobs.ProcessAutopayCharge{
		FamilyID:         fam.ID,
		AutopayMandateID: mandate.ID,
	}).AssertSucceeded()
	if chargeCalls.Load() != 0 {
		t.Fatalf("expected 0 Paystack charges when flag is inactive, got %d", chargeCalls.Load())
	}
	client.AssertDatabaseCount("autopay_attempts", 0)

	// Enable ONLY for this user (global remains OFF, otherUser remains OFF).
	if err := features.ActivateForUser(ctx, &user, features.PaystackAutopay); err != nil {
		t.Fatalf("activate autopay for user: %v", err)
	}
	if otherActive, err := features.IsActiveForUser(ctx, &otherUser, features.PaystackAutopay); err != nil || otherActive {
		t.Fatalf("expected otherUser autopay flag to remain inactive, got active=%v err=%v", otherActive, err)
	}

	client.Attempt(jobs.ProcessAutopayCharge{
		FamilyID:         fam.ID,
		AutopayMandateID: mandate.ID,
	}).AssertSucceeded()
	if chargeCalls.Load() != 1 {
		t.Fatalf("expected 1 Paystack charge after per-user activation, got %d", chargeCalls.Load())
	}
	if capturedAuthCode != "AUTH_reusable_secret" {
		t.Errorf("expected decrypted authorization_code AUTH_reusable_secret, got %q", capturedAuthCode)
	}
	client.AssertDatabaseHas("autopay_attempts", db.Values{
		"autopay_mandate_id": mandate.ID,
		"provider_status":    "success",
	})
	client.AssertDatabaseHas("paystack_transactions", db.Values{
		"user_id":   user.ID,
		"family_id": fam.ID,
		"type":      string(enums.TransactionTypeAutopay),
	})
}
