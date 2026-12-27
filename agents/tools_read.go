package agents

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const (
	ToolNameGetFundBalance         = "get_fund_balance"
	ToolNameGetMyOutstanding       = "get_my_outstanding"
	ToolNameGetContributionSummary = "get_contribution_summary"
	ToolNameGetExpenseSummary      = "get_expense_summary"
	ToolNameGetMemberOverview      = "get_member_overview"
	ToolNameQueryFamilyWorkflow    = "query_family_workflow"
	ToolNamePrepareFinancialReview = "prepare_financial_review"
)

// GetFundBalanceInput is the schema input for get_fund_balance.
type GetFundBalanceInput struct {
	IncludeBreakdown bool `json:"include_breakdown,omitzero" description:"Include payments, adjustments, expenses breakdown and recent adjustments when permitted."`
}

// GetFundBalanceTool returns a role-scoped tool that calculates the current
// effective family fund balance (payments + fund adjustments - expenses).
func GetFundBalanceTool(user *models.User) ai.FunctionTool[GetFundBalanceInput] {
	return ai.Function(
		ToolNameGetFundBalance,
		"Calculates the current family fund balance. Formula: total payments + fund adjustments - expenses. Can optionally include a breakdown of each component. Use this tool when the user asks about the family balance, available funds, or how much money the family has.",
		func(ctx context.Context, in GetFundBalanceInput) (map[string]any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !canViewTotals(family, membership) {
				return map[string]any{"error": "The family has restricted access to its totals."}, nil
			}

			totalPayments, err := effectivePaymentsTotal(ctx, family.ID)
			if err != nil {
				return nil, err
			}
			totalAdjustments, err := effectiveAdjustmentsTotal(ctx, family.ID)
			if err != nil {
				return nil, err
			}
			totalExpenses, err := effectiveExpensesTotal(ctx, family.ID)
			if err != nil {
				return nil, err
			}

			balance := totalPayments + totalAdjustments - totalExpenses
			result := map[string]any{
				"as_of":        date.Now(ctx).UTC().Format(time.RFC3339),
				"period":       "All recorded effective entries, including future-dated entries",
				"source_url":   familyRouteURL(family.Slug, "dashboard", nil),
				"fund_balance": balance,
				"currency":     familyCurrency(family),
			}

			if in.IncludeBreakdown && canViewTransactions(family, membership) {
				adjs, err := db.Table("fund_adjustments").
					WhereEq("family_id", family.ID).
					WhereRaw(
						"NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = fund_adjustments.id)",
						models.FundAdjustmentMorphType,
					).
					OrderByDesc("recorded_at").
					OrderByDesc("id").
					Limit(10).
					Get[models.FundAdjustment](ctx)
				if err != nil {
					return nil, err
				}

				recorderNames, err := loadUserNames(ctx, collectRecorderIDsFromAdjustments(adjs))
				if err != nil {
					return nil, err
				}

				recent := make([]map[string]any, 0, len(adjs))
				for _, adj := range adjs {
					recordedBy := "Unknown"
					if adj.RecordedBy != nil {
						if name, ok := recorderNames[*adj.RecordedBy]; ok {
							recordedBy = name
						}
					}
					recent = append(recent, map[string]any{
						"amount":      adj.Amount,
						"description": adj.Description,
						"recorded_at": adj.RecordedAt.String(),
						"recorded_by": recordedBy,
					})
				}

				result["breakdown"] = map[string]any{
					"total_payments":         totalPayments,
					"total_fund_adjustments": totalAdjustments,
					"total_expenses":         totalExpenses,
				}
				result["recent_adjustments"] = recent
			}

			return result, nil
		},
	)
}

// GetMyOutstandingInput is the schema input for get_my_outstanding.
type GetMyOutstandingInput struct {
	Year  *int `json:"year,omitzero" description:"Optional year filter (2020-2030), only when explicitly requested by the user." ai:"min=2020,max=2030"`
	Month *int `json:"month,omitzero" description:"Optional month filter (1-12), requires year and only when explicitly requested by the user." ai:"min=1,max=12"`
}

