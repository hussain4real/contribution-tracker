package finance

import (
	"context"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"math"

	"app/enums"
	"app/models"
)

// ContributionReviewFilters selects period, status, and branch filters for the contribution review screen.
type ContributionReviewFilters struct {
	Year      int64
	Month     int64
	Status    string
	BranchIDs []int64
}

// ContributionReviewRow holds one member's contribution state for the reviewed month.
type ContributionReviewRow struct {
	MembershipID   int64  `json:"membership_id"`
	UserID         int64  `json:"user_id"`
	MemberName     string `json:"member_name"`
	Category       string `json:"category"`
	CategoryLabel  string `json:"category_label"`
	ContributionID *int64 `json:"contribution_id"`
	ExpectedAmount int64  `json:"expected_amount"`
	PaidAmount     int64  `json:"paid_amount"`
	Balance        int64  `json:"balance"`
	Status         string `json:"status"`
	StatusLabel    string `json:"status_label"`
}

// ContributionReviewSummary aggregates review KPIs and status counts.
type ContributionReviewSummary struct {
	TotalExpected    int64          `json:"total_expected"`
	TotalCollected   int64          `json:"total_collected"`
	TotalOutstanding int64          `json:"total_outstanding"`
	CollectionRate   float64        `json:"collection_rate"`
	MemberCount      int            `json:"member_count"`
	StatusCounts     map[string]int `json:"status_counts"`
}

// ContributionReviewResult combines rows and summary for a family month.
type ContributionReviewResult struct {
	Rows    []ContributionReviewRow   `json:"rows"`
	Summary ContributionReviewSummary `json:"summary"`
}

// BuildContributionReview builds the per-member contribution status table and summary for a month.
func BuildContributionReview(ctx context.Context, family *models.Family, filters ContributionReviewFilters) (ContributionReviewResult, error) {
	if filters.Year == 0 || filters.Month == 0 {
		now := date.Now(ctx).UTC()
		filters.Year = int64(now.Year())
		filters.Month = int64(now.Month())
	}

	mq := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user").
		With("family_category").
		OrderBy("id")
	if filters.BranchIDs != nil {
		if len(filters.BranchIDs) == 0 {
			return ContributionReviewResult{
				Rows:    []ContributionReviewRow{},
				Summary: emptyReviewSummary(),
			}, nil
		}
		mq = mq.WhereIn("primary_branch_id", filters.BranchIDs)
	}
	memberships, err := mq.Get(ctx)
	if err != nil {
		return ContributionReviewResult{}, err
	}

	cq := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("year", filters.Year).
		WhereEq("month", filters.Month)
	if filters.BranchIDs != nil {
		cq = cq.WhereIn("branch_id", filters.BranchIDs)
	}
	contribs, err := cq.Get(ctx)
	if err != nil {
		return ContributionReviewResult{}, err
	}
	contribByUser := make(map[int64]models.Contribution, len(contribs))
	for _, c := range contribs {
		contribByUser[c.UserID] = c
	}

	today := date.Now(ctx).UTC().Format("2006-01-02")
	rows := make([]ContributionReviewRow, 0, len(memberships))
	summary := emptyReviewSummary()

	for _, m := range memberships {
		var cPtr *models.Contribution
		if c, ok := contribByUser[m.UserID]; ok {
			cc := c
			cPtr = &cc
		}

		var expected, paid int64
		var contribID *int64
		catSlug := "uncategorized"
		catLabel := "Uncategorized"
		status := enums.PaymentStatusUnpaid
		if cPtr != nil {
			cid := cPtr.ID
			contribID = &cid
			expected = cPtr.ExpectedAmount
			if cPtr.CategorySlug != nil && *cPtr.CategorySlug != "" {
				catSlug = *cPtr.CategorySlug
			}
			if cPtr.CategoryName != nil && *cPtr.CategoryName != "" {
				catLabel = *cPtr.CategoryName
			}
			if catSlug == "uncategorized" || catLabel == "Uncategorized" {
				snap := m.ContributionCategorySnapshot(ctx, int(filters.Year), int(filters.Month))
				if catSlug == "uncategorized" && snap.CategorySlug != nil && *snap.CategorySlug != "" {
					catSlug = *snap.CategorySlug
				}
				if catLabel == "Uncategorized" && snap.CategoryName != nil && *snap.CategoryName != "" {
					catLabel = *snap.CategoryName
				}
			}
			paid, err = effectiveContributionPaid(ctx, cPtr.ID)
			if err != nil {
				return ContributionReviewResult{}, err
			}
			if paid >= expected && expected > 0 {
				status = enums.PaymentStatusPaid
			} else if cPtr.EffectiveDueDate().String() < today {
				status = enums.PaymentStatusOverdue
			} else if paid > 0 {
				status = enums.PaymentStatusPartial
			}
		} else {
			snap := m.ContributionCategorySnapshot(ctx, int(filters.Year), int(filters.Month))
			if snap.CategoryAmount == nil || *snap.CategoryAmount <= 0 {
				continue
			}
			expected = *snap.CategoryAmount
			if snap.CategorySlug != nil && *snap.CategorySlug != "" {
				catSlug = *snap.CategorySlug
			}
			if snap.CategoryName != nil && *snap.CategoryName != "" {
				catLabel = *snap.CategoryName
			}
		}

		if filters.Status != "" && filters.Status != "all" && string(status) != filters.Status {
			continue
		}

		bal := expected - paid
		if bal < 0 {
			bal = 0
		}

		rows = append(rows, ContributionReviewRow{
			MembershipID:   m.ID,
			UserID:         m.UserID,
			MemberName:     m.DisplayName(),
			Category:       catSlug,
			CategoryLabel:  catLabel,
			ContributionID: contribID,
			ExpectedAmount: expected,
			PaidAmount:     paid,
			Balance:        bal,
			Status:         string(status),
			StatusLabel:    status.Label(),
		})

		summary.TotalExpected += expected
		summary.TotalCollected += paid
		summary.TotalOutstanding += bal
		summary.MemberCount++
		summary.StatusCounts[string(status)]++
	}

	if summary.TotalExpected > 0 {
		summary.CollectionRate = math.Round((float64(summary.TotalCollected)/float64(summary.TotalExpected))*1000) / 10
	}

	return ContributionReviewResult{Rows: rows, Summary: summary}, nil
}

func emptyReviewSummary() ContributionReviewSummary {
	return ContributionReviewSummary{
		StatusCounts: map[string]int{
			string(enums.PaymentStatusPaid):    0,
			string(enums.PaymentStatusPartial): 0,
			string(enums.PaymentStatusUnpaid):  0,
			string(enums.PaymentStatusOverdue): 0,
		},
	}
}

// AnnualContributions returns the recorded obligations and effective payments used by the annual report.
func AnnualContributions(ctx context.Context, familyID int64, year int, branchIDs []int64) ([]models.Contribution, error) {
	q := model.Query[models.Contribution]().
		WhereEq("family_id", familyID).
		WhereEq("year", year).
		With("payments")
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			return nil, nil
		}
		q = q.WhereIn("branch_id", branchIDs)
	}
	return q.Get(ctx)
}
