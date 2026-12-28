package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/audit"
	"app/enums"
	"app/expenses"
	"app/features"
	"app/jobs"
	"app/models"
	"app/paystack"
	"app/services"
)

func TestContributionsGenerateAndFIFOPaymentReversalAndReceiptPDF(t *testing.T) {
	client, fakePDF := newClientWithFakePDF(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	employed := createCategory(t, client, fam, "Employed", 4000)
	admin, _ := createUser(t, client, userOpts{name: "Admin", role: enums.RoleAdmin, family: &fam, category: &employed})
	member, _ := createUser(t, client, userOpts{name: "Chidi", role: enums.RoleMember, family: &fam, category: &employed})

	// Generate contributions for current month via HTTP endpoint.
	now := time.Now().UTC()
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/contributions").
		Post("/f/"+fam.Slug+"/contributions/generate", url.Values{
			"year":  {strconv.Itoa(now.Year())},
			"month": {strconv.Itoa(int(now.Month()))},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertDatabaseHas("contributions", db.Values{
		"family_id":       fam.ID,
		"user_id":         member.ID,
		"year":            now.Year(),
		"month":           int(now.Month()),
		"expected_amount": 4000,
	})

	// Also seed an older unpaid contribution so FIFO allocates oldest first.
	prev := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC)
	_ = createContribution(t, client, fam, member, prev.Year(), int(prev.Month()), 4000)

	// Step 1: Review a 5,000 payment (should allocate 4,000 to prev month and 1,000 to current month).
	idemKey := uuid.New().String()
	paidAt := now.Format("2006-01-02")
	review := map[string]any{
		"member_id":       member.ID,
		"amount":          5000,
		"paid_at":         paidAt,
		"method":          string(enums.PaymentMethodCash),
		"idempotency_key": idemKey,
	}
	reviewPath := "/f/" + fam.Slug + "/payments/review"
	client.ActingAs(&member).PostJSON(reviewPath, review).AssertForbidden()
	reviewRes := client.ActingAs(&admin).PostJSON(reviewPath, review)
	reviewRes.AssertOK()
	client.AssertDatabaseCount("payment_batches", 0)
	client.AssertDatabaseCount("payments", 0)
	reviewBody := reviewRes.JSON[struct {
		Token       string `json:"token"`
		Allocations []struct {
			Year   int64  `json:"year"`
			Month  int64  `json:"month"`
			Period string `json:"period"`
			Amount int64  `json:"amount"`
		} `json:"allocations"`
	}]()
	if reviewBody.Token == "" {
		t.Fatal("expected non-empty review token")
	}
	if len(reviewBody.Allocations) != 2 {
		t.Fatalf("expected 2 FIFO allocations, got %d (%+v)", len(reviewBody.Allocations), reviewBody.Allocations)
	}
	if reviewBody.Allocations[0].Year != int64(prev.Year()) || reviewBody.Allocations[0].Month != int64(prev.Month()) || reviewBody.Allocations[0].Amount != 4000 {
		t.Errorf("first FIFO allocation = %+v, want %d-%02d amount 4000", reviewBody.Allocations[0], prev.Year(), int(prev.Month()))
	}
	if reviewBody.Allocations[1].Year != int64(now.Year()) || reviewBody.Allocations[1].Month != int64(now.Month()) || reviewBody.Allocations[1].Amount != 1000 {
		t.Errorf("second FIFO allocation = %+v, want %d-%02d amount 1000", reviewBody.Allocations[1], now.Year(), int(now.Month()))
	}

	// Step 2: Store the reviewed payment.
	client.ActingAs(&admin).
		Post("/f/"+fam.Slug+"/payments", url.Values{
			"member_id":       {strconv.FormatInt(member.ID, 10)},
			"amount":          {"5000"},
			"paid_at":         {paidAt},
			"method":          {string(enums.PaymentMethodCash)},
			"idempotency_key": {idemKey},
			"review_token":    {reviewBody.Token},
		}).
		AssertRedirectContains("/f/" + fam.Slug + "/payments?receipt=")

	batch, err := model.Query[models.PaymentBatch]().
		WhereEq("family_id", fam.ID).
		WhereEq("idempotency_key", idemKey).
		First(client.Context())
	if err != nil {
		t.Fatalf("payment batch not created: %v", err)
	}
	if batch.TotalAmount != 5000 {
		t.Errorf("batch.TotalAmount = %d, want 5000", batch.TotalAmount)
	}

	// Step 3: Download Receipt PDF via FakeDriver.
	pdfRes := client.ActingAs(&admin).Get("/f/" + fam.Slug + "/payment-batches/" + strconv.FormatInt(batch.ID, 10) + "/receipt")
	pdfRes.AssertOK()
	if ct := pdfRes.Header.Get("Content-Type"); !strings.Contains(ct, "pdf") {
		t.Errorf("receipt Content-Type = %q, want pdf", ct)
	}
	if len(fakePDF.Requests()) == 0 {
		t.Errorf("expected FakeDriver to record PDF render request")
	}

	// Step 4: Reverse the payment batch and verify append-only invariant!
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/payments").
		Post("/f/"+fam.Slug+"/payment-batches/"+strconv.FormatInt(batch.ID, 10)+"/reverse", url.Values{
			"reason": {"Recorded against wrong member account"},
		}).
		AssertRedirectBackWithoutErrors()

	// Original batch and payment rows MUST still exist (append-only).
	client.AssertModelExists(&batch)
	client.AssertDatabaseCount("payments", 2)
	client.AssertDatabaseHas("financial_reversals", db.Values{
		"family_id":       fam.ID,
		"reversible_type": audit.MorphPaymentBatch,
		"reversible_id":   batch.ID,
	})
}

func TestReceiptRetryQueuesOneDeliveryWithoutChangingThePayment(t *testing.T) {
	client := newDefaultClient(t)
	queued := queuetest.New(client)
	plan := createFamilyPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	member, membership := createUser(t, client, userOpts{family: &family})
	batch := models.PaymentBatch{
		FamilyID:           family.ID,
		FamilyMembershipID: &membership.ID,
		MemberName:         member.Name,
		TotalAmount:        3000,
		PaidAt:             date.Of(client.Now()),
		Method:             enums.PaymentMethodCash,
		Source:             enums.PaymentSourceManual,
		RecordedBy:         &admin.ID,
		ReceiptNumber:      1,
		IdempotencyKey:     uuid.New().String(),
	}
	if err := model.Create(client.Context(), &batch); err != nil {
		t.Fatal(err)
	}
	delivery := models.PaymentReceiptDelivery{PaymentBatchID: batch.ID, Channel: "mail", Status: "failed"}
	if err := model.Create(client.Context(), &delivery); err != nil {
		t.Fatal(err)
	}

	index := "/f/" + family.Slug + "/payments"
	retry := "/f/" + family.Slug + "/payment-receipt-deliveries/" + strconv.FormatInt(delivery.ID, 10) + "/retry"
	client.ActingAs(&member).Post(retry, nil).AssertForbidden()
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](0)
	client.ActingAs(&admin).From(index).Post(retry, nil).AssertRedirectBackWithoutErrors()
	client.ActingAs(&admin).From(index).Post(retry, nil).AssertRedirectBack()
	queued.AssertPushed(func(j queuetest.Job[jobs.SendPaymentReceipt]) bool {
		return j.Job.PaymentBatchID == batch.ID && j.Job.Channel == delivery.Channel
	})
	queued.AssertPushedTimes[jobs.SendPaymentReceipt](1)
	client.AssertDatabaseHas("payment_receipt_deliveries", db.Values{"id": delivery.ID, "status": "queued"})
	client.AssertDatabaseHas("payment_batches", db.Values{"id": batch.ID, "total_amount": batch.TotalAmount})
	client.AssertDatabaseCount("payment_batches", 1)
}

func TestExpensesBudgetsRequestsAndFundAdjustmentsWithReversal(t *testing.T) {
	client := newDefaultClient(t)
	plan := createOrganizationPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{name: "Admin", role: enums.RoleAdmin, family: &fam})
	finSec, _ := createUser(t, client, userOpts{name: "Secretary", role: enums.RoleFinancialSecretary, family: &fam})

	// Create expense category and monthly budget.
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/expense-budgets").
		Post("/f/"+fam.Slug+"/expense-categories", url.Values{"name": {"Utilities"}}).
		AssertRedirectBackWithoutErrors()

	cat, err := model.Query[models.ExpenseCategory]().
		WhereEq("family_id", fam.ID).
		WhereEq("name", "Utilities").
		First(client.Context())
	if err != nil {
		t.Fatalf("expense category missing: %v", err)
	}

	month := time.Now().UTC().Format("2006-01")
	client.ActingAs(&admin).
		Post("/f/"+fam.Slug+"/expense-budgets", url.Values{
			"expense_category_id": {strconv.FormatInt(cat.ID, 10)},
			"month":               {month},
			"amount":              {"25000"},
		}).
		AssertRedirectContains("/f/" + fam.Slug + "/expense-budgets")

	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/expense-budgets").AssertOK().AssertInertia("Expenses/Budgets")

	// Record an expense and reverse it (append-only).
	expKey := uuid.New().String()
	spentAt := time.Now().UTC().Format("2006-01-02")
	client.ActingAs(&admin).
		Post("/f/"+fam.Slug+"/expenses", url.Values{
			"expense_category_id": {strconv.FormatInt(cat.ID, 10)},
			"amount":              {"3500"},
			"description":         {"Generator fuel"},
			"spent_at":            {spentAt},
			"idempotency_key":     {expKey},
		}).
		AssertRedirectContains("/f/" + fam.Slug + "/expenses")

	exp, err := model.Query[models.Expense]().WhereEq("idempotency_key", expKey).First(client.Context())
	if err != nil {
		t.Fatalf("expense not found: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/expenses").
		Post("/f/"+fam.Slug+"/expenses/"+strconv.FormatInt(exp.ID, 10)+"/reverse", url.Values{
			"reason": {"Duplicate fuel voucher"},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertModelExists(&exp)
	client.AssertDatabaseHas("financial_reversals", db.Values{
		"family_id":       fam.ID,
		"reversible_type": audit.MorphExpense,
		"reversible_id":   exp.ID,
	})

	// Submit an expense request and approve it as another officer.
	reqKey := uuid.New().String()
	client.ActingAs(&finSec).
		From("/f/"+fam.Slug+"/expense-requests").
		Post("/f/"+fam.Slug+"/expense-requests", url.Values{
			"expense_category_id": {strconv.FormatInt(cat.ID, 10)},
			"amount":              {"8000"},
			"description":         {"Annual hall deposit"},
			"spent_at":            {spentAt},
			"idempotency_key":     {reqKey},
		}).
		AssertRedirectBackWithoutErrors()

	expReq, err := model.Query[models.ExpenseRequest]().WhereEq("idempotency_key", reqKey).First(client.Context())
	if err != nil {
		t.Fatalf("expense request missing: %v", err)
	}
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/expense-requests").
		Post("/f/"+fam.Slug+"/expense-requests/"+strconv.FormatInt(expReq.ID, 10)+"/decision", url.Values{
			"decision": {"approved"},
		}).
		AssertRedirectBackWithoutErrors()

	// Record a fund adjustment and reverse it.
	adjKey := uuid.New().String()
	client.ActingAs(&admin).
		Post("/f/"+fam.Slug+"/fund-adjustments", url.Values{
			"amount":          {"10000"},
			"description":     {"Opening balance correction"},
			"recorded_at":     {spentAt},
			"idempotency_key": {adjKey},
		}).
		AssertRedirectContains("/f/" + fam.Slug + "/fund-adjustments")

	adj, err := model.Query[models.FundAdjustment]().WhereEq("idempotency_key", adjKey).First(client.Context())
	if err != nil {
		t.Fatalf("fund adjustment missing: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/fund-adjustments").
		Post("/f/"+fam.Slug+"/fund-adjustments/"+strconv.FormatInt(adj.ID, 10)+"/reverse", url.Values{
			"reason": {"Adjusted twice"},
		}).
		AssertRedirectBackWithoutErrors()

	client.AssertModelExists(&adj)
	client.AssertDatabaseHas("financial_reversals", db.Values{
		"family_id":       fam.ID,
		"reversible_type": audit.MorphFundAdjustment,
		"reversible_id":   adj.ID,
	})
}

func TestReconciliationPeriodLockBlocksWrites(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/reconciliation").AssertOK().AssertInertia("Reconciliation/Index")

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/reconciliation").
		Post("/f/"+fam.Slug+"/reconciliation/periods", url.Values{
			"starts_at": {"2026-01-01"},
			"ends_at":   {"2026-01-31"},
		}).
		AssertRedirectBackWithoutErrors()

	period, err := model.Query[models.ReconciliationPeriod]().WhereEq("family_id", fam.ID).First(client.Context())
	if err != nil {
		t.Fatalf("reconciliation period missing: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/reconciliation").
		Post("/f/"+fam.Slug+"/reconciliation/periods/"+strconv.FormatInt(period.ID, 10)+"/close", nil).
		AssertRedirectBackWithoutErrors()

	// Posting a fund adjustment inside the closed period must be rejected.
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/fund-adjustments").
		Post("/f/"+fam.Slug+"/fund-adjustments", url.Values{
			"amount":          {"500"},
			"description":     {"Backdated adjustment"},
			"recorded_at":     {"2026-01-15"},
			"idempotency_key": {uuid.New().String()},
		}).
		AssertRedirectBackWithErrors("recorded_at")
}

func TestReportsMonthlyAnnualAndCSVExport(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	now := time.Now().UTC()
	createContribution(t, client, fam, member, now.Year(), int(now.Month()), 4000)

	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/reports").AssertOK().AssertInertia("Reports/Index")
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/reports/monthly").AssertOK().AssertInertia("Reports/Monthly")
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/reports/annual").AssertOK().AssertInertia("Reports/Annual")

	csvRes := client.ActingAs(&admin).Get("/f/" + fam.Slug + "/reports/export?type=contribution_register&format=csv")
	csvRes.AssertOK()
	if ct := csvRes.Header.Get("Content-Type"); !strings.Contains(ct, "csv") {
		t.Errorf("export Content-Type = %q, want csv", ct)
	}
	if !strings.Contains(csvRes.Body, "Period") || !strings.Contains(csvRes.Body, "4000") {
		t.Errorf("unexpected CSV body: %q", csvRes.Body)
	}
}

func TestFamilyActivityHonorsTransactionVisibility(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	plan := createFamilyPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	officer, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleFinancialSecretary})
	member, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleMember})
	expense := models.Expense{
		FamilyID: &family.ID, Description: "Family hall booking", Amount: 7000,
		SpentAt: date.Of(client.Now().UTC()), RecordedBy: &admin.ID,
	}
	if err := model.Create(ctx, &expense); err != nil {
		t.Fatal(err)
	}
	path := "/f/" + family.Slug + "/activity"
	for _, visibility := range []string{"personal", "private", "summary", "transactions"} {
		if err := model.Update(ctx, &family, db.Values{"member_financial_visibility": visibility}); err != nil {
			t.Fatal(err)
		}
		allowed := []*models.User{&admin, &officer}
		if visibility == "transactions" {
			allowed = append(allowed, &member)
		} else {
			client.ActingAs(&member).Get(path).AssertForbidden()
			client.ActingAs(&member).Get(path + "?period=invalid").AssertForbidden()
		}
		for _, reader := range allowed {
			client.ActingAs(reader).Get(path).AssertOK().AssertInertia("Family/Activity").
				AssertProp("entries.data.0.description", expense.Description).
				AssertProp("entries.data.0.amount", expense.Amount)
		}
	}
}

func TestAutopayConsentChangesStayWithTheOwner(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	plan := createOrganizationPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	if err := features.ActivateForEveryone(ctx, features.PaystackAutopay); err != nil {
		t.Fatal(err)
	}
	member, membership := createUser(t, client, userOpts{family: &family, role: enums.RoleMember})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	card := models.PaystackAuthorization{
		FamilyID: family.ID, FamilyMembershipID: membership.ID, UserID: member.ID,
		AuthorizationCodeEncrypted: crypt.NewEncrypted("test-card"), AuthorizationEmail: member.Email,
		Channel: "card", Reusable: true,
	}
	if err := model.Create(ctx, &card); err != nil {
		t.Fatal(err)
	}
	path := "/f/" + family.Slug + "/pay/autopay"
	cardPath := path + "/authorizations/" + strconv.FormatInt(card.ID, 10)
	client.ActingAs(&admin).Delete(cardPath).AssertForbidden()
	for _, remove := range []string{"mandate", "card"} {
		mandate := models.AutopayMandate{
			FamilyID: family.ID, FamilyMembershipID: membership.ID, UserID: member.ID,
			PaystackAuthorizationID: card.ID, Status: enums.AutopayStatusActive,
			AmountPolicy: enums.AutopayAmountPolicyMonthlyDue, MaxChargeAmount: 50000,
			ChargeDayOfMonth: 1, ConsentVersion: "v1", ConsentedAt: client.Now(),
		}
		if err := model.Create(ctx, &mandate); err != nil {
			t.Fatal(err)
		}
		consent := path + "/" + strconv.FormatInt(mandate.ID, 10)
		client.ActingAs(&admin).Post(consent+"/pause", nil).AssertForbidden()
		client.ActingAs(&member).From(path).Post(consent+"/pause", nil).AssertRedirectBackWithoutErrors()
		client.AssertDatabaseHas("autopay_mandates", db.Values{"id": mandate.ID, "status": enums.AutopayStatusPaused})
		event := "revoked"
		if remove == "mandate" {
			client.ActingAs(&member).From(path).Post(consent+"/resume", nil).AssertRedirectBackWithoutErrors()
			client.AssertDatabaseHas("autopay_mandates", db.Values{"id": mandate.ID, "status": enums.AutopayStatusActive})
			client.ActingAs(&member).From(path).Post(consent+"/revoke", nil).AssertRedirectBackWithoutErrors()
			client.AssertDatabaseHas("paystack_authorizations", db.Values{"id": card.ID, "reusable": true})
		} else {
			client.ActingAs(&member).From(path).Delete(cardPath).AssertRedirectBackWithoutErrors()
			client.AssertDatabaseHas("paystack_authorizations", db.Values{"id": card.ID, "reusable": false})
			event = "authorization_revoked"
		}
		client.ActingAs(&member).From(path).Post(consent+"/resume", nil).AssertRedirectBackWithoutErrors()
		client.AssertDatabaseHas("autopay_mandates", db.Values{"id": mandate.ID, "status": enums.AutopayStatusCancelled})
		client.AssertDatabaseHas("autopay_consent_events", db.Values{"autopay_mandate_id": mandate.ID, "event_type": event, "actor_id": member.ID})
	}
	client.AssertDatabaseCount("autopay_attempts", 0)
}

func TestRecurringExpenseRequiresApprovalBeforePayment(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	plan := createOrganizationPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	settings := db.JSON[map[string]any]{V: map[string]any{"enabled": true, "threshold": 1000, "approvers": 1}}
	if err := model.Update(ctx, &family, db.Values{"expense_approval_settings": settings}); err != nil {
		t.Fatal(err)
	}
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	officer, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleFinancialSecretary})
	member, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleMember})
	now := client.Now().UTC()
	today := date.Of(now)
	template := models.ExpenseTemplate{
		FamilyID: family.ID, Amount: 3000, Description: "Monthly maintenance",
		DayOfMonth: now.Day(), NextRunOn: &today, IdempotencyKey: uuid.New(),
	}
	if err := model.Create(ctx, &template); err != nil {
		t.Fatal(err)
	}
	templates := "/f/" + family.Slug + "/expense-templates"
	path := templates + "/" + strconv.FormatInt(template.ID, 10)
	client.ActingAs(&officer).Post(path+"/pause", nil).AssertForbidden()
	client.ActingAs(&admin).From(templates).Post(path+"/pause", nil).AssertRedirectBackWithoutErrors()
	if created, err := expenses.GenerateRecurringDraft(ctx, &template, now); err != nil || created {
		t.Fatalf("paused template generated a draft or returned an error: %v", err)
	}
	client.ActingAs(&admin).From(templates).Post(path+"/resume", nil).AssertRedirectBackWithoutErrors()
	if created, err := expenses.GenerateRecurringDraft(ctx, &template, now); err != nil || !created {
		t.Fatalf("expected resumed template to generate a draft: %v", err)
	}
	draft, err := model.Query[models.ExpenseRequest]().WhereEq("expense_template_id", template.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	requests := "/f/" + family.Slug + "/expense-requests"
	request := requests + "/" + strconv.FormatInt(draft.ID, 10)
	client.ActingAs(&member).Post(request+"/submit", nil).AssertForbidden()
	client.ActingAs(&officer).From(requests).Post(request+"/submit", nil).AssertRedirectBackWithoutErrors()
	client.ActingAs(&officer).From(requests).Post(request+"/pay", nil).AssertRedirectBackWithErrors("request")
	client.AssertDatabaseCount("expenses", 0)
	client.ActingAs(&admin).From(requests).Post(request+"/decision", url.Values{
		"decision": {"approved"},
	}).AssertRedirectBackWithoutErrors()
	client.ActingAs(&member).Post(request+"/pay", nil).AssertForbidden()
	for range 2 {
		client.ActingAs(&officer).From(requests).Post(request+"/pay", nil).AssertRedirectBackWithoutErrors()
	}
	client.AssertDatabaseCount("expenses", 1)
	client.AssertDatabaseHas("expenses", db.Values{"expense_request_id": draft.ID, "amount": template.Amount})
	client.AssertDatabaseHas("expense_requests", db.Values{"id": draft.ID, "status": "paid"})
}

