package finance_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/finance"
	"app/models"
	"app/tests"
)

func TestOnboardingForFamilyUsesFamilyPrefixURLs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := date.Now(ctx).UTC()

	if err := db.Table("families").Insert(ctx, db.Values{
		"name":       "Adeyemi Family",
		"slug":       "adeyemi-family",
		"currency":   "NGN",
		"due_day":    28,
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert family: %v", err)
	}
	family, err := model.Query[models.Family]().WhereEq("slug", "adeyemi-family").First(ctx)
	if err != nil {
		t.Fatalf("load family: %v", err)
	}

	status, err := finance.OnboardingForFamily(ctx, &family)
	if err != nil {
		t.Fatalf("OnboardingForFamily: %v", err)
	}
	for _, step := range status.Steps {
		if !strings.HasPrefix(step.URL, "/f/adeyemi-family/") {
			t.Errorf("step %q URL = %q, want prefix /f/adeyemi-family/", step.Key, step.URL)
		}
	}
}

func TestBuildReportCoversAllTypesAppliesFiltersAndExcludesReversals(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := date.Now(ctx).UTC()

	mustInsert := func(table string, vals db.Values) {
		t.Helper()
		if err := db.Table(table).Insert(ctx, vals); err != nil {
			t.Fatalf("insert %s: %v", table, err)
		}
	}

	// Seed users & family.
	mustInsert("users", db.Values{
		"name": "Alice Member", "email": "alice@example.com", "password": "x", "role": "admin", "created_at": now, "updated_at": now,
	})
	mustInsert("users", db.Values{
		"name": "Bob Member", "email": "bob@example.com", "password": "x", "role": "member", "created_at": now, "updated_at": now,
	})
	alice, _ := model.Query[models.User]().WhereEq("email", "alice@example.com").First(ctx)
	bob, _ := model.Query[models.User]().WhereEq("email", "bob@example.com").First(ctx)

	mustInsert("families", db.Values{
		"name": "Report Family", "slug": "report-family", "currency": "NGN", "due_day": 28, "branches_enabled": true, "created_at": now, "updated_at": now,
	})
	family, _ := model.Query[models.Family]().WhereEq("slug", "report-family").First(ctx)

	mustInsert("family_branches", db.Values{
		"family_id": family.ID, "name": "Lagos", "slug": "lagos", "is_head_office": true, "created_at": now, "updated_at": now,
	})
	mustInsert("family_branches", db.Values{
		"family_id": family.ID, "name": "Abuja", "slug": "abuja", "is_head_office": false, "created_at": now, "updated_at": now,
	})
	branchA, _ := model.Query[models.FamilyBranch]().WhereEq("slug", "lagos").First(ctx)
	branchB, _ := model.Query[models.FamilyBranch]().WhereEq("slug", "abuja").First(ctx)

	mustInsert("family_categories", db.Values{
		"family_id": family.ID, "name": "Senior", "slug": "senior", "monthly_amount": 10000, "sort_order": 1, "created_at": now, "updated_at": now,
	})
	mustInsert("family_categories", db.Values{
		"family_id": family.ID, "name": "Junior", "slug": "junior", "monthly_amount": 5000, "sort_order": 2, "created_at": now, "updated_at": now,
	})
	catSenior, _ := model.Query[models.FamilyCategory]().WhereEq("slug", "senior").First(ctx)
	catJunior, _ := model.Query[models.FamilyCategory]().WhereEq("slug", "junior").First(ctx)

	// Contributions: Alice (branchA, senior, 2026-01, 10000), Bob (branchB, junior, 2026-02, 5000).
	mustInsert("contributions", db.Values{
		"family_id": family.ID, "branch_id": branchA.ID, "family_category_id": catSenior.ID,
		"category_name": "Senior", "category_slug": "senior", "category_amount": 10000,
		"user_id": alice.ID, "year": 2026, "month": 1, "expected_amount": 10000, "due_date": "2026-01-28",
		"created_at": now, "updated_at": now,
	})
	mustInsert("contributions", db.Values{
		"family_id": family.ID, "branch_id": branchB.ID, "family_category_id": catJunior.ID,
		"category_name": "Junior", "category_slug": "junior", "category_amount": 5000,
		"user_id": bob.ID, "year": 2026, "month": 2, "expected_amount": 5000, "due_date": "2026-02-28",
		"created_at": now, "updated_at": now,
	})
	cAlice, _ := model.Query[models.Contribution]().WhereEq("user_id", alice.ID).First(ctx)
	cBob, _ := model.Query[models.Contribution]().WhereEq("user_id", bob.ID).First(ctx)

	// Payment batches: one effective (Alice, 6000) and one reversed (Bob, 5000).
	mustInsert("payment_batches", db.Values{
		"family_id": family.ID, "branch_id": branchA.ID, "member_name": alice.Name, "total_amount": 6000,
		"paid_at": "2026-01-15", "method": "cash", "source": "manual", "receipt_number": 1, "idempotency_key": uuid.New().String(),
		"created_at": now, "updated_at": now,
	})
	mustInsert("payment_batches", db.Values{
		"family_id": family.ID, "branch_id": branchB.ID, "member_name": bob.Name, "total_amount": 5000,
		"paid_at": "2026-02-15", "method": "cash", "source": "manual", "receipt_number": 2, "idempotency_key": uuid.New().String(),
		"created_at": now, "updated_at": now,
	})
	bAlice, _ := model.Query[models.PaymentBatch]().WhereEq("receipt_number", 1).First(ctx)
	bBob, _ := model.Query[models.PaymentBatch]().WhereEq("receipt_number", 2).First(ctx)

	mustInsert("payments", db.Values{
		"contribution_id": cAlice.ID, "payment_batch_id": bAlice.ID, "amount": 6000, "paid_at": "2026-01-15", "created_at": now, "updated_at": now,
	})
	mustInsert("payments", db.Values{
		"contribution_id": cBob.ID, "payment_batch_id": bBob.ID, "amount": 5000, "paid_at": "2026-02-15", "created_at": now, "updated_at": now,
	})
	mustInsert("financial_reversals", db.Values{
		"family_id": family.ID, "reversible_type": audit.MorphPaymentBatch, "reversible_id": bBob.ID,
		"reason": "Duplicate entry", "reversed_by": alice.ID, "request_id": uuid.New().String(), "created_at": "2026-02-16 10:00:00",
	})

	// Expenses: one effective (2000, expCatA), one reversed (9000, expCatB).
	mustInsert("expense_categories", db.Values{
		"family_id": family.ID, "name": "Utilities", "created_at": now, "updated_at": now,
	})
	mustInsert("expense_categories", db.Values{
		"family_id": family.ID, "name": "Misc", "created_at": now, "updated_at": now,
	})
	expCatUtil, _ := model.Query[models.ExpenseCategory]().WhereEq("name", "Utilities").First(ctx)
	expCatMisc, _ := model.Query[models.ExpenseCategory]().WhereEq("name", "Misc").First(ctx)

	mustInsert("expenses", db.Values{
		"family_id": family.ID, "branch_id": branchA.ID, "expense_category_id": expCatUtil.ID,
		"amount": 2000, "description": "Power bill", "spent_at": "2026-01-20", "created_at": now, "updated_at": now,
	})
	mustInsert("expenses", db.Values{
		"family_id": family.ID, "branch_id": branchB.ID, "expense_category_id": expCatMisc.ID,
		"amount": 9000, "description": "Mistaken expense", "spent_at": "2026-02-20", "created_at": now, "updated_at": now,
	})
	expRev, _ := model.Query[models.Expense]().WhereEq("description", "Mistaken expense").First(ctx)
	mustInsert("financial_reversals", db.Values{
		"family_id": family.ID, "reversible_type": audit.MorphExpense, "reversible_id": expRev.ID,
		"reason": "Entered twice", "reversed_by": alice.ID, "request_id": uuid.New().String(), "created_at": "2026-02-21 10:00:00",
	})

	// Fund adjustment & audit event.
	mustInsert("fund_adjustments", db.Values{
		"family_id": family.ID, "branch_id": branchA.ID, "amount": 1000, "description": "Interest",
		"recorded_at": "2026-01-25", "created_at": now, "updated_at": now,
	})
	mustInsert("audit_events", db.Values{
		"family_id": family.ID, "actor_id": alice.ID, "action": "payment_batch.posted",
		"auditable_type": audit.MorphPaymentBatch, "auditable_id": bAlice.ID, "request_id": uuid.New().String(),
		"created_at": "2026-01-15 12:00:00",
	})

	// Campaign & allocation.
	mustInsert("campaigns", db.Values{
		"family_id": family.ID, "branch_id": branchA.ID, "name": "Hall Renovation", "status": "active",
		"assignment_scope": "all_active_members", "schedule_type": "one_time", "amount_per_obligation": 3000,
		"starts_on": "2026-01-01", "due_date": "2026-06-30", "idempotency_key": uuid.New().String(),
		"created_at": now, "updated_at": now,
	})
	camp, _ := model.Query[models.Campaign]().WhereEq("name", "Hall Renovation").First(ctx)
	mustInsert("campaign_obligations", db.Values{
		"family_id": family.ID, "campaign_id": camp.ID, "installment_number": 1, "subject_type": "member",
		"subject_name": alice.Name, "expected_amount": 3000, "due_date": "2026-06-30", "materialization_key": "member:1:inst:1",
		"created_at": now, "updated_at": now,
	})
	ob, _ := model.Query[models.CampaignObligation]().WhereEq("campaign_id", camp.ID).First(ctx)
	mustInsert("campaign_payment_allocations", db.Values{
		"family_id": family.ID, "campaign_id": camp.ID, "campaign_obligation_id": ob.ID,
		"payment_batch_id": bAlice.ID, "amount": 3000, "paid_at": "2026-01-18", "created_at": now, "updated_at": now,
	})

	// 1. Every single enums.ReportType succeeds and populates Title + Columns.
	for _, rt := range enums.AllReportTypes() {
		rep, err := finance.BuildReport(ctx, &family, rt, map[string]any{
			"start_date": "2026-01-01",
			"end_date":   "2026-12-31",
		})
		if err != nil {
			t.Fatalf("BuildReport(%s) failed: %v", rt, err)
		}
		if rep.Title == "" || len(rep.Columns) == 0 {
			t.Errorf("BuildReport(%s) missing title or columns: %+v", rt, rep)
		}
	}

	// 2. Member self-statement strictly isolates member_id (never leaks Bob's rows).
	stmt, err := finance.BuildReport(ctx, &family, enums.ReportTypeMemberStatement, map[string]any{
		"member_id": alice.ID,
	})
	if err != nil {
		t.Fatalf("member statement: %v", err)
	}
	if len(stmt.Rows) != 1 || stmt.Rows[0]["member_name"] != "Alice Member" {
		t.Fatalf("member statement leaked rows: %+v", stmt.Rows)
	}
	if stmt.Rows[0]["paid_amount"] != int64(6000) || stmt.Rows[0]["outstanding_amount"] != int64(4000) {
		t.Fatalf("unexpected member statement amounts: %+v", stmt.Rows[0])
	}

	// 3. Reversed payment batch for Bob excluded (paid_amount=0, outstanding=5000).
	bobStmt, err := finance.BuildReport(ctx, &family, enums.ReportTypeMemberStatement, map[string]any{
		"member_id": bob.ID,
	})
	if err != nil {
		t.Fatalf("bob statement: %v", err)
	}
	if len(bobStmt.Rows) != 1 || bobStmt.Rows[0]["paid_amount"] != int64(0) || bobStmt.Rows[0]["outstanding_amount"] != int64(5000) {
		t.Fatalf("reversed payment batch should be excluded for Bob, got %+v", bobStmt.Rows)
	}

	// 4. branch_ids, year, month, status, category_id filters.
	// Alice's 2026-01 contribution (due 2026-01-28, paid 6000/10000) is past due, so overdue takes precedence over partial.
	filteredReg, err := finance.BuildReport(ctx, &family, enums.ReportTypeContributionRegister, map[string]any{
		"branch_ids":  []int64{branchA.ID},
		"year":        2026,
		"month":       1,
		"status":      "overdue",
		"category_id": catSenior.ID,
	})
	if err != nil || len(filteredReg.Rows) != 1 || filteredReg.Rows[0]["status_label"] != "Overdue" || filteredReg.Rows[0]["outstanding_amount"] != int64(4000) {
		t.Fatalf("filtered register (overdue): rows=%+v err=%v", filteredReg.Rows, err)
	}
	filteredPartial, err := finance.BuildReport(ctx, &family, enums.ReportTypeContributionRegister, map[string]any{
		"branch_ids":  []int64{branchA.ID},
		"year":        2026,
		"month":       1,
		"status":      "partial",
		"category_id": catSenior.ID,
	})
	if err != nil || len(filteredPartial.Rows) != 0 {
		t.Fatalf("expected 0 partial rows for past-due contribution, got rows=%+v err=%v", filteredPartial.Rows, err)
	}
	emptyBranch, err := finance.BuildReport(ctx, &family, enums.ReportTypeContributionRegister, map[string]any{
		"branch_ids": []int64{},
	})
	if err != nil || len(emptyBranch.Rows) != 0 {
		t.Fatalf("empty branch_ids must yield 0 rows, got rows=%d err=%v", len(emptyBranch.Rows), err)
	}

	// 5. Expense totals excludes reversed expense and applies category_id & date filters.
	expRep, err := finance.BuildReport(ctx, &family, enums.ReportTypeExpenseTotals, map[string]any{
		"start_date":  "2026-01-01",
		"end_date":    "2026-12-31",
		"category_id": expCatUtil.ID,
	})
	if err != nil {
		t.Fatalf("expense totals: %v", err)
	}
	if len(expRep.Rows) != 1 || expRep.Rows[0]["amount"] != int64(2000) {
		t.Fatalf("expected only effective Utilities expense of 2000, got %+v", expRep.Rows)
	}

	// 6. Fund statement excludes reversed payments/expenses and reflects net balance: 6000 + 1000 - 2000 = 5000.
	fundRep, err := finance.BuildReport(ctx, &family, enums.ReportTypeFundStatement, map[string]any{
		"start_date": "2026-01-01",
		"end_date":   "2026-12-31",
	})
	if err != nil {
		t.Fatalf("fund statement: %v", err)
	}
	closing := fundRep.Rows[5]["amount"]
	if closing != int64(5000) {
		t.Fatalf("fund statement closing balance = %v, want 5000 (rows=%+v)", closing, fundRep.Rows)
	}

	// 7. Campaign filter on fund statement / cash flow isolates campaign allocations.
	campCash, err := finance.BuildReport(ctx, &family, enums.ReportTypeCashFlow, map[string]any{
		"campaign_id": camp.ID,
		"start_date":  "2026-01-01",
		"end_date":    "2026-12-31",
	})
	if err != nil || len(campCash.Rows) != 1 || campCash.Rows[0]["amount"] != int64(3000) {
		t.Fatalf("campaign cash flow: rows=%+v err=%v", campCash.Rows, err)
	}

	// 8. Reversals & audit activity reports.
	revRep, err := finance.BuildReport(ctx, &family, enums.ReportTypeReversals, map[string]any{
		"start_date": "2026-02-01",
		"end_date":   "2026-02-28",
	})
	if err != nil || len(revRep.Rows) != 2 {
		t.Fatalf("reversals report: rows=%d err=%v", len(revRep.Rows), err)
	}
	auditRep, err := finance.BuildReport(ctx, &family, enums.ReportTypeAuditActivity, map[string]any{
		"member_id":  alice.ID,
		"start_date": "2026-01-01",
		"end_date":   "2026-01-31",
	})
	if err != nil || len(auditRep.Rows) != 1 {
		t.Fatalf("audit activity report: rows=%d err=%v", len(auditRep.Rows), err)
	}

	// 9. A future-due partially-paid contribution must still be classified as partial.
	futureDue := time.Now().UTC().AddDate(0, 2, 0)
	mustInsert("contributions", db.Values{
		"family_id": family.ID, "branch_id": branchA.ID, "family_category_id": catSenior.ID,
		"category_name": "Senior", "category_slug": "senior", "category_amount": 10000,
		"user_id": alice.ID, "year": futureDue.Year(), "month": int(futureDue.Month()), "expected_amount": 10000,
		"due_date": futureDue.Format("2006-01-02"), "created_at": now, "updated_at": now,
	})
	cFuture, _ := model.Query[models.Contribution]().
		WhereEq("user_id", alice.ID).
		WhereEq("year", futureDue.Year()).
		WhereEq("month", int(futureDue.Month())).
		First(ctx)
	mustInsert("payments", db.Values{
		"contribution_id": cFuture.ID, "payment_batch_id": bAlice.ID, "amount": 2500, "paid_at": now.Format("2006-01-02"),
		"created_at": now, "updated_at": now,
	})
	futurePartial, err := finance.BuildReport(ctx, &family, enums.ReportTypeContributionRegister, map[string]any{
		"year":   futureDue.Year(),
		"month":  int(futureDue.Month()),
		"status": "partial",
	})
	if err != nil || len(futurePartial.Rows) != 1 || futurePartial.Rows[0]["status_label"] != "Partial" {
		t.Fatalf("expected future-due partial contribution to remain partial, got rows=%+v err=%v", futurePartial.Rows, err)
	}
}
