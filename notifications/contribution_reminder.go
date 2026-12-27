package notifications

import (
	"context"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/urls"
	"slices"

	"app/mails"
	"app/models"
	"app/webpush"
	"app/whatsapp"
)

type ContributionReminderNotification struct {
	Contribution models.Contribution
	Family       models.Family
	Type         string // "reminder" | "follow_up"
	Channels     []string
}

func NewContributionReminderNotification(contribution models.Contribution, family models.Family, reminderType string) ContributionReminderNotification {
	if reminderType != "follow_up" {
		reminderType = "reminder"
	}
	return ContributionReminderNotification{
		Contribution: contribution,
		Family:       family,
		Type:         reminderType,
	}
}

func (n ContributionReminderNotification) OnlyChannels(channels ...string) ContributionReminderNotification {
	n.Channels = append([]string(nil), channels...)
	return n
}

func (n ContributionReminderNotification) ResolveChannels(ctx context.Context, user *models.User) []string {
	if user == nil || n.Contribution.FamilyID == nil {
		return nil
	}

	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", *n.Contribution.FamilyID).
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return nil
	}

	settings, err := n.Family.ReminderSettingsForMonth(date.Now(ctx).UTC().Format("2006-01"))
	if err != nil {
		settings = models.DefaultFamilyReminderSettings()
	}

	prefs := []string{"mail", "whatsapp", "webpush"}
	if membership.ReminderChannels != nil && len(membership.ReminderChannels.V) > 0 {
		prefs = membership.ReminderChannels.V
	}

	var allowed []string
	for _, ch := range prefs {
		if slices.Contains(settings.Channels, ch) {
			allowed = append(allowed, ch)
		}
	}

	if len(n.Channels) == 0 {
		return allowed
	}

	var filtered []string
	for _, ch := range n.Channels {
		if slices.Contains(allowed, ch) {
			filtered = append(filtered, ch)
		}
	}
	return filtered
}

func (n ContributionReminderNotification) Messages(ctx context.Context, user *models.User) (notification.Messages, error) {
	channels := n.ResolveChannels(ctx, user)
	previous, total := n.outstandingBalances(ctx)
	currency := n.Family.Currency
	if currency == "" {
		currency = "NGN"
	}
	dueDate := n.Contribution.EffectiveDueDate().Format("Jan 2, 2006")
	periodLabel := n.Contribution.PeriodLabel()
	contribURL := urls.To(ctx, fmt.Sprintf("/f/%s/contributions/%d", n.Family.Slug, n.Contribution.ID))
	if contribURL == "" {
		contribURL = fmt.Sprintf("/f/%s/contributions/%d", n.Family.Slug, n.Contribution.ID)
	}

	isFollowUp := n.Type == "follow_up"
	title := fmt.Sprintf("Payment Reminder: %s", periodLabel)
	body := fmt.Sprintf("Your %s contribution (%s %d) for %s is due on %s.", periodLabel, currency, total, n.Family.Name, dueDate)
	if isFollowUp {
		title = fmt.Sprintf("Payment Follow-up: %s", periodLabel)
		body = fmt.Sprintf("Follow-up: your %s contribution (%s %d) for %s is due on %s.", periodLabel, currency, total, n.Family.Name, dueDate)
	}

	var msgs notification.Messages
	if slices.Contains(channels, "mail") {
		msgs.Mail = mails.ContributionReminderMail{
			UserName:         user.Name,
			FamilyName:       n.Family.Name,
			PeriodLabel:      periodLabel,
			DueDate:          dueDate,
			ExpectedAmount:   formatMoney(currency, n.Contribution.ExpectedAmount),
			AmountPaid:       formatMoney(currency, n.Contribution.TotalPaid()),
			PeriodBalance:    formatMoney(currency, n.Contribution.RemainingAmount()),
			PreviousBalance:  formatMoney(currency, previous),
			RemainingBalance: formatMoney(currency, total),
			ContributionsURL: contribURL,
			IsFollowUp:       isFollowUp,
		}
	}

	if slices.Contains(channels, "whatsapp") {
		waMsg := whatsapp.NewTextMessage(body)
		fid := n.Family.ID
		uid := user.ID
		waMsg.FamilyID = &fid
		waMsg.UserID = &uid
		msgs.Channels = append(msgs.Channels, waMsg)
	}

	if slices.Contains(channels, "webpush") {
		msgs.Channels = append(msgs.Channels, webpush.Message{
			Title: title,
			Body:  body,
			Tag:   fmt.Sprintf("contribution-%d-%s", n.Contribution.ID, n.Type),
			Data: map[string]any{
				"contribution_id": n.Contribution.ID,
				"url":             contribURL,
				"type":            n.Type,
			},
			TTL: 86400,
		})
	}

	return msgs, nil
}

func (n ContributionReminderNotification) outstandingBalances(ctx context.Context) (previous, total int64) {
	if n.Contribution.FamilyID == nil {
		rem := n.Contribution.RemainingAmount()
		return 0, rem
	}

	rows, err := model.Query[models.Contribution]().
		WhereEq("family_id", *n.Contribution.FamilyID).
		WhereEq("user_id", n.Contribution.UserID).
		With("payments").
		Get(ctx)
	if err != nil {
		rem := n.Contribution.RemainingAmount()
		return 0, rem
	}

	for _, c := range rows {
		if c.Year < n.Contribution.Year || (c.Year == n.Contribution.Year && c.Month < n.Contribution.Month) {
			previous += c.RemainingAmount()
		}
	}
	return previous, previous + n.Contribution.RemainingAmount()
}

func formatMoney(currency string, amount int64) string {
	return fmt.Sprintf("%s %d.00", currency, amount)
}
