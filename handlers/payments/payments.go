package payments

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/policies"
	"app/services"
)

type IndexQuery struct {
	BranchID *int64 `json:"branch_id"`
	Receipt  int64  `json:"receipt"`
}

type CreateQuery struct {
	AIDraft string `json:"ai_draft"`
}

type PaymentInput struct {
	MemberID       int64   `json:"member_id"`
	Amount         int64   `json:"amount"`
	PaidAt         string  `json:"paid_at"`
	Notes          *string `json:"notes"`
	Method         *string `json:"method"`
	Reference      *string `json:"reference"`
	IdempotencyKey *string `json:"idempotency_key"`
	ReviewToken    *string `json:"review_token"`
	TargetYear     *int64  `json:"target_year"`
	TargetMonth    *int64  `json:"target_month"`
}

func (f *PaymentInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MemberID, rule.Required, rule.Min(1)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.PaidAt, rule.Required, rule.Date),
		rule.Field(&f.Notes, rule.Max(500)),
		rule.Field(&f.Method, rule.In(
			string(enums.PaymentMethodCash),
			string(enums.PaymentMethodBankTransfer),
			string(enums.PaymentMethodPaystack),
			string(enums.PaymentMethodOther),
		)),
		rule.Field(&f.Reference, rule.Max(255)),
		rule.Field(&f.ReviewToken, rule.Max(16000)),
		rule.Field(&f.TargetYear, rule.Min(2020), rule.Max(2100)),
		rule.Field(&f.TargetMonth, rule.Min(1), rule.Max(12)),
	)
}

