package agents

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/urls"

	"app/finance"
)

func (m *WhatsAppMember) Money(amount int64) string {
	return formatCurrency(amount, WhatsAppLabel(familyCurrency(m.Family)))
}

func branchNote(ids []int64) string {
	if ids == nil {
		return ""
	}
	return "\n_Only your assigned branches are included._"
}

func (m *WhatsAppMember) fundBalance(ctx context.Context) (WhatsAppAnswer, error) {
	balance, err := finance.EffectiveBalance(ctx, m.FamilyID, m.branches)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	link, err := urls.Route(ctx, "dashboard", m.Family.Slug)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	var spoken string
	if amount := spokenAmount(balance, familyCurrency(m.Family)); amount != "" {
		spoken = "The current fund balance is " + amount + "."
		if m.branches != nil {
			spoken = "For your assigned branches, the current fund balance is " + amount + "."
		}
	}
	text := "🏦 *Fund balance*" + branchNote(m.branches) + "\n\n*" + m.Money(balance) +
		"*\n_All posted payments and campaign receipts, plus adjustments, less expenses. Reversals excluded._\n\n🔗 *Open dashboard*\n" + link
	return WhatsAppAnswer{Text: text, Spoken: spoken}, nil
}

func (m *WhatsAppMember) contributionReport(ctx context.Context, q WhatsAppQuestion) (WhatsAppAnswer, error) {
	start := time.Date(q.Year, time.Month(max(1, q.Month)), 1, 0, 0, 0, 0, time.UTC)
	label, end := start.Format("January 2006"), start.AddDate(0, 1, 0)
	var link, note, caveat string
	var expected, collected, outstanding int64
	if q.Month == 0 {
		label, end = start.Format("2006"), start.AddDate(1, 0, 0)
		rows, err := finance.AnnualContributions(ctx, m.FamilyID, q.Year, m.reportBranches)
		if err != nil {
			return WhatsAppAnswer{}, err
		}
		for _, c := range rows {
			expected += c.ExpectedAmount
			collected += c.TotalPaid()
		}
		outstanding = expected - collected
		note = "_Recorded contributions for the year._"
		link, err = urls.Route(ctx, "reports.annual", "current_family", m.Family.Slug, "year", q.Year)
		if err != nil {
			return WhatsAppAnswer{}, err
		}
	} else {
		review, err := finance.BuildContributionReview(ctx, m.Family, finance.ContributionReviewFilters{
			Year: int64(q.Year), Month: int64(q.Month), BranchIDs: m.reportBranches,
		})
		if err != nil {
			return WhatsAppAnswer{}, err
		}
		s := review.Summary
		expected, collected, outstanding = s.TotalExpected, s.TotalCollected, s.TotalOutstanding
		if s.MemberCount == 0 {
			note = "_No contributions scheduled for this month._"
			caveat = " No contributions were scheduled for this month."
		} else {
			note = fmt.Sprintf("Collection rate · %.1f%%", s.CollectionRate)
			for _, row := range review.Rows {
				if row.ContributionID == nil {
					caveat = " This includes estimated contributions."
					note += "\n_Includes category estimates for members without a scheduled contribution._"
					break
				}
			}
		}
		link, err = urls.Route(ctx, "reports.monthly", "current_family", m.Family.Slug, "year", q.Year, "month", q.Month)
		if err != nil {
			return WhatsAppAnswer{}, err
		}
	}
	title := "Contribution summary"
	if q.Intent == "report" && m.activity {
		title = "Financial report"
	} else if q.Intent == "report" {
		title = "Contribution report"
	}
	lines := []string{
		"📊 *" + title + " · " + label + "*" + branchNote(m.reportBranches),
		"\n*Contributions due in " + label + "*",
		"Expected · " + m.Money(expected),
		"Collected · " + m.Money(collected),
		"Outstanding · *" + m.Money(outstanding) + "*",
		note,
	}
	if q.Intent == "report" && m.activity {
		flow, err := finance.FundActivityForPeriod(ctx, m.FamilyID, start, end, m.reportBranches)
		if err != nil {
			return WhatsAppAnswer{}, err
		}
		lines = append(lines, "\n🏦 *Fund activity by posting date*",
			"Opening balance · "+m.Money(flow.OpeningBalance),
			"Payments and campaigns · "+m.Money(flow.Received),
			"Adjustments · "+m.Money(flow.Adjustments),
			"Expenses · "+m.Money(flow.Expenses),
			"Closing balance · *"+m.Money(flow.ClosingBalance)+"*")
	}
	var spoken string
	currency := familyCurrency(m.Family)
	if amount := spokenAmount(collected, currency); amount != "" {
		spoken = "For " + label + ", members paid " + amount + " in contributions. The outstanding amount is " + spokenAmount(outstanding, currency) + "." + caveat
		if m.reportBranches != nil {
			spoken = "This covers only your assigned branches. " + spoken
		}
	}
	if m.members && outstanding > 0 && q.Month != 0 {
		lines = append(lines, "\n💬 Ask “Who still owes?” to check scheduled contributions for this month.")
	}
	text := strings.Join(lines, "\n") + "\n\n🔗 *Sign in for the contribution report*\n" + link
	return WhatsAppAnswer{Text: text, Spoken: spoken, FollowUp: q.Intent}, nil
}

func (m *WhatsAppMember) participation(ctx context.Context, q WhatsAppQuestion) (WhatsAppAnswer, error) {
	if q.Month == 0 {
		return WhatsAppAnswer{Text: "Which month should I compare with the month before it?", FollowUp: "participation"}, nil
	}
	start := time.Date(q.Year, time.Month(q.Month), 1, 0, 0, 0, 0, time.UTC)
	lines := []string{"🤝 *Contribution participation*" + branchNote(m.reportBranches)}
	for _, month := range []time.Time{start, start.AddDate(0, -1, 0)} {
		review, err := finance.BuildContributionReview(ctx, m.Family, finance.ContributionReviewFilters{
			Year: int64(month.Year()), Month: int64(month.Month()), BranchIDs: m.reportBranches,
		})
		if err != nil {
			return WhatsAppAnswer{}, err
		}
		var scheduled, contributing, settled int
		var paid int64
		for _, row := range review.Rows {
			// Category estimates don't establish that a member was expected to contribute.
			if row.ContributionID == nil || row.ExpectedAmount <= 0 {
				continue
			}
			scheduled++
			if row.PaidAmount > 0 {
				contributing++
				paid += row.PaidAmount
			}
			if row.PaidAmount >= row.ExpectedAmount {
				settled++
			}
		}
		label := "*" + month.Format("January 2006") + "*"
		if scheduled == 0 {
			lines = append(lines, label+"\nNo scheduled contributions.")
			continue
		}
		lines = append(lines, fmt.Sprintf("%s\n%d of %d contributed · %d paid in full\n%s received so far", label, contributing, scheduled, settled, m.Money(paid)))
	}
	lines = append(lines, "_Based on payments towards scheduled contributions for each month. Reversed payments are excluded._")
	return WhatsAppAnswer{Text: strings.Join(lines, "\n\n"), FollowUp: "participation"}, nil
}