func TestSubscriptionCheckoutVerificationAndCancellation(t *testing.T) {
	for _, first := range []string{"callback", "webhook"} {
		t.Run(first+" first", func(t *testing.T) {
			webhookFirst := first == "webhook"
			client := newDefaultClient(t)
			ctx := client.Context()
			free := createFreePlan(t, client)
			paid := createFamilyPlan(t, client)
			family := createFamily(t, client, familyOpts{planID: &free.ID})
			admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
			member, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleMember})
			services.From(ctx).Paystack = paystack.NewClient(paystack.Config{BaseURL: "https://paystack.test", RestrictedKey: "rk_test_only"})
			api := httpclienttest.New(client).
				Respond("paystack.test/plan", httpclienttest.JSON(map[string]any{"data": map[string]string{"plan_code": "PLN_test"}})).
				Respond("paystack.test/customer", httpclienttest.JSON(map[string]any{"data": map[string]string{"customer_code": "CUS_test"}})).
				Respond("paystack.test/transaction/initialize", httpclienttest.JSON(map[string]any{
					"data": map[string]string{"access_code": "checkout", "authorization_url": "https://paystack.test/start"},
				})).
				Respond("paystack.test/subscription/disable", httpclienttest.JSON(map[string]bool{"status": true}))
			path := "/f/" + family.Slug + "/subscription"
			client.ActingAs(&admin).PostJSON(path+"/subscribe", map[string]any{"plan_id": paid.ID}).
				AssertOK().AssertJSONPath("access_code", "checkout")
			tx, err := model.Query[models.PaystackTransaction]().WhereEq("family_id", family.ID).First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			api.AssertSent(func(req *httpclienttest.Request) bool {
				callback, _ := req.Data()["callback_url"].(string)
				return req.Data()["reference"] == tx.Reference && strings.HasSuffix(callback, path+"/callback")
			})
			charge := map[string]any{
				"reference": tx.Reference,
				"amount":    paid.Price * 100,
				"currency":  "NGN",
				"status":    "success",
				"paid_at":   "2026-06-18T10:00:00Z",
			}
			api.Respond("paystack.test/transaction/verify/"+tx.Reference, httpclienttest.JSON(map[string]any{"data": charge}))
			webhook := jobs.ProcessPaystackWebhook{Payload: map[string]any{"event": "charge.success", "data": charge}}
			if webhookFirst {
				if err := webhook.Handle(ctx); err != nil {
					t.Fatal(err)
				}
			}
			callback := path + "/callback?reference=" + url.QueryEscape(tx.Reference)
			client.ActingAs(&admin).Get(callback).AssertRedirectContains(path)
			client.Refresh(&tx)
			if tx.Status != enums.TransactionStatusSuccess || tx.PaystackResponse == nil || tx.PaystackResponse.V["reference"] != tx.Reference || tx.VerifiedAt == nil {
				t.Fatal("expected the verified charge to be stored as structured data")
			}
			client.Refresh(&family)
			if family.CurrentPeriodEnd == nil || family.CurrentPeriodEnd.UTC().Format(time.RFC3339) != "2026-07-18T10:00:00Z" {
				t.Fatalf("unexpected paid period end: %v", family.CurrentPeriodEnd)
			}
			client.AssertDatabaseHas("families", db.Values{"id": family.ID, "platform_plan_id": paid.ID, "subscription_status": "active"})
			if err := model.Update(ctx, &family, db.Values{
				"paystack_subscription_code": "SUB_test", "paystack_subscription_email_token": "test-token",
			}); err != nil {
				t.Fatal(err)
			}
			client.ActingAs(&member).Post(path+"/cancel", nil).AssertForbidden()
			if webhookFirst {
				api.AssertSentCount(3)
			} else {
				api.AssertSentCount(4)
			}
			client.ActingAs(&admin).Post(path+"/cancel", nil).AssertRedirectContains(path)
			api.AssertSent(func(req *httpclienttest.Request) bool {
				return req.URL == "https://paystack.test/subscription/disable" && req.Data()["code"] == "SUB_test"
			})
			if err := webhook.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			failure := jobs.ProcessPaystackWebhook{Payload: map[string]any{"event": "charge.failed", "data": map[string]any{"reference": tx.Reference}}}
			if err := failure.Handle(ctx); err != nil {
				t.Fatal(err)
			}
			client.ActingAs(&admin).Get(callback).AssertRedirectContains(path)
			client.AssertDatabaseHas("families", db.Values{"id": family.ID, "subscription_status": "cancelled"})
			client.AssertDatabaseHas("paystack_transactions", db.Values{"id": tx.ID, "status": enums.TransactionStatusSuccess})
			client.AssertDatabaseCount("paystack_transactions", 1)
			client.AssertDatabaseCount("payments", 0)
		})
	}
}

