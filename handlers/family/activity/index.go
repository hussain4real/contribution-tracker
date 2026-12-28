package activity

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audit"
	"app/familymw"
	"app/finance"
	"app/models"
)

type ActivityQuery struct {
	Period    string `json:"period"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Type      string `json:"type"`
	Search    string `json:"search"`
}

type activityEntry struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	Date        string `json:"date"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	allowed, err := finance.CanViewTransactions(r, user, family)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[ActivityQuery]()
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	period := strings.TrimSpace(query.Period)
	if period == "" {
		period = now.Format("2006-01")
	}

	var start, end time.Time
	isRange := strings.TrimSpace(query.StartDate) != "" && strings.TrimSpace(query.EndDate) != ""
	if isRange {
		s, errS := time.Parse("2006-01-02", query.StartDate)
		e, errE := time.Parse("2006-01-02", query.EndDate)
		if errS != nil || errE != nil {
			return web.Invalid("start_date", "Enter valid start and end dates.")
		}
		start = s
		end = e.AddDate(0, 0, 1)
	} else {
		s, err := time.Parse("2006-01", period)
		if err != nil {
			return web.Invalid("period", "Period must be in YYYY-MM format.")
		}
		start = s
		end = s.AddDate(0, 1, 0)
	}

	startStr := start.Format("2006-01-02")
	endStr := end.Format("2006-01-02")
	kindFilter := strings.TrimSpace(query.Type)
	if kindFilter == "" {
		kindFilter = "all"
	}
	search := strings.TrimSpace(query.Search)
	searchLower := strings.ToLower(search)

	payments, err := model.Query[models.Payment]().
		WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ?)", family.ID).
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		Where("paid_at", ">=", startStr).
		Where("paid_at", "<", endStr).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	expenses, err := model.Query[models.Expense]().
		WhereEq("family_id", family.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
		Where("spent_at", ">=", startStr).
		Where("spent_at", "<", endStr).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	adjustments, err := model.Query[models.FundAdjustment]().
		WhereEq("family_id", family.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment).
		Where("recorded_at", ">=", startStr).
		Where("recorded_at", "<", endStr).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	var (
		receivedSum   int64
		expenseSum    int64
		adjustmentSum int64
		entries       []activityEntry
	)

	for _, p := range payments {
		receivedSum += p.Amount
		if (kindFilter == "all" || kindFilter == "payment") &&
			(searchLower == "" || strings.Contains("contribution payment", searchLower)) {
			entries = append(entries, activityEntry{
				ID:          p.ID,
				Kind:        "payment",
				Date:        p.PaidAt.String(),
				Amount:      p.Amount,
				Description: "Contribution payment",
			})
		}
	}
	for _, e := range expenses {
		expenseSum += e.Amount
		if (kindFilter == "all" || kindFilter == "expense") &&
			(searchLower == "" || strings.Contains(strings.ToLower(e.Description), searchLower)) {
			entries = append(entries, activityEntry{
				ID:          e.ID,
				Kind:        "expense",
				Date:        e.SpentAt.String(),
				Amount:      e.Amount,
				Description: e.Description,
			})
		}
	}
	for _, a := range adjustments {
		adjustmentSum += a.Amount
		if (kindFilter == "all" || kindFilter == "adjustment") &&
			(searchLower == "" || strings.Contains(strings.ToLower(a.Description), searchLower)) {
			entries = append(entries, activityEntry{
				ID:          a.ID,
				Kind:        "adjustment",
				Date:        a.RecordedAt.String(),
				Amount:      a.Amount,
				Description: a.Description,
			})
		}
	}

	slices.SortFunc(entries, func(a, b activityEntry) int {
		if a.Date != b.Date {
			return strings.Compare(b.Date, a.Date)
		}
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
	if len(entries) > 100 {
		entries = entries[:100]
	}
	if entries == nil {
		entries = []activityEntry{}
	}

	evQ := model.Query[models.AuditEvent]().
		WhereEq("family_id", family.ID).
		Where("created_at", ">=", startStr).
		Where("created_at", "<", endStr).
		With("actor").
		OrderByDesc("id")
	if search != "" {
		evQ = evQ.WhereRaw("LOWER(action) LIKE ?", "%"+searchLower+"%")
	}
	evPage, err := evQ.Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	events := evPage.Map(func(ev models.AuditEvent) map[string]any {
		actor := "System"
		if ev.Actor != nil {
			actor = ev.Actor.Name
		}
		var reason any
		if (ev.Action == "financial.reversed" || ev.Action == "financial.corrected") && ev.After != nil && ev.After.V != nil {
			if rs, ok := ev.After.V["reason"].(string); ok {
				reason = rs
			}
		}
		return map[string]any{
			"id":     ev.ID,
			"action": headline(ev.Action),
			"actor":  actor,
			"date":   ev.CreatedAt.UTC().Format(time.RFC3339),
			"reason": reason,
		}
	})

	var overview any
	var rangeSummary any
	if isRange {
		rangeSummary = map[string]any{
			"start_date":  startStr,
			"end_date":    query.EndDate,
			"received":    receivedSum,
			"expenses":    expenseSum,
			"adjustments": adjustmentSum,
		}
	} else {
		overview, err = finance.OverviewForMonth(r, family.ID, start, nil)
		if err != nil {
			return web.Fail(err)
		}
	}

	filters := map[string]any{
		"mode":   "month",
		"period": start.Format("2006-01"),
		"type":   kindFilter,
		"search": search,
	}
	if isRange {
		filters = map[string]any{
			"mode":       "range",
			"start_date": startStr,
			"end_date":   query.EndDate,
			"type":       kindFilter,
			"search":     search,
		}
	}

	return inertia.Render("Family/Activity", inertia.Props{
		"overview":     overview,
		"rangeSummary": rangeSummary,
		"entries":      map[string]any{"data": entries},
		"events":       events,
		"filters":      filters,
	})
}

func headline(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, ".", " "), " ")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
