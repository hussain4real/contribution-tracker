package auth

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/authflow"
	"app/models"
)

func VerifyEmailNotice(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if user.HasVerifiedEmail() {
		return authflow.RedirectHome(r, user)
	}

	return inertia.Render("auth/VerifyEmail", inertia.Props{
		"status": r.Session().Get("status"),
	})
}

func VerifyEmail(r *web.Request) *web.Response {
	user, err := auth.VerifyEmail[models.User](r)
	switch {
	case errors.Is(err, urls.ErrExpired),
		errors.Is(err, urls.ErrInvalidSignature),
		errors.Is(err, auth.ErrInvalidVerificationLink):
		inertia.Flash(r, "status", "That verification link has expired or is invalid. Please request a new one.")
		if urls.Has(r, "verification.notice") {
			return web.RedirectRoute("verification.notice")
		}
		return web.Redirect("/email/verify")
	case err != nil:
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "Your email is verified.")

	return authflow.RedirectHome(r, user)
}

func ResendVerification(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if user.HasVerifiedEmail() {
		return authflow.RedirectHome(r, user)
	}

	if err := auth.SendVerificationLink(r, user); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "verification-link-sent")
	r.Session().Flash("status", "verification-link-sent")

	return web.Back()
}
