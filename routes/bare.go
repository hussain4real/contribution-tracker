package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Bare(route *routing.Router, cfg *config.Config) {
	Webhooks(route, cfg)

	// Existing installs update the worker at its original URL and cannot follow redirects.
	route.Get("/manifest.webmanifest", manifest)
	route.Get("/build/manifest.webmanifest", manifest)
	route.Get("/web-push-sw.js", serviceWorker)
	route.Get("/build/sw.js", serviceWorker)
	route.Get("/offline.html", func(_ *web.Request) *web.Response {
		return web.File("public/offline.html").WithHeader("Cache-Control", "no-cache")
	})
}

func manifest(_ *web.Request) *web.Response {
	return web.File("public/manifest.webmanifest").
		WithHeader("Content-Type", "application/manifest+json").
		WithHeader("Cache-Control", "no-cache")
}

func serviceWorker(_ *web.Request) *web.Response {
	return web.File("public/web-push-sw.js").
		WithHeader("Content-Type", "text/javascript; charset=utf-8").
		WithHeader("Service-Worker-Allowed", "/").
		WithHeader("Cache-Control", "no-cache")
}
