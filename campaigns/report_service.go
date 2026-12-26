package campaigns

import (
	"context"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/models"
)

type ObligationSummary struct {
	ID                int64  `json:"id"`
	SubjectType       string `json:"subject_type"`
	SubjectName       string `json:"subject_name"`
	InstallmentNumber int    `json:"installment_number"`
	ExpectedAmount    int64  `json:"expected_amount"`
	PaidAmount        int64  `json:"paid_amount"`
	WaivedAmount      int64  `json:"waived_amount"`
	RemainingAmount   int64  `json:"remaining_amount"`
	DueDate           string `json:"due_date"`
}

type HouseholdProgress struct {
	HouseholdID      int64   `json:"household_id"`
	HouseholdName    string  `json:"household_name"`
	ObligationsCount int     `json:"obligations_count"`
	Expected         int64   `json:"expected"`
	Waived           int64   `json:"waived"`
	Collected        int64   `json:"collected"`
	Outstanding      int64   `json:"outstanding"`
	CompletionRate   float64 `json:"completion_rate"`
}

type VelocityPoint struct {
	Date       string `json:"date"`
	Amount     int64  `json:"amount"`
	Cumulative int64  `json:"cumulative"`
}

type CollectionVelocity struct {
	TotalCollected int64           `json:"total_collected"`
	ActiveDays     int             `json:"active_days"`
	AveragePerDay  float64         `json:"average_per_day"`
	Timeline       []VelocityPoint `json:"timeline"`
}

type CampaignProgress struct {
	Expected        int64   `json:"expected"`
	Waived          int64   `json:"waived"`
	NetExpected     int64   `json:"net_expected"`
	Collected       int64   `json:"collected"`
	Outstanding     int64   `json:"outstanding"`
	CompletionRate  float64 `json:"completion_rate"`
	TargetAmount    *int64  `json:"target_amount"`
	ObligationCount int     `json:"obligation_count"`
	SettledCount    int     `json:"settled_count"`
}

type CampaignReport struct {
	Progress               CampaignProgress    `json:"progress"`
	OverdueObligations     []ObligationSummary `json:"overdue_obligations"`
	HouseholdProgress      []HouseholdProgress `json:"household_progress"`
	CollectionVelocity     CollectionVelocity  `json:"collection_velocity"`
	OutstandingObligations []ObligationSummary `json:"outstanding_obligations"`
}

