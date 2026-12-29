package agents

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/urls"

	"app/finance"
)

func (m *WhatsAppMember) money(amount int64) string {
	return formatCurrency(amount, WhatsAppLabel(familyCurrency(m.Family)))
}

func branchNote(ids []int64) string {
	if ids == nil {
		return ""
	}
	return "\n_Only your assigned branches are included._"
}

func (m *WhatsAppMember) fundBalance(ctx context.Context) (string, error) {
	balance, err := finance.EffectiveBalance(ctx, m.FamilyID, m.branches)
	if err != nil {
		return "", err
	}
	link, err := urls.Route(ctx, "dashboard", m.Family.Slug)
	if err != nil {
		return "", err
	}
	return "🏦 *Fund balance*" + branchNote(m.branches) + "\n\n*" + m.money(balance) +
		"*\n_All posted payments and campaign receipts, plus adjustments, less expenses. Reversals excluded._\n\n🔗 *Open dashboard*\n" + link, nil
}

func (m *WhatsAppMember) contributionReport(ctx context.Context, q WhatsAppQuestion) (string, error) {
	start := time.Date(q.Year, time.Month(max(1, q.Month)), 1, 0, 0, 0, 0, time.UTC)
	label, end := start.Format("January 2006"), start.AddDate(0, 1, 0)
	var link, note string
	var expected, collected, outstanding int64
	if q.Month == 0 {
		label, end = start.Format("2006"), start.AddDate(1, 0, 0)
		rows, err := finance.AnnualContributions(ctx, m.FamilyID, q.Year, m.reportBranches)
		if err != nil {
			return "", err
		}
		for _, c := range rows {
			expected += c.ExpectedAmount
			collected += c.TotalPaid()
		}
		outstanding = expected - collected
		note = "_Recorded contributions for the year._"
		link, err = urls.Route(ctx, "reports.annual", "current_family", m.Family.Slug, "year", q.Year)
		if err != nil {
			return "", err
		}
	} else {
		review, err := finance.BuildContributionReview(ctx, m.Family, finance.ContributionReviewFilters{
			Year: int64(q.Year), Month: int64(q.Month), BranchIDs: m.reportBranches,
		})
		if err != nil {
			return "", err
		}
		s := review.Summary
		expected, collected, outstanding = s.TotalExpected, s.TotalCollected, s.TotalOutstanding
		if s.MemberCount == 0 {
			note = "_No contributions scheduled for this month._"
		} else {
			note = fmt.Sprintf("Collection rate · %.1f%%", s.CollectionRate)
			for _, row := range review.Rows {
				if row.ContributionID == nil {
					note += "\n_Includes category estimates for members without a scheduled contribution._"
					break
				}
			}
		}
		link, err = urls.Route(ctx, "reports.monthly", "current_family", m.Family.Slug, "year", q.Year, "month", q.Month)
		if err != nil {
			return "", err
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
		"Expected · " + m.money(expected),
		"Collected · " + m.money(collected),
		"Outstanding · *" + m.money(outstanding) + "*",
		note,
	}
	if q.Intent == "report" && m.activity {
		flow, err := finance.FundActivityForPeriod(ctx, m.FamilyID, start, end, m.reportBranches)
		if err != nil {
			return "", err
		}
		lines = append(lines, "\n🏦 *Fund activity by posting date*",
			"Opening balance · "+m.money(flow.OpeningBalance),
			"Payments and campaigns · "+m.money(flow.Received),
			"Adjustments · "+m.money(flow.Adjustments),
			"Expenses · "+m.money(flow.Expenses),
			"Closing balance · *"+m.money(flow.ClosingBalance)+"*")
	}
	return strings.Join(lines, "\n") + "\n\n🔗 *Sign in for the contribution report*\n" + link, nil
}
