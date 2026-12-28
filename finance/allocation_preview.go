package finance

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

// AllocationLine represents a single month allocation slice.
type AllocationLine struct {
	Year   int64  `json:"year"`
	Month  int64  `json:"month"`
	Period string `json:"period"`
	Amount int64  `json:"amount"`
}

// AllocationPreviewResult is the preview breakdown returned before confirming a payment.
type AllocationPreviewResult struct {
	Allocations []AllocationLine `json:"allocations"`
	Outstanding int64            `json:"outstanding"`
	Advance     int64            `json:"advance"`
}

type previewBucket struct {
	year     int64
	month    int64
	expected int64
	paid     int64
}

func (b *previewBucket) balance() int64 {
	if rem := b.expected - b.paid; rem > 0 {
		return rem
	}
	return 0
}

func (b *previewBucket) periodKey() int64 {
	return b.year*100 + b.month
}

func (b *previewBucket) periodLabel() string {
	return time.Date(int(b.year), time.Month(b.month), 1, 0, 0, 0, 0, time.UTC).Format("January 2006")
}

// ComputeAllocationPreview is the pure FIFO allocation engine (oldest unpaid balance first, up to 6 months ahead).
func ComputeAllocationPreview(
	existing []previewBucket,
	amount int64,
	now time.Time,
	targetYear, targetMonth *int64,
	fallbackExpected func(year, month int64) (int64, error),
) (AllocationPreviewResult, error) {
	if amount < 1 {
		return AllocationPreviewResult{}, errors.New("the payment amount must be at least one whole currency unit")
	}

	maxDate := addMonthsNoOverflow(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), 6)
	maxPeriod := int64(maxDate.Year()*100) + int64(maxDate.Month())

	if targetYear != nil && targetMonth != nil {
		if (*targetYear)*100+*targetMonth > maxPeriod {
			return AllocationPreviewResult{}, errors.New("the payment exceeds the six-month advance-payment limit")
		}
	}

	byKey := make(map[int64]*previewBucket, len(existing))
	var outstanding int64
	pending := make([]*previewBucket, 0, len(existing))
	for i := range existing {
		b := existing[i]
		byKey[b.periodKey()] = &b
		bal := b.balance()
		outstanding += bal
		if bal > 0 && b.periodKey() <= maxPeriod {
			pending = append(pending, &b)
		}
	}

	resolve := func(year, month int64) (*previewBucket, error) {
		key := year*100 + month
		if b, ok := byKey[key]; ok {
			return b, nil
		}
		expected, err := fallbackExpected(year, month)
		if err != nil {
			return nil, err
		}
		if expected < 1 {
			return nil, errors.New("the member has no contribution category for this period")
		}
		b := &previewBucket{year: year, month: month, expected: expected}
		byKey[key] = b
		return b, nil
	}

	hasPeriod := func(key int64) bool {
		for _, p := range pending {
			if p.periodKey() == key {
				return true
			}
		}
		return false
	}

	if targetYear != nil && targetMonth != nil {
		target, err := resolve(*targetYear, *targetMonth)
		if err != nil {
			return AllocationPreviewResult{}, err
		}
		if target.balance() > 0 && !hasPeriod(target.periodKey()) {
			pending = append(pending, target)
		}
	}

	if len(pending) == 0 {
		y := int64(now.Year())
		m := int64(now.Month())
		if targetYear != nil && targetMonth != nil {
			y, m = *targetYear, *targetMonth
		}
		b, err := resolve(y, m)
		if err != nil {
			return AllocationPreviewResult{}, err
		}
		pending = append(pending, b)
	}

	sort.Slice(pending, func(i, j int) bool {
		return pending[i].periodKey() < pending[j].periodKey()
	})

	remaining := amount
	allocs := make([]AllocationLine, 0)
	apply := func(b *previewBucket) {
		bal := b.balance()
		applied := remaining
		if bal < applied {
			applied = bal
		}
		if applied > 0 {
			allocs = append(allocs, AllocationLine{
				Year:   b.year,
				Month:  b.month,
				Period: b.periodLabel(),
				Amount: applied,
			})
			remaining -= applied
		}
	}

	for _, b := range pending {
		apply(b)
		if remaining == 0 {
			break
		}
	}

	if remaining > 0 {
		last := pending[len(pending)-1]
		cursor := time.Date(int(last.year), time.Month(last.month), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		for !cursor.After(maxDate) && remaining > 0 {
			b, err := resolve(int64(cursor.Year()), int64(cursor.Month()))
			if err != nil {
				return AllocationPreviewResult{}, err
			}
			apply(b)
			cursor = cursor.AddDate(0, 1, 0)
		}
	}

	if remaining != 0 {
		return AllocationPreviewResult{}, errors.New("the payment exceeds the six-month advance-payment limit")
	}

	advance := amount - outstanding
	if advance < 0 {
		advance = 0
	}
	return AllocationPreviewResult{
		Allocations: allocs,
		Outstanding: outstanding,
		Advance:     advance,
	}, nil
}

// PreviewPaymentAllocation loads member contributions from DB and computes the FIFO preview.
func PreviewPaymentAllocation(ctx context.Context, member *models.User, family *models.Family, membership *models.FamilyMembership, amount int64, targetYear, targetMonth *int64) (AllocationPreviewResult, error) {
	contribs, err := model.Query[models.Contribution]().
		WhereEq("user_id", member.ID).
		WhereEq("family_id", family.ID).
		Get(ctx)
	if err != nil {
		return AllocationPreviewResult{}, err
	}

	buckets := make([]previewBucket, 0, len(contribs))
	for _, c := range contribs {
		paid, err := effectiveContributionPaid(ctx, c.ID)
		if err != nil {
			return AllocationPreviewResult{}, err
		}
		buckets = append(buckets, previewBucket{
			year:     c.Year,
			month:    c.Month,
			expected: c.ExpectedAmount,
			paid:     paid,
		})
	}

	return ComputeAllocationPreview(buckets, amount, date.Now(ctx).UTC(), targetYear, targetMonth, func(year, month int64) (int64, error) {
		return expectedAmountForPeriod(ctx, membership, year, month)
	})
}

func expectedAmountForPeriod(ctx context.Context, membership *models.FamilyMembership, year, month int64) (int64, error) {
	periodDate := fmt.Sprintf("%04d-%02d-01", year, month)
	assign, err := model.Query[models.FamilyMembershipCategoryAssignment]().
		WhereEq("family_membership_id", membership.ID).
		Where("effective_from", "<=", periodDate).
		WhereRaw("(effective_until IS NULL OR effective_until >= ?)", periodDate).
		OrderByDesc("effective_from").
		First(ctx)
	if err == nil {
		return assign.MonthlyAmount, nil
	}
	if membership.FamilyCategoryID != nil {
		cat, err := model.Query[models.FamilyCategory]().WhereEq("id", *membership.FamilyCategoryID).First(ctx)
		if err == nil {
			return cat.MonthlyAmount, nil
		}
	}
	if amt := membership.MonthlyAmount(); amt != nil {
		return *amt, nil
	}
	return 0, errors.New("the member has no contribution category for this period")
}

func addMonthsNoOverflow(t time.Time, months int) time.Time {
	year, month, day := t.Date()
	total := int(month) - 1 + months
	ty := year + total/12
	tmIdx := total % 12
	if tmIdx < 0 {
		tmIdx += 12
		ty--
	}
	tm := time.Month(tmIdx + 1)
	lastDay := time.Date(ty, tm+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(ty, tm, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}
