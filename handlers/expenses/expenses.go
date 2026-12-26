package expenses

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/expenses"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/policies"
	"app/services"
)

type IndexQuery struct {
	BranchID *int64 `json:"branch_id"`
	Entry    *int64 `json:"entry"`
}

type CreateQuery struct {
	AiDraft string `json:"ai_draft"`
}

type StoreExpenseForm struct {
	ExpenseCategoryID *int64 `json:"expense_category_id"`
	Amount            int64  `json:"amount"`
	Description       string `json:"description"`
	SpentAt           string `json:"spent_at"`
	IdempotencyKey    string `json:"idempotency_key"`
	BranchID          *int64 `json:"branch_id"`
}

func (f *StoreExpenseForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.Description, rule.Required, rule.Max(1000)),
		rule.Field(&f.SpentAt, rule.Required, rule.Date),
		rule.Field(&f.IdempotencyKey, rule.Required, rule.UUID),
	)
}

type ReversalForm struct {
	Reason string `json:"reason"`
}

func (f *ReversalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

// Index lists recorded expenses for the active family.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewAnyExpense()); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}

	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	q := model.Query[models.Expense]().
		WhereEq("family_id", family.ID).
		With("category").
		With("documents").
		OrderByDesc("spent_at").
		OrderByDesc("id")
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			q = q.WhereRaw("1 = 0")
		} else {
			q = q.WhereIn("branch_id", branchIDs)
		}
	}
	if query.Entry != nil && *query.Entry > 0 {
		q = q.WhereEq("id", *query.Entry)
	}

	page, err := q.Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	items := page.Items()
	expIDs := make([]int64, 0, len(items))
	recIDs := make([]int64, 0, len(items))
	for _, e := range items {
		expIDs = append(expIDs, e.ID)
		if e.RecordedBy != nil {
			recIDs = append(recIDs, *e.RecordedBy)
		}
	}
	revsByID := reversalsMap(r, family.ID, audit.MorphExpense, expIDs)
	usersByID := usersNameMap(r, recIDs)
	canRecord := user.CanRecordPayments()

	rows := page.Map(func(e models.Expense) map[string]any {
		docs := make([]map[string]any, 0)
		if canRecord {
			for _, d := range e.Documents {
				if d.Ready {
					docs = append(docs, map[string]any{"id": d.ID, "filename": d.Filename})
				}
			}
		}
		catName := "Uncategorized"
		if e.Category != nil {
			catName = e.Category.Name
		}
		var recorder *string
		if e.RecordedBy != nil {
			if n, ok := usersByID[*e.RecordedBy]; ok {
				recorder = &n
			}
		}
		rev, isRev := revsByID[e.ID]
		var revReason *string
		if isRev {
			rs := rev.Reason
			revReason = &rs
		}
		return map[string]any{
			"id":              e.ID,
			"documents":       docs,
			"can_upload":      canRecord,
			"amount":          e.Amount,
			"description":     e.Description,
			"category":        catName,
			"spent_at":        e.SpentAt.String(),
			"recorded_by":     recorder,
			"created_at":      e.CreatedAt.UTC().Format("2006-01-02"),
			"is_reversed":     isRev,
			"reversal_reason": revReason,
			"can_reverse":     !isRev && can(r, user, policies.DeleteExpense(&e)),
		}
	})

	supportsApprovals, _ := expenses.SupportsApprovals(r, family)
	return inertia.Render("Expenses/Index", inertia.Props{
		"expenses":             rows,
		"can_create":           canRecord,
		"can_manage_templates": supportsApprovals && user.IsAdmin(),
	})
}

// Create renders the new expense form, hydrating an optional AI draft.
func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.CreateExpense()); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}

	var draftValues map[string]any
	idempotencyKey := uuid.New().String()
	idempotencyScope := fmt.Sprintf("expense-%d-%d", family.ID, user.ID)
	if strings.TrimSpace(query.AiDraft) != "" {
		draft, err := services.From(r).AiDrafts.Read(r, query.AiDraft, user, family, enums.AiActionKindExpense)
		if err != nil {
			return web.Fail(err)
		}
		if draft != nil {
			draftValues = draft.Values
			idempotencyKey = draft.Key
			idempotencyScope += "-" + draft.Key
		}
	}

	cats, err := model.Query[models.ExpenseCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	catOptions := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		catOptions = append(catOptions, map[string]any{"id": c.ID, "name": c.Name})
	}

	return inertia.Render("Expenses/Create", inertia.Props{
		"aiDraft":          draftValues,
		"categories":       catOptions,
		"idempotencyKey":   idempotencyKey,
		"idempotencyScope": idempotencyScope,
	})
}

