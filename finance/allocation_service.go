package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
	"app/reconciliation"
)

var dispatchPaymentReceipt = func(context.Context, int64, string) error {
	return errors.New("payment receipt dispatcher is not registered")
}

// RegisterPaymentReceiptDispatcher keeps ledger reads independent of the jobs that send receipts.
func RegisterPaymentReceiptDispatcher(dispatch func(context.Context, int64, string) error) {
	dispatchPaymentReceipt = dispatch
}

// CreateBatchInput holds parameters for recording an immutable payment batch with FIFO contribution allocation.
type CreateBatchInput struct {
	Member              *models.User
	Family              *models.Family
	RecordedBy          *models.User
	Amount              int64
	PaidAt              date.Date
	Method              enums.PaymentMethod
	Source              enums.PaymentSource
	Reference           *string
	Notes               *string
	TargetYear          *int64
	TargetMonth         *int64
	IdempotencyKey      string
	Replaces            *models.PaymentBatch
	ExpectedAllocations []AllocationLine
	ReviewExpiresAt     *time.Time
}

// ErrPaymentIdempotencyMismatch is returned when a payment idempotency key is reused with different details.
var ErrPaymentIdempotencyMismatch = errors.New("this payment request key was already used for different details")

// CreateBatch atomically allocates a payment batch across a member's contributions with idempotency,
// period locking, receipt numbering, 6-month advance cap, and receipt delivery queuing.
func CreateBatch(ctx context.Context, input CreateBatchInput) (*models.PaymentBatch, error) {
	if input.Family == nil {
		return nil, errors.New("a family context is required to allocate a payment")
	}
	if input.Member == nil || input.RecordedBy == nil {
		return nil, errors.New("member and recorder are required")
	}
	if input.Amount < 1 {
		return nil, errors.New("the payment amount must be at least one whole currency unit")
	}
	if input.Method == "" {
		input.Method = enums.PaymentMethodCash
	}
	if input.Source == "" {
		input.Source = enums.PaymentSourceManual
	}
	if input.IdempotencyKey == "" {
		input.IdempotencyKey = uuid.New().String()
	}

	var result *models.PaymentBatch
	var receiptChannels []string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		receiptChannels = nil
		lockedFamily, err := model.Query[models.Family]().
			WhereEq("id", input.Family.ID).
			LockForUpdate().
			First(ctx)
		if err != nil {
			return err
		}

		// Idempotent replay check.
		existing, err := model.Query[models.PaymentBatch]().
			WhereEq("family_id", lockedFamily.ID).
			WhereEq("idempotency_key", input.IdempotencyKey).
			With("membership").
			LockForUpdate().
			First(ctx)
		if err == nil {
			allocs, err := model.Query[models.Payment]().WhereEq("payment_batch_id", existing.ID).LockForUpdate().Get(ctx)
			if err != nil {
				return err
			}
			existing.Allocations = allocs
			if err := verifyBatchReplayMatch(&existing, input); err != nil {
				return err
			}
			if input.ExpectedAllocations != nil {
				if err := verifyReviewedReplay(ctx, &existing, input); err != nil {
					return err
				}
			}
			result = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if input.ReviewExpiresAt != nil && input.ReviewExpiresAt.Before(date.Now(ctx).UTC()) {
			return errors.New("the payment details changed or the review expired; review it again")
		}

		if err := reconciliation.EnsureDateIsWritable(ctx, lockedFamily.ID, input.PaidAt); err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		maxDate := addMonthsNoOverflow(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), 6)
		maxPeriod := int64(maxDate.Year()*100) + int64(maxDate.Month())
		if input.TargetYear != nil && input.TargetMonth != nil {
			if (*input.TargetYear)*100+*input.TargetMonth > maxPeriod {
				return errors.New("the payment exceeds the six-month advance-payment limit")
			}
		}

		membership, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", lockedFamily.ID).
			WhereEq("user_id", input.Member.ID).
			WhereNull("archived_at").
			With("user").
			With("family_category").
			LockForUpdate().
			First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("the selected member does not belong to the active family")
		}
		if err != nil {
			return err
		}

		if input.Replaces != nil {
			if input.Replaces.FamilyID != lockedFamily.ID ||
				input.Replaces.FamilyMembershipID == nil ||
				*input.Replaces.FamilyMembershipID != membership.ID {
				return errors.New("a corrected receipt must replace a receipt for the same family membership")
			}
		}

		var maxReceipt int64
		lastBatch, err := model.Query[models.PaymentBatch]().
			WhereEq("family_id", lockedFamily.ID).
			OrderByDesc("receipt_number").
			LockForUpdate().
			First(ctx)
		if err == nil {
			maxReceipt = lastBatch.ReceiptNumber
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		var branchID *int64
		if lockedFamily.BranchesEnabled {
			if membership.PrimaryBranchID != nil {
				id := *membership.PrimaryBranchID
				branchID = &id
			} else if head, err := model.Query[models.FamilyBranch]().
				WhereEq("family_id", lockedFamily.ID).
				OrderByDesc("is_head_office").
				OrderBy("id").
				First(ctx); err == nil {
				id := head.ID
				branchID = &id
			}
		}

		actorID := input.RecordedBy.ID
		mid := membership.ID
		batch := models.PaymentBatch{
			FamilyID:           lockedFamily.ID,
			BranchID:           branchID,
			FamilyMembershipID: &mid,
			MemberName:         membership.DisplayName(),
			TotalAmount:        input.Amount,
			PaidAt:             input.PaidAt,
			Method:             input.Method,
			Source:             input.Source,
			Reference:          input.Reference,
			RecordedBy:         &actorID,
			Notes:              input.Notes,
			ReceiptNumber:      maxReceipt + 1,
			IdempotencyKey:     input.IdempotencyKey,
		}
		if err := model.Create(ctx, &batch); err != nil {
			return err
		}
		if _, err := audit.RecordPaymentBatchPosted(ctx, &batch); err != nil {
			return err
		}

		allocs, actualLines, err := allocateToContributions(ctx, &batch, &lockedFamily, &membership, input, maxDate, maxPeriod)
		if err != nil {
			return err
		}
		batch.Allocations = allocs

		if input.ExpectedAllocations != nil && !allocationLinesMatch(actualLines, input.ExpectedAllocations) {
			return errors.New("contribution balances changed; review the payment again before recording it")
		}

		if input.Source != enums.PaymentSourceBackfill {
			waStatus := "unavailable"
			if input.Member.HasVerifiedWhatsApp() {
				waStatus = "queued"
			}
			for _, ch := range []struct {
				channel string
				status  string
			}{
				{"mail", "queued"},
				{"whatsapp", waStatus},
			} {
				del := models.PaymentReceiptDelivery{
					PaymentBatchID: batch.ID,
					Channel:        ch.channel,
					Status:         ch.status,
				}
				if err := model.Create(ctx, &del); err != nil {
					return err
				}
			}
			receiptChannels = append(receiptChannels, "mail")
			if input.Member.HasVerifiedWhatsApp() {
				receiptChannels = append(receiptChannels, "whatsapp")
			}
		}

		result = &batch
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, ch := range receiptChannels {
		if dispatchErr := dispatchPaymentReceipt(ctx, result.ID, ch); dispatchErr != nil {
			slog.WarnContext(ctx, "failed to dispatch payment receipt job", "payment_batch_id", result.ID, "channel", ch, "error", dispatchErr)
			now := date.Now(ctx).UTC()
			_, _ = db.Table("payment_receipt_deliveries").
				WhereEq("payment_batch_id", result.ID).
				WhereEq("channel", ch).
				WhereEq("status", "queued").
				Update(ctx, db.Values{
					"status":     "failed",
					"failed_at":  now,
					"updated_at": now,
				})
		}
	}

	return result, nil
}

