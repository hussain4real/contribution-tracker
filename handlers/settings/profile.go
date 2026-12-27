package settings

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type UpdateProfileForm struct {
	Name  string `json:"name"`
	Email string `json:"email" transform:"lowercase"`
}

func (f *UpdateProfileForm) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]().Ignore(r.User[models.User]())),
	), nil
}

type DeleteProfileForm struct {
	Password string `json:"password"`
}

func (f *DeleteProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, auth.CurrentPassword),
	)
}

func ProfileEdit(r *web.Request) *web.Response {
	return inertia.Render("settings/Profile", inertia.Props{
		"mustVerifyEmail": true,
		"status":          r.Session().Get("status"),
	})
}

func ProfileUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateProfileForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
	emailChanged := user.Email != form.Email
	values := db.Values{
		"name":  form.Name,
		"email": form.Email,
	}
	if emailChanged {
		values["email_verified_at"] = nil
	}

	if err := model.Update(r, user, values); err != nil {
		return web.Fail(err)
	}

	if emailChanged {
		if err := auth.SendVerificationLink(r, user); err != nil {
			r.Report(err)
		}
	}

	if urls.Has(r, "profile.edit") {
		return web.RedirectRoute("profile.edit")
	}

	return web.Redirect("/settings/profile")
}

func ProfileDestroy(r *web.Request) *web.Response {
	if _, err := r.Validate[DeleteProfileForm](); err != nil {
		return web.Fail(err)
	}

	user := r.User[models.User]()
	hasContributions, err := model.Query[models.Contribution]().
		WhereEq("user_id", user.ID).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if hasContributions {
		return web.Invalid("password", "This account has financial history and cannot be deleted. Contact support to request a privacy-safe anonymization.")
	}

	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, user); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.Redirect("/")
}
