package finance

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
	"app/reports"
)

// BuildReport compiles filtered report data for every enums.ReportType,
// excluding reversed payment batches, expenses, and fund adjustments via financial_reversals.
func BuildReport(ctx context.Context, family *models.Family, reportType enums.ReportType, filters map[string]any) (reports.ReportData, error) {
	if family == nil {
		return reports.ReportData{Title: reportType.Label(), Filters: filters}, nil
	}
	if filters == nil {
		filters = map[string]any{}
	}

	switch reportType {
	case enums.ReportTypeContributionRegister, enums.ReportTypeMemberStatement, enums.ReportTypeReceipt:
		targetType := reportType
		if reportType == enums.ReportTypeReceipt {
			targetType = enums.ReportTypeMemberStatement
		}
		return buildContributionReport(ctx, family, targetType, filters)
	case enums.ReportTypeContributionAging:
		return buildAgingReport(ctx, family, filters)
	case enums.ReportTypeCategoryPerformance:
		return buildCategoryPerformanceReport(ctx, family, filters)
	case enums.ReportTypeFundStatement:
		return buildFundStatementReport(ctx, family, filters)
	case enums.ReportTypeCashFlow:
		return buildCashFlowReport(ctx, family, filters)
	case enums.ReportTypeExpenseTotals:
		return buildExpenseTotalsReport(ctx, family, filters)
	case enums.ReportTypeReversals:
		return buildReversalReport(ctx, family, filters)
	case enums.ReportTypeAuditActivity:
		return buildAuditReport(ctx, family, filters)
	default:
		return reports.ReportData{}, fmt.Errorf("unsupported report type %q", reportType)
	}
}

type registerRow struct {
	ID                int64
	MemberID          int64
	MemberName        string
	MemberEmail       string
	Period            string
	PeriodDate        string
	DueDate           string
	Category          string
	CategoryLabel     string
	ExpectedAmount    int64
	PaidAmount        int64
	OutstandingAmount int64
	Status            string
	StatusLabel       string
	AgeDays           int
}

