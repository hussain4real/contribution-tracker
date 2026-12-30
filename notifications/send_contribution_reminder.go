package notifications

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/services"
	"app/webpush"
	"app/whatsapp"
)

// SendContributionReminder delivers a single tracked contribution reminder row and records its outcome.
type SendContributionReminder struct {
	DeliveryID    int64
	SingleAttempt bool
	Scheduled     bool
}

func (j SendContributionReminder) JobOptions() queue.Options {
	if j.SingleAttempt {
		return queue.Options{Tries: 1}
	}
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{30 * time.Second, 120 * time.Second, 300 * time.Second},
	}
}

func (j SendContributionReminder) Handle(ctx context.Context) error {
	delivery, err := model.Find[models.ContributionReminderDelivery](ctx, j.DeliveryID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil || delivery.Status != "queued" {
		return err
	}

	contrib, err := model.Query[models.Contribution]().
		WhereEq("id", delivery.ContributionID).
		With("user", "family", "payments").
		First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	now := date.Now(ctx).UTC()
	unavailable := func() error {
		_, err := db.Table("contribution_reminder_deliveries").WhereEq("id", delivery.ID).
			WhereEq("status", "queued").Update(ctx, db.Values{"status": "unavailable", "updated_at": now})
		return err
	}
	if err != nil || contrib.User == nil || contrib.Family == nil || contrib.RemainingAmount() <= 0 {
		return unavailable()
	}
	notif := NewContributionReminderNotification(contrib, *contrib.Family, delivery.ReminderType).
		OnlyChannels(delivery.Channel)
	if !slices.Contains(notif.ResolveChannels(ctx, contrib.User), delivery.Channel) {
		return unavailable()
	}
	if j.Scheduled && delivery.Channel == "whatsapp" {
		recent, err := HasRecentWhatsAppReminder(ctx, contrib.ID, delivery.ID)
		if err != nil {
			return err
		}
		if recent {
			return unavailable()
		}
	}

	if _, err := db.Table("contribution_reminder_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
		"attempted_at": now,
		"updated_at":   now,
	}); err != nil {
		return err
	}

	msgs, err := notif.Messages(ctx, contrib.User)
	if err != nil {
		return err
	}

	switch delivery.Channel {
	case "mail":
		if msgs.Mail == nil {
			return nil
		}
		if err := mail.To(contrib.User).Send(ctx, msgs.Mail); err != nil {
			return err
		}
		_, err = db.Table("contribution_reminder_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
			"status":      "accepted",
			"accepted_at": now,
			"failed_at":   nil,
			"updated_at":  now,
		})
		return err

	case "whatsapp":
		var waMsg *whatsapp.Message
		for _, ch := range msgs.Channels {
			if m, ok := ch.(whatsapp.Message); ok {
				cp := m
				waMsg = &cp
				break
			}
		}
		if waMsg == nil {
			return errors.New("WhatsApp reminder template unavailable")
		}
		return j.SendWhatsApp(ctx, contrib.User, contrib.Family.ID, *waMsg)

	case "webpush":
		var wpMsg *webpush.Message
		for _, ch := range msgs.Channels {
			if m, ok := ch.(webpush.Message); ok {
				cp := m
				wpMsg = &cp
				break
			}
		}
		if wpMsg == nil {
			return nil
		}
		if err := webpush.SendToUser(ctx, contrib.User.ID, *wpMsg); err != nil {
			return err
		}
		_, err = db.Table("contribution_reminder_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
			"status":      "accepted",
			"accepted_at": now,
			"failed_at":   nil,
			"updated_at":  now,
		})
		return err
	}

	return nil
}

func (j SendContributionReminder) SendWhatsApp(ctx context.Context, member *models.User, familyID int64, msg whatsapp.Message) error {
	if member == nil || !member.HasVerifiedWhatsApp() {
		return errors.New("member has no verified WhatsApp number")
	}
	now := date.Now(ctx).UTC()
	wa := services.From(ctx).WhatsApp
	if wa == nil {
		wa = whatsapp.NewClient()
	}
	msg.FamilyID, msg.UserID = &familyID, &member.ID
	res, row := wa.PostMessage(ctx, whatsapp.NormalisePhone(*member.WhatsappPhone), msg)
	if !res.Success || res.WAMessageID == "" {
		row.Status = "failed"
		if err := model.Create(ctx, row); err != nil {
			return err
		}
		msg := res.Error
		if msg == "" {
			msg = "No provider message ID was returned"
		}
		return fmt.Errorf("WhatsApp contribution reminder delivery failed: %s", msg)
	}
	err := whatsapp.RecordReserved(ctx, row, func(ctx context.Context) error {
		_, err := db.Table("contribution_reminder_deliveries").WhereEq("id", j.DeliveryID).Update(ctx, db.Values{
			"status":              "accepted",
			"provider_message_id": res.WAMessageID,
			"accepted_at":         now,
			"failed_at":           nil,
			"updated_at":          now,
		})
		return err
	})
	if err != nil {
		// The provider already accepted this reminder. Never retry the send on a bookkeeping error.
		return queue.Fail(err)
	}
	return nil
}

func (j SendContributionReminder) Failed(ctx context.Context, _ error) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("contribution_reminder_deliveries").
		WhereEq("id", j.DeliveryID).
		WhereNe("status", "accepted").
		Update(ctx, db.Values{
			"status":      "failed",
			"accepted_at": nil,
			"failed_at":   now,
			"updated_at":  now,
		})
	return err
}
