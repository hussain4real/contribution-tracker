package whatsappassistant

import (
	"errors"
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

type PreferenceForm struct {
	UserID   int64  `json:"userId"`
	LinkID   int64  `json:"linkId"`
	FamilyID int64  `json:"familyId"`
	Action   string `json:"action"`
}

func (f *PreferenceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UserID, rule.Required, rule.Min(1)),
		rule.Field(&f.LinkID, rule.Required, rule.Min(1)),
		rule.Field(&f.FamilyID, rule.Required, rule.Min(1)),
		rule.Field(&f.Action, rule.Required, rule.In("enable", "disable", "enable_spoken_replies", "disable_spoken_replies")),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[PreferenceForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.UserID != models.CurrentUser(r).ID || r.Session().Has("impersonating_from") {
		return web.Abort(http.StatusForbidden)
	}
	err = assistant.UpdatePreference(r, form.UserID, form.LinkID, form.FamilyID, form.Action)
	if errors.Is(err, assistant.ErrPreferenceUnavailable) {
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Fail(err)
	}
	return Show(r)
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
