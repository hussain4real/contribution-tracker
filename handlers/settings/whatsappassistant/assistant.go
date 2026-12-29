package whatsappassistant

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/whatsapp/assistant"
)

type LinkForm struct {
	UserID int64 `json:"userId"`
}

func (f *LinkForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.UserID, rule.Required))
}

func Show(r *web.Request) *web.Response {
	if r.Session().Has("impersonating_from") {
		return web.Abort(http.StatusForbidden)
	}
	state, err := assistant.Profile(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(state).WithHeader("Cache-Control", "private, no-store")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[LinkForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.UserID != models.CurrentUser(r).ID || r.Session().Has("impersonating_from") {
		return web.Abort(http.StatusForbidden)
	}
	state, err := assistant.Issue(r, form.UserID)
	if err != nil {
		return web.Fail(err)
	}
	if state.Unavailable != "" {
		return web.Invalid("whatsapp", state.Unavailable)
	}
	return web.JSON(state).WithHeader("Cache-Control", "private, no-store")
}

func Destroy(r *web.Request) *web.Response {
	form, err := r.Validate[LinkForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.UserID != models.CurrentUser(r).ID || r.Session().Has("impersonating_from") {
		return web.Abort(http.StatusForbidden)
	}
	if err := assistant.Disconnect(r, form.UserID); err != nil {
		return web.Fail(err)
	}
	return Show(r)
}