// GetMyOutstandingTool returns a tool that reads only the current user's unpaid
// contributions across all years (or an explicitly requested period).
func GetMyOutstandingTool(user *models.User) ai.FunctionTool[GetMyOutstandingInput] {
	return ai.Function(
		ToolNameGetMyOutstanding,
		"Retrieves only the current user's unpaid contributions across all years by default. Includes overdue and upcoming amounts, effective payments, reporting period and source links. Optional year and month filters must be explicitly requested by the user.",
		func(ctx context.Context, in GetMyOutstandingInput) (map[string]any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "No active family membership."}, nil
			}
			if in.Month != nil && in.Year == nil {
				return map[string]any{"error": "Year is required when filtering by month."}, nil
			}
			if in.Year != nil && (*in.Year < 2020 || *in.Year > 2030) {
				return map[string]any{"error": "Year must be between 2020 and 2030."}, nil
			}
			if in.Month != nil && (*in.Month < 1 || *in.Month > 12) {
				return map[string]any{"error": "Month must be between 1 and 12."}, nil
			}

			q := model.Query[models.Contribution]().
				WhereEq("family_id", family.ID).
				WhereEq("user_id", user.ID)
			if in.Year != nil {
				q = q.WhereEq("year", *in.Year)
			}
			if in.Month != nil {
				q = q.WhereEq("month", *in.Month)
			}
			contribs, err := q.OrderBy("due_date").OrderBy("id").Get(ctx)
			if err != nil {
				return nil, err
			}

			contribIDs := make([]int64, len(contribs))
			for i, c := range contribs {
				contribIDs[i] = c.ID
			}
			paidMap, err := effectivePaymentsByContribution(ctx, contribIDs)
			if err != nil {
				return nil, err
			}

			today := date.Of(date.Now(ctx).UTC())
			var (
				totalOutstanding int64
				overdueTotal     int64
				unpaidCount      int
				items            []map[string]any
			)
			for _, c := range contribs {
				paid := paidMap[c.ID]
				rem := c.ExpectedAmount - paid
				if rem <= 0 {
					continue
				}
				unpaidCount++
				totalOutstanding += rem
				due := c.EffectiveDueDate()
				if due.Before(today) {
					overdueTotal += rem
				}
				if len(items) < 50 {
					items = append(items, map[string]any{
						"period":      c.PeriodLabel(),
						"due_date":    due.String(),
						"expected":    c.ExpectedAmount,
						"paid":        paid,
						"outstanding": rem,
						"source_url":  familyRouteURL(family.Slug, fmt.Sprintf("contributions/%d", c.ID), nil),
					})
				}
			}
			if items == nil {
				items = []map[string]any{}
			}

			period := "All years"
			if in.Year != nil {
				if in.Month == nil {
					period = fmt.Sprintf("Year %d", *in.Year)
				} else {
					period = fmt.Sprintf("%04d-%02d", *in.Year, *in.Month)
				}
			}

			return map[string]any{
				"as_of":             date.Now(ctx).UTC().Format(time.RFC3339),
				"currency":          familyCurrency(family),
				"scope":             "personal",
				"period":            period,
				"outstanding":       totalOutstanding,
				"overdue":           overdueTotal,
				"not_yet_overdue":   totalOutstanding - overdueTotal,
				"unpaid_count":      unpaidCount,
				"entries_truncated": unpaidCount > 50,
				"source_url":        familyRouteURL(family.Slug, "contributions/my", nil),
				"contributions":     items,
			}, nil
		},
	)
}

// GetContributionSummaryInput is the schema input for get_contribution_summary.
type GetContributionSummaryInput struct {
	Year  *int `json:"year,omitzero" description:"Year to summarize (2020-2030). Defaults to current year." ai:"min=2020,max=2030"`
	Month *int `json:"month,omitzero" description:"Optional month (1-12) to filter." ai:"min=1,max=12"`
}

