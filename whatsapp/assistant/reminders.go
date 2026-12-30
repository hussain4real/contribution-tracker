package assistant

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/agents"
	"app/models"
	"app/notifications"
	"app/plans"
	"app/whatsapp"
)

const (
	reminderBatchLimit = 20
	remindersChanged   = "🔄 *Review reminders again*\n\nThe recipients, balances or permissions changed. Nothing was queued. Ask for a new preview."
	noReminders        = "✅ *No eligible recipients*\n\nNo reminders were queued. I skip paid contributions, unverified numbers, disabled reminders and recent or pending sends."
	reminderQuota      = "⏸️ *WhatsApp limit*\n\nThere aren’t enough messages left for this group and the confirmation reply. Try one member or check your plan. Nothing was queued."
)

type reviewedReminder struct {
	ContributionID, MembershipID, UserID int64
	Name, UserName, FamilyName, Currency string
	PhoneHash, Kind, Period, Due         string
	VerifiedAt, Remaining, Total         int64
}

func reminderPreview(ctx context.Context, m *agents.WhatsAppMember, in transactionInput) (review, error) {
	if !m.Transactions.Remind || !m.Transactions.Enabled() || in.AllMembers != (in.Record == 0) {
		return review{}, refusal(restricted)
	}
	now := date.Now(ctx).UTC()
	month := time.Date(in.Year, time.Month(in.Month), 1, 0, 0, 0, 0, time.UTC)
	if in.Year < 2000 || in.Year > 2100 || in.Month < 1 || in.Month > 12 || month.After(now) {
		return review{}, refusal("📅 *Check the month*\n\nChoose this month or an earlier month, for example *REMIND 2026-03*.")
	}
	members, err := m.VisibleMembers(ctx, in.Record)
	if err != nil {
		return review{}, err
	}
	byUser := make(map[int64]*models.FamilyMembership, len(members))
	ids := make([]int64, 0, len(members))
	for i := range members {
		member := &members[i]
		if member.User == nil || !member.User.HasVerifiedWhatsApp() {
			continue
		}
		byUser[member.UserID] = member
		ids = append(ids, member.UserID)
	}
	rows, err := m.ScheduledContributions(ctx, agents.WhatsAppQuestion{Year: in.Year, Month: in.Month}, ids)
	if err != nil {
		return review{}, err
	}
	var targets []reviewedReminder
	for _, row := range rows {
		member := byUser[row.UserID]
		if member == nil {
			continue
		}
		target, err := checkReminder(ctx, m, member, row, 0)
		if err != nil {
			return review{}, err
		}
		if target != nil {
			targets = append(targets, *target)
			if len(targets) > reminderBatchLimit {
				return review{}, refusal(fmt.Sprintf("👥 *Choose a smaller group*\n\nI can preview up to %d recipients at once. Try *REMIND Ada Okafor %s* for one member. Nothing was queued.", reminderBatchLimit, month.Format("2006-01")))
			}
		}
	}
	if len(targets) == 0 {
		return review{}, refusal(noReminders)
	}
	slices.SortFunc(targets, func(a, b reviewedReminder) int {
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		return cmp.Compare(a.MembershipID, b.MembershipID)
	})

	lines := []string{"🔔 *WhatsApp reminder preview · " + month.Format("January 2006") + "*",
		fmt.Sprintf("Recipients · *%d* · One message each", len(targets)),
		"Balances include earlier unpaid contributions.\n"}
	if m.BranchIDs() != nil {
		lines = append(lines, "_Only your assigned branches are included._")
	}
	for _, t := range targets {
		kind := "reminder"
		if t.Kind == "follow_up" {
			kind = "follow-up"
		}
		lines = append(lines, fmt.Sprintf("• %s · *%s* · %s", agents.WhatsAppLabel(t.Name), m.Money(t.Total), kind))
	}
	lines = append(lines, "\nOnly eligible members with verified WhatsApp numbers are included. I skip pending sends and attempts within the last 24 hours.")
	return review{Body: strings.Join(lines, "\n"), Reminders: targets}, nil
}

func checkReminder(ctx context.Context, m *agents.WhatsAppMember, member *models.FamilyMembership, row models.Contribution, deliveryID int64) (*reviewedReminder, error) {
	user := member.User
	if row.FamilyID == nil || *row.FamilyID != m.FamilyID || user == nil || user.IsArchived() || row.UserID != user.ID ||
		row.RemainingAmount() <= 0 || !user.HasVerifiedWhatsApp() || agents.WhatsAppLabel(member.DisplayName()) == "" {
		return nil, nil
	}
	if branches := m.BranchIDs(); branches != nil && (row.BranchID == nil || !slices.Contains(branches, *row.BranchID)) {
		return nil, nil
	}
	phone := whatsapp.NormalisePhone(*user.WhatsappPhone)
	if !phoneDigits.MatchString(phone) || (*user.WhatsappPhone != phone && *user.WhatsappPhone != "+"+phone) {
		return nil, nil
	}
	shared, err := db.Table("users").WhereNe("id", user.ID).WhereNotNull("whatsapp_verified_at").WhereNull("archived_at").
		WhereIn("whatsapp_phone", []string{phone, "+" + phone}).Exists(ctx)
	if err != nil || shared {
		return nil, err
	}
	now := date.Now(ctx).UTC()
	kind := "reminder"
	if !date.Of(now).Before(row.EffectiveDueDate()) {
		kind = "follow_up"
	}
	if _, err := m.Family.ReminderSettingsForMonth(now.Format("2006-01")); err != nil {
		return nil, nil
	}
	n := notifications.NewContributionReminderNotification(row, *m.Family, kind).OnlyChannels("whatsapp")
	if len(n.ResolveChannels(ctx, user)) == 0 {
		return nil, nil
	}
	since := now.Add(-24 * time.Hour)
	recent, err := db.Table("contribution_reminder_deliveries").WhereEq("contribution_id", row.ID).
		WhereEq("channel", "whatsapp").WhereNe("id", deliveryID).WhereNe("status", "unavailable").
		WhereRaw("(status = 'queued' OR created_at >= ? OR attempted_at >= ? OR accepted_at >= ?)", since, since, since).Exists(ctx)
	if err != nil || recent {
		return nil, err
	}
	previous, visible, err := n.PreviousBalance(ctx, m.BranchIDs())
	if err != nil || !visible {
		return nil, err
	}
	return &reviewedReminder{
		ContributionID: row.ID, MembershipID: member.ID, UserID: user.ID,
		Name: member.DisplayName(), UserName: user.Name, FamilyName: m.Family.Name, Currency: m.Family.Currency,
		PhoneHash: phoneHash(phone), VerifiedAt: user.WhatsappVerifiedAt.UnixMicro(), Kind: kind,
		Period: row.PeriodLabel(), Due: row.EffectiveDueDate().String(),
		Remaining: row.RemainingAmount(), Total: previous + row.RemainingAmount(),
	}, nil
}

func checkReminderQuota(ctx context.Context, family *models.Family, count int) error {
	limit, err := plans.MonthlyWhatsAppLimit(ctx, family)
	if err != nil || limit == nil {
		return err
	}
	used, err := plans.WhatsAppMessagesThisMonth(ctx, family.ID)
	if err != nil {
		return err
	}
	queued, err := db.Table("contribution_reminder_deliveries").WhereEq("channel", "whatsapp").WhereEq("status", "queued").
		WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ?)", family.ID).Count(ctx)
	if err != nil {
		return err
	}
	if used+queued+count > *limit {
		return refusal(reminderQuota)
	}
	return nil
}
