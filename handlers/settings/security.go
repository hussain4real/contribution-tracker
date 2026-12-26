package settings

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authflow"
	"app/mails"
	"app/models"
)

type UpdatePasswordForm struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *UpdatePasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

type ConfirmTwoFactorForm struct {
	Code string `json:"code"`
}

func (f *ConfirmTwoFactorForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Digits(6)),
	)
}

func SecurityEdit(r *web.Request) *web.Response {
	user := r.User[models.User]()
	passkeys, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		Latest().
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	passkeyItems := make([]map[string]any, 0, len(passkeys))
	for _, p := range passkeys {
		authenticator := "Passkey"
		if p.Credential.V != nil {
			if label, ok := p.Credential.V["authenticator"].(string); ok && label != "" {
				authenticator = label
			}
		}
		passkeyItems = append(passkeyItems, map[string]any{
			"id":            p.ID,
			"name":          p.Name,
			"authenticator": authenticator,
			"created_at":    p.CreatedAt,
			"last_used_at":  p.LastUsedAt,
		})
	}

	twoFactorEnabled := user.TwoFactorSecret != nil &&
		*user.TwoFactorSecret != "" &&
		user.TwoFactorConfirmedAt != nil

	return inertia.Render("settings/Security", inertia.Props{
		"canManageTwoFactor":   true,
		"canManagePasskeys":    true,
		"passkeys":             passkeyItems,
		"passwordRules":        "minlength: 8;",
		"twoFactorEnabled":     twoFactorEnabled,
		"requiresConfirmation": true,
	})
}

func UpdatePassword(r *web.Request) *web.Response {
	form, err := r.Validate[UpdatePasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
	if user.MustChangePasswordAt != nil {
		if err := model.Update(r, user, db.Values{"must_change_password_at": nil}); err != nil {
			return web.Fail(err)
		}
	}

	inertia.Flash(r, "toast", map[string]string{
		"type":    "success",
		"message": "Password updated.",
	})

	return web.Back()
}

func EnableTwoFactor(r *web.Request) *web.Response {
	user := r.User[models.User]()
	secret, err := authflow.GenerateTOTPSecret()
	if err != nil {
		return web.Fail(err)
	}
	codes, err := authflow.GenerateRecoveryCodes(authflow.DefaultRecoveryCount)
	if err != nil {
		return web.Fail(err)
	}

	encSecret, err := authflow.EncryptSecret(r, secret)
	if err != nil {
		return web.Fail(err)
	}
	encCodes, err := authflow.EncryptRecoveryCodes(r, codes)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, user, db.Values{
		"two_factor_secret":         encSecret,
		"two_factor_recovery_codes": encCodes,
		"two_factor_confirmed_at":   nil,
	}); err != nil {
		return web.Fail(err)
	}

	cfg := config.From(r)
	uri := authflow.TOTPProvisioningURI(cfg.App.Name, user.Email, secret)
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{
			"secret": secret,
			"qr_uri": uri,
		})
	}

	inertia.Flash(r, "status", "two-factor-authentication-enabled")
	return web.Back()
}

func ConfirmTwoFactor(r *web.Request) *web.Response {
	form, err := r.Validate[ConfirmTwoFactorForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return web.Invalid("code", "Two-factor authentication has not been enabled.")
	}

	secret, err := authflow.DecryptSecret(r, *user.TwoFactorSecret)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r).UTC()
	ok, err := authflow.VerifyTOTPCode(secret, strings.TrimSpace(form.Code), now)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Invalid("code", "The provided two factor authentication code was invalid.")
	}

	if err := model.Update(r, user, db.Values{"two_factor_confirmed_at": now}); err != nil {
		return web.Fail(err)
	}

	if user.TwoFactorRecoveryCodes != nil && *user.TwoFactorRecoveryCodes != "" {
		if codes, err := authflow.DecryptRecoveryCodes(r, *user.TwoFactorRecoveryCodes); err == nil && len(codes) > 0 {
			if err := mail.To(user).Send(r, mails.TwoFactorRecoveryCodesMail{
				User:          *user,
				RecoveryCodes: codes,
			}); err != nil {
				r.Report(err)
			}
		}
	}

	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"confirmed": true})
	}

	inertia.Flash(r, "status", "two-factor-authentication-confirmed")
	return web.Back()
}

func DisableTwoFactor(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if err := model.Update(r, user, db.Values{
		"two_factor_secret":         nil,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
	}); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	inertia.Flash(r, "status", "two-factor-authentication-disabled")
	return web.Back()
}

func RecoveryCodes(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" || user.TwoFactorRecoveryCodes == nil || *user.TwoFactorRecoveryCodes == "" {
		return web.JSON([]string{}).WithStatus(http.StatusOK)
	}

	codes, err := authflow.DecryptRecoveryCodes(r, *user.TwoFactorRecoveryCodes)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(codes)
}

func RegenerateRecoveryCodes(r *web.Request) *web.Response {
	user := r.User[models.User]()
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return web.Fail(&web.Error{
			Status:  http.StatusUnprocessableEntity,
			Message: "Two-factor authentication is not enabled.",
		})
	}

	codes, err := authflow.GenerateRecoveryCodes(authflow.DefaultRecoveryCount)
	if err != nil {
		return web.Fail(err)
	}
	encCodes, err := authflow.EncryptRecoveryCodes(r, codes)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, user, db.Values{"two_factor_recovery_codes": encCodes}); err != nil {
		return web.Fail(err)
	}

	if err := mail.To(user).Send(r, mails.TwoFactorRecoveryCodesMail{
		User:          *user,
		RecoveryCodes: codes,
	}); err != nil {
		r.Report(err)
	}

	if r.ExpectsJSON() {
		return web.JSON(codes)
	}

	inertia.Flash(r, "status", "recovery-codes-generated")
	return web.Back()
}
