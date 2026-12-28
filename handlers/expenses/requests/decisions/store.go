package decisions

import (
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/expenses"
	expensehandlers "app/handlers/expenses"
)

type StoreInput struct {
	Decision string  `json:"decision"`
	Reason   *string `json:"reason"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Decision, rule.Required, rule.In("approved", "rejected")),
		rule.Field(&f.Reason, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	req, user, resp := expensehandlers.OfficerRequest(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}
	var reason *string
	if form.Reason != nil && strings.TrimSpace(*form.Reason) != "" {
		t := strings.TrimSpace(*form.Reason)
		reason = &t
	}
	if err := expenses.Decide(r, req, user, form.Decision, reason); err != nil {
		return web.Invalid("decision", err.Error())
	}
	return web.Back().With("success", "Expense decision recorded.")
}
