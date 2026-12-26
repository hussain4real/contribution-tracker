package dashboard

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
)

type Query struct {
	BranchID *int64 `json:"branch_id"`
}

type dashContribution struct {
	ID             int64
	UserID         int64
	Name           string
	CategorySlug   *string
	CategoryLabel  *string
	CategoryName   *string
	Year           int64
	Month          int64
	ExpectedAmount int64
	TotalPaid      int64
	Status         enums.PaymentStatus
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	q, _ := r.Query[Query]()
	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, q.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	currentYear := int64(now.Year())
	currentMonth := int64(now.Month())

	canSeeAllMembers := user.CanViewAllMembers()
	canRecordPayments := user.CanRecordPayments()
	isAdmin := user.Role == enums.RoleAdmin
	if membership != nil {
		canSeeAllMembers = membership.Role.CanViewAllMembers()
		canRecordPayments = user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
			user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)
		isAdmin = membership.Role == enums.RoleAdmin
	}

	var activeMemberships []models.FamilyMembership
	if canSeeAllMembers {
		mq := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			With("user", "family_category")
		if branchIDs != nil {
			if len(branchIDs) == 0 {
				activeMemberships = []models.FamilyMembership{}
			} else {
				mq = mq.WhereIn("primary_branch_id", branchIDs)
				activeMemberships, err = mq.Get(r)
			}
		} else {
			activeMemberships, err = mq.Get(r)
		}
		if err != nil {
			return web.Fail(err)
		}
	}

	allContributions, err := loadDashboardContributions(r, family, canSeeAllMembers, activeMemberships, branchIDs, currentYear, currentMonth, now)
	if err != nil {
		return web.Fail(err)
	}

	currentMonthContribs := make([]dashContribution, 0)
	currentMonthUserIDs := make(map[int64]bool)
	for _, c := range allContributions {
		if c.Year == currentYear && c.Month == currentMonth {
			currentMonthContribs = append(currentMonthContribs, c)
			currentMonthUserIDs[c.UserID] = true
		}
	}

	membersNeedingContributions := false
	if canSeeAllMembers {
		for _, m := range activeMemberships {
			if (m.FamilyCategoryID != nil || m.Category != nil) && !currentMonthUserIDs[m.UserID] {
				membersNeedingContributions = true
				break
			}
		}
	} else {
		mq := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			WhereRaw("(family_category_id IS NOT NULL OR category IS NOT NULL)")
		if branchIDs != nil {
			if len(branchIDs) == 0 {
				mq = mq.WhereEq("id", -1)
			} else {
				mq = mq.WhereIn("primary_branch_id", branchIDs)
			}
		}
		if len(currentMonthUserIDs) > 0 {
			ids := make([]int64, 0, len(currentMonthUserIDs))
			for id := range currentMonthUserIDs {
				ids = append(ids, id)
			}
			mq = mq.WhereNotIn("user_id", ids)
		}
		membersNeedingContributions, err = mq.Exists(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	canViewTotals, err := finance.CanViewTotals(r, user, family)
	if err != nil {
		return web.Fail(err)
	}
	canViewActivity, err := finance.CanViewTransactions(r, user, family)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"can_record_payments":         canRecordPayments,
		"can_generate_contributions":  isAdmin,
		"has_pending_contributions":   membersNeedingContributions,
		"selected_branch_id":          q.BranchID,
		"can_view_financial_activity": canViewActivity,
	}

	if canViewTotals {
		bal, err := finance.EffectiveBalance(r, family.ID, branchIDs)
		if err != nil {
			return web.Fail(err)
		}
		props["fund_balance"] = bal
	}

	if canSeeAllMembers {
		monthStart := time.Date(int(currentYear), time.Month(currentMonth), 1, 0, 0, 0, 0, time.UTC)
		overview, err := finance.OverviewForMonth(r, family.ID, monthStart, branchIDs)
		if err != nil {
			return web.Fail(err)
		}
		pendingRequests, err := model.Query[models.ExpenseRequest]().
			WhereEq("family_id", family.ID).
			WhereIn("status", []string{"submitted", "approved"}).
			WhereRaw("NOT EXISTS (SELECT 1 FROM expenses WHERE expenses.expense_request_id = expense_requests.id)").
			Count(r)
		if err != nil {
			return web.Fail(err)
		}
		recentPayments, err := loadRecentPayments(r, family, allContributions, branchIDs)
		if err != nil {
			return web.Fail(err)
		}

		props["financial_overview"] = overview
		props["expense_requests_pending"] = pendingRequests
		props["summary"] = buildSummary(currentMonthContribs, allContributions, len(activeMemberships))
		props["member_statuses"] = buildMemberStatuses(currentMonthContribs, allContributions)
		props["recent_payments"] = recentPayments
		allCopy := allContributions
		props["overdue_members"] = inertia.Optional(func(context.Context) ([]map[string]any, error) {
			return buildOverdueMembers(allCopy), nil
		})
	} else {
		if canViewTotals {
			props["family_aggregate"] = buildFamilyAggregate(currentMonthContribs)
		}
		personal, err := loadPersonalStatus(r, user, family, currentYear, currentMonth, now)
		if err != nil {
			return web.Fail(err)
		}
		props["personal"] = personal
	}

	if isAdmin {
		guide, err := finance.OnboardingForFamily(r, family)
		if err == nil {
			props["onboarding"] = map[string]any{
				"completed":   guide.Completed,
				"total":       guide.Total,
				"next":        guide.Next,
				"invitations": guide.Invitations,
			}
		}
	}

	return inertia.Render("Dashboard/Index", props)
}

