package activation

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/campaigns"
	"app/models"
	"app/policies"
)

func Store(r *web.Request) *web.Response {
	campaign, err := model.FromRoute[models.Campaign](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ActivateCampaign(&campaign)); err != nil {
		return web.Fail(err)
	}
	if _, err := campaigns.ActivateCampaign(r, &campaign, models.CurrentUser(r)); err != nil {
		return web.Invalid("campaign", err.Error())
	}
	return web.Back().With("success", "Campaign activated and obligations materialized.")
}
