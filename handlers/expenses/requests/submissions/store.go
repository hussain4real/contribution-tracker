package submissions

import (
	"go.laravel.com/web"

	"app/expenses"
	expensehandlers "app/handlers/expenses"
)

func Store(r *web.Request) *web.Response {
	req, user, resp := expensehandlers.OfficerRequest(r)
	if resp != nil {
		return resp
	}
	if err := expenses.SubmitDraft(r, req, user); err != nil {
		return web.Invalid("request", err.Error())
	}
	return web.Back().With("success", "Expense draft submitted for review.")
}
