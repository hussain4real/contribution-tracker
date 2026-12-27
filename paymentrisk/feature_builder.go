package paymentrisk

import (
	"context"
	"errors"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/models"
)

type FeatureSnapshot struct {
	MembershipID   int64
	HistoryPeriods int
	TimingEligible bool
	CutoffAt       time.Time
	Features       map[string]float64
}

type priorSnapshot struct {
	onTime              bool
	partial             bool
	settlementDelayDays *float64
	outstandingAtCutoff bool
	outstandingMinor    int64
}

type HistoricalPaymentRiskFeatureBuilder struct{}

func NewHistoricalPaymentRiskFeatureBuilder() *HistoricalPaymentRiskFeatureBuilder {
	return &HistoricalPaymentRiskFeatureBuilder{}
}

func (b *HistoricalPaymentRiskFeatureBuilder) BuildForFamily(ctx context.Context, family *models.Family, targets []models.Contribution) (map[int64]FeatureSnapshot, error) {
	if len(targets) == 0 {
		return map[int64]FeatureSnapshot{}, nil
	}

	userIDSet := make(map[int64]struct{}, len(targets))
	var latestCutoff time.Time
	for _, target := range targets {
		if target.FamilyID == nil || *target.FamilyID != family.ID {
			return nil, errors.New("Every payment-risk target must belong to the requested family.")
		}
		if target.CreatedAt.IsZero() {
			return nil, errors.New("Payment-risk targets must have a recorded creation timestamp.")
		}
		userIDSet[target.UserID] = struct{}{}
		if latestCutoff.IsZero() || target.CreatedAt.After(latestCutoff) {
			latestCutoff = target.CreatedAt
		}
	}

	userIDs := make([]any, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereIn("user_id", userIDs).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	membershipByUser := make(map[int64]models.FamilyMembership, len(memberships))
	for _, m := range memberships {
		membershipByUser[m.UserID] = m
	}

	historyByUser, err := loadHistoriesByUser(ctx, family.ID, userIDs, latestCutoff)
	if err != nil {
		return nil, err
	}

	minLeadDays := minimumLeadDaysFromEnv()
	results := make(map[int64]FeatureSnapshot, len(targets))

	for _, target := range targets {
		membership, ok := membershipByUser[target.UserID]
		if !ok {
			return nil, errors.New("The payment-risk target has no family membership.")
		}
		cutoff := target.CreatedAt.UTC()
		dueDate := target.EffectiveDueDate()
		dueStart := time.Date(dueDate.Year, dueDate.Month, dueDate.Day, 0, 0, 0, 0, time.UTC)
		cutoffStart := time.Date(cutoff.Year(), cutoff.Month(), cutoff.Day(), 0, 0, 0, 0, time.UTC)
		timingEligible := daysBetween(cutoffStart, dueStart) >= minLeadDays

		var prior []priorSnapshot
		for _, hist := range historyByUser[target.UserID] {
			if !isEligiblePriorPeriod(hist, target, cutoff, minLeadDays) {
				continue
			}
			prior = append(prior, snapshotAtCutoff(hist, cutoff))
		}

		results[target.ID] = FeatureSnapshot{
			MembershipID:   membership.ID,
			HistoryPeriods: len(prior),
			TimingEligible: timingEligible,
			CutoffAt:       cutoff,
			Features:       buildFeatures(target, cutoff, prior),
		}
	}

	return results, nil
}

type historicalContribution struct {
	contribution models.Contribution
	payments     []paymentWithReversal
}

type paymentWithReversal struct {
	payment    models.Payment
	reversedAt *time.Time
}

func loadHistoriesByUser(ctx context.Context, familyID int64, userIDs []any, latestCutoff time.Time) (map[int64][]historicalContribution, error) {
	contribs, err := model.Query[models.Contribution]().
		WhereEq("family_id", familyID).
		WhereIn("user_id", userIDs).
		WhereNotNull("due_date").
		Where("created_at", "<=", latestCutoff).
		OrderBy("year").
		OrderBy("month").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	contribIDs := make([]any, 0, len(contribs))
	for _, c := range contribs {
		contribIDs = append(contribIDs, c.ID)
	}

	paymentsByContrib := make(map[int64][]paymentWithReversal, len(contribs))
	if len(contribIDs) > 0 {
		payments, err := model.Query[models.Payment]().
			WhereIn("contribution_id", contribIDs).
			OrderBy("created_at").
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return nil, err
		}

		batchIDSet := make(map[int64]struct{})
		for _, p := range payments {
			if p.PaymentBatchID != nil {
				batchIDSet[*p.PaymentBatchID] = struct{}{}
			}
		}

		reversalsByBatch := make(map[int64]time.Time, len(batchIDSet))
		if len(batchIDSet) > 0 {
			batchIDs := make([]any, 0, len(batchIDSet))
			for id := range batchIDSet {
				batchIDs = append(batchIDs, id)
			}
			reversals, err := model.Query[models.FinancialReversal]().
				WhereEq("reversible_type", models.PaymentBatchMorphType).
				WhereIn("reversible_id", batchIDs).
				Get(ctx)
			if err == nil {
				for _, rev := range reversals {
					reversalsByBatch[rev.ReversibleID] = rev.CreatedAt.UTC()
				}
			}
		}

		for _, p := range payments {
			var revAt *time.Time
			if p.PaymentBatchID != nil {
				if t, ok := reversalsByBatch[*p.PaymentBatchID]; ok {
					tc := t
					revAt = &tc
				}
			}
			paymentsByContrib[p.ContributionID] = append(paymentsByContrib[p.ContributionID], paymentWithReversal{
				payment:    p,
				reversedAt: revAt,
			})
		}
	}

	out := make(map[int64][]historicalContribution, len(userIDs))
	for _, c := range contribs {
		out[c.UserID] = append(out[c.UserID], historicalContribution{
			contribution: c,
			payments:     paymentsByContrib[c.ID],
		})
	}

	return out, nil
}