func buildRegisterRows(ctx context.Context, family *models.Family, filters map[string]any) ([]registerRow, error) {
	branchIDs, hasBranchFilter := filterBranchIDs(filters)
	if hasBranchFilter && len(branchIDs) == 0 {
		return []registerRow{}, nil
	}

	// Contributions are not linked to campaigns, so an explicit campaign filter yields no contribution rows.
	if filterInt64(filters, "campaign_id", 0) > 0 {
		return []registerRow{}, nil
	}

	q := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		With("user").
		With("family_category").
		OrderByDesc("year").
		OrderByDesc("month").
		OrderBy("user_id")

	if hasBranchFilter {
		q = q.WhereIn("branch_id", branchIDs)
	}

	if dateFrom := filterDateFrom(filters); dateFrom != "" {
		q = q.Where("due_date", ">=", dateFrom)
	}
	if dateTo := filterDateTo(filters); dateTo != "" {
		q = q.Where("due_date", "<=", dateTo)
	}
	if year := filterInt64(filters, "year", 0); year > 0 {
		q = q.WhereEq("year", year)
	}
	if month := filterInt64(filters, "month", 0); month >= 1 && month <= 12 {
		q = q.WhereEq("month", month)
	}
	if memberID := filterInt64(filters, "member_id", 0); memberID > 0 {
		q = q.WhereEq("user_id", memberID)
	}
	if categoryID := filterInt64(filters, "category_id", 0); categoryID > 0 {
		q = q.WhereEq("family_category_id", categoryID)
	}
	if category := filterString(filters, "category", ""); category != "" {
		q = q.WhereEq("category_slug", category)
	}
	if search := strings.ToLower(strings.TrimSpace(filterString(filters, "search", ""))); search != "" {
		pattern := "%" + search + "%"
		q = q.WhereRaw(
			"(LOWER(COALESCE(category_name, '')) LIKE ? OR user_id IN (SELECT id FROM users WHERE LOWER(name) LIKE ? OR LOWER(email) LIKE ?))",
			pattern, pattern, pattern,
		)
	}

	contribs, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(contribs) == 0 {
		return []registerRow{}, nil
	}

	contribIDs := make([]int64, len(contribs))
	for i, c := range contribs {
		contribIDs[i] = c.ID
	}
	paidByContrib, err := effectivePaymentsByContribution(ctx, contribIDs)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx).UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	todayStr := today.Format("2006-01-02")

	statusFilter := filterString(filters, "status", "")
	minOutstanding := filterInt64(filters, "min_outstanding", -1)

	rows := make([]registerRow, 0, len(contribs))
	for _, c := range contribs {
		paid := paidByContrib[c.ID]
		outstanding := c.ExpectedAmount - paid
		if outstanding < 0 {
			outstanding = 0
		}

		due := c.EffectiveDueDate()
		dueStr := due.String()
		status := enums.PaymentStatusUnpaid
		if paid >= c.ExpectedAmount && c.ExpectedAmount > 0 {
			status = enums.PaymentStatusPaid
		} else if paid > 0 {
			status = enums.PaymentStatusPartial
		} else if dueStr < todayStr {
			status = enums.PaymentStatusOverdue
		}

		if statusFilter != "" && statusFilter != "all" && string(status) != statusFilter {
			continue
		}
		if minOutstanding >= 0 && outstanding < minOutstanding {
			continue
		}

		ageDays := 0
		if outstanding > 0 && dueStr < todayStr {
			dueTime := time.Date(due.Year, due.Month, due.Day, 0, 0, 0, 0, time.UTC)
			ageDays = int(today.Sub(dueTime).Hours() / 24)
			if ageDays < 0 {
				ageDays = 0
			}
		}

		memberName := fmt.Sprintf("Member #%d", c.UserID)
		memberEmail := ""
		if c.User != nil {
			if c.User.Name != "" {
				memberName = c.User.Name
			}
			memberEmail = c.User.Email
		}

		catSlug := "uncategorized"
		catLabel := "Uncategorized"
		if c.CategorySlug != nil && *c.CategorySlug != "" {
			catSlug = *c.CategorySlug
		} else if c.FamilyCategory != nil && c.FamilyCategory.Slug != "" {
			catSlug = c.FamilyCategory.Slug
		}
		if c.CategoryName != nil && *c.CategoryName != "" {
			catLabel = *c.CategoryName
		} else if c.FamilyCategory != nil && c.FamilyCategory.Name != "" {
			catLabel = c.FamilyCategory.Name
		}

		rows = append(rows, registerRow{
			ID:                c.ID,
			MemberID:          c.UserID,
			MemberName:        memberName,
			MemberEmail:       memberEmail,
			Period:            c.PeriodLabel(),
			PeriodDate:        fmt.Sprintf("%04d-%02d-01", c.Year, c.Month),
			DueDate:           dueStr,
			Category:          catSlug,
			CategoryLabel:     catLabel,
			ExpectedAmount:    c.ExpectedAmount,
			PaidAmount:        paid,
			OutstandingAmount: outstanding,
			Status:            string(status),
			StatusLabel:       status.Label(),
			AgeDays:           ageDays,
		})
	}

	return rows, nil
}

func buildContributionReport(ctx context.Context, family *models.Family, reportType enums.ReportType, filters map[string]any) (reports.ReportData, error) {
	rows, err := buildRegisterRows(ctx, family, filters)
	if err != nil {
		return reports.ReportData{}, err
	}

	outRows := make([]map[string]any, 0, len(rows))
	var expected, collected, outstanding int64
	for _, r := range rows {
		expected += r.ExpectedAmount
		collected += r.PaidAmount
		outstanding += r.OutstandingAmount
		outRows = append(outRows, map[string]any{
			"member_name":        r.MemberName,
			"period":             r.Period,
			"category_label":     r.CategoryLabel,
			"expected_amount":    r.ExpectedAmount,
			"paid_amount":        r.PaidAmount,
			"outstanding_amount": r.OutstandingAmount,
			"status_label":       r.StatusLabel,
		})
	}

	return reports.ReportData{
		Title: reportType.Label(),
		Columns: []reports.ReportColumn{
			{Key: "member_name", Label: "Member"},
			{Key: "period", Label: "Period"},
			{Key: "category_label", Label: "Category"},
			{Key: "expected_amount", Label: "Expected"},
			{Key: "paid_amount", Label: "Paid"},
			{Key: "outstanding_amount", Label: "Outstanding"},
			{Key: "status_label", Label: "Status"},
		},
		Rows: outRows,
		Totals: []reports.ReportTotal{
			{Label: "Expected", Value: strconv.FormatInt(expected, 10)},
			{Label: "Collected", Value: strconv.FormatInt(collected, 10)},
			{Label: "Outstanding", Value: strconv.FormatInt(outstanding, 10)},
		},
		Filters: filters,
	}, nil
}

func buildAgingReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	rows, err := buildRegisterRows(ctx, family, filters)
	if err != nil {
		return reports.ReportData{}, err
	}

	outRows := make([]map[string]any, 0, len(rows))
	var totalOutstanding int64
	for _, r := range rows {
		if r.OutstandingAmount <= 0 {
			continue
		}
		totalOutstanding += r.OutstandingAmount
		bucket := "90+ days"
		switch {
		case r.AgeDays <= 0:
			bucket = "Current"
		case r.AgeDays <= 30:
			bucket = "1-30 days"
		case r.AgeDays <= 60:
			bucket = "31-60 days"
		case r.AgeDays <= 90:
			bucket = "61-90 days"
		}
		outRows = append(outRows, map[string]any{
			"member_name":        r.MemberName,
			"period":             r.Period,
			"due_date":           r.DueDate,
			"outstanding_amount": r.OutstandingAmount,
			"age_days":           r.AgeDays,
			"age_bucket":         bucket,
		})
	}

	return reports.ReportData{
		Title: enums.ReportTypeContributionAging.Label(),
		Columns: []reports.ReportColumn{
			{Key: "member_name", Label: "Member"},
			{Key: "period", Label: "Period"},
			{Key: "due_date", Label: "Due Date"},
			{Key: "outstanding_amount", Label: "Outstanding"},
			{Key: "age_days", Label: "Age (days)"},
			{Key: "age_bucket", Label: "Age Bucket"},
		},
		Rows: outRows,
		Totals: []reports.ReportTotal{
			{Label: "Outstanding", Value: strconv.FormatInt(totalOutstanding, 10)},
		},
		Filters: filters,
	}, nil
}

func buildCategoryPerformanceReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	rows, err := buildRegisterRows(ctx, family, filters)
	if err != nil {
		return reports.ReportData{}, err
	}

	type catAgg struct {
		label       string
		records     int
		expected    int64
		collected   int64
		outstanding int64
	}
	byCat := make(map[string]*catAgg)
	order := make([]string, 0)
	for _, r := range rows {
		key := r.Category
		if key == "" {
			key = "uncategorized"
		}
		agg, ok := byCat[key]
		if !ok {
			label := r.CategoryLabel
			if label == "" {
				label = "Uncategorized"
			}
			agg = &catAgg{label: label}
			byCat[key] = agg
			order = append(order, key)
		}
		agg.records++
		agg.expected += r.ExpectedAmount
		agg.collected += r.PaidAmount
		agg.outstanding += r.OutstandingAmount
	}

	outRows := make([]map[string]any, 0, len(order))
	var totalExpected, totalCollected int64
	for _, key := range order {
		agg := byCat[key]
		totalExpected += agg.expected
		totalCollected += agg.collected
		rate := 0.0
		if agg.expected > 0 {
			rate = math.Round((float64(agg.collected)/float64(agg.expected))*1000) / 10
		}
		outRows = append(outRows, map[string]any{
			"category":        agg.label,
			"records":         agg.records,
			"expected":        agg.expected,
			"collected":       agg.collected,
			"outstanding":     agg.outstanding,
			"collection_rate": rate,
		})
	}

	return reports.ReportData{
		Title: enums.ReportTypeCategoryPerformance.Label(),
		Columns: []reports.ReportColumn{
			{Key: "category", Label: "Category"},
			{Key: "records", Label: "Records"},
			{Key: "expected", Label: "Expected"},
			{Key: "collected", Label: "Collected"},
			{Key: "outstanding", Label: "Outstanding"},
			{Key: "collection_rate", Label: "Rate (%)"},
		},
		Rows: outRows,
		Totals: []reports.ReportTotal{
			{Label: "Expected", Value: strconv.FormatInt(totalExpected, 10)},
			{Label: "Collected", Value: strconv.FormatInt(totalCollected, 10)},
		},
		Filters: filters,
	}, nil
}

func buildFundStatementReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	from, to := resolveReportDateRange(ctx, filters)
	branchIDs, hasBranchFilter := filterBranchIDs(filters)
	memberID := filterInt64(filters, "member_id", 0)
	categoryID := filterInt64(filters, "category_id", 0)
	campaignID := filterInt64(filters, "campaign_id", 0)
	nextDay := nextDateString(to)

	if hasBranchFilter && len(branchIDs) == 0 {
		return reports.ReportData{
			Title:   enums.ReportTypeFundStatement.Label(),
			Columns: fundStatementColumns(),
			Rows:    fundStatementRows(0, 0, 0, 0, 0, 0),
			Totals:  fundStatementTotals(0, 0, 0, 0, 0, 0),
			Filters: filters,
		}, nil
	}

	var openingPayments, periodPayments int64
	var openingAdjustments, periodAdjustments int64
	var openingExpenses, periodExpenses int64
	var err error

	if campaignID > 0 {
		openingPayments, err = filteredCampaignAllocationsSum(ctx, family.ID, branchIDs, hasBranchFilter, campaignID, "", from)
		if err != nil {
			return reports.ReportData{}, err
		}
		periodPayments, err = filteredCampaignAllocationsSum(ctx, family.ID, branchIDs, hasBranchFilter, campaignID, from, nextDay)
		if err != nil {
			return reports.ReportData{}, err
		}
	} else {
		openingPayments, err = filteredPaymentsSum(ctx, family.ID, branchIDs, hasBranchFilter, memberID, categoryID, "", from)
		if err != nil {
			return reports.ReportData{}, err
		}
		periodPayments, err = filteredPaymentsSum(ctx, family.ID, branchIDs, hasBranchFilter, memberID, categoryID, from, nextDay)
		if err != nil {
			return reports.ReportData{}, err
		}
		if memberID == 0 {
			if categoryID == 0 {
				openingAdjustments, err = effectiveAdjustmentsSum(ctx, family.ID, branchOrNil(branchIDs, hasBranchFilter), "", from)
				if err != nil {
					return reports.ReportData{}, err
				}
				periodAdjustments, err = effectiveAdjustmentsSum(ctx, family.ID, branchOrNil(branchIDs, hasBranchFilter), from, nextDay)
				if err != nil {
					return reports.ReportData{}, err
				}
			}
			openingExpenses, err = filteredExpensesSum(ctx, family.ID, branchIDs, hasBranchFilter, categoryID, "", from)
			if err != nil {
				return reports.ReportData{}, err
			}
			periodExpenses, err = filteredExpensesSum(ctx, family.ID, branchIDs, hasBranchFilter, categoryID, from, nextDay)
			if err != nil {
				return reports.ReportData{}, err
			}
		}
	}

	fromTS := from + " 00:00:00"
	toTS := to + " 23:59:59"
	reversalCount, err := model.Query[models.FinancialReversal]().
		WhereEq("family_id", family.ID).
		Where("created_at", ">=", fromTS).
		Where("created_at", "<=", toTS).
		Count(ctx)
	if err != nil {
		return reports.ReportData{}, err
	}

	opening := openingPayments + openingAdjustments - openingExpenses
	closing := opening + periodPayments + periodAdjustments - periodExpenses

	return reports.ReportData{
		Title:   enums.ReportTypeFundStatement.Label(),
		Columns: fundStatementColumns(),
		Rows:    fundStatementRows(opening, periodPayments, periodAdjustments, periodExpenses, reversalCount, closing),
		Totals:  fundStatementTotals(opening, periodPayments, periodAdjustments, periodExpenses, reversalCount, closing),
		Filters: filters,
	}, nil
}

func fundStatementColumns() []reports.ReportColumn {
	return []reports.ReportColumn{
		{Key: "item", Label: "Statement Item"},
		{Key: "amount", Label: "Amount"},
		{Key: "count", Label: "Count"},
	}
}

func fundStatementRows(opening, payments, adjustments, expenses int64, reversals int, closing int64) []map[string]any {
	return []map[string]any{
		{"item": "Opening balance", "amount": opening},
		{"item": "Posted payments", "amount": payments},
		{"item": "Adjustments", "amount": adjustments},
		{"item": "Expenses", "amount": -expenses},
		{"item": "Reversals posted", "amount": 0, "count": reversals},
		{"item": "Closing balance", "amount": closing},
		{"item": "Reconciliation variance", "amount": 0},
	}
}

func fundStatementTotals(opening, payments, adjustments, expenses int64, reversals int, closing int64) []reports.ReportTotal {
	return []reports.ReportTotal{
		{Label: "Opening balance", Value: strconv.FormatInt(opening, 10)},
		{Label: "Posted payments", Value: strconv.FormatInt(payments, 10)},
		{Label: "Adjustments", Value: strconv.FormatInt(adjustments, 10)},
		{Label: "Expenses", Value: strconv.FormatInt(expenses, 10)},
		{Label: "Reversals", Value: strconv.Itoa(reversals)},
		{Label: "Closing balance", Value: strconv.FormatInt(closing, 10)},
		{Label: "Reconciliation variance", Value: "0"},
	}
}

func buildCashFlowReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	from, to := resolveReportDateRange(ctx, filters)
	branchIDs, hasBranchFilter := filterBranchIDs(filters)
	memberID := filterInt64(filters, "member_id", 0)
	categoryID := filterInt64(filters, "category_id", 0)
	campaignID := filterInt64(filters, "campaign_id", 0)

	columns := []reports.ReportColumn{
		{Key: "date", Label: "Date"},
		{Key: "type", Label: "Type"},
		{Key: "description", Label: "Description"},
		{Key: "amount", Label: "Amount"},
	}
	if hasBranchFilter && len(branchIDs) == 0 {
		return reports.ReportData{
			Title:   enums.ReportTypeCashFlow.Label(),
			Columns: columns,
			Rows:    []map[string]any{},
			Totals:  []reports.ReportTotal{{Label: "Net cash flow", Value: "0"}},
			Filters: filters,
		}, nil
	}

	type flowEntry struct {
		date        string
		kind        string
		description string
		amount      int64
	}
	entries := make([]flowEntry, 0)

	if campaignID > 0 {
		cq := model.Query[models.CampaignPaymentAllocation]().
			WhereEq("family_id", family.ID).
			WhereEq("campaign_id", campaignID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
			Where("paid_at", ">=", from).
			Where("paid_at", "<=", to)
		if hasBranchFilter {
			cq = cq.WhereRaw("campaign_id IN (SELECT id FROM campaigns WHERE family_id = ? AND branch_id IN ("+int64Placeholders(len(branchIDs))+"))", append([]any{family.ID}, toAnySlice(branchIDs)...)...)
		}
		allocs, err := cq.Get(ctx)
		if err != nil {
			return reports.ReportData{}, err
		}
		for _, a := range allocs {
			desc := "Campaign payment"
			if a.Notes != nil && strings.TrimSpace(*a.Notes) != "" {
				desc = *a.Notes
			}
			entries = append(entries, flowEntry{
				date:        a.PaidAt.String(),
				kind:        "Payment",
				description: desc,
				amount:      a.Amount,
			})
		}
	} else {
		pq := buildEffectivePaymentsQuery(family.ID, branchIDs, hasBranchFilter, memberID, categoryID).
			Where("payments.paid_at", ">=", from).
			Where("payments.paid_at", "<=", to)
		var payments []models.Payment
		if err := pq.Select("payments.*").GetInto(ctx, &payments); err != nil {
			return reports.ReportData{}, err
		}
		for _, p := range payments {
			desc := "Contribution payment"
			if p.Notes != nil && strings.TrimSpace(*p.Notes) != "" {
				desc = *p.Notes
			}
			entries = append(entries, flowEntry{
				date:        p.PaidAt.String(),
				kind:        "Payment",
				description: desc,
				amount:      p.Amount,
			})
		}

		if memberID == 0 {
			eq := model.Query[models.Expense]().
				WhereEq("family_id", family.ID).
				WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
				Where("spent_at", ">=", from).
				Where("spent_at", "<=", to)
			if hasBranchFilter {
				eq = eq.WhereIn("branch_id", branchIDs)
			}
			if categoryID > 0 {
				eq = eq.WhereEq("expense_category_id", categoryID)
			}
			expenses, err := eq.Get(ctx)
			if err != nil {
				return reports.ReportData{}, err
			}
			for _, e := range expenses {
				entries = append(entries, flowEntry{
					date:        e.SpentAt.String(),
					kind:        "Expense",
					description: e.Description,
					amount:      -e.Amount,
				})
			}

			if categoryID == 0 {
				aq := model.Query[models.FundAdjustment]().
					WhereEq("family_id", family.ID).
					WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment).
					Where("recorded_at", ">=", from).
					Where("recorded_at", "<=", to)
				if hasBranchFilter {
					aq = aq.WhereIn("branch_id", branchIDs)
				}
				adjustments, err := aq.Get(ctx)
				if err != nil {
					return reports.ReportData{}, err
				}
				for _, a := range adjustments {
					entries = append(entries, flowEntry{
						date:        a.RecordedAt.String(),
						kind:        "Adjustment",
						description: a.Description,
						amount:      a.Amount,
					})
				}
			}
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].date < entries[j].date
	})

	outRows := make([]map[string]any, 0, len(entries))
	var net int64
	for _, e := range entries {
		net += e.amount
		outRows = append(outRows, map[string]any{
			"date":        e.date,
			"type":        e.kind,
			"description": e.description,
			"amount":      e.amount,
		})
	}

	return reports.ReportData{
		Title:   enums.ReportTypeCashFlow.Label(),
		Columns: columns,
		Rows:    outRows,
		Totals:  []reports.ReportTotal{{Label: "Net cash flow", Value: strconv.FormatInt(net, 10)}},
		Filters: filters,
	}, nil
}

func buildExpenseTotalsReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	columns := []reports.ReportColumn{
		{Key: "category", Label: "Expense Category"},
		{Key: "count", Label: "Entries"},
		{Key: "amount", Label: "Total"},
	}

	branchIDs, hasBranchFilter := filterBranchIDs(filters)
	if hasBranchFilter && len(branchIDs) == 0 {
		return reports.ReportData{
			Title:   enums.ReportTypeExpenseTotals.Label(),
			Columns: columns,
			Rows:    []map[string]any{},
			Totals:  []reports.ReportTotal{{Label: "Expenses", Value: "0"}},
			Filters: filters,
		}, nil
	}

	q := model.Query[models.Expense]().
		WhereEq("family_id", family.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense)
	if hasBranchFilter {
		q = q.WhereIn("branch_id", branchIDs)
	}
	if categoryID := filterInt64(filters, "category_id", 0); categoryID > 0 {
		q = q.WhereEq("expense_category_id", categoryID)
	}
	if dateFrom, dateTo := explicitReportDateRange(ctx, filters); dateFrom != "" || dateTo != "" {
		if dateFrom != "" {
			q = q.Where("spent_at", ">=", dateFrom)
		}
		if dateTo != "" {
			q = q.Where("spent_at", "<=", dateTo)
		}
	}

	expenses, err := q.Get(ctx)
	if err != nil {
		return reports.ReportData{}, err
	}

	type expAgg struct {
		label  string
		count  int
		amount int64
	}
	byDesc := make(map[string]*expAgg)
	order := make([]string, 0)
	var total int64
	for _, e := range expenses {
		key := strings.ToLower(strings.TrimSpace(e.Description))
		agg, ok := byDesc[key]
		if !ok {
			agg = &expAgg{label: headline(key)}
			byDesc[key] = agg
			order = append(order, key)
		}
		agg.count++
		agg.amount += e.Amount
		total += e.Amount
	}

	outRows := make([]map[string]any, 0, len(order))
	for _, key := range order {
		agg := byDesc[key]
		outRows = append(outRows, map[string]any{
			"category": agg.label,
			"count":    agg.count,
			"amount":   agg.amount,
		})
	}

	return reports.ReportData{
		Title:   enums.ReportTypeExpenseTotals.Label(),
		Columns: columns,
		Rows:    outRows,
		Totals:  []reports.ReportTotal{{Label: "Expenses", Value: strconv.FormatInt(total, 10)}},
		Filters: filters,
	}, nil
}

func buildReversalReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	columns := []reports.ReportColumn{
		{Key: "date", Label: "Date"},
		{Key: "type", Label: "Type"},
		{Key: "record_id", Label: "Record"},
		{Key: "reason", Label: "Reason"},
		{Key: "reversed_by", Label: "Reversed By"},
	}

	q := model.Query[models.FinancialReversal]().
		WhereEq("family_id", family.ID).
		With("reverser").
		OrderByDesc("created_at").
		OrderByDesc("id")
	if dateFrom, dateTo := explicitReportDateRange(ctx, filters); dateFrom != "" || dateTo != "" {
		if dateFrom != "" {
			q = q.Where("created_at", ">=", dateFrom+" 00:00:00")
		}
		if dateTo != "" {
			q = q.Where("created_at", "<=", dateTo+" 23:59:59")
		}
	}

	reversals, err := q.Get(ctx)
	if err != nil {
		return reports.ReportData{}, err
	}

	outRows := make([]map[string]any, 0, len(reversals))
	for _, rev := range reversals {
		reversedBy := "System"
		if rev.Reverser != nil && rev.Reverser.Name != "" {
			reversedBy = rev.Reverser.Name
		}
		outRows = append(outRows, map[string]any{
			"date":        rev.CreatedAt.UTC().Format("2006-01-02"),
			"type":        headline(rev.ReversibleType),
			"record_id":   rev.ReversibleID,
			"reason":      rev.Reason,
			"reversed_by": reversedBy,
		})
	}

	return reports.ReportData{
		Title:   enums.ReportTypeReversals.Label(),
		Columns: columns,
		Rows:    outRows,
		Totals:  []reports.ReportTotal{{Label: "Reversals", Value: strconv.Itoa(len(outRows))}},
		Filters: filters,
	}, nil
}