// GetContributionSummaryTool returns a role- and visibility-scoped tool for
// family contribution expectations, collections, and per-member breakdown.
func GetContributionSummaryTool(user *models.User) ai.FunctionTool[GetContributionSummaryInput] {
	return ai.Function(
		ToolNameGetContributionSummary,
		"Retrieves contribution summary data for the family. Can filter by year and month. Returns total expected, total paid, outstanding balance, and per-member breakdown.",
		func(ctx context.Context, in GetContributionSummaryInput) (map[string]any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}

			now := date.Now(ctx).UTC()
			year := now.Year()
			if in.Year != nil {
				if *in.Year < 2020 || *in.Year > 2030 {
					return map[string]any{"error": "Year must be between 2020 and 2030."}, nil
				}
				year = *in.Year
			}
			var month *int
			if in.Month != nil {
				if *in.Month < 1 || *in.Month > 12 {
					return map[string]any{"error": "Month must be between 1 and 12."}, nil
				}
				month = in.Month
			}

			// Active memberships for display names and filtering out archived members.
			activeMembers, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereNull("archived_at").
				With("user").
				Get(ctx)
			if err != nil {
				return nil, err
			}
			activeUserIDs := make([]any, 0, len(activeMembers))
			displayNames := make(map[int64]string, len(activeMembers))
			for _, m := range activeMembers {
				activeUserIDs = append(activeUserIDs, m.UserID)
				name := m.DisplayName()
				if name == "" {
					name = "Unknown"
				}
				displayNames[m.UserID] = name
			}

			allowTotals := canViewTotals(family, membership)
			officer := isOfficer(membership)

			var contribs []models.Contribution
			if len(activeUserIDs) > 0 {
				q := model.Query[models.Contribution]().
					WhereEq("family_id", family.ID).
					WhereEq("year", year).
					WhereIn("user_id", activeUserIDs)
				if !allowTotals {
					q = q.WhereEq("user_id", user.ID)
				}
				if month != nil {
					q = q.WhereEq("month", *month)
				}
				contribs, err = q.Get(ctx)
				if err != nil {
					return nil, err
				}
			}

			contribIDs := make([]int64, len(contribs))
			for i, c := range contribs {
				contribIDs[i] = c.ID
			}
			paidMap, err := effectivePaymentsByContribution(ctx, contribIDs)
			if err != nil {
				return nil, err
			}

			type memberAgg struct {
				userID      int64
				name        string
				expected    int64
				paid        int64
				outstanding int64
				months      int
			}

			var (
				totalExpected int64
				totalPaid     int64
				outstanding   int64
			)
			byMember := map[int64]*memberAgg{}

			for _, c := range contribs {
				paid := paidMap[c.ID]
				rem := max(int64(0), c.ExpectedAmount-paid)
				totalExpected += c.ExpectedAmount
				totalPaid += paid
				outstanding += rem

				if !officer && c.UserID != user.ID {
					continue
				}
				agg, ok := byMember[c.UserID]
				if !ok {
					name := displayNames[c.UserID]
					if name == "" {
						name = "Unknown"
					}
					agg = &memberAgg{userID: c.UserID, name: name}
					byMember[c.UserID] = agg
				}
				agg.expected += c.ExpectedAmount
				agg.paid += paid
				agg.outstanding += rem
				agg.months++
			}

			memberList := make([]*memberAgg, 0, len(byMember))
			for _, agg := range byMember {
				memberList = append(memberList, agg)
			}
			sort.Slice(memberList, func(i, j int) bool {
				return strings.ToLower(memberList[i].name) < strings.ToLower(memberList[j].name)
			})

			membersOut := make([]map[string]any, 0, len(memberList))
			for _, agg := range memberList {
				membersOut = append(membersOut, map[string]any{
					"name":           agg.name,
					"expected":       agg.expected,
					"paid":           agg.paid,
					"outstanding":    agg.outstanding,
					"months_covered": agg.months,
				})
			}

			period := fmt.Sprintf("Year %d", year)
			startMonth, endMonth := 1, 12
			if month != nil {
				period = monthLabel(year, *month)
				startMonth, endMonth = *month, *month
			}
			dateFrom := fmt.Sprintf("%04d-%02d-01", year, startMonth)
			lastDay := time.Date(year, time.Month(endMonth)+1, 0, 0, 0, 0, 0, time.UTC).Day()
			dateTo := fmt.Sprintf("%04d-%02d-%02d", year, endMonth, lastDay)

			sourceURL := familyRouteURL(family.Slug, "contributions/my", nil)
			if officer {
				sourceURL = familyRouteURL(family.Slug, "contributions", map[string]string{
					"date_from": dateFrom,
					"date_to":   dateTo,
				})
			}

			scopeLabel := "personal"
			if allowTotals {
				scopeLabel = "family"
			}

			collectionRate := 0.0
			if totalExpected > 0 {
				collectionRate = round1dp((float64(totalPaid) / float64(totalExpected)) * 100)
			}

			return map[string]any{
				"as_of":           now.Format(time.RFC3339),
				"currency":        familyCurrency(family),
				"scope":           scopeLabel,
				"source_url":      sourceURL,
				"period":          period,
				"total_expected":  totalExpected,
				"total_paid":      totalPaid,
				"outstanding":     outstanding,
				"collection_rate": collectionRate,
				"member_count":    len(membersOut),
				"members":         membersOut,
			}, nil
		},
	)
}