func TestSubscriptionOnlyAcceptsMatchingCharges(t *testing.T) {
	client := newDefaultClient(t)
	ctx := client.Context()
	free := createFreePlan(t, client)
	paid := createFamilyPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &free.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	tx := models.PaystackTransaction{
		FamilyID: family.ID, UserID: admin.ID, Type: enums.TransactionTypeSubscription,
		Status: enums.TransactionStatusPending, Reference: "SUB_test", Amount: paid.Price,
		Metadata: &db.JSON[map[string]any]{V: map[string]any{"plan_id": paid.ID}},
	}
	if err := model.Create(ctx, &tx); err != nil {
		t.Fatal(err)
	}
	services.From(ctx).Paystack = paystack.NewClient(paystack.Config{BaseURL: "https://paystack.test", RestrictedKey: "rk_test_only"})
	mismatch := map[string]any{"status": "success", "reference": "SUB_other", "amount": paid.Price * 100, "currency": "NGN", "paid_at": "2026-06-18T10:00:00Z"}
	api := httpclienttest.New(client).Respond("paystack.test/transaction/verify/*", httpclienttest.JSON(map[string]any{"data": mismatch}))
	other := createFamily(t, client, familyOpts{planID: &free.ID})
	otherAdmin, _ := createUser(t, client, userOpts{family: &other, role: enums.RoleAdmin})
	client.ActingAs(&otherAdmin).Get("/f/" + other.Slug + "/subscription/callback?reference=SUB_test").AssertRedirectContains("/f/" + other.Slug + "/subscription")
	api.AssertSentCount(0)
	path := "/f/" + family.Slug + "/subscription"
	client.ActingAs(&admin).Get(path + "/callback?reference=SUB_test").AssertRedirectContains(path)
	api.AssertSentCount(1)
	mismatch["reference"] = tx.Reference
	job := jobs.ProcessPaystackWebhook{Payload: map[string]any{"event": "charge.success", "data": mismatch}}
	for _, amount := range []any{paid.Price*100 - 1, float64(paid.Price*100) + 0.5} {
		mismatch["amount"] = amount
		if err := job.Handle(ctx); err == nil {
			t.Errorf("accepted invalid subscription charge %v", amount)
		}
	}
	mismatch["amount"] = paid.Price * 100
	mismatch["currency"] = "USD"
	if err := job.Handle(ctx); err == nil {
		t.Fatal("accepted charge in another currency")
	}
	client.AssertDatabaseHas("paystack_transactions", db.Values{"id": tx.ID, "status": enums.TransactionStatusPending})
	failure := jobs.ProcessPaystackWebhook{Payload: map[string]any{"event": "charge.failed", "data": map[string]any{"reference": tx.Reference}}}
	if err := failure.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("paystack_transactions", db.Values{"id": tx.ID, "status": enums.TransactionStatusFailed})
	client.AssertDatabaseHas("families", db.Values{"id": family.ID, "platform_plan_id": free.ID})
}