func loadDashboardContributions(
	ctx context.Context,
	family *models.Family,
	includeHistory bool,
	activeMemberships []models.FamilyMembership,
	branchIDs []int64,
	year, month int64,
	now time.Time,
) ([]dashContribution, error) {
	if branchIDs != nil && len(branchIDs) == 0 {
		return []dashContribution{}, nil
	}

	memberInfo := make(map[int64]struct {
		name     string
		catLabel *string
	}, len(activeMemberships))
	for _, m := range activeMemberships {
		memberInfo[m.UserID] = struct {
			name     string
			catLabel *string
		}{
			name:     m.DisplayName(),
			catLabel: m.CategoryLabel(),
		}
	}

	q := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereRaw("user_id IN (SELECT user_id FROM family_members WHERE family_id = ? AND archived_at IS NULL)", family.ID)
	if branchIDs != nil {
		q = q.WhereIn("branch_id", branchIDs)
	}
	if !includeHistory {
		q = q.WhereEq("year", year).WhereEq("month", month)
	}
	contribs, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(contribs) == 0 {
		return []dashContribution{}, nil
	}

	ids := make([]int64, len(contribs))
	for i, c := range contribs {
		ids[i] = c.ID
	}
	paidByContrib, err := effectivePaidMap(ctx, ids)
	if err != nil {
		return nil, err
	}

	today := date.Of(now)
	out := make([]dashContribution, 0, len(contribs))
	for _, c := range contribs {
		paid := paidByContrib[c.ID]
		isOverdue := today.After(c.EffectiveDueDate())
		status := enums.PaymentStatusUnpaid
		if paid >= c.ExpectedAmount {
			status = enums.PaymentStatusPaid
		} else if isOverdue {
			status = enums.PaymentStatusOverdue
		} else if paid > 0 {
			status = enums.PaymentStatusPartial
		}

		info := memberInfo[c.UserID]
		catLabel := c.CategoryName
		if catLabel == nil {
			catLabel = info.catLabel
		}

		out = append(out, dashContribution{
			ID:             c.ID,
			UserID:         c.UserID,
			Name:           info.name,
			CategorySlug:   c.CategorySlug,
			CategoryLabel:  catLabel,
			CategoryName:   c.CategoryName,
			Year:           c.Year,
			Month:          c.Month,
			ExpectedAmount: c.ExpectedAmount,
			TotalPaid:      paid,
			Status:         status,
		})
	}

	return out, nil
}

