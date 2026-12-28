package activation

import (
	"errors"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/expenses"
	expensehandlers "app/handlers/expenses"
	"app/models"
)

func Update(active bool) web.Handler {
	return func(r *web.Request) *web.Response {
		user, family, resp := expensehandlers.TemplateAdmin(r)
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

		err = expenses.SetTemplateActive(r, &tmpl, user, active)
		if errors.Is(err, expenses.ErrForbidden) {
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
}
