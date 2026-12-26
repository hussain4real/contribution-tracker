package settings

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func AppearanceEdit(r *web.Request) *web.Response {
	return inertia.Render("settings/Appearance")
}
