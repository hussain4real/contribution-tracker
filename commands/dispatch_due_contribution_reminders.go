package commands

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

type DispatchDueContributionReminders struct{}

func (*DispatchDueContributionReminders) Name() string { return "contributions:dispatch-due-reminders" }
func (*DispatchDueContributionReminders) Description() string {
	return "Dispatch due family contribution reminders in UTC"
}

func (*DispatchDueContributionReminders) Run(ctx context.Context, c *console.Console) error {
	now := date.Now(ctx).UTC()
	monthStr := now.Format("2006-01")
	families, err := model.Query[models.Family]().
		WhereNull("archived_at").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}

	failed := false
	for _, family := range families {
		settings, err := family.ReminderSettingsForMonth(monthStr)
		if err != nil {
			slog.WarnContext(ctx, "Invalid family contribution reminder settings.", "family_id", family.ID, "month", monthStr)
			failed = true
			continue
		}

		for _, pair := range [][2]int{{25, settings.ReminderDay}, {28, settings.FollowUpDay}} {
			dueStr := fmt.Sprintf("%s-%02d %s", monthStr, pair[1], settings.Time)
			due, err := time.Parse("2006-01-02 15:04", dueStr)
			if err != nil || due.After(now) {
				continue
			}
			cmd := &SendContributionReminders{
				day:      pair[0],
				year:     now.Year(),
				month:    int(now.Month()),
				familyID: family.ID,
			}
			if err := cmd.runWithOptions(ctx, c); err != nil {
				failed = true
			}
		}
	}
	if failed {
		return console.Exit(1)
	}
	return nil
}
