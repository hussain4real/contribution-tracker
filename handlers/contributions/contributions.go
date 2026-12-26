package contributions

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/paymentrisk"
	"app/plans"
	"app/policies"
	"app/services"
)

type IndexQuery struct {
	DateFrom       string `json:"date_from"`
	DateTo         string `json:"date_to"`
	MemberID       *int64 `json:"member_id"`
	Category       string `json:"category"`
	Status         string `json:"status"`
	MinOutstanding *int64 `json:"min_outstanding"`
	BranchID       *int64 `json:"branch_id"`
	Search         string `json:"search"`
	PerPage        int    `json:"per_page"`
	Page           int    `json:"page"`
	AIDraft        string `json:"ai_draft"`
}

type MyQuery struct {
	ReceiptsPage int `json:"receipts_page"`
}

type GenerateInput struct {
	Year  *int `json:"year"`
	Month *int `json:"month"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	allowed, err := policies.CanGenerateReports(r, user, family)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}

	q, _ := r.Query[IndexQuery]()
	now := date.Now(r).UTC()
	dateFrom := q.DateFrom
	if dateFrom == "" {
		dateFrom = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	dateTo := q.DateTo
	if dateTo == "" {
		dateTo = time.Date(now.Year(), 12, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	perPage := 25
	if slices.Contains([]int{25, 50, 100}, q.PerPage) {
		perPage = q.PerPage
	}
	page := 1
	if q.Page > 0 {
		page = q.Page
	}

	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, q.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	var aiDraft any
	if q.AIDraft != "" {
		draft, err := services.From(r).AiDrafts.Read(r, q.AIDraft, user, family, enums.AiActionKindContributions)
		if err != nil {
			return web.Fail(err)
		}
		if draft != nil {
			aiDraft = draft.Values
		}
	}

	allRows, err := queryRegisterRows(r, family, q, dateFrom, dateTo, branchIDs, now)
	if err != nil {
		return web.Fail(err)
	}

	total := len(allRows)
	lastPage := max(1, (total+perPage-1)/perPage)
	if page > lastPage {
		page = lastPage
	}
	start := (page - 1) * perPage
	end := min(start+perPage, total)
	pageRows := []map[string]any{}
	if start < total {
		pageRows = allRows[start:end]
	}

	from := 0
	to := 0
	if total > 0 && start < total {
		from = start + 1
		to = end
	}

	membersList, err := familyMemberOptions(r, family, branchIDs)
	if err != nil {
		return web.Fail(err)
	}
	cats, err := model.Query[models.FamilyCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	catPayload := make([]map[string]string, 0, len(cats))
	for _, c := range cats {
		catPayload = append(catPayload, map[string]string{"slug": c.Slug, "name": c.Name})
	}

	allCopy := allRows
	return inertia.Render("Contributions/Index", inertia.Props{
		"aiDraft": aiDraft,
		"contributions": map[string]any{
			"data":         pageRows,
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
			"from":         from,
			"to":           to,
		},
		"filters": map[string]any{
			"date_from":       dateFrom,
			"date_to":         dateTo,
			"member_id":       q.MemberID,
			"category":        nullableString(q.Category),
			"status":          nullableString(q.Status),
			"min_outstanding": q.MinOutstanding,
			"branch_id":       q.BranchID,
			"search":          nullableString(q.Search),
			"per_page":        perPage,
		},
		"summary": inertia.Defer(func(context.Context) (map[string]any, error) {
			return summarizeRegisterRows(allCopy), nil
		}),
		"members":    membersList,
		"categories": catPayload,
		"statuses":   paymentStatusOptions(),
	})
}

func My(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	membership := familymw.CurrentMembership(r)
	if user == nil || family == nil || membership == nil {
		return web.Abort(http.StatusForbidden)
	}

	now := date.Now(r).UTC()
	contribs, err := model.Query[models.Contribution]().
		WhereEq("user_id", user.ID).
		WhereEq("family_id", family.ID).
		With("payments.recorder").
		OrderByDesc("year").
		OrderByDesc("month").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	contribPayload := make([]map[string]any, 0, len(contribs))
	var personalExpected, personalPaid, personalOutstanding int64
	var latestPayment *models.Payment
	var latestBatchTotal map[int64]int64 = make(map[int64]int64)
	var nextContrib *models.Contribution

	for i := range contribs {
		c := &contribs[i]
		paid := c.TotalPaid()
		bal := c.ExpectedAmount - paid
		if bal < 0 {
			bal = 0
		}
		status := c.Status(now)

		paymentsPayload := make([]map[string]any, 0, len(c.Payments))
		for j := range c.Payments {
			p := &c.Payments[j]
			if p.PaymentBatchID != nil {
				latestBatchTotal[*p.PaymentBatchID] += p.Amount
			}
			if latestPayment == nil || p.PaidAt.After(latestPayment.PaidAt) || (p.PaidAt == latestPayment.PaidAt && p.ID > latestPayment.ID) {
				cp := *p
				latestPayment = &cp
			}
			paymentsPayload = append(paymentsPayload, paymentPayload(*p))
		}

		personalExpected += c.ExpectedAmount
		personalPaid += paid
		personalOutstanding += bal

		if bal > 0 {
			if nextContrib == nil || c.Year < nextContrib.Year || (c.Year == nextContrib.Year && c.Month < nextContrib.Month) {
				nextContrib = c
			}
		}

		contribPayload = append(contribPayload, map[string]any{
			"id":              c.ID,
			"year":            c.Year,
			"month":           c.Month,
			"expected_amount": c.ExpectedAmount,
			"total_paid":      paid,
			"balance":         bal,
			"status":          string(status),
			"period_label":    c.PeriodLabel(),
			"due_date":        c.EffectiveDueDate().String(),
			"payments":        paymentsPayload,
		})
	}

	q, _ := r.Query[MyQuery]()
	receiptsPage := 1
	if q.ReceiptsPage > 0 {
		receiptsPage = q.ReceiptsPage
	}
	batchPage, err := model.Query[models.PaymentBatch]().
		WhereEq("family_id", family.ID).
		WhereEq("family_membership_id", membership.ID).
		With("allocations.contribution").
		OrderByDesc("paid_at").
		OrderByDesc("id").
		Paginate(r, pagination.Page{Number: receiptsPage, Size: 20})
	if err != nil {
		return web.Fail(err)
	}

	batchItems := batchPage.Items()
	batchIDs := make([]int64, len(batchItems))
	for i, b := range batchItems {
		batchIDs[i] = b.ID
	}
	reversedSet, err := reversedBatchSet(r, batchIDs)
	if err != nil {
		return web.Fail(err)
	}

	receiptRows := make([]map[string]any, 0, len(batchItems))
	for _, b := range batchItems {
		periodSeen := map[string]bool{}
		periods := []string{}
		for _, a := range b.Allocations {
			if a.Contribution != nil {
				lbl := a.Contribution.PeriodLabel()
				if !periodSeen[lbl] {
					periodSeen[lbl] = true
					periods = append(periods, lbl)
				}
			}
		}
		receiptRows = append(receiptRows, map[string]any{
			"id":             b.ID,
			"receipt_number": b.ReceiptNumber,
			"amount":         b.TotalAmount,
			"paid_at":        b.PaidAt.String(),
			"is_reversed":    reversedSet[b.ID],
			"periods":        periods,
		})
	}

	ent, _ := plans.ForFamily(r, family)
	onlineAvailable := plans.AllowsFrom(ent, plans.OnlinePayments) &&
		family.HasBankDetails() &&
		services.From(r).Paystack.IsConfigured()

	var nextDetails any
	if nextContrib != nil {
		maxAdvance := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 6, 0)
		nextDetails = map[string]any{
			"period_label":   nextContrib.PeriodLabel(),
			"due_date":       nextContrib.EffectiveDueDate().String(),
			"balance":        nextContrib.RemainingAmount(),
			"can_pay_online": nextContrib.Year*12+nextContrib.Month <= int64(maxAdvance.Year()*12+int(maxAdvance.Month())),
		}
	}

	var latestPayload any
	if latestPayment != nil {
		amt := latestPayment.Amount
		if latestPayment.PaymentBatchID != nil {
			amt = latestBatchTotal[*latestPayment.PaymentBatchID]
		}
		latestPayload = map[string]any{
			"paid_at": latestPayment.PaidAt.String(),
			"amount":  amt,
		}
	}

	rate := 0.0
	if personalExpected > 0 {
		rate = math.Round((float64(personalPaid)/float64(personalExpected))*1000) / 10
	}

	receiptFrom, receiptTo := 0, 0
	if batchPage.Total() > 0 && len(batchItems) > 0 {
		receiptFrom = (batchPage.CurrentPage()-1)*batchPage.PerPage() + 1
		receiptTo = receiptFrom + len(batchItems) - 1
	}

	props := inertia.Props{
		"member_id":                 user.ID,
		"next_contribution":         nextDetails,
		"latest_payment":            latestPayload,
		"receipts":                  paginatorPayload(receiptRows, batchPage.CurrentPage(), batchPage.LastPage(), batchPage.PerPage(), batchPage.Total(), receiptFrom, receiptTo),
		"online_payments_available": onlineAvailable,
		"statement_period": map[string]string{
			"date_from": time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02"),
			"date_to":   time.Date(now.Year(), 12, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02"),
		},
		"contributions": contribPayload,
		"personal_stats": map[string]any{
			"total_expected":     personalExpected,
			"total_paid":         personalPaid,
			"total_outstanding":  personalOutstanding,
			"payment_rate":       rate,
			"contribution_count": len(contribPayload),
		},
	}

	if canTotals, err := finance.CanViewTotals(r, user, family); err == nil && canTotals {
		agg, err := familyContributionAggregate(r, family, now)
		if err == nil {
			props["family_aggregate"] = agg
		}
	}

	return inertia.Render("Contributions/My", props)
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	contrib, err := model.FromRoute[models.Contribution](r, "contribution")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewContribution(&contrib)); err != nil {
		return web.Fail(err)
	}

	if user.ID != contrib.UserID {
		if err := finance.EnsureBranchAccessible(r, user, family, contrib.BranchID, false); err != nil {
			return web.Abort(http.StatusForbidden)
		}
	}

	if err := model.Load(r, &contrib, "user", "payments.recorder"); err != nil {
		return web.Fail(err)
	}

	var membership *models.FamilyMembership
	if contrib.FamilyID != nil {
		if m, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", *contrib.FamilyID).
			WhereEq("user_id", contrib.UserID).
			With("family_category").
			First(r); err == nil {
			membership = &m
		}
	}

	canRecord := user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
		user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)
	ent, _ := plans.ForFamily(r, family)
	canEmail := canRecord && plans.AllowsFrom(ent, plans.EmailReminders)
	canWA := canRecord && plans.AllowsFrom(ent, plans.WhatsappReminders)
	canPush := canRecord && plans.AllowsFrom(ent, plans.WebPushReminders)

	now := date.Now(r).UTC()
	paid := contrib.TotalPaid()
	bal := contrib.RemainingAmount()
	status := contrib.Status(now)

	paymentsPayload := make([]map[string]any, 0, len(contrib.Payments))
	for _, p := range contrib.Payments {
		paymentsPayload = append(paymentsPayload, paymentPayload(p))
	}

	deliveriesPayload := []map[string]any{}
	if canRecord {
		deliveriesPayload, _ = loadReminderDeliveries(r, &contrib, bal)
	}

	var userPayload map[string]any
	if contrib.User != nil {
		pushSub, _ := model.Query[models.PushSubscription]().
			WhereEq("subscribable_type", model.MorphName[models.User]()).
			WhereEq("subscribable_id", contrib.User.ID).
			Exists(r)
		var catLabel *string
		if membership != nil {
			catLabel = membership.CategoryLabel()
		}
		userPayload = map[string]any{
			"id":                  contrib.User.ID,
			"name":                contrib.User.Name,
			"email":               contrib.User.Email,
			"category":            catLabel,
			"whatsapp_verified":   contrib.User.WhatsappVerifiedAt != nil,
			"web_push_subscribed": pushSub,
		}
	}

	return inertia.Render("Contributions/Show", inertia.Props{
		"contribution": map[string]any{
			"id":              contrib.ID,
			"year":            contrib.Year,
			"month":           contrib.Month,
			"expected_amount": contrib.ExpectedAmount,
			"total_paid":      paid,
			"balance":         bal,
			"status":          string(status),
			"period_label":    contrib.PeriodLabel(),
			"due_date":        contrib.EffectiveDueDate().String(),
			"payments":        paymentsPayload,
			"user":            userPayload,
		},
		"can_record_payment":         canRecord,
		"can_send_email_reminder":    canEmail,
		"can_send_whatsapp_reminder": canWA,
		"can_send_web_push_reminder": canPush,
		"reminder_deliveries":        deliveriesPayload,
	})
}

func Generate(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreateContribution()); err != nil {
		return web.Fail(err)
	}

	body, _ := r.Bind[GenerateInput]()
	now := date.Now(r).UTC()
	year := now.Year()
	month := int(now.Month())
	if body.Year != nil && *body.Year >= 2000 && *body.Year <= 2100 {
		year = *body.Year
	}
	if body.Month != nil && *body.Month >= 1 && *body.Month <= 12 {
		month = *body.Month
	}

	if err := generateForFamily(r, family, year, month); err != nil {
		return web.Fail(err)
	}

	label := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Format("January 2006")
	return web.Back().With("success", fmt.Sprintf("Contributions generated for %s.", label))
}

func generateForFamily(ctx context.Context, family *models.Family, year, month int) error {
	var defaultBranchID *int64
	if family.BranchesEnabled {
		if br, err := model.Query[models.FamilyBranch]().
			WhereEq("family_id", family.ID).
			OrderByDesc("is_head_office").
			OrderBy("id").
			First(ctx); err == nil {
			id := br.ID
			defaultBranchID = &id
		}
	}

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("family_category", "user").
		Get(ctx)
	if err != nil {
		return err
	}

	dueDay := int(family.DueDay)
	if dueDay < 1 {
		dueDay = models.ContributionDueDay
	}
	dueDate := models.ContributionDueDateForMonth(year, month, dueDay)

	for _, m := range memberships {
		if m.User == nil {
			continue
		}
		amountPtr := m.MonthlyAmount()
		if amountPtr == nil || *amountPtr < 1 {
			continue
		}
		var branchID *int64
		if family.BranchesEnabled {
			branchID = m.PrimaryBranchID
			if branchID == nil {
				branchID = defaultBranchID
			}
		}

		attrs := db.Values{
			"expected_amount": *amountPtr,
			"due_date":        dueDate.String(),
		}
		if branchID != nil {
			attrs["branch_id"] = *branchID
		}
		if m.FamilyCategoryID != nil {
			attrs["family_category_id"] = *m.FamilyCategoryID
		}
		if lbl := m.CategoryLabel(); lbl != nil {
			attrs["category_name"] = *lbl
		}
		if m.FamilyCategory != nil {
			attrs["category_slug"] = m.FamilyCategory.Slug
			attrs["category_amount"] = m.FamilyCategory.MonthlyAmount
		} else if m.Category != nil {
			attrs["category_slug"] = string(*m.Category)
			attrs["category_amount"] = *amountPtr
		}

		_, _, err := model.FirstOrCreate[models.Contribution](ctx, db.Values{
			"family_id": family.ID,
			"user_id":   m.User.ID,
			"year":      year,
			"month":     month,
		}, attrs)
		if err != nil {
			return err
		}
	}

	scorer := paymentrisk.NewScoreFamilyPaymentRisk(nil, nil, nil)
	_, _ = scorer.Handle(ctx, family, year, month)
	return nil
}

func queryRegisterRows(ctx context.Context, family *models.Family, q IndexQuery, dateFrom, dateTo string, branchIDs []int64, now time.Time) ([]map[string]any, error) {
	if branchIDs != nil && len(branchIDs) == 0 {
		return []map[string]any{}, nil
	}

	cq := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		Where("due_date", ">=", dateFrom).
		Where("due_date", "<=", dateTo).
		With("user")
	if q.MemberID != nil && *q.MemberID > 0 {
		cq = cq.WhereEq("user_id", *q.MemberID)
	}
	if q.Category != "" {
		cq = cq.WhereEq("category_slug", q.Category)
	}
	if branchIDs != nil {
		cq = cq.WhereIn("branch_id", branchIDs)
	}
	contribs, err := cq.OrderByDesc("year").OrderByDesc("month").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(contribs) == 0 {
		return []map[string]any{}, nil
	}

	ids := make([]int64, len(contribs))
	for i, c := range contribs {
		ids[i] = c.ID
	}
	paidMap, err := effectivePaidMap(ctx, ids)
	if err != nil {
		return nil, err
	}

	memberships, _ := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		With("family_category").
		Get(ctx)
	memByUser := make(map[int64]models.FamilyMembership, len(memberships))
	for _, m := range memberships {
		memByUser[m.UserID] = m
	}

	searchLower := strings.ToLower(strings.TrimSpace(q.Search))
	today := date.Of(now)
	rows := make([]map[string]any, 0, len(contribs))
	for _, c := range contribs {
		paid := paidMap[c.ID]
		bal := c.ExpectedAmount - paid
		if bal < 0 {
			bal = 0
		}
		status := enums.PaymentStatusUnpaid
		if paid >= c.ExpectedAmount {
			status = enums.PaymentStatusPaid
		} else if today.After(c.EffectiveDueDate()) {
			status = enums.PaymentStatusOverdue
		} else if paid > 0 {
			status = enums.PaymentStatusPartial
		}

		if q.Status != "" && string(status) != q.Status {
			continue
		}
		if q.MinOutstanding != nil && bal < *q.MinOutstanding {
			continue
		}

		memberName := ""
		if m, ok := memByUser[c.UserID]; ok {
			memberName = m.DisplayName()
		}
		if memberName == "" && c.User != nil {
			memberName = c.User.Name
		}

		catName := c.CategoryName
		if catName == nil {
			if m, ok := memByUser[c.UserID]; ok {
				catName = m.CategoryLabel()
			}
		}

		if searchLower != "" {
			if !strings.Contains(strings.ToLower(memberName), searchLower) &&
				!strings.Contains(strings.ToLower(c.PeriodLabel()), searchLower) {
				continue
			}
		}

		rows = append(rows, map[string]any{
			"id":              c.ID,
			"user_id":         c.UserID,
			"member_name":     memberName,
			"category":        catName,
			"category_slug":   c.CategorySlug,
			"year":            c.Year,
			"month":           c.Month,
			"period_label":    c.PeriodLabel(),
			"due_date":        c.EffectiveDueDate().String(),
			"expected_amount": c.ExpectedAmount,
			"total_paid":      paid,
			"balance":         bal,
			"status":          string(status),
			"status_label":    status.Label(),
		})
	}
	return rows, nil
}

func summarizeRegisterRows(rows []map[string]any) map[string]any {
	var expected, paid, outstanding int64
	counts := map[string]int{
		string(enums.PaymentStatusPaid):    0,
		string(enums.PaymentStatusPartial): 0,
		string(enums.PaymentStatusUnpaid):  0,
		string(enums.PaymentStatusOverdue): 0,
	}
	for _, r := range rows {
		expected += r["expected_amount"].(int64)
		paid += r["total_paid"].(int64)
		outstanding += r["balance"].(int64)
		counts[r["status"].(string)]++
	}
	rate := 0.0
	if expected > 0 {
		rate = math.Round((float64(paid)/float64(expected))*1000) / 10
	}
	return map[string]any{
		"total_expected":    expected,
		"total_paid":        paid,
		"total_outstanding": outstanding,
		"collection_rate":   rate,
		"record_count":      len(rows),
		"status_counts":     counts,
	}
}

func familyContributionAggregate(ctx context.Context, family *models.Family, now time.Time) (map[string]any, error) {
	contribs, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("year", int64(now.Year())).
		WhereEq("month", int64(now.Month())).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(contribs))
	var expected int64
	for i, c := range contribs {
		ids[i] = c.ID
		expected += c.ExpectedAmount
	}
	paidMap, err := effectivePaidMap(ctx, ids)
	if err != nil {
		return nil, err
	}
	var collected int64
	for _, p := range paidMap {
		collected += p
	}
	rate := 0.0
	if expected > 0 {
		rate = math.Round((float64(collected)/float64(expected))*1000) / 10
	}
	return map[string]any{
		"total_expected":    expected,
		"total_collected":   collected,
		"total_outstanding": expected - collected,
		"collection_rate":   rate,
		"period_label":      now.Format("January 2006"),
	}, nil
}

func loadReminderDeliveries(ctx context.Context, contrib *models.Contribution, balance int64) ([]map[string]any, error) {
	deliveries, err := model.Query[models.ContributionReminderDelivery]().
		WhereEq("contribution_id", contrib.ID).
		OrderByDesc("id").
		Limit(30).
		Get(ctx)
	if err != nil {
		return []map[string]any{}, err
	}

	out := make([]map[string]any, 0, len(deliveries))
	for _, d := range deliveries {
		providerStatus, errorCode := "", ""
		if d.ProviderMessageID != nil && *d.ProviderMessageID != "" {
			if msg, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", *d.ProviderMessageID).First(ctx); err == nil {
				providerStatus = msg.Status
				if msg.ErrorCode != nil {
					errorCode = *msg.ErrorCode
				}
			}
		}
		displayStatus := d.DisplayStatus(providerStatus)
		canRetry := balance > 0 &&
			slices.Contains([]string{"mail", "whatsapp", "webpush"}, d.Channel) &&
			slices.Contains([]string{"reminder", "follow_up"}, d.ReminderType) &&
			slices.Contains([]string{"failed", "unconfirmed"}, displayStatus)
		out = append(out, map[string]any{
			"id":             d.ID,
			"type":           d.ReminderType,
			"channel":        d.Channel,
			"status":         displayStatus,
			"created_at":     d.CreatedAt.UTC().Format(time.RFC3339),
			"failure_reason": d.FailureReason(providerStatus, errorCode),
			"can_retry":      canRetry,
		})
	}
	return out, nil
}

func familyMemberOptions(ctx context.Context, family *models.Family, branchIDs []int64) ([]map[string]any, error) {
	if branchIDs != nil && len(branchIDs) == 0 {
		return []map[string]any{}, nil
	}
	q := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user")
	if branchIDs != nil {
		q = q.WhereIn("primary_branch_id", branchIDs)
	}
	mems, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(mems))
	for _, m := range mems {
		out = append(out, map[string]any{"id": m.UserID, "name": m.DisplayName()})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]["name"].(string)) < strings.ToLower(out[j]["name"].(string))
	})
	return out, nil
}

func effectivePaidMap(ctx context.Context, contribIDs []int64) (map[int64]int64, error) {
	res := make(map[int64]int64, len(contribIDs))
	if len(contribIDs) == 0 {
		return res, nil
	}
	placeholders := make([]byte, 0, len(contribIDs)*2-1)
	args := make([]any, 0, len(contribIDs)+1)
	for i, id := range contribIDs {
		if i > 0 {
			placeholders = append(placeholders, ',')
		}
		placeholders = append(placeholders, '?')
		args = append(args, id)
	}
	args = append(args, audit.MorphPaymentBatch)
	type row struct {
		ContributionID int64 `db:"contribution_id"`
		Paid           int64 `db:"paid"`
	}
	rows, err := db.Select[row](ctx,
		"SELECT contribution_id, COALESCE(SUM(amount), 0) AS paid FROM payments "+
			"WHERE contribution_id IN ("+string(placeholders)+") "+
			"AND (payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id)) "+
			"GROUP BY contribution_id",
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		res[r.ContributionID] = r.Paid
	}
	return res, nil
}

func reversedBatchSet(ctx context.Context, batchIDs []int64) (map[int64]bool, error) {
	set := make(map[int64]bool, len(batchIDs))
	if len(batchIDs) == 0 {
		return set, nil
	}
	revs, err := model.Query[models.FinancialReversal]().
		WhereEq("reversible_type", audit.MorphPaymentBatch).
		WhereIn("reversible_id", batchIDs).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, rv := range revs {
		set[rv.ReversibleID] = true
	}
	return set, nil
}

func paymentPayload(p models.Payment) map[string]any {
	var recID any
	var recName any
	if p.Recorder != nil {
		recID = p.Recorder.ID
		recName = p.Recorder.Name
	}
	return map[string]any{
		"id":      p.ID,
		"amount":  p.Amount,
		"paid_at": p.PaidAt.String(),
		"notes":   p.Notes,
		"recorder": map[string]any{
			"id":   recID,
			"name": recName,
		},
		"created_at": p.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func paymentStatusOptions() []map[string]string {
	statuses := []enums.PaymentStatus{
		enums.PaymentStatusPaid,
		enums.PaymentStatusPartial,
		enums.PaymentStatusUnpaid,
		enums.PaymentStatusOverdue,
	}
	out := make([]map[string]string, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, map[string]string{"value": string(s), "label": s.Label()})
	}
	return out
}

func paginatorPayload(data []map[string]any, currentPage, lastPage, perPage, total, from, to int) map[string]any {
	return map[string]any{
		"data":         data,
		"current_page": currentPage,
		"last_page":    lastPage,
		"per_page":     perPage,
		"total":        total,
		"from":         from,
		"to":           to,
	}
}

func nullableString(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	t := strings.TrimSpace(s)
	return &t
}
