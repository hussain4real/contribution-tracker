package notifications

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dustin/go-humanize"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/urls"

	"app/mails"
	"app/models"
	"app/plans"
	"app/webpush"
	"app/whatsapp"
)

type ContributionReminderNotification struct {
	Contribution models.Contribution
	Family       models.Family
	Type         string // "reminder" | "follow_up"
	Channels     []string
	Scheduled    bool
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
		WhereNull("archived_at").
		First(ctx)
	if err != nil {
		return nil
	}

	preferenceType := "contribution_due"
	if n.Type == "follow_up" {
		preferenceType = "contribution_follow_up"
	}

	var prefs []string
	if membershipAllowsReminderType(&membership, preferenceType) {
		switch {
		case membership.ReminderChannels != nil:
			prefs = membership.ReminderChannels.V
		case membership.NotificationPreferences != nil && membership.NotificationPreferences.V != nil:
			if raw, exists := membership.NotificationPreferences.V["channels"]; exists {
				if parsed, ok := parseStringSlice(raw); ok {
					prefs = parsed
				}
			} else {
				prefs = []string{"mail", "whatsapp", "webpush"}
			}
		default:
			prefs = []string{"mail", "whatsapp", "webpush"}
		}
	}

	settings, err := n.Family.ReminderSettingsForMonth(date.Now(ctx).UTC().Format("2006-01"))
	if err != nil {
		settings = models.DefaultFamilyReminderSettings()
	}

	var allowedExternal []string
	for _, ch := range prefs {
		if slices.Contains(settings.Channels, ch) && !slices.Contains(allowedExternal, ch) {
			allowedExternal = append(allowedExternal, ch)
		}
	}

	access, err := plans.ForFamily(ctx, &n.Family)
	if err != nil {
		allowedExternal = nil
	} else if access.Configured {
		if access.Inactive {
			allowedExternal = nil
		} else {
			featureByChannel := map[string]string{
				"mail":     plans.EmailReminders,
				"whatsapp": plans.WhatsappReminders,
				"webpush":  plans.WebPushReminders,
			}
			entitled := make([]string, 0, len(allowedExternal))
			for _, ch := range allowedExternal {
				if feat, ok := featureByChannel[ch]; ok && slices.Contains(access.Features, feat) {
					entitled = append(entitled, ch)
				}
			}
			allowedExternal = entitled
		}
	}

	allowed := append([]string{"database"}, allowedExternal...)
	if len(n.Channels) == 0 {
		return allowed
	}

	var filtered []string
	for _, ch := range n.Channels {
		if slices.Contains(allowed, ch) && !slices.Contains(filtered, ch) {
			filtered = append(filtered, ch)
		}
	}
	return filtered
}

func (n ContributionReminderNotification) DatabaseNotificationPayload(ctx context.Context) map[string]any {
	_, total := n.outstandingBalances(ctx)
	currency := n.Family.Currency
	if currency == "" {
		currency = "NGN"
	}
	periodLabel := n.Contribution.PeriodLabel()
	due := n.Contribution.EffectiveDueDate()
	dueFormatted := due.Format("Jan 2, 2006")
	contribURL := fmt.Sprintf("/f/%s/contributions/%d", n.Family.Slug, n.Contribution.ID)

	title := fmt.Sprintf("Payment Reminder: %s", periodLabel)
	message := fmt.Sprintf("Your %s contribution (%s %d) for %s is due on %s.", periodLabel, currency, total, n.Family.Name, dueFormatted)
	if n.Type == "follow_up" {
		title = fmt.Sprintf("Payment Follow-up: %s", periodLabel)
		message = fmt.Sprintf("Follow-up: your %s contribution (%s %d) for %s is due on %s.", periodLabel, currency, total, n.Family.Name, dueFormatted)
	}

	return map[string]any{
		"title":             title,
		"message":           message,
		"url":               contribURL,
		"contribution_id":   n.Contribution.ID,
		"family_name":       n.Family.Name,
		"period_label":      periodLabel,
		"amount_owed":       total,
		"total_outstanding": total,
		"due_date":          due.String(),
		"type":              n.Type,
	}
}

func membershipAllowsReminderType(m *models.FamilyMembership, reminderType string) bool {
	if m == nil || m.NotificationPreferences == nil || m.NotificationPreferences.V == nil {
		return true
	}
	raw, exists := m.NotificationPreferences.V["reminder_types"]
	if !exists {
		return true
	}
	types, ok := parseStringSlice(raw)
	if !ok {
		return false
	}
	return slices.Contains(types, reminderType)
}

func parseStringSlice(v any) ([]string, bool) {
	switch s := v.(type) {
	case []string:
		return s, true
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out, true
	default:
		return nil, false
	}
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
		msgs.Channels = append(msgs.Channels, n.WhatsAppMessage(user, total))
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

// WhatsAppMessage uses the approved template even outside the 24-hour reply window.
func (n ContributionReminderNotification) WhatsAppMessage(user *models.User, total int64) whatsapp.Message {
	wording := "reminder"
	if n.Type == "follow_up" {
		wording = "follow-up"
	}
	currency := n.Family.Currency
	if currency == "" {
		currency = "NGN"
	}
	msg := whatsapp.NewTemplateMessage("contribution_reminder", "en",
		user.Name, wording, n.Contribution.PeriodLabel(), n.Family.Name, whatsAppBalance(currency, total),
	)
	msg.FamilyID = &n.Family.ID
	msg.UserID = &user.ID
	return msg
}

func (n ContributionReminderNotification) outstandingBalances(ctx context.Context) (previous, total int64) {
	previous, _, _ = n.PreviousBalance(ctx, nil)
	return previous, previous + n.Contribution.RemainingAmount()
}

// A scoped officer must be able to review the whole balance that the template will disclose.
func (n ContributionReminderNotification) PreviousBalance(ctx context.Context, branches []int64) (int64, bool, error) {
	if n.Contribution.FamilyID == nil {
		return 0, true, nil
	}

	rows, err := model.Query[models.Contribution]().
		WhereEq("family_id", *n.Contribution.FamilyID).
		WhereEq("user_id", n.Contribution.UserID).
		WhereRaw("(year < ? OR (year = ? AND month < ?))", n.Contribution.Year, n.Contribution.Year, n.Contribution.Month).
		With("payments").Get(ctx)
	if err != nil {
		return 0, false, err
	}
	var previous int64
	for _, c := range rows {
		if c.RemainingAmount() == 0 {
			continue
		}
		if branches != nil && (c.BranchID == nil || !slices.Contains(branches, *c.BranchID)) {
			return 0, false, nil
		}
		previous += c.RemainingAmount()
	}
	return previous, true, nil
}

func formatMoney(currency string, amount int64) string {
	return fmt.Sprintf("%s %d.00", currency, amount)
}

func whatsAppBalance(currency string, amount int64) string {
	currency = strings.TrimSpace(currency)
	if utf8.RuneCountInString(currency) > 1 {
		currency += " "
	}
	return currency + humanize.Comma(amount) + ".00"
}
