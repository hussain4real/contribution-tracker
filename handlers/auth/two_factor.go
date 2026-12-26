package auth

import (
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authflow"
	"app/models"
)

type TwoFactorChallengeForm struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

func (f *TwoFactorChallengeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Max(16)),
		rule.Field(&f.RecoveryCode, rule.Max(64)),
	)
}

func TwoFactorCreate(r *web.Request) *web.Response {
	if !r.HasSession() || !r.Session().Has(SessionLoginID) {
		return redirectToLogin(r)
	}

	return inertia.Render("auth/TwoFactorChallenge")
}

func TwoFactorStore(r *web.Request) *web.Response {
	loginID, ok := r.Session().Value[int64](SessionLoginID)
	if !ok || loginID <= 0 {
		return redirectToLogin(r)
	}

	if _, err := rate.Attempt(r, fmt.Sprintf("two-factor:%d", loginID), rate.PerMinute(5)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("code", "Too many attempts. Please wait :seconds seconds."))
		}
		return web.Fail(err)
	}

	form, err := r.Validate[TwoFactorChallengeForm]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().
		WhereEq("id", loginID).
		WhereNull("archived_at").
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		r.Session().Forget(SessionLoginID, SessionLoginRemember)
		return redirectToLogin(r)
	}
	if err != nil {
		return web.Fail(err)
	}

	code := strings.TrimSpace(form.Code)
	recovery := strings.TrimSpace(form.RecoveryCode)
	if code == "" && recovery == "" {
		return web.Invalid("code", "Enter an authentication code or a recovery code.")
	}

	if recovery != "" {
		if user.TwoFactorRecoveryCodes == nil || *user.TwoFactorRecoveryCodes == "" {
			return web.Invalid("recovery_code", "The provided two factor recovery code was invalid.")
		}
		codes, err := authflow.DecryptRecoveryCodes(r, *user.TwoFactorRecoveryCodes)
		if err != nil {
			return web.Fail(err)
		}
		remaining, ok := authflow.VerifyAndConsumeRecoveryCode(codes, recovery)
		if !ok {
			return web.Invalid("recovery_code", "The provided two factor recovery code was invalid.")
		}
		encrypted, err := authflow.EncryptRecoveryCodes(r, remaining)
		if err != nil {
			return web.Fail(err)
		}
		if err := model.Update(r, &user, db.Values{"two_factor_recovery_codes": encrypted}); err != nil {
			return web.Fail(err)
		}
	} else {
		if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
			return web.Invalid("code", "The provided two factor authentication code was invalid.")
		}
		secret, err := authflow.DecryptSecret(r, *user.TwoFactorSecret)
		if err != nil {
			return web.Fail(err)
		}
		valid, err := authflow.VerifyTOTPCode(secret, code, date.Now(r).UTC())
		if err != nil || !valid {
			return web.Invalid("code", "The provided two factor authentication code was invalid.")
		}
	}

	remember := r.Session().ValueOr(SessionLoginRemember, false)
	r.Session().Forget(SessionLoginID, SessionLoginRemember)

	if err := auth.Login(r, &user, remember); err != nil {
		return web.Fail(err)
	}

	return authflow.RedirectHome(r, &user)
}

func redirectToLogin(r *web.Request) *web.Response {
	if urls.Has(r, "login") {
		return web.RedirectRoute("login")
	}
	return web.Redirect("/login")
}