func TestCampaignCreateActivatePayWaiveAndClose(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})
	member, memberMembership := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})

	now := time.Now().UTC()
	startsOn := now.Format("2006-01-02")
	dueDate := now.AddDate(0, 1, 0).Format("2006-01-02")
	idemKey := uuid.New().String()

	client.ActingAs(&admin).
		Post("/f/"+fam.Slug+"/campaigns", url.Values{
			"name":                  {"Reunion Fund"},
			"schedule_type":         {string(enums.CampaignScheduleTypeOneTime)},
			"assignment_scope":      {string(enums.CampaignAssignmentScopeAllMembers)},
			"amount_per_obligation": {"10000"},
			"starts_on":             {startsOn},
			"due_date":              {dueDate},
			"idempotency_key":       {idemKey},
		}).
		AssertRedirectContains("/f/" + fam.Slug + "/campaigns")

	camp, err := model.Query[models.Campaign]().WhereEq("family_id", fam.ID).WhereEq("name", "Reunion Fund").First(client.Context())
	if err != nil {
		t.Fatalf("campaign missing: %v", err)
	}

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/campaigns/"+strconv.FormatInt(camp.ID, 10)).
		Post("/f/"+fam.Slug+"/campaigns/"+strconv.FormatInt(camp.ID, 10)+"/activate", nil).
		AssertRedirectBackWithoutErrors()

	client.Refresh(&camp)
	if camp.Status != enums.CampaignStatusActive {
		t.Fatalf("campaign.Status = %q, want active", camp.Status)
	}

	ob, err := model.Query[models.CampaignObligation]().
		WhereEq("campaign_id", camp.ID).
		WhereEq("family_membership_id", memberMembership.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("campaign obligation missing: %v", err)
	}

	// Pay 6,000 and waive 4,000.
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/campaigns/"+strconv.FormatInt(camp.ID, 10)).
		Post("/f/"+fam.Slug+"/campaigns/obligations/"+strconv.FormatInt(ob.ID, 10)+"/payments", url.Values{
			"amount":          {"6000"},
			"paid_at":         {startsOn},
			"method":          {string(enums.PaymentMethodBankTransfer)},
			"idempotency_key": {uuid.New().String()},
		}).
		AssertRedirectBackWithoutErrors()

	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/campaigns/"+strconv.FormatInt(camp.ID, 10)).
		Post("/f/"+fam.Slug+"/campaigns/obligations/"+strconv.FormatInt(ob.ID, 10)+"/waivers", url.Values{
			"amount": {"4000"},
			"reason": {"Approved hardship waiver"},
		}).
		AssertRedirectBackWithoutErrors()

	path := "/f/" + fam.Slug + "/campaigns/" + strconv.FormatInt(camp.ID, 10)
	client.ActingAs(&member).Post(path+"/close", nil).AssertForbidden()
	client.ActingAs(&admin).From(path).Post(path+"/close", nil).AssertRedirectBackWithoutErrors()
	client.Refresh(&camp)
	if camp.Status != enums.CampaignStatusClosed || camp.ClosedAt == nil {
		t.Fatalf("expected campaign to be closed, got %q", camp.Status)
	}
	client.ActingAs(&admin).From(path).Post(path+"/cancel", url.Values{
		"reason": {"Already settled"},
	}).AssertRedirectBackWithErrors("reason")

	client.AssertDatabaseHas("campaign_payment_allocations", db.Values{
		"campaign_obligation_id": ob.ID,
		"amount":                 6000,
	})
	client.AssertDatabaseHas("campaign_obligation_waivers", db.Values{
		"campaign_obligation_id": ob.ID,
		"amount":                 4000,
	})
}

