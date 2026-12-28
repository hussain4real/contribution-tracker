package cancellation

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/campaigns"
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
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.CancelCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := campaigns.CancelCampaign(r, &campaign, models.CurrentUser(r), form.Reason); err != nil {
		return web.Invalid("reason", err.Error())
	}
	return web.Back().With("success", "Campaign cancelled. Existing payments and obligations remain preserved.")
}
