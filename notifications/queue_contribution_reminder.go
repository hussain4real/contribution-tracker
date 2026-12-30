package notifications

import (
	"context"
	"encoding/json"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
)

func HasRecentWhatsAppReminder(ctx context.Context, contributionID, exceptDeliveryID int64) (bool, error) {
	since := date.Now(ctx).UTC().Add(-24 * time.Hour)
	return db.Table("contribution_reminder_deliveries").WhereEq("contribution_id", contributionID).
		WhereEq("channel", "whatsapp").WhereNe("id", exceptDeliveryID).WhereNe("status", "unavailable").
		WhereRaw("(status = 'queued' OR created_at >= ? OR attempted_at >= ? OR accepted_at >= ?)", since, since, since).Exists(ctx)
}

type QueueContributionReminder struct {
	txQueue *TransactionalNotificationQueue
}

func NewQueueContributionReminder(txQueue *TransactionalNotificationQueue) *QueueContributionReminder {
	if txQueue == nil {
		txQueue = NewTransactionalNotificationQueue()
	}
	return &QueueContributionReminder{txQueue: txQueue}
}

func (q *QueueContributionReminder) Queue(ctx context.Context, member *models.User, n ContributionReminderNotification) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		conn, err := q.txQueue.ConnectionFor(ctx)
		if err != nil {
			return err
		}

		channels := n.ResolveChannels(ctx, member)
		for _, ch := range channels {
			if ch == "whatsapp" && n.Scheduled {
				recent, err := HasRecentWhatsAppReminder(ctx, n.Contribution.ID, 0)
				if err != nil {
					return err
				}
				if recent {
					continue
				}
			}
			if ch == "database" {
				payload, err := json.Marshal(n.DatabaseNotificationPayload(ctx))
				if err != nil {
					return err
				}
				now := date.Now(ctx).UTC()
				dbNotif := models.Notification{
					ID:             uuid.New(),
					Type:           contributionReminderType,
					NotifiableType: model.MorphName[models.User](),
					NotifiableID:   member.ID,
					Data:           string(payload),
					CreatedAt:      now,
					UpdatedAt:      now,
				}
				if err := model.Create(ctx, &dbNotif); err != nil {
					return err
				}
				delivery := models.ContributionReminderDelivery{
					ContributionID: n.Contribution.ID,
					ReminderType:   n.Type,
					Channel:        "database",
					Status:         "accepted",
					AttemptedAt:    &now,
					AcceptedAt:     &now,
				}
				if err := model.Create(ctx, &delivery); err != nil {
					return err
				}
				continue
			}

			delivery := models.ContributionReminderDelivery{
				ContributionID: n.Contribution.ID,
				ReminderType:   n.Type,
				Channel:        ch,
				Status:         "queued",
			}
			if err := model.Create(ctx, &delivery); err != nil {
				return err
			}
			if _, err := queue.OnConnection(conn).Dispatch(ctx, SendContributionReminder{
				DeliveryID: delivery.ID,
				Scheduled:  n.Scheduled,
			}); err != nil {
				return err
			}
		}

		return nil
	})
}