func isEligiblePriorPeriod(hist historicalContribution, target models.Contribution, cutoff time.Time, minLeadDays int) bool {
	c := hist.contribution
	if c.ID == target.ID || c.CreatedAt.IsZero() || c.DueDate == nil {
		return false
	}
	createdAt := c.CreatedAt.UTC()
	due := c.EffectiveDueDate()
	dueStart := time.Date(due.Year, due.Month, due.Day, 0, 0, 0, 0, time.UTC)
	dueEnd := time.Date(due.Year, due.Month, due.Day, 23, 59, 59, 999999999, time.UTC)
	createdStart := time.Date(createdAt.Year(), createdAt.Month(), createdAt.Day(), 0, 0, 0, 0, time.UTC)

	isEarlierPeriod := c.Year < target.Year || (c.Year == target.Year && c.Month < target.Month)
	return createdAt.Before(cutoff) &&
		isEarlierPeriod &&
		!dueEnd.After(cutoff) &&
		daysBetween(createdStart, dueStart) >= minLeadDays
}

func snapshotAtCutoff(hist historicalContribution, cutoff time.Time) priorSnapshot {
	c := hist.contribution
	due := c.EffectiveDueDate()
	dueStart := time.Date(due.Year, due.Month, due.Day, 0, 0, 0, 0, time.UTC)
	dueEnd := time.Date(due.Year, due.Month, due.Day, 23, 59, 59, 999999999, time.UTC)

	paymentsAtDue := effectivePaymentsAt(hist.payments, dueEnd, false)
	var paidAtDue int64
	for _, p := range paymentsAtDue {
		paidAtDue += p.Amount
	}

	outstanding := max(int64(0), c.ExpectedAmount-paidAtDue)
	settledAt := settledAtCutoff(hist.payments, c.ExpectedAmount, cutoff)
	outstandingAtCutoff := settledAt == nil

	var delay *float64
	if settledAt != nil {
		settledStart := time.Date(settledAt.Year(), settledAt.Month(), settledAt.Day(), 0, 0, 0, 0, time.UTC)
		d := float64(daysBetween(dueStart, settledStart))
		delay = &d
	}

	var outstandingMinor int64
	if outstandingAtCutoff {
		outstandingMinor = outstanding * 100
	}

	return priorSnapshot{
		onTime:              paidAtDue >= c.ExpectedAmount,
		partial:             paidAtDue > 0 && paidAtDue < c.ExpectedAmount,
		settlementDelayDays: delay,
		outstandingAtCutoff: outstandingAtCutoff,
		outstandingMinor:    outstandingMinor,
	}
}

