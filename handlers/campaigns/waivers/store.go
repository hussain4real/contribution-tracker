package waivers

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
	Amount int64  `json:"amount"`
	Reason string `json:"reason"`
}

func (f *StoreInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	ob, err := model.FromRoute[models.CampaignObligation](r, "campaign_obligation")
	if err != nil {
		return web.Fail(err)
	}
	campaign, err := model.Query[models.Campaign]().WhereEq("id", ob.CampaignID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.WaiveCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreInput]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := campaigns.WaiveCampaignObligation(r, &ob, models.CurrentUser(r), form.Amount, form.Reason); err != nil {
		return web.Invalid("amount", err.Error())
	}

	return web.Back().With("success", "Obligation waiver recorded.")
}