// GetExpenseSummaryInput is the schema input for get_expense_summary.
type GetExpenseSummaryInput struct {
	StartDate string `json:"start_date,omitzero" description:"Start date in YYYY-MM-DD format. Defaults to start of current month."`
	EndDate   string `json:"end_date,omitzero" description:"End date in YYYY-MM-DD format. Defaults to end of current month."`
}

// GetExpenseSummaryTool returns a visibility-scoped tool for family expenses
// excluding reversed expenses.
func GetExpenseSummaryTool(user *models.User) ai.FunctionTool[GetExpenseSummaryInput] {
	return ai.Function(
		ToolNameGetExpenseSummary,
		"Retrieves family expense totals, counts, and entries excluding reversed expenses. Can filter by expense date (start_date and end_date in Y-m-d format).",
		func(ctx context.Context, in GetExpenseSummaryInput) (map[string]any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}
			if !canViewTransactions(family, membership) {
				return map[string]any{"error": "The family has restricted access to expense details."}, nil
			}

			now := date.Now(ctx).UTC()
			startStr := strings.TrimSpace(in.StartDate)
			if startStr == "" {
				startStr = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
			}
			endStr := strings.TrimSpace(in.EndDate)
			if endStr == "" {
				endStr = time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
			}

			startTime, err := parseDateYMD(startStr)
			if err != nil {
				return map[string]any{"error": "start_date must be in YYYY-MM-DD format."}, nil
			}
			endTime, err := parseDateYMD(endStr)
			if err != nil {
				return map[string]any{"error": "end_date must be in YYYY-MM-DD format."}, nil
			}
			if endTime.Before(startTime) {
				return map[string]any{"error": "end_date must be on or after start_date."}, nil
			}
			nextDayStr := endTime.AddDate(0, 0, 1).Format("2006-01-02")

			baseQ := func() *db.Query {
				return db.Table("expenses").
					WhereEq("family_id", family.ID).
					WhereRaw(
						"NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = expenses.id)",
						models.ExpenseMorphType,
					).
					Where("spent_at", ">=", startStr).
					Where("spent_at", "<", nextDayStr)
			}

			type aggRow struct {
				TotalAmount int64 `db:"total_amount"`
				TotalCount  int64 `db:"total_count"`
			}
			agg, err := baseQ().SelectRaw("COALESCE(SUM(amount), 0) AS total_amount, COUNT(*) AS total_count").First[aggRow](ctx)
			if err != nil {
				return nil, err
			}

			expenses, err := baseQ().
				OrderByDesc("spent_at").
				OrderByDesc("id").
				Limit(50).
				Get[models.Expense](ctx)
			if err != nil {
				return nil, err
			}

			recorderNames, err := loadUserNames(ctx, collectRecorderIDsFromExpenses(expenses))
			if err != nil {
				return nil, err
			}

			expenseList := make([]map[string]any, 0, len(expenses))
			for _, exp := range expenses {
				recordedBy := "Unknown"
				if exp.RecordedBy != nil {
					if name, ok := recorderNames[*exp.RecordedBy]; ok {
						recordedBy = name
					}
				}
				expenseList = append(expenseList, map[string]any{
					"description": exp.Description,
					"amount":      exp.Amount,
					"spent_at":    exp.SpentAt.String(),
					"recorded_by": recordedBy,
				})
			}

			return map[string]any{
				"as_of":                      now.Format(time.RFC3339),
				"currency":                   familyCurrency(family),
				"source_url":                 familyRouteURL(family.Slug, "activity", map[string]string{"start_date": startStr, "end_date": endStr, "type": "expense"}),
				"entries_truncated":          agg.TotalCount > int64(len(expenses)),
				"period":                     startStr + " to " + endStr,
				"excludes_reversed_expenses": true,
				"total_amount":               agg.TotalAmount,
				"expense_count":              agg.TotalCount,
				"expenses":                   expenseList,
			}, nil
		},
	)
}

