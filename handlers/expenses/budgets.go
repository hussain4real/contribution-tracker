package expenses

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/expenses"
	"app/models"
)

type BudgetQuery struct {
	Month    string `json:"month"`
	Category *int64 `json:"category"`
	Amount   int64  `json:"amount"`
	Kind     string `json:"kind"`
}

type StoreBudgetForm struct {
	ExpenseCategoryID int64  `json:"expense_category_id"`
	Month             string `json:"month"`
	Amount            int64  `json:"amount"`
}

func (f *StoreBudgetForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ExpenseCategoryID, rule.Required, rule.Min(1)),
		rule.Field(&f.Month, rule.Required, rule.Regex(`^\d{4}-(0[1-9]|1[0-2])$`)),
		rule.Field(&f.Amount, rule.Required, rule.Min(0), rule.Max(999_999_999)),
	)
}

type StoreCategoryForm struct {
	Name string `json:"name"`
}

func (f *StoreCategoryForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
	)
}

// BudgetIndex displays advisory monthly expense budgets vs actual and committed spend.
func BudgetIndex(r *web.Request) *web.Response {
	user, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	query, err := r.Query[BudgetQuery]()
	if err != nil {
		return web.Fail(err)
	}
	month := strings.TrimSpace(query.Month)
	if month == "" {
		month = date.Now(r).Format("2006-01")
	}

	rows, err := expenses.BudgetSummary(r, family, month)
	if err != nil {
		return web.Invalid("month", err.Error())
	}

	supportsApprovals, _ := expenses.SupportsApprovals(r, family)
	return inertia.Render("Expenses/Budgets", inertia.Props{
		"month":                month,
		"rows":                 rows,
		"can_manage":           user.IsAdmin(),
		"can_manage_templates": supportsApprovals && user.IsAdmin(),
	})
}

// BudgetStore creates or updates a monthly expense category budget.
func BudgetStore(r *web.Request) *web.Response {
	user, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}
	if !user.IsAdmin() {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreBudgetForm]()
	if err != nil {
		return web.Fail(err)
	}
	monthDate, err := date.Parse(form.Month + "-01")
	if err != nil {
		return web.Invalid("month", "Enter a valid month in YYYY-MM format.")
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		catExists, err := model.Query[models.ExpenseCategory]().
			WhereEq("family_id", family.ID).
			WhereEq("id", form.ExpenseCategoryID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !catExists {
			return errCategoryNotFound
		}

		existing, err := model.Query[models.ExpenseBudget]().
			WhereEq("family_id", family.ID).
			WhereEq("expense_category_id", form.ExpenseCategoryID).
			WhereEq("month", monthDate.String()).
			First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			budget := models.ExpenseBudget{
				FamilyID:          family.ID,
				ExpenseCategoryID: form.ExpenseCategoryID,
				Month:             monthDate,
				Amount:            form.Amount,
			}
			if err := model.Create(ctx, &budget); err != nil {
				return err
			}
			fid, uid := family.ID, user.ID
			_, err = audit.Record(ctx, audit.Entry{
				FamilyID:      &fid,
				ActorID:       &uid,
				Action:        "expense_budget.saved",
				AuditableType: "expense_budget",
				AuditableID:   budget.ID,
				After: map[string]any{
					"amount":              budget.Amount,
					"month":               budget.Month.String(),
					"expense_category_id": budget.ExpenseCategoryID,
				},
			})
			return err
		}
		if err != nil {
			return err
		}
		if existing.Amount == form.Amount {
			return nil
		}
		before := map[string]any{"amount": existing.Amount}
		if err := model.Update(ctx, &existing, db.Values{
			"amount":     form.Amount,
			"updated_at": date.Now(ctx),
		}); err != nil {
			return err
		}
		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "expense_budget.saved",
			AuditableType: "expense_budget",
			AuditableID:   existing.ID,
			Before:        before,
			After: map[string]any{
				"amount":              form.Amount,
				"month":               existing.Month.String(),
				"expense_category_id": existing.ExpenseCategoryID,
			},
		})
		return err
	})
	if errors.Is(err, errCategoryNotFound) {
		return web.Invalid("expense_category_id", "The selected expense category does not belong to this family.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if urls.Has(r, "expense-budgets.index") {
		return web.RedirectRoute("expense-budgets.index", "current_family", family.Slug, "month", form.Month).
			With("success", "Monthly budget saved. Budget limits are advisory.")
	}
	return web.Redirect("/f/"+family.Slug+"/expense-budgets?month="+form.Month).
		With("success", "Monthly budget saved. Budget limits are advisory.")
}

// BudgetStoreCategory creates an expense category if it does not already exist (case-insensitive).
func BudgetStoreCategory(r *web.Request) *web.Response {
	user, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[StoreCategoryForm]()
	if err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(form.Name)

	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		exists, err := model.Query[models.ExpenseCategory]().
			WhereEq("family_id", family.ID).
			WhereRaw("LOWER(name) = ?", strings.ToLower(name)).
			Exists(ctx)
		if err != nil || exists {
			return err
		}
		cat := models.ExpenseCategory{
			FamilyID: family.ID,
			Name:     name,
		}
		if err := model.Create(ctx, &cat); err != nil {
			return err
		}
		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "expense_category.created",
			AuditableType: "expense_category",
			AuditableID:   cat.ID,
			After:         map[string]any{"name": name},
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Expense category is ready.")
}