func effectivePaidMap(ctx context.Context, contribIDs []int64) (map[int64]int64, error) {
	result := make(map[int64]int64, len(contribIDs))
	if len(contribIDs) == 0 {
		return result, nil
	}

	type paidRow struct {
		ContributionID int64 `db:"contribution_id"`
		Paid           int64 `db:"paid"`
	}
	rows, err := db.Select[paidRow](
		ctx,
		"SELECT contribution_id, COALESCE(SUM(amount), 0) AS paid FROM payments "+
			"WHERE contribution_id IN ("+int64Placeholders(len(contribIDs))+") "+
			"AND (payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id)) "+
			"GROUP BY contribution_id",
		append(toAnySlice(contribIDs), audit.MorphPaymentBatch)...,
	)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ContributionID] = row.Paid
	}
	return result, nil
}

func buildSummary(current, all []dashContribution, totalMembers int) map[string]any {
	var totalExpected, currentCollected, totalOutstanding int64
	for _, c := range current {
		totalExpected += c.ExpectedAmount
		currentCollected += c.TotalPaid
		if rem := c.ExpectedAmount - c.TotalPaid; rem > 0 {
			totalOutstanding += rem
		}
	}

	var allCollected int64
	var overdueCount int
	byPeriod := map[string]map[string]any{}
	for _, c := range all {
		allCollected += c.TotalPaid
		if c.Status == enums.PaymentStatusOverdue {
			overdueCount++
		}
		key := fmt.Sprintf("%04d-%02d", c.Year, c.Month)
		bucket, ok := byPeriod[key]
		if !ok {
			bucket = map[string]any{
				"period":    key,
				"year":      c.Year,
				"month":     c.Month,
				"expected":  int64(0),
				"collected": int64(0),
			}
			byPeriod[key] = bucket
		}
		bucket["expected"] = bucket["expected"].(int64) + c.ExpectedAmount
		bucket["collected"] = bucket["collected"].(int64) + c.TotalPaid
	}

	keys := make([]string, 0, len(byPeriod))
	for k := range byPeriod {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	breakdown := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		breakdown = append(breakdown, byPeriod[k])
	}

	rate := 0.0
	if totalExpected > 0 {
		rate = math.Round((float64(currentCollected)/float64(totalExpected))*1000) / 10
	}

	return map[string]any{
		"total_members":                 totalMembers,
		"total_expected":                totalExpected,
		"total_collected":               allCollected,
		"current_month_collected":       currentCollected,
		"total_outstanding":             totalOutstanding,
		"monthly_breakdown":             breakdown,
		"overdue_count":                 overdueCount,
		"current_month_collection_rate": rate,
	}
}

func buildMemberStatuses(current, all []dashContribution) []map[string]any {
	overdueByUser := make(map[int64]bool)
	accruedByUser := make(map[int64]int64)
	for _, c := range all {
		if c.Status == enums.PaymentStatusOverdue {
			overdueByUser[c.UserID] = true
		}
		if rem := c.ExpectedAmount - c.TotalPaid; rem > 0 {
			accruedByUser[c.UserID] += rem
		}
	}

	out := make([]map[string]any, 0, len(current))
	for _, c := range current {
		out = append(out, map[string]any{
			"id":                    c.UserID,
			"name":                  c.Name,
			"category":              c.CategorySlug,
			"category_label":        c.CategoryLabel,
			"expected_amount":       c.ExpectedAmount,
			"total_paid":            c.TotalPaid,
			"current_month_status":  string(c.Status),
			"current_month_balance": c.ExpectedAmount - c.TotalPaid,
			"accrued_balance":       accruedByUser[c.UserID],
			"contribution_id":       c.ID,
			"has_overdue":           overdueByUser[c.UserID],
		})
	}
	return out
}

