package auth

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authflow"
	"app/models"
)

const (
	SessionLoginID       = "login.id"
	SessionLoginRemember = "login.remember"
)

type LoginForm struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("auth/Login", inertia.Props{
		"canResetPassword": true,
		"canRegister":      authflow.AllowRegistration(),
		"status":           r.Session().Get("status"),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "login:" + strings.ToLower(str.ASCII(strings.TrimSpace(form.Email))) + "|" + r.IPNetwork()
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again in :seconds seconds."))
		}
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", "These credentials do not match our records.")
	}
	if user.IsArchived() {
		return web.Invalid("email", "Your account has been archived.")
	}

	if err := rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}

	if hasConfirmedTwoFactor(user) {
		r.Session().Put(SessionLoginID, user.ID)
		r.Session().Put(SessionLoginRemember, form.Remember)
		if urls.Has(r, "two-factor.login") {
			return web.RedirectRoute("two-factor.login")
		}
		return web.Redirect("/two-factor-challenge")
	}

	if err := auth.Login(r, user, form.Remember); err != nil {
		return web.Fail(err)
	}

	return authflow.RedirectHome(r, user)
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.Redirect("/")
}

func hasConfirmedTwoFactor(user *models.User) bool {
	return user.TwoFactorSecret != nil &&
		*user.TwoFactorSecret != "" &&
		user.TwoFactorConfirmedAt != nil
}
