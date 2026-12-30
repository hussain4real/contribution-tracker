package commands

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/schedule"

	"app/services"
	"app/whatsapp/assistant"
)

var ErrUnencryptedProductionBackups = errors.New("production backups require BACKUP_ARCHIVE_PASSWORD to be configured")

// RequireEncryptedProductionBackups verifies that production backups use encrypted archives.
func RequireEncryptedProductionBackups(envName, archivePassword string) error {
	if strings.EqualFold(strings.TrimSpace(envName), "production") && strings.TrimSpace(archivePassword) == "" {
		return ErrUnencryptedProductionBackups
	}
	return nil
}

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("whatsapp:prune-drafts", assistant.PruneDrafts).EveryFiveMinutes().OnOneRunner()

	s.Command("trials:dispatch-welcomes").EveryMinute().WithoutOverlapping().OnOneRunner()

	s.Command("contributions:generate").
		MonthlyOn(1, "00:00").
		WithoutOverlapping().
		OnOneRunner()

	s.Command("contributions:dispatch-due-reminders").
		EveryFiveMinutes().
		WithoutOverlapping().
		OnOneRunner()

	s.Command("reports:dispatch-scheduled").
		EveryFiveMinutes().
		WithoutOverlapping().
		OnOneRunner()

	s.Command("expenses:generate-drafts").
		EveryFiveMinutes().
		WithoutOverlapping().
		OnOneRunner()

	s.Command("autopay:dispatch-charges").
		Hourly().
		WithoutOverlapping().
		OnOneRunner()

	s.Command("families:purge-archived").
		DailyAt("01:30").
		WithoutOverlapping().
		OnOneRunner()

	s.Command("backup:run --only-db --only-to-disk=s3 --isolated").
		Name("backup-run-staging").
		DailyAt("02:10").
		Environments("staging").
		WithoutOverlapping().
		OnOneRunner()

	s.Command("backup:clean --isolated").
		Name("backup-clean-staging").
		DailyAt("03:10").
		Environments("staging").
		WithoutOverlapping().
		OnOneRunner()

	if cfg := config.From(ctx); cfg.App.Env == config.Production && cfg.Filesystems.Default == "s3" {
		s.Command("backup:run --only-db --only-to-disk=backups --isolated").
			Name("backup-run-production").
			DailyAt("23:30").
			WithoutOverlapping().
			OnOneRunner()
		s.Command("backup:clean --isolated").
			Name("backup-clean-production").
			DailyAt("00:15").
			WithoutOverlapping().
			OnOneRunner()
		s.Command("backup:monitor").
			Name("backup-monitor-production").
			DailyAt("05:00").
			WithoutOverlapping().
			OnOneRunner()
		return
	}

	// Asia/Qatar (UTC+3, no DST) production backup schedule.
	qatar, err := time.LoadLocation("Asia/Qatar")
	if err != nil {
		qatar = time.FixedZone("Asia/Qatar", 3*60*60)
	}

	s.Command("backup:run --only-to-disk=local").
		Name("backup-run-local").
		DailyAt("23:30"). // 02:30 Asia/Qatar
		Environments("production").
		WithoutOverlapping().
		OnOneRunner().
		When(func(ctx context.Context) (bool, error) {
			if err := RequireEncryptedProductionBackups(string(config.From(ctx).App.Env), services.From(ctx).Config.BackupArchivePassword); err != nil {
				return false, err
			}
			now := date.Now(ctx).In(qatar)
			return now.Hour() == 2 && now.Minute() == 30, nil
		})

	s.Command("backup:clean").
		Name("backup-clean-local").
		DailyAt("00:15"). // 03:15 Asia/Qatar
		Environments("production").
		WithoutOverlapping().
		OnOneRunner().
		When(func(ctx context.Context) (bool, error) {
			now := date.Now(ctx).In(qatar)
			return now.Hour() == 3 && now.Minute() == 15, nil
		})

	s.Command("backups:sync-google-drive").
		Name("backup-sync-google-drive").
		DailyAt("00:30"). // 03:30 Asia/Qatar
		Environments("production").
		WithoutOverlapping().
		OnOneRunner().
		When(func(ctx context.Context) (bool, error) {
			now := date.Now(ctx).In(qatar)
			return now.Hour() == 3 && now.Minute() == 30, nil
		})

	s.Command("backup:monitor").
		Name("backup-monitor-local").
		DailyAt("05:00"). // 08:00 Asia/Qatar
		Environments("production").
		WithoutOverlapping().
		OnOneRunner().
		When(func(ctx context.Context) (bool, error) {
			now := date.Now(ctx).In(qatar)
			return now.Hour() == 8 && now.Minute() == 0, nil
		})
}
