package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authflow"
	"app/models"
	"app/services"
)

type StorePasskeyForm struct {
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

func (f *StorePasskeyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
	)
}

type PasskeyLoginOptionsForm struct {
	Email string `json:"email" transform:"lowercase"`
}

type PasskeyLoginForm struct {
	Credential json.RawMessage `json:"credential"`
	Remember   bool            `json:"remember"`
}

func PasskeyRegisterOptions(r *web.Request) *web.Response {
	user := r.User[models.User]()
	existing, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	exclude := make([]string, 0, len(existing))
	for _, p := range existing {
		exclude = append(exclude, p.CredentialID)
	}

	options, err := authflow.BuildRegistrationOptions(r, user, exclude)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(options)
}

func PasskeyRegisterStore(r *web.Request) *web.Response {
	user := r.User[models.User]()
	// The form binder treats json.RawMessage as a list of bytes. WebAuthn sends an object.
	form, err := r.JSON[StorePasskeyForm]()
	if err != nil {
		return web.Fail(err)
	}
	failed, err := validation.Validate(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	if len(failed) != 0 {
		return web.InvalidErrors(failed)
	}

	credJSON := unwrapRawCredential(form.Credential)
	if len(credJSON) == 0 {
		return web.Invalid("credential", "Passkey credential data is required.")
	}

	cfg := config.From(r)
	reg, err := authflow.VerifyRegistration(r, cfg.App.URL, services.From(r).Config.PasskeysAllowedOrigins, credJSON)
	if err != nil {
		return web.Fail(&web.Error{
			Status:  http.StatusUnprocessableEntity,
			Message: err.Error(),
		})
	}

	userHandle := authflow.PasskeyUserHandle(cfg.App.Key, user.ID)
	record := models.Passkey{
		UserID:       user.ID,
		Name:         strings.TrimSpace(form.Name),
		CredentialID: reg.CredentialID,
		Credential:   db.NewJSON(authflow.EncodeCredentialRecord(reg, userHandle)),
	}
	if err := model.Create(r, &record); err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("credential", "This passkey is already registered.")
		}
		return web.Fail(err)
	}

	return web.Created(map[string]any{
		"id":            record.ID,
		"name":          record.Name,
		"credential_id": record.CredentialID,
		"authenticator": reg.Authenticator,
	})
}

func PasskeyLoginOptions(r *web.Request) *web.Response {
	var email string
	if r.Method == http.MethodPost {
		var form PasskeyLoginOptionsForm
		if err := r.BindInto(&form); err == nil {
			email = strings.ToLower(strings.TrimSpace(form.Email))
		}
	} else {
		q, _ := r.Query[PasskeyLoginOptionsForm]()
		email = strings.ToLower(strings.TrimSpace(q.Email))
	}

	var allow []string
	if email != "" {
		user, err := model.Query[models.User]().
			WhereEq("email", email).
			WhereNull("archived_at").
			First(r)
		if err == nil {
			passkeys, err := model.Query[models.Passkey]().
				WhereEq("user_id", user.ID).
				Get(r)
			if err != nil {
				return web.Fail(err)
			}
			for _, p := range passkeys {
				allow = append(allow, p.CredentialID)
			}
		}
	}

	options, err := authflow.BuildLoginOptions(r, allow)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(options)
}

func PasskeyLoginStore(r *web.Request) *web.Response {
	if _, err := rate.Attempt(r, "passkeys:"+r.IPNetwork(), rate.PerMinute(6)); err != nil {
		return web.Fail(err)
	}

	form, err := r.JSON[PasskeyLoginForm]()
	if err != nil {
		return web.Fail(err)
	}

	credJSON := unwrapRawCredential(form.Credential)
	if len(credJSON) == 0 {
		return web.Invalid("credential", "Passkey assertion data is required.")
	}

	var envelope struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(credJSON, &envelope); err != nil || strings.TrimSpace(envelope.ID) == "" {
		return web.Invalid("credential", "Passkey credential identifier is missing.")
	}

	passkey, err := model.Query[models.Passkey]().
		WhereEq("credential_id", envelope.ID).
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Invalid("credential", "We could not verify that passkey.")
	}
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().
		WhereEq("id", passkey.UserID).
		WhereNull("archived_at").
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Fail(&web.Error{Status: http.StatusForbidden, Message: "Your account is not eligible to sign in."})
	}
	if err != nil {
		return web.Fail(err)
	}

	coseKey, storedCount, err := authflow.DecodeStoredCredential(passkey.Credential.V)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusUnprocessableEntity, Message: "Stored passkey credential is invalid."})
	}

	cfg := config.From(r)
	res, err := authflow.VerifyAssertion(r, cfg.App.URL, services.From(r).Config.PasskeysAllowedOrigins, coseKey, storedCount, credJSON)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusUnprocessableEntity, Message: err.Error()})
	}

	updatedCred := passkey.Credential.V
	if updatedCred == nil {
		updatedCred = map[string]any{}
	}
	updatedCred["signCount"] = res.SignCount
	updatedCred["backupEligible"] = res.BackupEligible
	updatedCred["backupState"] = res.BackupState
	now := date.Now(r).UTC()

	if err := model.Update(r, &passkey, db.Values{
		"credential":   db.NewJSON(updatedCred),
		"last_used_at": now,
	}); err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, form.Remember); err != nil {
		return web.Fail(err)
	}

	homeURL, err := authflow.HomeURL(r, &user)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]string{"redirect": homeURL})
	}

	return auth.RedirectIntended(homeURL)
}

func PasskeyDestroy(r *web.Request) *web.Response {
	user := r.User[models.User]()
	id, err := r.PathInt("passkey")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	passkey, err := model.Query[models.Passkey]().
		WhereEq("id", id).
		WhereEq("user_id", user.ID).
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &passkey); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	return web.Back()
}

func PasskeyWellKnown(r *web.Request) *web.Response {
	securityURL := urls.To(r, "/settings/security")
	if urls.Has(r, "security.edit") {
		if resolved, err := urls.Route(r, "security.edit"); err == nil {
			securityURL = resolved
		}
	}

	return web.JSON(map[string]string{
		"enroll": securityURL,
		"manage": securityURL,
	})
}

func unwrapRawCredential(raw json.RawMessage) []byte {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var nested string
		if err := json.Unmarshal(raw, &nested); err == nil {
			return []byte(nested)
		}
	}
	return raw
}
