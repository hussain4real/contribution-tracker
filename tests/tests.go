package tests

import (
	"testing"

	pdf "github.com/spatie/laravel-pdf-go"
	laravel "go.laravel.com"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	client, _ := NewWithFakePDF(t, with...)
	return client
}

func NewWithFakePDF(t testing.TB, with ...laraveltest.Option) (*laraveltest.Client, *pdf.FakeDriver) {
	t.Helper()
	fakePDF := &pdf.FakeDriver{}
	opts := Options()
	useFakePDF(&opts, fakePDF)
	with = append([]laraveltest.Option{laraveltest.Env(testVariables), laraveltest.RefreshDatabase}, with...)
	return laraveltest.New(t, opts, with...), fakePDF
}

// Options keeps the application defaults for fixtures with their own routes.
func Options() laravel.Options {
	opts := bootstrap.Options()
	for i, driver := range opts.Drivers {
		if driver == sqlite.Driver {
			opts.Drivers[i] = templateDriver{driver.(sqliteDriver)}
		}
	}
	return opts
}

func useFakePDF(opts *laravel.Options, fakePDF *pdf.FakeDriver) {
	cloned := append(opts.Packages[:0:0], opts.Packages...)
	for i, pkg := range cloned {
		if _, ok := pkg.(*pdf.Package); ok {
			cloned[i] = pdf.New(func(cfg *pdf.Config) {
				cfg.Driver = "fake"
				cfg.Drivers = map[string]pdf.Driver{"fake": fakePDF}
			})
		}
	}
	opts.Packages = cloned
}

var testVariables = map[string]string{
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
}