func allocateToContributions(
	ctx context.Context,
	batch *models.PaymentBatch,
	family *models.Family,
	membership *models.FamilyMembership,
	input CreateBatchInput,
	maxDate time.Time,
	maxPeriod int64,
) ([]models.Payment, []AllocationLine, error) {
	allContribs, err := model.Query[models.Contribution]().
		WhereEq("user_id", input.Member.ID).
		WhereEq("family_id", family.ID).
		OrderBy("year").
		OrderBy("month").
		LockForUpdate().
		Get(ctx)
	if err != nil {
		return nil, nil, err
	}

	paidByContrib := make(map[int64]int64, len(allContribs))
	byPeriod := make(map[int64]*models.Contribution, len(allContribs))
	for i := range allContribs {
		c := &allContribs[i]
		paid, err := effectiveContributionPaid(ctx, c.ID)
		if err != nil {
			return nil, nil, err
		}
		paidByContrib[c.ID] = paid
		byPeriod[c.Year*100+c.Month] = c
	}

	replacedSet := make(map[int64]bool)
	if input.Replaces != nil {
		oldPayments, err := model.Query[models.Payment]().WhereEq("payment_batch_id", input.Replaces.ID).LockForUpdate().Get(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, op := range oldPayments {
			replacedSet[op.ContributionID] = true
			paidByContrib[op.ContributionID] -= op.Amount
			if paidByContrib[op.ContributionID] < 0 {
				paidByContrib[op.ContributionID] = 0
			}
		}
		for i := range allContribs {
			c := &allContribs[i]
			if replacedSet[c.ID] && c.Year*100+c.Month > maxPeriod {
				return nil, nil, errors.New("the original receipt includes a contribution beyond the six-month advance-payment limit")
			}
		}
	}

	pending := make([]*models.Contribution, 0)
	for i := range allContribs {
		c := &allContribs[i]
		bal := c.ExpectedAmount - paidByContrib[c.ID]
		if c.Year*100+c.Month <= maxPeriod && (bal > 0 || replacedSet[c.ID]) {
			pending = append(pending, c)
		}
	}

	resolveOrCreate := func(year, month int64) (*models.Contribution, error) {
		key := year*100 + month
		if c, ok := byPeriod[key]; ok {
			return c, nil
		}
		expected, err := expectedAmountForPeriod(ctx, membership, year, month)
		if err != nil {
			return nil, err
		}
		dueDay := int(family.DueDay)
		if dueDay < 1 {
			dueDay = 1
		}
		lastDay := time.Date(int(year), time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
		if dueDay > lastDay {
			dueDay = lastDay
		}
		due := date.Date{Year: int(year), Month: time.Month(month), Day: dueDay}
		fid := family.ID
		snap := membership.ContributionCategorySnapshot(ctx, int(year), int(month))
		c := models.Contribution{
			FamilyID:         &fid,
			BranchID:         batch.BranchID,
			FamilyCategoryID: snap.FamilyCategoryID,
			CategoryName:     snap.CategoryName,
			CategorySlug:     snap.CategorySlug,
			CategoryAmount:   snap.CategoryAmount,
			UserID:           input.Member.ID,
			Year:             year,
			Month:            month,
			ExpectedAmount:   expected,
			DueDate:          &due,
		}
		if err := model.Create(ctx, &c); err != nil {
			return nil, err
		}
		paidByContrib[c.ID] = 0
		byPeriod[key] = &c
		return &c, nil
	}

	hasContrib := func(id int64) bool {
		for _, p := range pending {
			if p.ID == id {
				return true
			}
		}
		return false
	}

	if input.TargetYear != nil && input.TargetMonth != nil {
		target, err := resolveOrCreate(*input.TargetYear, *input.TargetMonth)
		if err != nil {
			return nil, nil, err
		}
		bal := target.ExpectedAmount - paidByContrib[target.ID]
		if bal > 0 && !hasContrib(target.ID) {
			pending = append(pending, target)
		}
	}

	if len(pending) == 0 {
		now := date.Now(ctx).UTC()
		y, m := int64(now.Year()), int64(now.Month())
		if input.TargetYear != nil && input.TargetMonth != nil {
			y, m = *input.TargetYear, *input.TargetMonth
		}
		c, err := resolveOrCreate(y, m)
		if err != nil {
			return nil, nil, err
		}
		pending = append(pending, c)
	}

	sort.Slice(pending, func(i, j int) bool {
		return pending[i].Year*100+pending[i].Month < pending[j].Year*100+pending[j].Month
	})

	remaining := input.Amount
	created := make([]models.Payment, 0)
	lines := make([]AllocationLine, 0)
	actorID := input.RecordedBy.ID
	bid := batch.ID

	apply := func(c *models.Contribution) error {
		bal := c.ExpectedAmount - paidByContrib[c.ID]
		if bal <= 0 {
			return nil
		}
		applied := remaining
		if bal < applied {
			applied = bal
		}
		if applied <= 0 {
			return nil
		}
		p := models.Payment{
			ContributionID: c.ID,
			PaymentBatchID: &bid,
			Amount:         applied,
			PaidAt:         input.PaidAt,
			RecordedBy:     &actorID,
			Notes:          input.Notes,
		}
		if err := model.Create(ctx, &p); err != nil {
			return err
		}
		paidByContrib[c.ID] += applied
		remaining -= applied
		created = append(created, p)
		lines = append(lines, AllocationLine{
			Year:   c.Year,
			Month:  c.Month,
			Period: time.Date(int(c.Year), time.Month(c.Month), 1, 0, 0, 0, 0, time.UTC).Format("January 2006"),
			Amount: applied,
		})
		return nil
	}

	for _, c := range pending {
		if err := apply(c); err != nil {
			return nil, nil, err
		}
		if remaining == 0 {
			break
		}
	}

	if remaining > 0 {
		last := pending[len(pending)-1]
		cursor := time.Date(int(last.Year), time.Month(last.Month), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		for !cursor.After(maxDate) && remaining > 0 {
			c, err := resolveOrCreate(int64(cursor.Year()), int64(cursor.Month()))
			if err != nil {
				return nil, nil, err
			}
			if err := apply(c); err != nil {
				return nil, nil, err
			}
			cursor = cursor.AddDate(0, 1, 0)
		}
	}

	if remaining != 0 {
		return nil, nil, errors.New("the payment exceeds the six-month advance-payment limit")
	}

	return created, lines, nil
}

func verifyBatchReplayMatch(batch *models.PaymentBatch, input CreateBatchInput) error {
	if input.Member != nil && (batch.Membership == nil || batch.Membership.UserID != input.Member.ID) {
		return ErrPaymentIdempotencyMismatch
	}
	if batch.PaidAt.String() != input.PaidAt.String() ||
		batch.TotalAmount != input.Amount ||
		batch.Method != input.Method ||
		!equalStrPtr(batch.Reference, input.Reference) ||
		!equalStrPtr(batch.Notes, input.Notes) {
		return ErrPaymentIdempotencyMismatch
	}
	if batch.RecordedBy == nil || input.RecordedBy == nil || *batch.RecordedBy != input.RecordedBy.ID {
		return ErrPaymentIdempotencyMismatch
	}
	return nil
}

func verifyReviewedReplay(ctx context.Context, batch *models.PaymentBatch, input CreateBatchInput) error {
	actual := make([]AllocationLine, 0, len(batch.Allocations))
	for _, p := range batch.Allocations {
		c, err := model.Query[models.Contribution]().WhereEq("id", p.ContributionID).First(ctx)
		if err != nil {
			return err
		}
		actual = append(actual, AllocationLine{
			Year:   c.Year,
			Month:  c.Month,
			Period: fmt.Sprintf("%s %d", time.Month(c.Month).String(), c.Year),
			Amount: p.Amount,
		})
	}
	if !allocationLinesMatch(actual, input.ExpectedAllocations) {
		return ErrPaymentIdempotencyMismatch
	}
	return nil
}

func allocationLinesMatch(a, b []AllocationLine) bool {
	if len(a) != len(b) {
		return false
	}
	ca := append([]AllocationLine(nil), a...)
	cb := append([]AllocationLine(nil), b...)
	less := func(s []AllocationLine) func(i, j int) bool {
		return func(i, j int) bool {
			if s[i].Year != s[j].Year {
				return s[i].Year < s[j].Year
			}
			if s[i].Month != s[j].Month {
				return s[i].Month < s[j].Month
			}
			if s[i].Period != s[j].Period {
				return s[i].Period < s[j].Period
			}
			return s[i].Amount < s[j].Amount
		}
	}
	sort.Slice(ca, less(ca))
	sort.Slice(cb, less(cb))
	for i := range ca {
		if ca[i] != cb[i] {
			return false
		}
	}
	return true
}

func equalStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
