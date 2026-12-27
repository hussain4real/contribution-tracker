package reversals

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/finance"
	"app/models"
	"app/policies"
)

type StoreInput struct {
	Reason string `json:"reason"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Min(5), rule.Max(1000)),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	batch, err := model.FromRoute[models.PaymentBatch](r, "payment_batch")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ReversePaymentBatch(&batch)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := finance.ReversePaymentBatch(r, &batch, user, form.Reason, nil); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Payment receipt reversed. The original record remains in the audit trail.")
}