type reviewPayload struct {
	Fingerprint string                   `json:"fingerprint"`
	ExpiresAt   int64                    `json:"expires_at"`
	Allocations []finance.AllocationLine `json:"allocations"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePayment()); err != nil {
		return web.Fail(err)
	}

	q, _ := r.Query[IndexQuery]()
	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, q.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	members, err := loadPayingMembers(r, family, branchIDs)
	if err != nil {
		return web.Fail(err)
	}

	receipts, err := loadReceipts(r, user, family, branchIDs, q.Receipt)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Payments/Index", inertia.Props{
		"members":  members,
		"receipts": receipts,
	})
}

func Create(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePayment()); err != nil {
		return web.Fail(err)
	}

	member, err := model.FromRoute[models.User](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", member.ID).
		WhereNull("archived_at").
		With("family_category").
		First(r)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := finance.EnsureBranchAccessible(r, user, family, membership.PrimaryBranchID, false); err != nil {
		return web.Abort(http.StatusForbidden)
	}

	q, _ := r.Query[CreateQuery]()
	var aiDraftValues any
	idempotencyKey := uuid.New().String()
	if q.AIDraft != "" {
		draft, err := services.From(r).AiDrafts.Read(r, q.AIDraft, user, family, enums.AiActionKindPayment)
		if err != nil {
			return web.Fail(err)
		}
		if draft != nil {
			if mid, ok := draft.Values["member_id"].(int64); ok && mid != member.ID {
				return web.Abort(http.StatusForbidden)
			}
			aiDraftValues = draft.Values
			idempotencyKey = draft.Key
		}
	}

	now := date.Now(r).UTC()
	contribs, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", member.ID).
		With("payments").
		OrderBy("year").
		OrderBy("month").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	pending := make([]map[string]any, 0)
	for _, c := range contribs {
		bal := c.RemainingAmount()
		if bal <= 0 {
			continue
		}
		pending = append(pending, map[string]any{
			"id":              c.ID,
			"year":            c.Year,
			"month":           c.Month,
			"expected_amount": c.ExpectedAmount,
			"total_paid":      c.TotalPaid(),
			"balance":         bal,
			"status":          string(c.Status(now)),
			"period_label":    c.PeriodLabel(),
		})
	}

	monthlyAmount := int64(0)
	if amt := membership.MonthlyAmount(); amt != nil {
		monthlyAmount = *amt
	}

	cats, err := model.Query[models.FamilyCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("sort_order").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	catOptions := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		catOptions = append(catOptions, map[string]any{
			"value": c.ID,
			"label": fmt.Sprintf("%s (%s %d/month)", c.Name, family.Currency, c.MonthlyAmount),
		})
	}

	var legacyCat *string
	if membership.Category != nil {
		s := string(*membership.Category)
		legacyCat = &s
	}

	return inertia.Render("Payments/Create", inertia.Props{
		"member": map[string]any{
			"id":             member.ID,
			"name":           membership.DisplayName(),
			"email":          member.Email,
			"category":       legacyCat,
			"category_label": membership.CategoryLabel(),
		},
		"pending_contributions": pending,
		"category_amount":       monthlyAmount,
		"formatted_amount":      formatCurrency(monthlyAmount, family.Currency),
		"categories":            catOptions,
		"paymentMethods":        paymentMethodOptions(),
		"aiDraft":               aiDraftValues,
		"idempotencyKey":        idempotencyKey,
	})
}

func Review(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePayment()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[PaymentInput]()
	if err != nil {
		return web.Fail(err)
	}
	if form.IdempotencyKey == nil || strings.TrimSpace(*form.IdempotencyKey) == "" {
		return web.Invalid("idempotency_key", "A payment request key is required.")
	}

	member, membership, err := resolvePayingMember(r, family, form.MemberID)
	if err != nil {
		return web.Invalid("member_id", err.Error())
	}
	if err := finance.EnsureBranchAccessible(r, user, family, membership.PrimaryBranchID, false); err != nil {
		return web.Abort(http.StatusForbidden)
	}

	if err := checkAdvanceCap(date.Now(r).UTC(), form.TargetYear, form.TargetMonth); err != nil {
		return web.Invalid("target_month", err.Error())
	}

	preview, err := finance.PreviewPaymentAllocation(r, &member, family, membership, form.Amount, form.TargetYear, form.TargetMonth)
	if err != nil {
		return web.Invalid("amount", err.Error())
	}

	duplicate := false
	if form.Reference != nil && strings.TrimSpace(*form.Reference) != "" {
		duplicate, _ = model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			WhereEq("reference", strings.TrimSpace(*form.Reference)).
			Exists(r)
	}

	now := date.Now(r).UTC()
	rp := reviewPayload{
		Fingerprint: reviewFingerprint(family.ID, user.ID, form),
		ExpiresAt:   now.Add(15 * time.Minute).Unix(),
		Allocations: preview.Allocations,
	}
	raw, err := json.Marshal(rp)
	if err != nil {
		return web.Fail(err)
	}
	token, err := crypt.EncryptString(r, string(raw))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"allocations":        preview.Allocations,
		"outstanding":        preview.Outstanding,
		"advance":            preview.Advance,
		"possible_duplicate": duplicate,
		"token":              token,
	})
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.CreatePayment()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[PaymentInput]()
	if err != nil {
		return web.Fail(err)
	}

	member, membership, err := resolvePayingMember(r, family, form.MemberID)
	if err != nil {
		return web.Invalid("member_id", err.Error())
	}
	if err := finance.EnsureBranchAccessible(r, user, family, membership.PrimaryBranchID, false); err != nil {
		return web.Abort(http.StatusForbidden)
	}
	if form.ReviewToken == nil || strings.TrimSpace(*form.ReviewToken) == "" ||
		form.IdempotencyKey == nil || strings.TrimSpace(*form.IdempotencyKey) == "" {
		return web.Invalid("review", "Review the payment before recording it.")
	}

	plain, err := crypt.DecryptString(r, *form.ReviewToken)
	if err != nil {
		return web.Invalid("review", "The payment review is invalid. Review it again.")
	}
	var rp reviewPayload
	if err := json.Unmarshal([]byte(plain), &rp); err != nil {
		return web.Invalid("review", "The payment review is invalid. Review it again.")
	}
	expectedFP := reviewFingerprint(family.ID, user.ID, form)
	if subtle.ConstantTimeCompare([]byte(expectedFP), []byte(rp.Fingerprint)) != 1 {
		return web.Invalid("review", "The payment details changed or the review expired. Review it again.")
	}

	paidAt, err := date.Parse(form.PaidAt)
	if err != nil {
		return web.Invalid("paid_at", "Please enter a valid date.")
	}

	method := enums.PaymentMethodCash
	if form.Method != nil && *form.Method != "" {
		method = enums.PaymentMethod(*form.Method)
	}
	expiresAt := time.Unix(rp.ExpiresAt, 0).UTC()

	batch, err := finance.CreateBatch(r, finance.CreateBatchInput{
		Member:              &member,
		Family:              family,
		RecordedBy:          user,
		Amount:              form.Amount,
		PaidAt:              paidAt,
		Method:              method,
		Source:              enums.PaymentSourceManual,
		Reference:           form.Reference,
		Notes:               form.Notes,
		TargetYear:          form.TargetYear,
		TargetMonth:         form.TargetMonth,
		IdempotencyKey:      strings.TrimSpace(*form.IdempotencyKey),
		ExpectedAllocations: rp.Allocations,
		ReviewExpiresAt:     &expiresAt,
	})
	if err != nil {
		return web.Invalid("payment", err.Error())
	}

	reversed, _ := model.Query[models.FinancialReversal]().
		WhereEq("reversible_type", audit.MorphPaymentBatch).
		WhereEq("reversible_id", batch.ID).
		Exists(r)
	formattedAmount := formatCurrency(batch.TotalAmount, family.Currency)
	msg := fmt.Sprintf("Receipt #%d: %s recorded for %s.", batch.ReceiptNumber, formattedAmount, batch.MemberName)
	if reversed {
		msg = fmt.Sprintf("Receipt #%d for %s was recorded and later reversed.", batch.ReceiptNumber, formattedAmount)
	}

	return web.Redirect(fmt.Sprintf("/f/%s/payments?receipt=%d", family.Slug, batch.ID)).With("success", msg)
}

func loadPayingMembers(r *web.Request, family *models.Family, branchIDs []int64) ([]map[string]any, error) {
	if branchIDs != nil && len(branchIDs) == 0 {
		return []map[string]any{}, nil
	}
	q := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		WhereRaw("(family_category_id IS NOT NULL OR category IS NOT NULL)").
		With("family_category", "user")
	if branchIDs != nil {
		q = q.WhereIn("primary_branch_id", branchIDs)
	}
	mems, err := q.Get(r)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(mems))
	for _, m := range mems {
		email := ""
		uid := m.UserID
		if m.User != nil {
			email = m.User.Email
			uid = m.User.ID
		}
		var legacyCat *string
		if m.Category != nil {
			s := string(*m.Category)
			legacyCat = &s
		}
		amt := int64(0)
		if a := m.MonthlyAmount(); a != nil {
			amt = *a
		}
		out = append(out, map[string]any{
			"id":             uid,
			"name":           m.DisplayName(),
			"email":          email,
			"category":       legacyCat,
			"category_label": m.CategoryLabel(),
			"monthly_amount": amt,
		})
	}
	slices.SortFunc(out, func(a, b map[string]any) int {
		return strings.Compare(strings.ToLower(a["name"].(string)), strings.ToLower(b["name"].(string)))
	})
	return out, nil
}

func loadReceipts(r *web.Request, user *models.User, family *models.Family, branchIDs []int64, focusReceiptID int64) ([]map[string]any, error) {
	if branchIDs != nil && len(branchIDs) == 0 {
		return []map[string]any{}, nil
	}
	q := model.Query[models.PaymentBatch]().
		WhereEq("family_id", family.ID).
		With("recorder", "membership.user", "receipt_deliveries")
	if branchIDs != nil {
		q = q.WhereIn("branch_id", branchIDs)
	}
	batches, err := q.OrderByDesc("paid_at").OrderByDesc("id").Limit(50).Get(r)
	if err != nil {
		return nil, err
	}
	if focusReceiptID > 0 {
		slices.SortStableFunc(batches, func(a, b models.PaymentBatch) int {
			if a.ID == focusReceiptID && b.ID != focusReceiptID {
				return -1
			}
			if b.ID == focusReceiptID && a.ID != focusReceiptID {
				return 1
			}
			return 0
		})
	}

	batchIDs := make([]int64, len(batches))
	for i, b := range batches {
		batchIDs[i] = b.ID
	}
	allocCounts := map[int64]int{}
	if len(batchIDs) > 0 {
		type countRow struct {
			PaymentBatchID int64 `db:"payment_batch_id"`
			Cnt            int   `db:"cnt"`
		}
		if rows, err := db.Select[countRow](r,
			"SELECT payment_batch_id, COUNT(*) AS cnt FROM payments WHERE payment_batch_id IN ("+int64Placeholders(len(batchIDs))+") GROUP BY payment_batch_id",
			toAnySlice(batchIDs)...,
		); err == nil {
			for _, row := range rows {
				allocCounts[row.PaymentBatchID] = row.Cnt
			}
		}
	}
	revs := map[int64]models.FinancialReversal{}
	if len(batchIDs) > 0 {
		revRows, _ := model.Query[models.FinancialReversal]().
			WhereEq("reversible_type", audit.MorphPaymentBatch).
			WhereIn("reversible_id", batchIDs).
			Get(r)
		for _, rv := range revRows {
			revs[rv.ReversibleID] = rv
		}
	}

	out := make([]map[string]any, 0, len(batches))
	for _, b := range batches {
		rev, isReversed := revs[b.ID]
		var revReason *string
		if isReversed {
			revReason = &rev.Reason
		}
		var recName *string
		if b.Recorder != nil {
			n := b.Recorder.Name
			recName = &n
		}
		canReverse := !isReversed && policies.ReversePaymentBatch(&b)(r, user) == nil

		deliveries := make([]map[string]any, 0, len(b.ReceiptDeliveries))
		for _, d := range b.ReceiptDeliveries {
			providerStatus, errorCode := "", ""
			if d.ProviderMessageID != nil && *d.ProviderMessageID != "" {
				if msg, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", *d.ProviderMessageID).First(r); err == nil {
					providerStatus = msg.Status
					if msg.ErrorCode != nil {
						errorCode = *msg.ErrorCode
					}
				}
			}
			disp := d.DisplayStatus(providerStatus)
			canRetry := !isReversed &&
				b.Membership != nil && b.Membership.User != nil && !b.Membership.IsArchived() &&
				slices.Contains([]string{"mail", "whatsapp"}, d.Channel) &&
				slices.Contains([]string{"failed", "unconfirmed"}, disp)
			deliveries = append(deliveries, map[string]any{
				"id":             d.ID,
				"channel":        d.Channel,
				"status":         disp,
				"failure_reason": d.FailureReason(providerStatus, errorCode),
				"can_retry":      canRetry,
			})
		}

		out = append(out, map[string]any{
			"id":                b.ID,
			"receipt_number":    b.ReceiptNumber,
			"member_name":       b.MemberName,
			"total_amount":      b.TotalAmount,
			"paid_at":           b.PaidAt.String(),
			"method":            b.Method.Label(),
			"source":            b.Source.Label(),
			"reference":         b.Reference,
			"recorded_by":       recName,
			"allocations_count": allocCounts[b.ID],
			"is_reversed":       isReversed,
			"reversal_reason":   revReason,
			"can_reverse":       canReverse,
			"deliveries":        deliveries,
		})
	}
	return out, nil
}

func resolvePayingMember(r *web.Request, family *models.Family, memberID int64) (models.User, *models.FamilyMembership, error) {
	member, err := model.Query[models.User]().WhereEq("id", memberID).First(r)
	if err != nil {
		return models.User{}, nil, fmt.Errorf("The selected member does not exist.")
	}
	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", member.ID).
		WhereNull("archived_at").
		With("family_category").
		First(r)
	if err != nil {
		return models.User{}, nil, fmt.Errorf("The selected member does not belong to this family.")
	}
	if membership.MonthlyAmount() == nil {
		return models.User{}, nil, fmt.Errorf("This member does not have a contribution category assigned.")
	}
	return member, &membership, nil
}

func reviewFingerprint(familyID, userID int64, f PaymentInput) string {
	method := string(enums.PaymentMethodCash)
	if f.Method != nil && *f.Method != "" {
		method = *f.Method
	}
	payload, _ := json.Marshal([]any{
		familyID, userID, f.MemberID, f.Amount, f.PaidAt, method,
		f.Reference, f.Notes, f.TargetYear, f.TargetMonth, f.IdempotencyKey,
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func checkAdvanceCap(now time.Time, targetYear, targetMonth *int64) error {
	if targetYear == nil || targetMonth == nil {
		return nil
	}
	maxDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 6, 0)
	if (*targetYear)*100+*targetMonth > int64(maxDate.Year()*100+int(maxDate.Month())) {
		return fmt.Errorf("Advance payments are limited to 6 months ahead.")
	}
	return nil
}

func paymentMethodOptions() []map[string]string {
	methods := []enums.PaymentMethod{
		enums.PaymentMethodCash,
		enums.PaymentMethodBankTransfer,
		enums.PaymentMethodPaystack,
		enums.PaymentMethodOther,
	}
	out := make([]map[string]string, 0, len(methods))
	for _, m := range methods {
		out = append(out, map[string]string{"value": string(m), "label": m.Label()})
	}
	return out
}

func formatCurrency(amount int64, currency string) string {
	if currency == "" {
		currency = "NGN"
	}
	return fmt.Sprintf("%s %d.00", currency, amount)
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
