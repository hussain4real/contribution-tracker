package expenses

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/models"
)

// BudgetRow summarizes budgeted, actual, committed, and remaining spending for an expense category.
type BudgetRow struct {
	CategoryID *int64 `json:"category_id"`
	Category   string `json:"category"`
	Budget     *int64 `json:"budget"`
	Actual     int64  `json:"actual"`
	Committed  int64  `json:"committed"`
	Remaining  *int64 `json:"remaining"`
}

// BudgetSummary computes per-category budget vs actual and committed expense spending for month (YYYY-MM).
func BudgetSummary(ctx context.Context, family *models.Family, month string) ([]BudgetRow, error) {
	start, err := time.Parse("2006-01", month)
	if err != nil {
		return nil, fmt.Errorf("invalid month %q: %w", month, err)
	}
	from := start.Format("2006-01-02")
	to := start.AddDate(0, 1, 0).Format("2006-01-02")

	type sumRow struct {
		CategoryID *int64 `db:"expense_category_id"`
		Total      int64  `db:"total"`
	}

	var actualRows []sumRow
	if err := db.Table("expenses").
		SelectRaw("expense_category_id, COALESCE(SUM(amount), 0) AS total").
		WhereEq("family_id", family.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
		Where("spent_at", ">=", from).
		Where("spent_at", "<", to).
		GroupBy("expense_category_id").
		GetInto(ctx, &actualRows); err != nil {
		return nil, err
	}
	actualMap := make(map[int64]int64, len(actualRows))
	var actualUncat int64
	for _, r := range actualRows {
		if r.CategoryID == nil {
			actualUncat = r.Total
		} else {
			actualMap[*r.CategoryID] = r.Total
		}
	}

	reqRows, err := model.Query[models.ExpenseRequest]().
		WhereEq("family_id", family.ID).
		WhereIn("status", []string{"submitted", "approved"}).
		Where("spent_at", ">=", from).
		Where("spent_at", "<", to).
		WhereRaw("NOT EXISTS (SELECT 1 FROM expenses WHERE expense_request_id = expense_requests.id)").
		WhereRaw("NOT EXISTS (SELECT 1 FROM expense_approvals WHERE expense_request_id = expense_requests.id AND decision = 'rejected')").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	committedMap := make(map[int64]int64)
	var committedUncat int64
	for i := range reqRows {
		req := &reqRows[i]
		ok, err := isCommittedRequest(ctx, family, req)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if req.ExpenseCategoryID == nil {
			committedUncat += req.Amount
		} else {
			committedMap[*req.ExpenseCategoryID] += req.Amount
		}
	}

	budgets, err := model.Query[models.ExpenseBudget]().
		WhereEq("family_id", family.ID).
		WhereEq("month", from).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	budgetMap := make(map[int64]int64, len(budgets))
	for _, b := range budgets {
		budgetMap[b.ExpenseCategoryID] = b.Amount
	}

	categories, err := model.Query[models.ExpenseCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	rows := make([]BudgetRow, 0, len(categories)+1)
	for _, cat := range categories {
		id := cat.ID
		actual := actualMap[id]
		committed := committedMap[id]
		var limitPtr, remPtr *int64
		if lim, ok := budgetMap[id]; ok {
			l := lim
			rem := lim - actual - committed
			limitPtr = &l
			remPtr = &rem
		}
		rows = append(rows, BudgetRow{
			CategoryID: &id,
			Category:   cat.Name,
			Budget:     limitPtr,
			Actual:     actual,
			Committed:  committed,
			Remaining:  remPtr,
		})
	}
	rows = append(rows, BudgetRow{
		CategoryID: nil,
		Category:   "Uncategorized",
		Budget:     nil,
		Actual:     actualUncat,
		Committed:  committedUncat,
		Remaining:  nil,
	})

	return rows, nil
}

// CommittedRequestIDs returns the IDs and summed amount of approved, unpaid, unrejected
// expense requests in [from, to) for categoryID (nil = uncategorized) that meet both their
// snapshotted approval requirement and the family's current approval policy.
func CommittedRequestIDs(ctx context.Context, family *models.Family, from, to string, categoryID *int64) ([]int64, int64, error) {
	q := model.Query[models.ExpenseRequest]().
		WhereEq("family_id", family.ID).
		WhereIn("status", []string{"submitted", "approved"}).
		Where("spent_at", ">=", from).
		Where("spent_at", "<", to).
		WhereRaw("NOT EXISTS (SELECT 1 FROM expenses WHERE expense_request_id = expense_requests.id)").
		WhereRaw("NOT EXISTS (SELECT 1 FROM expense_approvals WHERE expense_request_id = expense_requests.id AND decision = 'rejected')")
	if categoryID == nil {
		q = q.WhereNull("expense_category_id")
	} else {
		q = q.WhereEq("expense_category_id", *categoryID)
	}

	reqRows, err := q.Get(ctx)
	if err != nil {
		return nil, 0, err
	}

	ids := make([]int64, 0, len(reqRows))
	var total int64
	for i := range reqRows {
		req := &reqRows[i]
		ok, err := isCommittedRequest(ctx, family, req)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			continue
		}
		ids = append(ids, req.ID)
		total += req.Amount
	}
	return ids, total, nil
}

func isCommittedRequest(ctx context.Context, family *models.Family, req *models.ExpenseRequest) (bool, error) {
	cnt, err := ApprovedCount(ctx, req)
	if err != nil {
		return false, err
	}
	needed, err := RequiredForRequest(family, req)
	if err != nil {
		return false, err
	}
	return cnt >= needed, nil
}
