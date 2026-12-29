package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/models"
)

// ActiveFamilyForUser resolves the user's current active non-archived family where they hold an active membership.
func ActiveFamilyForUser(ctx context.Context, user *models.User) (*models.Family, error) {
	if user == nil {
		return nil, nil
	}
	fid, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil, nil
	}
	f, err := model.Query[models.Family]().
		WhereEq("id", fid).
		WhereNull("archived_at").
		WhereRaw("id IN (SELECT family_id FROM family_members WHERE user_id = ? AND archived_at IS NULL)", user.ID).
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// IsOfficer returns true if user holds an active officer membership (admin or financial_secretary) in family.
func IsOfficer(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	if user == nil || family == nil {
		return false, nil
	}
	m, err := activeMembership(ctx, user, family.ID)
	if err != nil || m == nil {
		return false, err
	}
	return m.Role.CanViewAllMembers(), nil
}

// CanViewTotals mirrors FamilyFinancialVisibility::totals.
func CanViewTotals(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	officer, err := IsOfficer(ctx, user, family)
	if err != nil || officer {
		return officer, err
	}
	return family.MemberFinancialVisibility == "summary" || family.MemberFinancialVisibility == "transactions", nil
}

// CanViewTransactions mirrors FamilyFinancialVisibility::transactions.
func CanViewTransactions(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	officer, err := IsOfficer(ctx, user, family)
	if err != nil || officer {
		return officer, err
	}
	return family.MemberFinancialVisibility == "transactions", nil
}

// FundActivity separates cash movement by posting date from obligations by contribution month.
type FundActivity struct {
	Received       int64 `json:"received"`
	Expenses       int64 `json:"expenses"`
	Adjustments    int64 `json:"adjustments"`
	OpeningBalance int64 `json:"opening_balance"`
	ClosingBalance int64 `json:"closing_balance"`
}

type MonthlyOverview struct {
	Period string `json:"period"`
	FundActivity
	Outstanding int64 `json:"outstanding"`
}

// FundActivityForPeriod computes effective ledger movement from start through the day before endExclusive.
func FundActivityForPeriod(ctx context.Context, familyID int64, start, endExclusive time.Time, branchIDs []int64) (FundActivity, error) {
	from := start.Format("2006-01-02")
	end := endExclusive.Format("2006-01-02")

	payBefore, err := effectivePaymentsSum(ctx, familyID, branchIDs, "", from)
	if err != nil {
		return FundActivity{}, err
	}
	campBefore, err := effectiveCampaignAllocationsSum(ctx, familyID, branchIDs, "", from)
	if err != nil {
		return FundActivity{}, err
	}
	adjBefore, err := effectiveAdjustmentsSum(ctx, familyID, branchIDs, "", from)
	if err != nil {
		return FundActivity{}, err
	}
	expBefore, err := effectiveExpensesSum(ctx, familyID, branchIDs, "", from)
	if err != nil {
		return FundActivity{}, err
	}
	opening := payBefore + campBefore + adjBefore - expBefore

	payments, err := effectivePaymentsSum(ctx, familyID, branchIDs, from, end)
	if err != nil {
		return FundActivity{}, err
	}
	campaigns, err := effectiveCampaignAllocationsSum(ctx, familyID, branchIDs, from, end)
	if err != nil {
		return FundActivity{}, err
	}
	received := payments + campaigns

	spent, err := effectiveExpensesSum(ctx, familyID, branchIDs, from, end)
	if err != nil {
		return FundActivity{}, err
	}
	adjusted, err := effectiveAdjustmentsSum(ctx, familyID, branchIDs, from, end)
	if err != nil {
		return FundActivity{}, err
	}

	return FundActivity{
		Received:       received,
		Expenses:       spent,
		Adjustments:    adjusted,
		OpeningBalance: opening,
		ClosingBalance: opening + received + adjusted - spent,
	}, nil
}

// OverviewForMonth computes the effective ledger overview for the calendar month starting at monthStart.
func OverviewForMonth(ctx context.Context, familyID int64, monthStart time.Time, branchIDs []int64) (MonthlyOverview, error) {
	start := time.Date(monthStart.Year(), monthStart.Month(), 1, 0, 0, 0, 0, time.UTC)
	activity, err := FundActivityForPeriod(ctx, familyID, start, start.AddDate(0, 1, 0), branchIDs)
	if err != nil {
		return MonthlyOverview{}, err
	}

	cq := model.Query[models.Contribution]().
		WhereEq("family_id", familyID).
		WhereEq("year", int64(start.Year())).
		WhereEq("month", int64(start.Month()))
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			cq = cq.WhereEq("branch_id", -1)
		} else {
			cq = cq.WhereIn("branch_id", branchIDs)
		}
	}
	contribs, err := cq.Get(ctx)
	if err != nil {
		return MonthlyOverview{}, err
	}
	var outstanding int64
	for _, c := range contribs {
		paid, err := effectiveContributionPaid(ctx, c.ID)
		if err != nil {
			return MonthlyOverview{}, err
		}
		if rem := c.ExpectedAmount - paid; rem > 0 {
			outstanding += rem
		}
	}

	return MonthlyOverview{
		Period:       fmt.Sprintf("%04d-%02d", start.Year(), start.Month()),
		FundActivity: activity,
		Outstanding:  outstanding,
	}, nil
}

