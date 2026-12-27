package notifications

import (
	"context"
	"encoding/json"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
)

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
			if ch == "database" {
				payload, err := json.Marshal(n.DatabaseNotificationPayload(ctx))
				if err != nil {
					return err
				}
				now := date.Now(ctx).UTC()
				dbNotif := models.Notification{
					ID:             uuid.New(),
					Type:           "App\\Notifications\\ContributionReminderNotification",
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
			}); err != nil {
				return err
			}
		}

		return nil
	})
}
