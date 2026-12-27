package notifications

import (
	"context"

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
