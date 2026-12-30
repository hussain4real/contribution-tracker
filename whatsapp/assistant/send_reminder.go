package assistant

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/agents"
	"app/audit"
	"app/models"
	"app/notifications"
	"app/whatsapp"
)

type reminderAuthorization struct {
	DeliveryID, LinkID, FamilyID, OfficerID int64
	Scope                                   transactionGuard
	Target                                  reviewedReminder
	Expires                                 time.Time
}

// The queue stores an encrypted snapshot, never the officer's confirmation or contact list.
type SendReminder struct {
	DeliveryID    int64
	Authorization string
}

func (d *draft) queueReminders(ctx context.Context, m *agents.WhatsAppMember) (string, error) {
	if err := checkReminderQuota(ctx, m.Family, len(d.Review.Reminders)+1); err != nil {
		return "", err
	}
	conn, err := notifications.NewTransactionalNotificationQueue().ConnectionFor(ctx)
	if err != nil {
		return "", err
	}
	expires := date.Now(ctx).UTC().Add(draftTTL)
	ids := make([]int64, 0, len(d.Review.Reminders))
	for _, target := range d.Review.Reminders {
		delivery := models.ContributionReminderDelivery{
			ContributionID: target.ContributionID, ReminderType: target.Kind, Channel: "whatsapp", Status: "queued",
		}
		if err := model.Create(ctx, &delivery); err != nil {
			return "", err
		}
		sealed, err := crypt.Encrypt(ctx, reminderAuthorization{
			DeliveryID: delivery.ID, LinkID: d.LinkID, FamilyID: m.FamilyID, OfficerID: m.ID,
			Scope: d.Scope, Target: target, Expires: expires,
		})
		if err != nil {
			return "", err
		}
		if _, err := queue.OnConnection(conn).Dispatch(ctx, SendReminder{DeliveryID: delivery.ID, Authorization: sealed}); err != nil {
			return "", err
		}
		ids = append(ids, delivery.ID)
	}
	_, err = audit.Record(ctx, audit.Entry{
		FamilyID: &m.FamilyID, ActorID: &m.UserID, AuditableType: audit.MorphFamilyMembership, AuditableID: m.ID,
		Action: "whatsapp.reminders_queued", Metadata: map[string]any{"delivery_ids": ids},
	})
	return fmt.Sprintf("🔔 *WhatsApp reminders queued* · %d\n\nI’ll recheck each recipient before sending. Open the contribution’s Reminder Delivery Log to check delivery.", len(ids)), err
}

func (SendReminder) JobOptions() queue.Options {
	return queue.Options{Tries: 1}
}

func (j SendReminder) Handle(ctx context.Context) error {
	a, err := crypt.Decrypt[reminderAuthorization](ctx, j.Authorization)
	if err != nil {
		return err
	}
	if j.DeliveryID != a.DeliveryID {
		return nil
	}
	delivery := db.Table("contribution_reminder_deliveries").WhereEq("id", j.DeliveryID).
		WhereEq("contribution_id", a.Target.ContributionID).WhereEq("reminder_type", a.Target.Kind).
		WhereEq("channel", "whatsapp").WhereEq("status", "queued").WhereNull("attempted_at")
	ready, err := delivery.Exists(ctx)
	if err != nil || !ready {
		return err
	}
	user, msg, err := a.message(ctx)
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	if user == nil || !now.Before(a.Expires) {
		_, err := delivery.Update(ctx, db.Values{"status": "unavailable", "updated_at": now})
		return err
	}
	// Claim once before contacting the provider. A timeout may still mean Meta received the message.
	claimed, err := delivery.Update(ctx, db.Values{"attempted_at": now, "updated_at": now})
	if err != nil || claimed != 1 {
		return err
	}
	return (notifications.SendContributionReminder{DeliveryID: j.DeliveryID}).SendWhatsApp(ctx, user, a.FamilyID, msg)
}

func (a reminderAuthorization) message(ctx context.Context) (*models.User, whatsapp.Message, error) {
	var empty whatsapp.Message
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", a.LinkID).WhereEq("family_id", a.FamilyID).
		WhereNotNull("linked_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, empty, nil
	}
	if err != nil {
		return nil, empty, err
	}
	p := pendingReply{UserID: link.UserID, LinkID: a.LinkID, FamilyID: a.FamilyID, MembershipID: a.OfficerID, VerifiedAt: link.VerifiedAt}
	m, err := p.currentMember(ctx, link.Phone)
	if err != nil || m == nil || !a.Scope.matches(m) || !m.Transactions.Enabled() || !m.Transactions.Remind {
		return nil, empty, err
	}
	members, err := m.VisibleMembers(ctx, a.Target.MembershipID)
	if err != nil || len(members) != 1 {
		return nil, empty, err
	}
	row, err := model.Query[models.Contribution]().WhereEq("id", a.Target.ContributionID).
		WhereEq("family_id", a.FamilyID).WhereEq("user_id", a.Target.UserID).With("payments").First(ctx)
	if db.IsNotFound(err) {
		return nil, empty, nil
	}
	if err != nil {
		return nil, empty, err
	}
	fresh, err := checkReminder(ctx, m, &members[0], row, a.DeliveryID)
	if err != nil || fresh == nil || *fresh != a.Target {
		return nil, empty, err
	}
	n := notifications.NewContributionReminderNotification(row, *m.Family, fresh.Kind)
	return members[0].User, n.WhatsAppMessage(members[0].User, fresh.Total), nil
}

func (j SendReminder) Failed(ctx context.Context, _ error) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("contribution_reminder_deliveries").WhereEq("id", j.DeliveryID).WhereEq("status", "queued").
		Update(ctx, db.Values{"status": "failed", "failed_at": now, "updated_at": now})
	return err
}