func effectivePaymentsAt(payments []paymentWithReversal, horizon time.Time, strictlyBefore bool) []models.Payment {
	var out []models.Payment
	for _, item := range payments {
		if item.payment.CreatedAt.IsZero() {
			continue
		}
		recordedAt := item.payment.CreatedAt.UTC()
		if strictlyBefore {
			if !recordedAt.Before(horizon) {
				continue
			}
		} else if recordedAt.After(horizon) {
			continue
		}

		if item.payment.PaymentBatchID != nil && item.reversedAt != nil {
			if strictlyBefore {
				if item.reversedAt.Before(horizon) {
					continue
				}
			} else if !item.reversedAt.After(horizon) {
				continue
			}
		}

		out = append(out, item.payment)
	}
	return out
}

func settledAtCutoff(payments []paymentWithReversal, expected int64, cutoff time.Time) *time.Time {
	var total int64
	for _, p := range effectivePaymentsAt(payments, cutoff, true) {
		total += p.Amount
		if total >= expected && !p.CreatedAt.IsZero() {
			t := p.CreatedAt.UTC()
			return &t
		}
	}
	return nil
}

func buildFeatures(target models.Contribution, cutoff time.Time, history []priorSnapshot) map[string]float64 {
	due := target.EffectiveDueDate()
	dueStart := time.Date(due.Year, due.Month, due.Day, 0, 0, 0, 0, time.UTC)
	cutoffStart := time.Date(cutoff.Year(), cutoff.Month(), cutoff.Day(), 0, 0, 0, 0, time.UTC)
	historyCount := len(history)
	month := int(target.Month)

	var (
		delays                 []float64
		partialCount           int
		outstandingCount       int
		outstandingAmountMinor int64
	)
	for _, snap := range history {
		if snap.settlementDelayDays != nil {
			delays = append(delays, *snap.settlementDelayDays)
		}
		if snap.partial {
			partialCount++
		}
		if snap.outstandingAtCutoff {
			outstandingCount++
		}
		outstandingAmountMinor += snap.outstandingMinor
	}

	partialRate := 0.0
	if historyCount > 0 {
		partialRate = float64(partialCount) / float64(historyCount)
	}

	return map[string]float64{
		"expected_amount_minor":                 float64(target.ExpectedAmount * 100),
		"days_until_due":                        float64(daysBetween(cutoffStart, dueStart)),
		"calendar_month":                        float64(month),
		"calendar_quarter":                      float64(int(math.Ceil(float64(month) / 3.0))),
		"previous_mature_period_count":          float64(historyCount),
		"prior_3_on_time_rate":                  onTimeRate(lastN(history, 3)),
		"prior_6_on_time_rate":                  onTimeRate(lastN(history, 6)),
		"prior_lifetime_on_time_rate":           onTimeRate(history),
		"prior_partial_payment_rate":            partialRate,
		"mean_recorded_settlement_delay_days":   mean(delays),
		"median_recorded_settlement_delay_days": median(delays),
		"prior_outstanding_count":               float64(outstandingCount),
		"prior_outstanding_amount_minor":        float64(outstandingAmountMinor),
		"overdue_streak":                        float64(overdueStreak(history)),
	}
}

func lastN(items []priorSnapshot, n int) []priorSnapshot {
	if len(items) <= n {
		return items
	}
	return items[len(items)-n:]
}

func onTimeRate(items []priorSnapshot) float64 {
	if len(items) == 0 {
		return 0
	}
	count := 0
	for _, s := range items {
		if s.onTime {
			count++
		}
	}
	return float64(count) / float64(len(items))
}

func overdueStreak(items []priorSnapshot) int {
	streak := 0
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].onTime {
			break
		}
		streak++
	}
	return streak
}

func mean(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2.0
}

func daysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}

func minimumLeadDaysFromEnv() int {
	raw := strings.TrimSpace(os.Getenv("PAYMENT_RISK_MINIMUM_DAYS_BEFORE_DUE"))
	if raw == "" {
		return DefaultMinimumDaysBeforeDue
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return DefaultMinimumDaysBeforeDue
	}
	return v
}