func TestCampaignCancellationRequiresAdminAndReason(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	member, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleMember})
	campaign := models.Campaign{
		FamilyID:            family.ID,
		Name:                "Reunion",
		Status:              enums.CampaignStatusDraft,
		ScheduleType:        enums.CampaignScheduleTypeOneTime,
		AssignmentScope:     enums.CampaignAssignmentScopeAllMembers,
		AmountPerObligation: 10000,
		StartsOn:            date.Of(client.Now()),
		DueDate:             date.Of(client.Now().AddDate(0, 1, 0)),
		CreatedBy:           &admin.ID,
		IdempotencyKey:      uuid.New().String(),
	}
	if err := model.Create(client.Context(), &campaign); err != nil {
		t.Fatal(err)
	}

	path := "/f/" + family.Slug + "/campaigns/" + strconv.FormatInt(campaign.ID, 10)
	form := url.Values{"reason": {"Reunion postponed"}}
	client.ActingAs(&member).Post(path+"/cancel", form).AssertForbidden()
	client.ActingAs(&admin).From(path).Post(path+"/cancel", nil).AssertRedirectBackWithErrors("reason")
	client.AssertDatabaseHas("campaigns", db.Values{"id": campaign.ID, "status": enums.CampaignStatusDraft})
	client.ActingAs(&admin).From(path).Post(path+"/cancel", form).AssertRedirectBackWithoutErrors()
	client.Refresh(&campaign)
	if campaign.Status != enums.CampaignStatusCancelled || campaign.CancelledAt == nil ||
		campaign.CancellationReason == nil || *campaign.CancellationReason != form.Get("reason") {
		t.Fatal("expected a cancelled campaign with its cancellation date and reason")
	}
}