// GetMemberOverviewInput is an empty schema input for get_member_overview.
type GetMemberOverviewInput struct{}

// GetMemberOverviewTool returns a role-scoped tool listing active family
// members, roles, categories, monthly amounts, and current-month payment status.
func GetMemberOverviewTool(user *models.User) ai.FunctionTool[GetMemberOverviewInput] {
	return ai.Function(
		ToolNameGetMemberOverview,
		"Retrieves an overview of all active family members including their role, contribution category, monthly amount, and current month payment status.",
		func(ctx context.Context, _ GetMemberOverviewInput) (map[string]any, error) {
			family, membership, err := activeFamilyAndMembership(ctx, user)
			if err != nil {
				return nil, err
			}
			if family == nil || membership == nil {
				return map[string]any{"error": "User is not associated with a family."}, nil
			}

			officer := isOfficer(membership)
			q := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereNull("archived_at").
				With("family_category", "user")
			if !officer {
				q = q.WhereEq("user_id", user.ID)
			}
			memberships, err := q.Get(ctx)
			if err != nil {
				return nil, err
			}
			sort.Slice(memberships, func(i, j int) bool {
				return strings.ToLower(memberships[i].DisplayName()) < strings.ToLower(memberships[j].DisplayName())
			})

			now := date.Now(ctx).UTC()
			contribs, err := model.Query[models.Contribution]().
				WhereEq("family_id", family.ID).
				WhereEq("year", now.Year()).
				WhereEq("month", int(now.Month())).
				Get(ctx)
			if err != nil {
				return nil, err
			}
			contribIDs := make([]int64, len(contribs))
			contribByUser := make(map[int64]models.Contribution, len(contribs))
			for i, c := range contribs {
				contribIDs[i] = c.ID
				contribByUser[c.UserID] = c
			}
			paidMap, err := effectivePaymentsByContribution(ctx, contribIDs)
			if err != nil {
				return nil, err
			}

			memberData := make([]map[string]any, 0, len(memberships))
			activePaying := 0
			for _, m := range memberships {
				monthly := m.MonthlyAmount()
				if monthly != nil {
					activePaying++
				}

				catLabel := "None"
				if lbl := m.CategoryLabel(); lbl != nil && *lbl != "" {
					catLabel = *lbl
				}

				var paidThisMonth int64
				status := "no_contribution"
				if c, ok := contribByUser[m.UserID]; ok {
					paidThisMonth = paidMap[c.ID]
					status = contributionStatusFromPaid(c, paidThisMonth, now)
				}

				var monthlyVal any
				var expected int64
				if monthly != nil {
					monthlyVal = *monthly
					expected = *monthly
				}
				outstandingThisMonth := max(int64(0), expected-paidThisMonth)

				memberData = append(memberData, map[string]any{
					"name":                   m.DisplayName(),
					"role":                   string(m.Role),
					"category":               catLabel,
					"monthly_amount":         monthlyVal,
					"paid_this_month":        paidThisMonth,
					"outstanding_this_month": outstandingThisMonth,
					"status":                 status,
				})
			}

			sourceURL := familyRouteURL(family.Slug, "contributions/my", nil)
			if officer {
				sourceURL = familyRouteURL(family.Slug, "members", nil)
			}

			return map[string]any{
				"as_of":                 now.Format(time.RFC3339),
				"currency":              familyCurrency(family),
				"source_url":            sourceURL,
				"total_members":         len(memberships),
				"active_paying_members": activePaying,
				"current_period":        now.Format("January 2006"),
				"members":               memberData,
			}, nil
		},
	)
}