func loadRecentPayments(ctx context.Context, family *models.Family, all []dashContribution, branchIDs []int64) ([]map[string]any, error) {
	if len(all) == 0 {
		return []map[string]any{}, nil
	}
	byID := make(map[int64]dashContribution, len(all))
	contribIDs := make([]int64, len(all))
	for i, c := range all {
		byID[c.ID] = c
		contribIDs[i] = c.ID
	}

	payments, err := model.Query[models.Payment]().
		WhereIn("contribution_id", contribIDs).
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		With("recorder").
		OrderByDesc("paid_at").
		OrderByDesc("id").
		Limit(10).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(payments))
	for _, p := range payments {
		c, ok := byID[p.ContributionID]
		if !ok {
			continue
		}
		var recordedBy *string
		if p.Recorder != nil {
			n := p.Recorder.Name
			recordedBy = &n
		}
		out = append(out, map[string]any{
			"id":          p.ID,
			"amount":      p.Amount,
			"paid_at":     p.PaidAt.String(),
			"member_name": c.Name,
			"category":    c.CategoryName,
			"recorded_by": recordedBy,
			"month":       c.Month,
			"year":        c.Year,
		})
	}
	return out, nil
}

func buildFamilyAggregate(current []dashContribution) map[string]any {
	var expected, collected, outstanding int64
	for _, c := range current {
		expected += c.ExpectedAmount
		collected += c.TotalPaid
		if rem := c.ExpectedAmount - c.TotalPaid; rem > 0 {
			outstanding += rem
		}
	}
	rate := 0.0
	if expected > 0 {
		rate = math.Round((float64(collected)/float64(expected))*1000) / 10
	}
	return map[string]any{
		"total_expected":    expected,
		"total_collected":   collected,
		"total_outstanding": outstanding,
		"collection_rate":   rate,
	}
}

func loadPersonalStatus(ctx context.Context, user *models.User, family *models.Family, year, month int64, now time.Time) (map[string]any, error) {
	c, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereEq("year", year).
		WhereEq("month", month).
		With("payments").
		First(ctx)
	if err != nil {
		var expected int64
		if m, mErr := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereEq("user_id", user.ID).
			WhereNull("archived_at").
			With("family_category").
			First(ctx); mErr == nil {
			if amt := m.MonthlyAmount(); amt != nil {
				expected = *amt
			}
		}
		return map[string]any{
			"expected_amount":       expected,
			"total_paid":            int64(0),
			"current_month_balance": expected,
			"current_month_status":  string(enums.PaymentStatusUnpaid),
		}, nil
	}

	paidMap, err := effectivePaidMap(ctx, []int64{c.ID})
	if err != nil {
		return nil, err
	}
	paid := paidMap[c.ID]
	status := enums.PaymentStatusUnpaid
	if paid >= c.ExpectedAmount {
		status = enums.PaymentStatusPaid
	} else if date.Of(now).After(c.EffectiveDueDate()) {
		status = enums.PaymentStatusOverdue
	} else if paid > 0 {
		status = enums.PaymentStatusPartial
	}

	return map[string]any{
		"expected_amount":       c.ExpectedAmount,
		"total_paid":            paid,
		"current_month_balance": c.ExpectedAmount - paid,
		"current_month_status":  string(status),
	}, nil
}

func buildOverdueMembers(all []dashContribution) []map[string]any {
	out := make([]dashContribution, 0)
	for _, c := range all {
		if c.Status == enums.PaymentStatusOverdue {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].Year != out[j].Year {
			return out[i].Year > out[j].Year
		}
		return out[i].Month > out[j].Month
	})

	rows := make([]map[string]any, 0, len(out))
	for _, c := range out {
		rows = append(rows, map[string]any{
			"id":              c.UserID,
			"name":            c.Name,
			"category":        c.CategorySlug,
			"category_label":  c.CategoryLabel,
			"month":           c.Month,
			"year":            c.Year,
			"expected_amount": c.ExpectedAmount,
			"total_paid":      c.TotalPaid,
			"balance":         c.ExpectedAmount - c.TotalPaid,
			"contribution_id": c.ID,
		})
	}
	return rows
}

func int64Placeholders(n int) string {
	out := make([]byte, 0, n*2-1)
	for i := 0; i < n; i++ {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, '?')
	}
	return string(out)
}

func toAnySlice(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}