// Store records an immutable expense idempotently.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.CreateExpense()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreExpenseForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	spentAt, err := date.Parse(form.SpentAt)
	if err != nil {
		return web.Invalid("spent_at", "Enter a valid expense date.")
	}
	keyUUID, err := uuid.Parse(form.IdempotencyKey)
	if err != nil {
		return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
	}

	branchID, err := finance.ResolveWriteBranchID(r, user, family, form.BranchID, nil)
	if err != nil {
		return web.Fail(err)
	}

	var wasReversed bool
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		existing, err := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			First(ctx)
		if err == nil {
			recMatch := existing.RecordedBy != nil && *existing.RecordedBy == user.ID
			catMatch := equalInt64Ptr(existing.ExpenseCategoryID, form.ExpenseCategoryID)
			if !recMatch || existing.Amount != form.Amount || !catMatch ||
				existing.Description != form.Description || existing.SpentAt.String() != spentAt.String() {
				return errIdempotencyConflict
			}
			rev, err := model.Query[models.FinancialReversal]().
				WhereEq("family_id", family.ID).
				WhereEq("reversible_type", audit.MorphExpense).
				WhereEq("reversible_id", existing.ID).
				Exists(ctx)
			if err != nil {
				return err
			}
			wasReversed = rev
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		fid := family.ID
		uid := user.ID
		exp := models.Expense{
			FamilyID:          &fid,
			BranchID:          branchID,
			ExpenseCategoryID: form.ExpenseCategoryID,
			Amount:            form.Amount,
			Description:       strings.TrimSpace(form.Description),
			SpentAt:           spentAt,
			RecordedBy:        &uid,
			IdempotencyKey:    &keyUUID,
		}
		_, err = expenses.PostExpense(ctx, &exp)
		return err
	})
	if errors.Is(err, errIdempotencyConflict) {
		return web.Invalid("idempotency_key", "This request was already used for a different expense. Check the expense list before starting a new expense.")
	}
	if err != nil {
		return web.Invalid("amount", err.Error())
	}

	msg := "Expense recorded successfully."
	if wasReversed {
		msg = "This expense was already recorded and later reversed."
	}
	if urls.Has(r, "expenses.index") {
		return web.RedirectRoute("expenses.index", "current_family", family.Slug).With("success", msg)
	}
	return web.Redirect("/"+family.Slug+"/expenses").With("success", msg)
}

// Reverse appends an immutable reversal for a posted expense.
func Reverse(r *web.Request) *web.Response {
	expense, err := model.FromRoute[models.Expense](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteExpense(&expense)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ReversalForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := expenses.ReverseExpense(r, &expense, models.CurrentUser(r), form.Reason, nil); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Expense reversed. The original record remains in the audit trail.")
}

var errIdempotencyConflict = errors.New("idempotency conflict")

func currentFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user == nil {
		return nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	return user.Family
}

func can(r *web.Request, user *models.User, ability auth.Ability[models.User]) bool {
	ok, err := auth.Allows(r, user, ability)
	return err == nil && ok
}

func officerFamily(r *web.Request, checkFamilyID *int64) (*models.User, *models.Family, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil || !user.CanRecordPayments() {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	if checkFamilyID != nil && *checkFamilyID != family.ID {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	return user, family, nil
}

func reversalsMap(r *web.Request, familyID int64, morphType string, ids []int64) map[int64]models.FinancialReversal {
	out := make(map[int64]models.FinancialReversal)
	if len(ids) == 0 {
		return out
	}
	revs, err := model.Query[models.FinancialReversal]().
		WhereEq("family_id", familyID).
		WhereEq("reversible_type", morphType).
		WhereIn("reversible_id", ids).
		Get(r)
	if err != nil {
		return out
	}
	for _, rev := range revs {
		out[rev.ReversibleID] = rev
	}
	return out
}

func usersNameMap(r *web.Request, ids []int64) map[int64]string {
	out := make(map[int64]string)
	if len(ids) == 0 {
		return out
	}
	users, err := model.Query[models.User]().WhereIn("id", ids).Get(r)
	if err != nil {
		return out
	}
	for _, u := range users {
		out[u.ID] = u.Name
	}
	return out
}

func equalInt64Ptr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
