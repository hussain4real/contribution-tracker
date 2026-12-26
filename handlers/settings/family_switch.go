package settings

import (
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func FamilySwitch(r *web.Request) *web.Response {
	user := r.User[models.User]()
	slug := r.PathValue("family")
	if slug == "" {
		slug = r.PathValue("current_family")
	}
	if slug == "" {
		return web.Abort(http.StatusNotFound)
	}

	family, err := model.Query[models.Family]().
		WhereEq("slug", slug).
		First(r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	hasMembership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !hasMembership {
		return web.Abort(http.StatusForbidden)
	}

	if err := model.Update(r, user, db.Values{
		"current_family_id": family.ID,
		"family_id":         family.ID,
	}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", map[string]string{
		"type":    "success",
		"message": "Switched to " + family.Name + ".",
	})

	return web.Redirect("/f/" + family.Slug + "/dashboard")
}
