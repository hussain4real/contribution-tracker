package commands

import (
	"context"
	"flag"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/notifications"
)

const reminderDeliveryLockTTL = 30 * time.Second

type SendContributionReminders struct {
	day      int
	year     int
	month    int
	familyID int64
	after    int64
	through  int64
}

func (*SendContributionReminders) Name() string { return "contributions:remind" }
func (*SendContributionReminders) Description() string {
	return "Send contribution payment reminders to members with unpaid contributions"
}

func (cmd *SendContributionReminders) Flags(flags *flag.FlagSet) {
	flags.IntVar(&cmd.day, "day", 0, "Day of month (25 or 28)")
	flags.IntVar(&cmd.year, "year", 0, "Contribution year")
	flags.IntVar(&cmd.month, "month", 0, "Contribution month")
	flags.Int64Var(&cmd.familyID, "family", 0, "Specific family ID")
	flags.Int64Var(&cmd.after, "after", 0, "Contribution IDs above this cursor")
	flags.Int64Var(&cmd.through, "through", 0, "Last contribution ID in this batch")
}

func (cmd *SendContributionReminders) Run(ctx context.Context, c *console.Console) error {
	return cmd.runWithOptions(ctx, c)
}

func (cmd *SendContributionReminders) runWithOptions(ctx context.Context, c *console.Console) error {
	now := date.Now(ctx).UTC()
	day := cmd.day
	if day == 0 {
		day = now.Day()
	}
	if day != 25 && day != 28 {
		c.Error("The --day option must be 25 or 28.")
		return console.Exit(1)
	}
	reminderType := "reminder"
	sentCol := "reminder_sent_at"
	if day >= 28 {
		reminderType = "follow_up"
		sentCol = "follow_up_sent_at"
	}

	year := cmd.year
	if year == 0 {
		year = now.Year()
	}
	month := cmd.month
	if month == 0 {
		month = int(now.Month())
	}
	if year < 1 || month < 1 || month > 12 {
		c.Error("The contribution year and month must be valid integers.")
		return console.Exit(1)
	}

	c.Infof("Sending %s notifications for %d/%d...", reminderType, month, year)

	q := model.Query[models.Contribution]().
		WhereNull(sentCol).
		WhereEq("year", year).
		WhereEq("month", month).
		OrderBy("id")
	if cmd.familyID > 0 {
		q = q.WhereEq("family_id", cmd.familyID)
	}
	if cmd.after > 0 {
		q = q.Where("id", ">", cmd.after)
	}
	if cmd.through > 0 {
		q = q.Where("id", "<=", cmd.through)
	}

	contribs, err := q.With("payments").Get(ctx)
	if err != nil {
		return err
	}

	queuer := notifications.NewQueueContributionReminder(nil)
	totalSent := 0
	for _, contrib := range contribs {
		if contrib.IsPaid() || contrib.FamilyID == nil {
			continue
		}
		lockKey := fmt.Sprintf("contribution-reminder:%s:%d", sentCol, contrib.ID)
		acquired, err := cache.Lock(lockKey, reminderDeliveryLockTTL).Run(ctx, func(ctx context.Context) error {
			return db.Transaction(ctx, func(ctx context.Context) error {
				// Serialize the delivery check and insert with WhatsApp assistant confirmations.
				family, err := model.Query[models.Family]().WhereEq("id", *contrib.FamilyID).LockForUpdate().First(ctx)
				if err != nil && !db.IsNotFound(err) {
					return err
				}
				if err != nil || family.IsArchived() {
					return nil
				}
				fresh, err := model.Find[models.Contribution](ctx, contrib.ID)
				if err != nil && !db.IsNotFound(err) {
					return err
				}
				if err != nil || fresh.FamilyID == nil || *fresh.FamilyID != family.ID {
					return nil
				}
				if sentCol == "reminder_sent_at" && fresh.ReminderSentAt != nil {
					return nil
				}
				if sentCol == "follow_up_sent_at" && fresh.FollowUpSentAt != nil {
					return nil
				}
				if err := model.Load(ctx, &fresh, "payments"); err != nil {
					return err
				}
				if fresh.IsPaid() {
					return nil
				}

				membership, err := model.Query[models.FamilyMembership]().
					WhereEq("family_id", family.ID).
					WhereEq("user_id", fresh.UserID).
					WhereNull("archived_at").
					First(ctx)
				if err != nil || membership.ID == 0 {
					return nil
				}
				user, err := model.Find[models.User](ctx, fresh.UserID)
				if err != nil {
					return nil
				}

				n := notifications.NewContributionReminderNotification(fresh, family, reminderType)
				n.Scheduled = true
				if err := queuer.Queue(ctx, &user, n); err != nil {
					return err
				}

				sentAt := date.Now(ctx).UTC()
				if _, err := db.Table("contributions").WhereEq("id", fresh.ID).Update(ctx, db.Values{
					sentCol:      sentAt,
					"updated_at": sentAt,
				}); err != nil {
					return err
				}
				totalSent++
				return nil
			})
		})
		if err != nil {
			return err
		}
		_ = acquired
	}

	c.Infof("Sent %d %s notifications.", totalSent, reminderType)
	return nil
}
