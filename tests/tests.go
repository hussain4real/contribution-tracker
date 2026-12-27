package tests

import (
	"testing"

	pdf "github.com/spatie/laravel-pdf-go"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	opts := bootstrap.Options()
	cloned := append(opts.Packages[:0:0], opts.Packages...)
	for i, pkg := range cloned {
		if _, ok := pkg.(*pdf.Package); ok {
			cloned[i] = pdf.New(func(cfg *pdf.Config) {
				cfg.Driver = "fake"
				cfg.Drivers = map[string]pdf.Driver{"fake": &pdf.FakeDriver{}}
			})
		}
	}
	opts.Packages = cloned

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"DATABASE_URL":         "sqlite::memory:",
			"DB_CONNECTION":        "",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"LARAVEL_PDF_DRIVER":   "fake",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, opts, with...)
}