func buildAuditReport(ctx context.Context, family *models.Family, filters map[string]any) (reports.ReportData, error) {
	columns := []reports.ReportColumn{
		{Key: "date", Label: "Date"},
		{Key: "action", Label: "Action"},
		{Key: "record_type", Label: "Record Type"},
		{Key: "record_id", Label: "Record"},
		{Key: "actor", Label: "Actor"},
		{Key: "request_id", Label: "Request ID"},
	}

	q := model.Query[models.AuditEvent]().
		WhereEq("family_id", family.ID).
		With("actor").
		OrderByDesc("created_at").
		OrderByDesc("id")
	if memberID := filterInt64(filters, "member_id", 0); memberID > 0 {
		q = q.WhereEq("actor_id", memberID)
	}
	if dateFrom, dateTo := explicitReportDateRange(ctx, filters); dateFrom != "" || dateTo != "" {
		if dateFrom != "" {
			q = q.Where("created_at", ">=", dateFrom+" 00:00:00")
		}
		if dateTo != "" {
			q = q.Where("created_at", "<=", dateTo+" 23:59:59")
		}
	}

	events, err := q.Get(ctx)
	if err != nil {
		return reports.ReportData{}, err
	}

	outRows := make([]map[string]any, 0, len(events))
	for _, ev := range events {
		actor := "System"
		if ev.Actor != nil && ev.Actor.Name != "" {
			actor = ev.Actor.Name
		}
		outRows = append(outRows, map[string]any{
			"date":        ev.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
			"action":      ev.Action,
			"record_type": headline(ev.AuditableType),
			"record_id":   ev.AuditableID,
			"actor":       actor,
			"request_id":  ev.RequestID.String(),
		})
	}

	return reports.ReportData{
		Title:   enums.ReportTypeAuditActivity.Label(),
		Columns: columns,
		Rows:    outRows,
		Totals:  []reports.ReportTotal{{Label: "Events", Value: strconv.Itoa(len(outRows))}},
		Filters: filters,
	}, nil
}

func buildEffectivePaymentsQuery(familyID int64, branchIDs []int64, hasBranchFilter bool, memberID, categoryID int64) *db.Query {
	q := db.Table("payments").
		Join("contributions", "contributions.id", "=", "payments.contribution_id").
		WhereEq("contributions.family_id", familyID).
		WhereRaw("(payments.payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch)
	if hasBranchFilter {
		q = q.WhereIn("contributions.branch_id", branchIDs)
	}
	if memberID > 0 {
		q = q.WhereEq("contributions.user_id", memberID)
	}
	if categoryID > 0 {
		q = q.WhereEq("contributions.family_category_id", categoryID)
	}
	return q
}

func filteredPaymentsSum(ctx context.Context, familyID int64, branchIDs []int64, hasBranchFilter bool, memberID, categoryID int64, from, before string) (int64, error) {
	q := buildEffectivePaymentsQuery(familyID, branchIDs, hasBranchFilter, memberID, categoryID)
	if from != "" {
		q = q.Where("payments.paid_at", ">=", from)
	}
	if before != "" {
		q = q.Where("payments.paid_at", "<", before)
	}
	return q.Sum[int64](ctx, "payments.amount")
}

func filteredCampaignAllocationsSum(ctx context.Context, familyID int64, branchIDs []int64, hasBranchFilter bool, campaignID int64, from, before string) (int64, error) {
	q := db.Table("campaign_payment_allocations").
		WhereEq("family_id", familyID).
		WhereEq("campaign_id", campaignID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch)
	if hasBranchFilter {
		q = q.WhereRaw("campaign_id IN (SELECT id FROM campaigns WHERE family_id = ? AND branch_id IN ("+int64Placeholders(len(branchIDs))+"))", append([]any{familyID}, toAnySlice(branchIDs)...)...)
	}
	if from != "" {
		q = q.Where("paid_at", ">=", from)
	}
	if before != "" {
		q = q.Where("paid_at", "<", before)
	}
	return q.Sum[int64](ctx, "amount")
}

func filteredExpensesSum(ctx context.Context, familyID int64, branchIDs []int64, hasBranchFilter bool, categoryID int64, from, before string) (int64, error) {
	q := db.Table("expenses").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense)
	if hasBranchFilter {
		q = q.WhereIn("branch_id", branchIDs)
	}
	if categoryID > 0 {
		q = q.WhereEq("expense_category_id", categoryID)
	}
	if from != "" {
		q = q.Where("spent_at", ">=", from)
	}
	if before != "" {
		q = q.Where("spent_at", "<", before)
	}
	return q.Sum[int64](ctx, "amount")
}

