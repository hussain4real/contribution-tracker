package auth

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authflow"
	"app/familymw"
	"app/models"
)

// RequirePassword is a middleware enforcing recent password confirmation.
type RequirePassword = familymw.RequirePassword

type ConfirmPasswordForm struct {
	Password string `json:"password"`
}

func (f *ConfirmPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, auth.CurrentPassword),
	)
}

func ConfirmPasswordCreate(r *web.Request) *web.Response {
	return inertia.Render("auth/ConfirmPassword")
}

func ConfirmPasswordStore(r *web.Request) *web.Response {
	if _, err := r.Validate[ConfirmPasswordForm](); err != nil {
		return web.Fail(err)
	}

	authflow.MarkPasswordConfirmed(r)

	user := models.CurrentUser(r)
	if user == nil {
		return auth.RedirectIntended("/")
	}

	return authflow.RedirectHome(r, user)
}