func contributionStatusFromPaid(c models.Contribution, paid int64, now time.Time) string {
	if paid >= c.ExpectedAmount {
		return "paid"
	}
	if date.Of(now).After(c.EffectiveDueDate()) {
		return "overdue"
	}
	if paid > 0 {
		return "partial"
	}
	return "unpaid"
}

// WorkflowOperationInput is the schema input for query_family_workflow,
// prepare_financial_review, and change_family_workflow.
type WorkflowOperationInput struct {
	Operation string `json:"operation" description:"The exact workflow action name from the available actions list." ai:"min_len=1,max_len=80"`
	Input     string `json:"input" description:"JSON object using the listed fields. Use {} for an action without fields." ai:"max_len=5000"`
}

// FamilyWorkflowQueryTool creates either the `query_family_workflow` (mode="read")
// or `prepare_financial_review` (mode="review") tool scoped to actor and family.
func FamilyWorkflowQueryTool(ctx context.Context, actor *models.User, family *models.Family, mode string) ai.FunctionTool[WorkflowOperationInput] {
	workflows := NewAiFamilyWorkflows()
	name := ToolNameQueryFamilyWorkflow
	purpose := "Read fresh family data or link to an existing screen. Screen links include billing, archive_workspace, managed_member, online_payment, import_bank_statement, upload_expense_document, family_report_export, bank_details and account_security."
	if mode == "review" {
		name = ToolNamePrepareFinancialReview
		purpose = "Prepare a financial proposal for the user to review and submit on its FamilyFunds screen."
	}

	available := workflows.availableSummary(ctx, actor, family, mode)
	description := fmt.Sprintf("%s Available actions and input fields: %s. Use exact IDs from query results.", purpose, available)

	return ai.Function(name, description, func(ctx context.Context, in WorkflowOperationInput) (any, error) {
		if family == nil {
			return map[string]any{"error": "This action is unavailable for your family or permissions."}, nil
		}
		if mode == "review" {
			res, err := workflows.PrepareReview(ctx, actor, family, in.Operation, in.Input)
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			return res, nil
		}
		res, err := workflows.Read(ctx, actor, family, in.Operation, in.Input)
		if err != nil {
			return map[string]any{"error": err.Error()}, nil
		}
		return res, nil
	})
}

func collectRecorderIDsFromExpenses(expenses []models.Expense) []int64 {
	seen := map[int64]struct{}{}
	var ids []int64
	for _, e := range expenses {
		if e.RecordedBy != nil {
			if _, ok := seen[*e.RecordedBy]; !ok {
				seen[*e.RecordedBy] = struct{}{}
				ids = append(ids, *e.RecordedBy)
			}
		}
	}
	return ids
}

func collectRecorderIDsFromAdjustments(adjs []models.FundAdjustment) []int64 {
	seen := map[int64]struct{}{}
	var ids []int64
	for _, a := range adjs {
		if a.RecordedBy != nil {
			if _, ok := seen[*a.RecordedBy]; !ok {
				seen[*a.RecordedBy] = struct{}{}
				ids = append(ids, *a.RecordedBy)
			}
		}
	}
	return ids
}

func loadUserNames(ctx context.Context, userIDs []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	ids := make([]any, len(userIDs))
	for i, id := range userIDs {
		ids[i] = id
	}
	type userRow struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
	}
	rows, err := db.Table("users").Select("id", "name").WhereIn("id", ids).Get[userRow](ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.Name
	}
	return out, nil
}