// EffectiveBalance returns total effective payments + campaign allocations + adjustments - expenses for familyID.
func EffectiveBalance(ctx context.Context, familyID int64, branchIDs []int64) (int64, error) {
	p, err := effectivePaymentsSum(ctx, familyID, branchIDs, "", "")
	if err != nil {
		return 0, err
	}
	c, err := effectiveCampaignAllocationsSum(ctx, familyID, branchIDs, "", "")
	if err != nil {
		return 0, err
	}
	a, err := effectiveAdjustmentsSum(ctx, familyID, branchIDs, "", "")
	if err != nil {
		return 0, err
	}
	e, err := effectiveExpensesSum(ctx, familyID, branchIDs, "", "")
	if err != nil {
		return 0, err
	}
	return p + c + a - e, nil
}

// EffectivePaymentsTotal returns total effective contribution payments + campaign allocations.
func EffectivePaymentsTotal(ctx context.Context, familyID int64, branchIDs []int64) (int64, error) {
	p, err := effectivePaymentsSum(ctx, familyID, branchIDs, "", "")
	if err != nil {
		return 0, err
	}
	c, err := effectiveCampaignAllocationsSum(ctx, familyID, branchIDs, "", "")
	if err != nil {
		return 0, err
	}
	return p + c, nil
}

func effectivePaymentsSum(ctx context.Context, familyID int64, branchIDs []int64, from, before string) (int64, error) {
	q := db.Table("payments").
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch)
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			return 0, nil
		}
		q = q.WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ? AND branch_id IN ("+int64Placeholders(len(branchIDs))+"))", append([]any{familyID}, toAnySlice(branchIDs)...)...)
	} else {
		q = q.WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ?)", familyID)
	}
	if from != "" {
		q = q.Where("paid_at", ">=", from)
	}
	if before != "" {
		q = q.Where("paid_at", "<", before)
	}
	return q.Sum[int64](ctx, "amount")
}

func effectiveCampaignAllocationsSum(ctx context.Context, familyID int64, branchIDs []int64, from, before string) (int64, error) {
	q := db.Table("campaign_payment_allocations").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch)
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			return 0, nil
		}
		q = q.WhereRaw("campaign_id IN (SELECT id FROM campaigns WHERE family_id = ? AND branch_id IN ("+int64Placeholders(len(branchIDs))+"))", append([]any{familyID}, toAnySlice(branchIDs)...)...)
	}
	if from != "" {
		q = q.Where("paid_at", ">=", from)
	}
	if before != "" {
		q = q.Where("paid_at", "<", before)
	}
	return q.Sum[int64](ctx, "amount")
}

func effectiveExpensesSum(ctx context.Context, familyID int64, branchIDs []int64, from, before string) (int64, error) {
	q := db.Table("expenses").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense)
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			return 0, nil
		}
		q = q.WhereIn("branch_id", branchIDs)
	}
	if from != "" {
		q = q.Where("spent_at", ">=", from)
	}
	if before != "" {
		q = q.Where("spent_at", "<", before)
	}
	return q.Sum[int64](ctx, "amount")
}

func effectiveAdjustmentsSum(ctx context.Context, familyID int64, branchIDs []int64, from, before string) (int64, error) {
	q := db.Table("fund_adjustments").
		WhereEq("family_id", familyID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = fund_adjustments.id)", audit.MorphFundAdjustment)
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			return 0, nil
		}
		q = q.WhereIn("branch_id", branchIDs)
	}
	if from != "" {
		q = q.Where("recorded_at", ">=", from)
	}
	if before != "" {
		q = q.Where("recorded_at", "<", before)
	}
	return q.Sum[int64](ctx, "amount")
}

func effectiveContributionPaid(ctx context.Context, contributionID int64) (int64, error) {
	return db.Table("payments").
		WhereEq("contribution_id", contributionID).
		WhereRaw("(payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payments.payment_batch_id))", audit.MorphPaymentBatch).
		Sum[int64](ctx, "amount")
}

func activeMembership(ctx context.Context, user *models.User, familyID int64) (*models.FamilyMembership, error) {
	if user == nil {
		return nil, nil
	}
	if user.RelationLoaded("family_memberships") {
		return user.MembershipForFamilyID(familyID), nil
	}
	m, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", familyID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		With("family_role").
		With("branch_memberships").
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func int64Placeholders(n int) string {
	if n <= 0 {
		return ""
	}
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
