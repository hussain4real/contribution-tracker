package bootstrap

import (
	"context"
	"fmt"
	"strings"

	backup "github.com/spatie/laravel-backup-go"
	pdf "github.com/spatie/laravel-pdf-go"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/storage"

	"app/authflow"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/familymw"
	"app/features"
	"app/finance"
	"app/jobs"
	"app/listeners"
	"app/mails"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/webpush"
	"app/whatsapp"
)

func Options() laravel.Options {
	jobs.BuildReportData = finance.BuildReport

	return laravel.Options{
		Configure: func(cfg *config.Config, env *config.Env) {
			if (cfg.App.Env == config.Staging || cfg.App.Env == config.Production) && cfg.Filesystems.Default == "s3" {
				// Private uploads and their database rows still refer to the "local" disk.
				env.Require("AWS_BUCKET")
				cfg.Filesystems.Disks["local"] = cfg.Filesystems.Disks["s3"]
				if cfg.App.Env == config.Production {
					if disk, ok := cfg.Filesystems.Disks["s3"].(config.S3Disk); ok {
						disk.Bucket = env.Require("AWS_BACKUP_BUCKET")
						cfg.Filesystems.Disks["backups"] = disk
					}
				}
			}
		},
		Register: func(app *laravel.Registrar) error {
			if proxies := app.Env().List("TRUSTED_PROXIES"); len(proxies) > 0 {
				app.Middleware(func(m *laravel.Middleware) {
					m.TrustedProxies = proxies
					m.TrustedHeaders = []string{"X-Forwarded-For", "X-Forwarded-Proto"}
				})
			}
			cfg := app.Config()
			if cfg.Mail.Mailer == "cloudflare" {
				app.Mailer("cloudflare", mails.Cloudflare{
					AccountID: app.Env().Require("CLOUDFLARE_MAIL_ACCOUNT_ID"),
					Token:     app.Env().Require("CLOUDFLARE_MAIL_TOKEN"),
				})
			}
			if cfg.App.Env == config.Production && cfg.Filesystems.Default == "s3" {
				backupBucket := strings.TrimSpace(app.Env().String("AWS_BACKUP_BUCKET"))
				if backupBucket == "" || backupBucket == app.Env().String("AWS_BUCKET") {
					return fmt.Errorf("production requires a separate AWS_BACKUP_BUCKET")
				}
			}
			app.Packages(backups(cfg.App.Env, cfg.Filesystems.Default))
			return nil
		},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Bare:     routes.Webhooks,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(
				auth.Session[models.User]{},
				familymw.EnsureUserIsNotArchived{},
				familymw.EnsureFamilyIsNotSuspended{},
				familymw.SetFamilyContext{},
				familymw.EnsurePasswordIsNotTemporary{},
				inertia.Middleware{
					Share:     familymw.ShareInertiaProps,
					ErrorPage: "Error",
				},
			)
		},
		Views: resources.Views,
		Users: []laravel.UserProvider{
			laravel.Users[models.User](authflow.Users{}),
		},
		NotificationChannels: []notification.Channel{
			webpush.Channel,
			whatsapp.NewChannel(func(ctx context.Context) *whatsapp.Client {
				return services.From(ctx).WhatsApp
			}),
		},

		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Packages: []laravel.Package{
			pdf.New(func(cfg *pdf.Config) {
				if cfg.Driver == "" || cfg.Driver == "browsershot" {
					cfg.Driver = "chrome"
				}
			}),
		},

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Features:  features.All,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func backups(env config.Environment, disk string) laravel.Package {
	return backup.New(func(cfg *backup.Config) {
		if cfg.Name == "" {
			cfg.Name = "familyfund"
		}
		if env == config.Staging {
			cfg.Disks = []string{"s3"}
			cfg.Files.Include = []string{}
		}
		if env == config.Production && disk == "s3" {
			cfg.Disks = []string{"backups"}
			cfg.Files.Include = []string{}
		}
		cfg.ResolveDisk = func(ctx context.Context, name string) (backup.Disk, error) {
			if env == config.Staging && strings.TrimSpace(cfg.Archive.Password) == "" {
				return nil, fmt.Errorf("staging backups require BACKUP_ARCHIVE_PASSWORD")
			}
			if err := commands.RequireEncryptedProductionBackups(string(env), cfg.Archive.Password); err != nil {
				return nil, err
			}
			if _, ok := config.From(ctx).Filesystems.Disks[name]; !ok {
				return nil, fmt.Errorf("backup: unknown disk %q", name)
			}
			return storage.From(ctx).Disk(name), nil
		}
	})
}