func TestHouseholdMembersAreReplacedOnlyByTheirFamilyAdmin(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	other := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, payer := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	member, replacement := createUser(t, client, userOpts{family: &family})
	_, outsider := createUser(t, client, userOpts{family: &other})

	index := "/f/" + family.Slug + "/households"
	client.ActingAs(&admin).From(index).PostJSON(index, map[string]any{
		"name":                        "Lagos",
		"primary_payer_membership_id": payer.ID,
	}).AssertRedirectBackWithoutErrors()
	household, err := model.Query[models.Household]().WhereEq("family_id", family.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := index + "/" + strconv.FormatInt(household.ID, 10)
	members := path + "/members"
	payload := map[string]any{"membership_ids": []int64{replacement.ID, replacement.ID}}
	client.ActingAs(&member).PutJSON(members, payload).AssertForbidden()
	client.ActingAs(&admin).From(index).PutJSON(members, map[string]any{
		"membership_ids": []int64{replacement.ID, outsider.ID},
	}).AssertInvalid("membership_ids")
	client.AssertDatabaseHas("household_memberships", db.Values{"household_id": household.ID, "family_membership_id": payer.ID})
	client.AssertDatabaseMissing("household_memberships", db.Values{"family_membership_id": replacement.ID})
	client.AssertDatabaseMissing("household_memberships", db.Values{"family_membership_id": outsider.ID})

	client.ActingAs(&admin).From(index).PutJSON(members, payload).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("household_memberships", db.Values{"household_id": household.ID, "family_membership_id": replacement.ID})
	client.AssertDatabaseMissing("household_memberships", db.Values{"family_membership_id": payer.ID})
	client.AssertDatabaseHas("households", db.Values{"id": household.ID, "primary_payer_membership_id": nil})
	client.AssertDatabaseHas("audit_events", db.Values{"family_id": family.ID, "action": "household.members_synced"})

	client.ActingAs(&admin).From(index).Post(path+"/archive", nil).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseMissing("household_memberships", db.Values{"household_id": household.ID})
	client.AssertDatabaseHas("households", db.Values{"id": household.ID})
	client.AssertDatabaseMissing("households", db.Values{"id": household.ID, "archived_at": nil})
}

func TestBranchMembershipReplacementRequiresAnExplicitList(t *testing.T) {
	client := newDefaultClient(t)
	plan := createOrganizationPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	member, membership := createUser(t, client, userOpts{family: &family})
	index := "/f/" + family.Slug + "/branches"
	client.ActingAs(&admin).From(index).Post(index, url.Values{"name": {"Lagos"}}).AssertRedirectBackWithoutErrors()
	branch, err := model.Query[models.FamilyBranch]().WhereEq("family_id", family.ID).WhereEq("name", "Lagos").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := index + "/" + strconv.FormatInt(branch.ID, 10)
	members := path + "/members"
	payload := map[string]any{
		"member_user_ids":  []int64{member.ID},
		"officer_user_ids": []int64{member.ID},
		"make_primary":     false,
	}
	client.ActingAs(&member).PostJSON(members, payload).AssertForbidden()
	client.ActingAs(&admin).From(index).PostJSON(members, payload).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("branch_memberships", db.Values{
		"branch_id": branch.ID, "family_membership_id": membership.ID, "is_branch_officer": true, "is_primary": false,
	})

	client.ActingAs(&admin).From(index).PostJSON(members, map[string]any{}).AssertInvalid("member_user_ids")
	client.ActingAs(&admin).From(index).PostJSON(members, map[string]any{"member_user_ids": nil}).AssertInvalid("member_user_ids")
	other := createFamily(t, client, familyOpts{planID: &plan.ID})
	outsider, _ := createUser(t, client, userOpts{family: &other})
	client.ActingAs(&admin).From(index).PostJSON(members, map[string]any{
		"member_user_ids": []int64{outsider.ID},
	}).AssertInvalid("member_user_ids")
	client.ActingAs(&admin).From(index).PostJSON(members, map[string]any{
		"member_user_ids":  []int64{},
		"officer_user_ids": []int64{outsider.ID},
	}).AssertInvalid("officer_user_ids")
	client.AssertDatabaseHas("branch_memberships", db.Values{"branch_id": branch.ID, "family_membership_id": membership.ID})
	client.ActingAs(&admin).From(index).PostJSON(members, map[string]any{
		"member_user_ids": []int64{},
	}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseMissing("branch_memberships", db.Values{"branch_id": branch.ID})

	payload["make_primary"] = true
	client.ActingAs(&admin).From(index).PostJSON(members, payload).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("family_members", db.Values{"id": membership.ID, "primary_branch_id": branch.ID})
	client.AssertDatabaseHas("branch_memberships", db.Values{
		"branch_id": branch.ID, "family_membership_id": membership.ID, "is_primary": true,
	})
	client.ActingAs(&admin).From(index).Post(path+"/archive", nil).AssertRedirectBackWithoutErrors()
	client.ActingAs(&admin).From(index).PostJSON(members, payload).AssertInvalid("branch")
}

func TestSwitchingPrimaryBranchPreservesOfficerMembership(t *testing.T) {
	client := newDefaultClient(t)
	plan := createOrganizationPlan(t, client)
	family := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{family: &family, role: enums.RoleAdmin})
	officer, membership := createUser(t, client, userOpts{family: &family, role: enums.RoleFinancialSecretary})
	index := "/f/" + family.Slug + "/branches"
	client.ActingAs(&admin).From(index).Post(index, url.Values{"name": {"Lagos"}}).AssertRedirectBackWithoutErrors()
	branch, err := model.Query[models.FamilyBranch]().WhereEq("family_id", family.ID).WhereEq("name", "Lagos").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	head, err := model.Query[models.FamilyBranch]().WhereEq("family_id", family.ID).WhereEq("is_head_office", true).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("branch_memberships", db.Values{
		"branch_id": head.ID, "family_membership_id": membership.ID, "is_primary": true, "is_branch_officer": true,
	})

	path := index + "/" + strconv.FormatInt(branch.ID, 10) + "/members"
	client.ActingAs(&admin).From(index).PostJSON(path, map[string]any{
		"member_user_ids": []int64{officer.ID},
		"make_primary":    true,
	}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("branch_memberships", db.Values{
		"branch_id": head.ID, "family_membership_id": membership.ID, "is_primary": false, "is_branch_officer": true,
	})
	client.AssertDatabaseHas("branch_memberships", db.Values{
		"branch_id": branch.ID, "family_membership_id": membership.ID, "is_primary": true, "is_branch_officer": false,
	})
	client.AssertDatabaseHas("family_members", db.Values{"id": membership.ID, "primary_branch_id": branch.ID})

	client.ActingAs(&admin).From(index).PostJSON(path, map[string]any{
		"member_user_ids": []int64{},
	}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseMissing("branch_memberships", db.Values{"branch_id": branch.ID})
	client.AssertDatabaseHas("family_members", db.Values{"id": membership.ID, "primary_branch_id": nil})
	client.AssertDatabaseHas("branch_memberships", db.Values{
		"branch_id": head.ID, "family_membership_id": membership.ID, "is_branch_officer": true,
	})
}

func TestHouseholdsBranchesAndRoles(t *testing.T) {
	client := newDefaultClient(t)
	plan := createFamilyPlan(t, client)
	fam := createFamily(t, client, familyOpts{planID: &plan.ID})
	admin, _ := createUser(t, client, userOpts{role: enums.RoleAdmin, family: &fam})

	// Households
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/households").AssertOK().AssertInertia("Households/Index")
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/households").
		Post("/f/"+fam.Slug+"/households", url.Values{"name": {"Lagos Household"}}).
		AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("households", db.Values{"family_id": fam.ID, "name": "Lagos Household"})

	// Branches
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/branches").AssertOK().AssertInertia("Branches/Index")
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/branches").
		Post("/f/"+fam.Slug+"/branches/enable", nil).
		AssertRedirectBackWithoutErrors()
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/branches").
		Post("/f/"+fam.Slug+"/branches", url.Values{"name": {"Abuja Chapter"}, "code": {"ABJ"}}).
		AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("family_branches", db.Values{"family_id": fam.ID, "name": "Abuja Chapter"})

	// Custom Roles
	client.ActingAs(&admin).Get("/f/" + fam.Slug + "/roles").AssertOK().AssertInertia("Roles/Index")
	client.ActingAs(&admin).
		From("/f/"+fam.Slug+"/roles").
		PostJSON("/f/"+fam.Slug+"/roles", map[string]any{
			"name":        "Auditor",
			"permissions": []string{string(enums.FamilyPermissionReportsView), string(enums.FamilyPermissionAuditsView)},
		}).
		AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("family_roles", db.Values{"family_id": fam.ID, "name": "Auditor"})

	// Unauthorized member check.
	member, _ := createUser(t, client, userOpts{role: enums.RoleMember, family: &fam})
	client.ActingAs(&member).Get("/f/" + fam.Slug + "/roles").AssertStatus(http.StatusForbidden)
}
