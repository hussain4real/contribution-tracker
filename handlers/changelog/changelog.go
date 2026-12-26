package changelog

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

func Index(r *web.Request) *web.Response {
	releases, err := services.From(r).GitHubRelease.Releases(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Changelog/Index", inertia.Props{
		"releases": releases,
	})
}

func Seen(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	if err := services.From(r).GitHubRelease.MarkLatestSeen(r, user); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
