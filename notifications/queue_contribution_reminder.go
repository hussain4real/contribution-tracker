package notifications

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"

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
		channels := n.ResolveChannels(ctx, member)
		for _, ch := range channels {
			delivery := models.ContributionReminderDelivery{
				ContributionID: n.Contribution.ID,
				ReminderType:   n.Type,
				Channel:        ch,
				Status:         "queued",
			}
			if err := model.Create(ctx, &delivery); err != nil {
				return err
			}
		}

		conn, err := q.txQueue.Connection()
		if err != nil {
			return err
		}

		notifier := notification.OnConnection(conn)
		_ = time.Now()

		return notifier.Queue(ctx, n, member)
	})
}
