package auth

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type ForgotPasswordForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
	)
}

type ResetPasswordForm struct {
	Token    string `json:"token"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *ResetPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

func ShowForgotPassword(r *web.Request) *web.Response {
	return inertia.Render("auth/ForgotPassword", inertia.Props{
		"status": r.Session().Get("status"),
	})
}

func SendResetLink(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.SendResetLink[models.User](r, form.Email); err != nil {
		return web.Fail(err)
	}

	const message = "A reset link will be sent if the account exists."
	inertia.Flash(r, "status", message)
	r.Session().Flash("status", message)

	return web.Back()
}

type ResetPasswordQuery struct {
	Email string `json:"email"`
}

func ShowResetPassword(r *web.Request) *web.Response {
	token := r.PathValue("token")
	q, _ := r.Query[ResetPasswordQuery]()
	email := q.Email

	if _, err := auth.ValidateResetToken[models.User](r, email, token); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("auth/ResetPassword", inertia.Props{
		"token": token,
		"email": email,
	})
}

func ResetPassword(r *web.Request) *web.Response {
	form, err := r.Validate[ResetPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password); err != nil {
		return web.Fail(err)
	}

	const message = "Your password has been reset."
	inertia.Flash(r, "status", message)
	r.Session().Flash("status", message)

	if urls.Has(r, "login") {
		return web.RedirectRoute("login")
	}

	return web.Redirect("/login")
}
