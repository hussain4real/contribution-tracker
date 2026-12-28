package reversals

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/expenses"
	"app/models"
	"app/policies"
)

type StoreInput struct {
	Reason string `json:"reason"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	expense, err := model.FromRoute[models.Expense](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteExpense(&expense)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := expenses.ReverseExpense(r, &expense, models.CurrentUser(r), form.Reason, nil); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Expense reversed. The original record remains in the audit trail.")
}
