package expenses

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/expenses"
	"app/models"
)

type StoreTemplateForm struct {
	Description       string `json:"description"`
	Amount            int64  `json:"amount"`
	ExpenseCategoryID *int64 `json:"expense_category_id"`
	DayOfMonth        int    `json:"day_of_month"`
	IdempotencyKey    string `json:"idempotency_key"`
}

func (f *StoreTemplateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Description, rule.Required, rule.Max(1000)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.DayOfMonth, rule.Required, rule.Min(1), rule.Max(31)),
		rule.Field(&f.IdempotencyKey, rule.Required, rule.UUID),
	)
}

// TemplateIndex lists recurring monthly expense templates for admins on Organization plans.
func TemplateIndex(r *web.Request) *web.Response {
	user, family, resp := adminTemplateFamily(r)
	if resp != nil {
		return resp
	}

	page, err := model.Query[models.ExpenseTemplate]().
		WhereEq("family_id", family.ID).
		With("category").
		OrderByDesc("id").
		Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	rows := page.Map(func(t models.ExpenseTemplate) map[string]any {
		cat := "Uncategorized"
		if t.Category != nil {
			cat = t.Category.Name
		}
		var nextRun *string
		if t.NextRunOn != nil {
			s := t.NextRunOn.String()
			nextRun = &s
		}
		return map[string]any{
			"id":           t.ID,
			"description":  t.Description,
			"amount":       t.Amount,
			"category":     cat,
			"day_of_month": t.DayOfMonth,
			"next_run_on":  nextRun,
		}
	})

	cats, _ := model.Query[models.ExpenseCategory]().WhereEq("family_id", family.ID).OrderBy("name").Get(r)
	catOptions := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		catOptions = append(catOptions, map[string]any{"id": c.ID, "name": c.Name})
	}

	return inertia.Render("Expenses/Templates", inertia.Props{
		"templates":        rows,
		"categories":       catOptions,
		"idempotencyKey":   uuid.New().String(),
		"idempotencyScope": fmt.Sprintf("expense-template-%d-%d", family.ID, user.ID),
	})
}

// TemplateStore creates a monthly recurring expense template idempotently.
func TemplateStore(r *web.Request) *web.Response {
	user, family, resp := adminTemplateFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[StoreTemplateForm]()
	if err != nil {
		return web.Fail(err)
	}
	keyUUID, err := uuid.Parse(form.IdempotencyKey)
	if err != nil {
		return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
	}
	desc := strings.TrimSpace(form.Description)

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := lockEligibleFamily(ctx, family.ID); err != nil {
			return err
		}
		if form.ExpenseCategoryID != nil {
			if *form.ExpenseCategoryID <= 0 {
				return errCategoryNotFound
			}
			catExists, err := model.Query[models.ExpenseCategory]().
				WhereEq("family_id", family.ID).
				WhereEq("id", *form.ExpenseCategoryID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !catExists {
				return errCategoryNotFound
			}
		}

		existing, err := model.Query[models.ExpenseTemplate]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			First(ctx)
		if err == nil {
			if existing.Description != desc || existing.Amount != form.Amount ||
				!equalInt64Ptr(existing.ExpenseCategoryID, form.ExpenseCategoryID) ||
				existing.DayOfMonth != form.DayOfMonth {
				return errIdempotencyConflict
			}
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		nextRun := expenses.NextRecurringDate(form.DayOfMonth, date.Now(ctx).UTC())
		tmpl := models.ExpenseTemplate{
			FamilyID:          family.ID,
			ExpenseCategoryID: form.ExpenseCategoryID,
			Amount:            form.Amount,
			Description:       desc,
			DayOfMonth:        form.DayOfMonth,
			NextRunOn:         &nextRun,
			IdempotencyKey:    keyUUID,
		}
		if err := model.Create(ctx, &tmpl); err != nil {
			return err
		}
		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "expense_template.created",
			AuditableType: "expense_template",
			AuditableID:   tmpl.ID,
			After: map[string]any{
				"description":         desc,
				"amount":              form.Amount,
				"expense_category_id": form.ExpenseCategoryID,
				"day_of_month":        form.DayOfMonth,
			},
		})
		return err
	})
	if errors.Is(err, errForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, errCategoryNotFound) {
		return web.Invalid("expense_category_id", "The selected expense category does not belong to this family.")
	}
	if errors.Is(err, errIdempotencyConflict) {
		return web.Invalid("idempotency_key", "This request key was already used.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Monthly expense template saved.")
}

// TemplatePause pauses future draft generation for a recurring expense template.
func TemplatePause(r *web.Request) *web.Response {
	return setTemplateActive(r, false)
}

// TemplateResume resumes monthly draft generation for a paused expense template.
func TemplateResume(r *web.Request) *web.Response {
	return setTemplateActive(r, true)
}

func setTemplateActive(r *web.Request, active bool) *web.Response {
	user, family, resp := adminTemplateFamily(r)
	if resp != nil {
		return resp
	}

	tmpl, err := model.FromRoute[models.ExpenseTemplate](r, "expense_template")
	if err != nil {
		return web.Fail(err)
	}
	if tmpl.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := lockEligibleFamily(ctx, family.ID); err != nil {
			return err
		}
		locked, err := model.Query[models.ExpenseTemplate]().WhereEq("id", tmpl.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if (locked.NextRunOn != nil) == active {
			return nil
		}

		var nextRun *date.Date
		if active {
			now := date.Now(ctx).UTC()
			cand := expenses.NextRecurringDate(locked.DayOfMonth, now)
			monthStart := date.Date{Year: cand.Year, Month: cand.Month, Day: 1}
			exists, err := model.Query[models.ExpenseRequest]().
				WhereEq("family_id", family.ID).
				WhereEq("expense_template_id", locked.ID).
				WhereEq("template_month", monthStart.String()).
				Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				nextMonth := time.Date(cand.Year, cand.Month+1, 1, 0, 0, 0, 0, time.UTC)
				cand = expenses.NextRecurringDate(locked.DayOfMonth, nextMonth)
			}
			nextRun = &cand
		}

		if err := model.Update(ctx, &locked, db.Values{
			"next_run_on": nextRun,
			"updated_at":  date.Now(ctx),
		}); err != nil {
			return err
		}
		action := "expense_template.paused"
		if active {
			action = "expense_template.resumed"
		}
		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        action,
			AuditableType: "expense_template",
			AuditableID:   locked.ID,
		})
		return err
	})
	if errors.Is(err, errForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Fail(err)
	}

	msg := "Expense template paused."
	if active {
		msg = "Expense template resumed."
	}
	return web.Back().With("success", msg)
}

func adminTemplateFamily(r *web.Request) (*models.User, *models.Family, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil || !user.IsAdmin() {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	ok, err := expenses.SupportsApprovals(r, family)
	if err != nil {
		return nil, nil, web.Fail(err)
	}
	if !ok {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	return user, family, nil
}

func lockEligibleFamily(ctx context.Context, familyID int64) error {
	locked, err := model.Query[models.Family]().WhereEq("id", familyID).LockForUpdate().First(ctx)
	if err != nil {
		return err
	}
	if locked.IsArchived() || locked.IsSuspended() {
		return errForbidden
	}
	ok, err := expenses.SupportsApprovals(ctx, &locked)
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden
	}
	return nil
}