// BuildReport compiles progress, overdue, household breakdown, and velocity metrics for a campaign.
func BuildReport(ctx context.Context, campaign *models.Campaign) (CampaignReport, error) {
	obligations, err := model.Query[models.CampaignObligation]().
		WhereEq("campaign_id", campaign.ID).
		OrderBy("due_date").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return CampaignReport{}, err
	}

	today := date.Now(ctx).UTC().Format("2006-01-02")
	var expected, waived, collected int64
	var settledCount int
	overdue := make([]ObligationSummary, 0)
	outstandingList := make([]ObligationSummary, 0)
	households := make(map[int64]*HouseholdProgress)
	householdOrder := make([]int64, 0)

	for _, ob := range obligations {
		paid, err := db.Table("campaign_payment_allocations").
			WhereEq("campaign_obligation_id", ob.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
			Sum[int64](ctx, "amount")
		if err != nil {
			return CampaignReport{}, err
		}
		obWaived, err := db.Table("campaign_obligation_waivers").
			WhereEq("campaign_obligation_id", ob.ID).
			Sum[int64](ctx, "amount")
		if err != nil {
			return CampaignReport{}, err
		}
		rem := ob.ExpectedAmount - paid - obWaived
		if rem < 0 {
			rem = 0
		}

		expected += ob.ExpectedAmount
		waived += obWaived
		collected += paid

		if rem == 0 {
			settledCount++
		} else {
			item := ObligationSummary{
				ID:                ob.ID,
				SubjectType:       ob.SubjectType,
				SubjectName:       ob.SubjectName,
				InstallmentNumber: ob.InstallmentNumber,
				ExpectedAmount:    ob.ExpectedAmount,
				PaidAmount:        paid,
				WaivedAmount:      obWaived,
				RemainingAmount:   rem,
				DueDate:           ob.DueDate.String(),
			}
			outstandingList = append(outstandingList, item)
			if ob.DueDate.String() < today {
				overdue = append(overdue, item)
			}
		}

		if ob.HouseholdID != nil {
			hid := *ob.HouseholdID
			b, ok := households[hid]
			if !ok {
				b = &HouseholdProgress{
					HouseholdID:   hid,
					HouseholdName: ob.SubjectName,
				}
				households[hid] = b
				householdOrder = append(householdOrder, hid)
			}
			b.ObligationsCount++
			b.Expected += ob.ExpectedAmount
			b.Waived += obWaived
			b.Collected += paid
			b.Outstanding += rem
		}
	}

	hhList := make([]HouseholdProgress, 0, len(householdOrder))
	for _, hid := range householdOrder {
		b := households[hid]
		net := b.Expected - b.Waived
		if net <= 0 {
			b.CompletionRate = 100.0
		} else {
			b.CompletionRate = round1((float64(b.Collected) / float64(net)) * 100)
		}
		hhList = append(hhList, *b)
	}

	netExpected := expected - waived
	if netExpected < 0 {
		netExpected = 0
	}
	outstanding := netExpected - collected
	if outstanding < 0 {
		outstanding = 0
	}
	rate := 0.0
	if netExpected > 0 {
		rate = round1((float64(collected) / float64(netExpected)) * 100)
	}

	velocity, err := buildVelocity(ctx, campaign, collected)
	if err != nil {
		return CampaignReport{}, err
	}

	return CampaignReport{
		Progress: CampaignProgress{
			Expected:        expected,
			Waived:          waived,
			NetExpected:     netExpected,
			Collected:       collected,
			Outstanding:     outstanding,
			CompletionRate:  rate,
			TargetAmount:    campaign.TargetAmount,
			ObligationCount: len(obligations),
			SettledCount:    settledCount,
		},
		OverdueObligations:     overdue,
		HouseholdProgress:      hhList,
		CollectionVelocity:     velocity,
		OutstandingObligations: outstandingList,
	}, nil
}

func buildVelocity(ctx context.Context, campaign *models.Campaign, totalCollected int64) (CollectionVelocity, error) {
	type dailyRow struct {
		PaidDate string `db:"paid_date"`
		DayTotal int64  `db:"day_total"`
	}
	var rows []dailyRow
	if err := db.Table("campaign_payment_allocations").
		SelectRaw("paid_at AS paid_date, COALESCE(SUM(amount), 0) AS day_total").
		WhereEq("campaign_id", campaign.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
		GroupBy("paid_at").
		OrderBy("paid_at").
		GetInto(ctx, &rows); err != nil {
		return CollectionVelocity{}, err
	}

	timeline := make([]VelocityPoint, 0, len(rows))
	var cumulative int64
	for _, r := range rows {
		cumulative += r.DayTotal
		dateStr := r.PaidDate
		if len(dateStr) > 10 {
			dateStr = dateStr[:10]
		}
		timeline = append(timeline, VelocityPoint{
			Date:       dateStr,
			Amount:     r.DayTotal,
			Cumulative: cumulative,
		})
	}

	start := campaign.StartsOn.In(time.UTC)
	if campaign.ActivatedAt != nil {
		start = *campaign.ActivatedAt
	}
	end := date.Now(ctx).UTC()
	if campaign.ClosedAt != nil {
		end = *campaign.ClosedAt
	} else if campaign.CancelledAt != nil {
		end = *campaign.CancelledAt
	}
	startDay := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	endDay := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	activeDays := int(endDay.Sub(startDay).Hours()/24) + 1
	if activeDays < 1 {
		activeDays = 1
	}

	return CollectionVelocity{
		TotalCollected: totalCollected,
		ActiveDays:     activeDays,
		AveragePerDay:  round2(float64(totalCollected) / float64(activeDays)),
		Timeline:       timeline,
	}, nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
