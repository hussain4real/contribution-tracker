package contributions

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/enums"
	"app/familymw"
	"app/models"
	"app/notifications"
)

func SendEmailReminder(r *web.Request) *web.Response {
	return sendManualReminder(r, "mail", func(member *models.User) string {
		if member.Email == "" {
			return "Member does not have an email address."
		}
		return ""
	}, "Email reminder queued for %s.", "This member has disabled email contribution reminders.")
}

func SendWhatsAppReminder(r *web.Request) *web.Response {
	return sendManualReminder(r, "whatsapp", func(member *models.User) string {
		if !member.HasVerifiedWhatsApp() {
			return "Member has not verified a WhatsApp number."
		}
		return ""
	}, "WhatsApp reminder queued for %s.", "This member has disabled WhatsApp contribution reminders.")
}

func SendWebPushReminder(r *web.Request) *web.Response {
	return sendManualReminder(r, "webpush", func(member *models.User) string {
		exists, err := models.RegisteredPushDevices(member.ID).Exists(r)
		if err != nil {
			return "Unable to check the member’s browser notifications. Please try again."
		}
		if !exists {
			return "Member has not enabled browser notifications."
		}
		return ""
	}, "Browser reminder queued for %s.", "This member has disabled browser contribution reminders.")
}

func RetryReminderDelivery(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if !user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) &&
		!user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family) {
		return web.Abort(http.StatusForbidden)
	}

	delivery, err := model.FromRoute[models.ContributionReminderDelivery](r, "delivery")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &delivery, "contribution.user", "contribution.family", "contribution.payments"); err != nil {
		return web.Fail(err)
	}
	contrib := delivery.Contribution
	if contrib == nil || contrib.FamilyID == nil || *contrib.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}

	providerStatus := ""
	if delivery.ProviderMessageID != nil && *delivery.ProviderMessageID != "" {
		if msg, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", *delivery.ProviderMessageID).First(r); err == nil {
			providerStatus = msg.Status
		}
	}

	member := contrib.User
	displayStatus := delivery.DisplayStatus(providerStatus)
	if member == nil || contrib.RemainingAmount() <= 0 || family.IsArchived() ||
		!slices.Contains([]string{"reminder", "follow_up"}, delivery.ReminderType) ||
		!slices.Contains([]string{"mail", "whatsapp", "webpush"}, delivery.Channel) ||
		!slices.Contains([]string{"failed", "unconfirmed"}, displayStatus) {
		return web.Back().With("error", "This reminder cannot currently be retried.")
	}

	notif := notifications.NewContributionReminderNotification(*contrib, *family, delivery.ReminderType).
		OnlyChannels(delivery.Channel)
	if len(notif.ResolveChannels(r, member)) == 0 {
		return web.Back().With("error", "The member or family has disabled this reminder channel.")
	}

	txQueue := notifications.NewTransactionalNotificationQueue()
	conn, err := txQueue.ConnectionFor(r)
	if err != nil {
		return web.Fail(err)
	}

	queued := false
	err = db.Transaction(r, func(ctx context.Context) error {
		q := db.Table("contribution_reminder_deliveries").
			WhereEq("id", delivery.ID).
			WhereEq("status", delivery.Status)
		if delivery.ProviderMessageID == nil {
			q = q.WhereNull("provider_message_id")
		} else {
			q = q.WhereEq("provider_message_id", *delivery.ProviderMessageID)
		}
		if delivery.Status == "accepted" {
			q = q.WhereRaw("provider_message_id IN (SELECT wa_message_id FROM whatsapp_messages WHERE status = 'failed')")
		}
		affected, err := q.Update(ctx, db.Values{
			"status":              "queued",
			"provider_message_id": nil,
			"attempted_at":        nil,
			"accepted_at":         nil,
			"failed_at":           nil,
			"updated_at":          date.Now(ctx).UTC(),
		})
		if err != nil {
			return err
		}
		if affected != 1 {
			return nil
		}
		// A timeout can leave a manually retried WhatsApp message in flight at Meta.
		if _, err := queue.OnConnection(conn).Dispatch(ctx, notifications.SendContributionReminder{
			DeliveryID:    delivery.ID,
			SingleAttempt: delivery.Channel == "whatsapp",
		}); err != nil {
			return err
		}
		queued = true
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}

	if queued {
		return web.Back().With("success", "Reminder delivery queued again.")
	}
	return web.Back().With("error", "Delivery status changed. Refresh and check it before retrying.")
}

func sendManualReminder(
	r *web.Request,
	channel string,
	checkRecipient func(member *models.User) string,
	successTpl string,
	disabledMsg string,
) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if !user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) &&
		!user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family) {
		return web.Abort(http.StatusForbidden)
	}

	contrib, err := model.FromRoute[models.Contribution](r, "contribution")
	if err != nil {
		return web.Fail(err)
	}
	if contrib.FamilyID == nil || *contrib.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}
	if err := model.Load(r, &contrib, "user", "family", "payments"); err != nil {
		return web.Fail(err)
	}

	member := contrib.User
	if member == nil {
		return web.Back().With("error", "Member not found.")
	}
	if msg := checkRecipient(member); msg != "" {
		return web.Back().With("error", msg)
	}
	if contrib.RemainingAmount() <= 0 {
		return web.Back().With("error", "This contribution is already fully paid.")
	}

	reminderType := "reminder"
	today := date.Of(date.Now(r).UTC())
	if !today.Before(contrib.EffectiveDueDate()) {
		reminderType = "follow_up"
	}

	notif := notifications.NewContributionReminderNotification(contrib, *family, reminderType).
		OnlyChannels(channel)
	if len(notif.ResolveChannels(r, member)) == 0 {
		return web.Back().With("error", disabledMsg)
	}

	if err := notifications.NewQueueContributionReminder(nil).Queue(r, member, notif); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf(successTpl, member.Name))
}
