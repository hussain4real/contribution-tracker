package commands

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/storage"

	"app/services"
)

type SyncBackupsToGoogleDrive struct {
	dryRun bool
}

func (*SyncBackupsToGoogleDrive) Name() string { return "backups:sync-google-drive" }
func (*SyncBackupsToGoogleDrive) Description() string {
	return "Sync retained local backups to Google Drive through rclone"
}

func (cmd *SyncBackupsToGoogleDrive) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "Show rclone actions without changing Google Drive")
}

func (cmd *SyncBackupsToGoogleDrive) Run(ctx context.Context, c *console.Console) error {
	appCfg := config.From(ctx)
	svcCfg := services.From(ctx).Config
	if err := RequireEncryptedProductionBackups(string(appCfg.App.Env), svcCfg.BackupArchivePassword); err != nil {
		c.Error(err.Error())
		return console.Exit(1)
	}

	if !svcCfg.BackupRcloneEnabled {
		c.Error("Google Drive backup sync is disabled. Set BACKUP_RCLONE_ENABLED=true to enable it.")
		return console.Exit(1)
	}

	remote := svcCfg.BackupRcloneRemote
	if remote == "" {
		c.Error("Google Drive backup sync remote is missing. Set BACKUP_RCLONE_REMOTE.")
		return console.Exit(1)
	}

	binary := svcCfg.BackupRcloneBinary
	if binary == "" {
		binary = "/usr/bin/rclone"
	}

	timeout := svcCfg.BackupRcloneTimeout
	if timeout <= 0 {
		timeout = 3600 * time.Second
	}

	backupName := svcCfg.BackupName
	if backupName == "" {
		backupName = "familyfund"
	}
	source, err := storage.Use("local").Path(ctx, backupName)
	if err != nil {
		c.Errorf("Unable to resolve local backup directory: %v", err)
		return console.Exit(1)
	}
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		c.Errorf("Local backup directory does not exist: %s", source)
		return console.Exit(1)
	}
	archives, _ := filepath.Glob(filepath.Join(source, "*.zip"))
	if len(archives) == 0 {
		c.Errorf("No local backup archives were found in: %s", source)
		return console.Exit(1)
	}

	syncArgs := []string{
		"sync",
		source,
		remote,
		"--create-empty-src-dirs",
		"--checksum",
		"--transfers", "4",
		"--checkers", "8",
	}
	if cmd.dryRun {
		syncArgs = append(syncArgs, "--dry-run")
	}
	if err := runRclone(ctx, c, binary, syncArgs, timeout, "sync"); err != nil {
		return console.Exit(1)
	}

	checkArgs := []string{
		"check",
		source,
		remote,
		"--one-way",
		"--checksum",
	}
	if err := runRclone(ctx, c, binary, checkArgs, timeout, "check"); err != nil {
		return console.Exit(1)
	}

	c.Info("Google Drive backup sync completed.")
	return nil
}

func runRclone(ctx context.Context, c *console.Console, binary string, args []string, timeout time.Duration, label string) error {
	c.Infof("Running rclone %s...", label)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, args...)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		c.Errorf("rclone %s failed: %v", label, err)
		if trimmed != "" {
			c.Line(trimmed)
		}
		return err
	}
	if trimmed != "" {
		c.Line(trimmed)
	}
	return nil
}