func effectivePaymentsByContribution(ctx context.Context, contributionIDs []int64) (map[int64]int64, error) {
	totals := make(map[int64]int64, len(contributionIDs))
	if len(contributionIDs) == 0 {
		return totals, nil
	}
	type paidRow struct {
		ContributionID int64 `db:"contribution_id"`
		Paid           int64 `db:"paid"`
	}
	rows, err := db.Table("payments").
		Select("contribution_id").
		SelectRaw("COALESCE(SUM(amount), 0) AS paid").
		WhereIn("contribution_id", toAnySlice(contributionIDs)).
		WhereRaw("(payments.payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		GroupBy("contribution_id").
		Get[paidRow](ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		totals[r.ContributionID] = r.Paid
	}
	return totals, nil
}

func resolveReportDateRange(ctx context.Context, filters map[string]any) (string, string) {
	from, to := explicitReportDateRange(ctx, filters)
	now := date.Now(ctx).UTC()
	if from == "" {
		from = time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	if to == "" {
		to = time.Date(now.Year(), time.December, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	return from, to
}

func explicitReportDateRange(ctx context.Context, filters map[string]any) (string, string) {
	from := filterDateFrom(filters)
	to := filterDateTo(filters)
	if from != "" || to != "" {
		return from, to
	}
	year := filterInt64(filters, "year", 0)
	month := filterInt64(filters, "month", 0)
	if year == 0 && month == 0 {
		return "", ""
	}
	if year == 0 {
		year = int64(date.Now(ctx).UTC().Year())
	}
	if month >= 1 && month <= 12 {
		start := time.Date(int(year), time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	}
	return fmt.Sprintf("%04d-01-01", year), fmt.Sprintf("%04d-12-31", year)
}

func nextDateString(ymd string) string {
	t, err := time.Parse("2006-01-02", ymd)
	if err != nil {
		return ymd
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

func filterDateFrom(filters map[string]any) string {
	if s := strings.TrimSpace(filterString(filters, "date_from", "")); s != "" {
		return s
	}
	return strings.TrimSpace(filterString(filters, "start_date", ""))
}

func filterDateTo(filters map[string]any) string {
	if s := strings.TrimSpace(filterString(filters, "date_to", "")); s != "" {
		return s
	}
	return strings.TrimSpace(filterString(filters, "end_date", ""))
}

func filterString(filters map[string]any, key, fallback string) string {
	v, ok := filters[key]
	if !ok || v == nil {
		return fallback
	}
	switch val := v.(type) {
	case string:
		return val
	case fmt.Stringer:
		return val.String()
	default:
		return fmt.Sprint(val)
	}
}

func filterInt64(filters map[string]any, key string, fallback int64) int64 {
	v, ok := filters[key]
	if !ok || v == nil {
		return fallback
	}
	switch val := v.(type) {
	case int:
		return int64(val)
	case int64:
		return val
	case int32:
		return int64(val)
	case float64:
		return int64(val)
	case string:
		if parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func filterBranchIDs(filters map[string]any) ([]int64, bool) {
	if raw, ok := filters["branch_ids"]; ok && raw != nil {
		ids := normalizeBranchIDList(raw)
		return ids, true
	}
	if raw, ok := filters["branch_id"]; ok && raw != nil {
		ids := normalizeBranchIDList([]any{raw})
		if len(ids) > 0 {
			return ids, true
		}
	}
	return nil, false
}

func branchOrNil(ids []int64, has bool) []int64 {
	if !has {
		return nil
	}
	return ids
}

func normalizeBranchIDList(raw any) []int64 {
	seen := make(map[int64]struct{})
	var out []int64
	add := func(id int64) {
		if id <= 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	switch list := raw.(type) {
	case []int64:
		for _, id := range list {
			add(id)
		}
	case []int:
		for _, id := range list {
			add(int64(id))
		}
	case []any:
		for _, item := range list {
			switch v := item.(type) {
			case int:
				add(int64(v))
			case int64:
				add(v)
			case float64:
				add(int64(v))
			case string:
				if parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
					add(parsed)
				}
			}
		}
	}
	return out
}

func headline(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), "_", " "), "-", " ")
	if s == "" {
		return ""
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}