// BudgetPreview returns an advisory JSON budget check for a candidate expense amount.
func BudgetPreview(r *web.Request) *web.Response {
	_, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	query, err := r.Query[BudgetQuery]()
	if err != nil {
		return web.Fail(err)
	}
	month := strings.TrimSpace(query.Month)
	if month == "" {
		month = date.Now(r).Format("2006-01")
	}

	advisory, err := computeAdvisory(r, family, query.Category, month, query.Amount, false)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"advisory": advisory}).
		WithHeader("Cache-Control", "private, no-store")
}

// BudgetDetails lists the underlying actual or committed entries for a category/month.
func BudgetDetails(r *web.Request) *web.Response {
	_, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	query, err := r.Query[BudgetQuery]()
	if err != nil {
		return web.Fail(err)
	}
	month := strings.TrimSpace(query.Month)
	if month == "" {
		month = date.Now(r).Format("2006-01")
	}
	start, err := time.Parse("2006-01", month)
	if err != nil {
		return web.Invalid("month", "Enter a valid month in YYYY-MM format.")
	}
	from := start.Format("2006-01-02")
	to := start.AddDate(0, 1, 0).Format("2006-01-02")

	catName := "Uncategorized"
	if query.Category != nil {
		cat, err := model.Query[models.ExpenseCategory]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *query.Category).
			First(r)
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		if err != nil {
			return web.Fail(err)
		}
		catName = cat.Name
	}

	kind := query.Kind
	if kind != "committed" {
		kind = "actual"
	}

	var total int64
	var entries any

	if kind == "actual" {
		q := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
			Where("spent_at", ">=", from).
			Where("spent_at", "<", to).
			OrderByDesc("spent_at").
			OrderByDesc("id")
		if query.Category == nil {
			q = q.WhereNull("expense_category_id")
		} else {
			q = q.WhereEq("expense_category_id", *query.Category)
		}
		sumQ := db.Table("expenses").
			WhereEq("family_id", family.ID).
			WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = expenses.id)", audit.MorphExpense).
			Where("spent_at", ">=", from).
			Where("spent_at", "<", to)
		if query.Category == nil {
			sumQ = sumQ.WhereNull("expense_category_id")
		} else {
			sumQ = sumQ.WhereEq("expense_category_id", *query.Category)
		}
		total, _ = sumQ.Sum[int64](r, "amount")
		page, err := q.Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}
		entries = page.Map(func(e models.Expense) map[string]any {
			return map[string]any{
				"id":          e.ID,
				"description": e.Description,
				"amount":      e.Amount,
				"spent_at":    e.SpentAt.String(),
				"url":         fmt.Sprintf("/f/%s/expenses?entry=%d", family.Slug, e.ID),
			}
		})
	} else {
		q := model.Query[models.ExpenseRequest]().
			WhereEq("family_id", family.ID).
			WhereIn("status", []string{"submitted", "approved"}).
			Where("spent_at", ">=", from).
			Where("spent_at", "<", to).
			WhereRaw("NOT EXISTS (SELECT 1 FROM expenses WHERE expense_request_id = expense_requests.id)").
			WhereRaw("NOT EXISTS (SELECT 1 FROM expense_approvals WHERE expense_request_id = expense_requests.id AND decision = 'rejected')").
			OrderByDesc("spent_at").
			OrderByDesc("id")
		if query.Category == nil {
			q = q.WhereNull("expense_category_id")
		} else {
			q = q.WhereEq("expense_category_id", *query.Category)
		}
		sumQ := db.Table("expense_requests").
			WhereEq("family_id", family.ID).
			WhereIn("status", []string{"submitted", "approved"}).
			Where("spent_at", ">=", from).
			Where("spent_at", "<", to).
			WhereRaw("NOT EXISTS (SELECT 1 FROM expenses WHERE expense_request_id = expense_requests.id)").
			WhereRaw("NOT EXISTS (SELECT 1 FROM expense_approvals WHERE expense_request_id = expense_requests.id AND decision = 'rejected')")
		if query.Category == nil {
			sumQ = sumQ.WhereNull("expense_category_id")
		} else {
			sumQ = sumQ.WhereEq("expense_category_id", *query.Category)
		}
		total, _ = sumQ.Sum[int64](r, "amount")
		page, err := q.Paginate(r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}
		entries = page.Map(func(er models.ExpenseRequest) map[string]any {
			return map[string]any{
				"id":          er.ID,
				"description": er.Description,
				"amount":      er.Amount,
				"spent_at":    er.SpentAt.String(),
				"url":         fmt.Sprintf("/f/%s/expense-requests?entry=%d", family.Slug, er.ID),
			}
		})
	}

	return inertia.Render("Expenses/BudgetDetails", inertia.Props{
		"entries":  entries,
		"total":    total,
		"month":    month,
		"category": catName,
		"kind":     kind,
	})
}

func computeAdvisory(ctx context.Context, family *models.Family, categoryID *int64, month string, amount int64, alreadyCommitted bool) (map[string]any, error) {
	if categoryID == nil {
		return nil, nil
	}
	rows, err := expenses.BudgetSummary(ctx, family, month)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.CategoryID == nil || *row.CategoryID != *categoryID || row.Budget == nil {
			continue
		}
		projected := row.Actual + row.Committed
		if !alreadyCommitted {
			projected += amount
		}
		return map[string]any{
			"category":  row.Category,
			"budget":    *row.Budget,
			"actual":    row.Actual,
			"committed": row.Committed,
			"projected": projected,
			"remaining": *row.Budget - projected,
			"over":      projected > *row.Budget,
		}, nil
	}
	return nil, nil
}

var errCategoryNotFound = errors.New("expense category not found")
