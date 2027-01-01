package agents

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/models"
)

func (m *WhatsAppMember) VisibleMembers(ctx context.Context, membershipID int64) ([]models.FamilyMembership, error) {
	q := model.Query[models.FamilyMembership]().
		WhereEq("family_id", m.FamilyID).
		WhereEqIf(membershipID != 0, "id", membershipID).
		WhereNull("archived_at").
		WhereRaw("user_id IN (SELECT id FROM users WHERE archived_at IS NULL)").
		With("user")
	if m.branches != nil {
		if len(m.branches) == 0 {
			return nil, nil
		}
		q = q.WhereIn("primary_branch_id", m.branches)
	}
	return q.Get(ctx)
}

func (m *WhatsAppMember) ScheduledContributions(ctx context.Context, q WhatsAppQuestion, ids []int64) ([]models.Contribution, error) {
	if len(ids) == 0 || (m.branches != nil && len(m.branches) == 0) {
		return nil, nil
	}
	query := model.Query[models.Contribution]().
		WhereEq("family_id", m.FamilyID).
		WhereIn("user_id", ids).
		WhereEqIf(q.Year != 0, "year", q.Year).
		WhereEqIf(q.Month != 0, "month", q.Month).
		With("payments").OrderBy("year").OrderBy("month")
	if m.branches != nil {
		query = query.WhereIn("branch_id", m.branches)
	}
	return query.Get(ctx)
}

func (m *WhatsAppMember) FindMember(ctx context.Context, name string) (*models.FamilyMembership, string, error) {
	if !strings.ContainsFunc(name, unicode.IsLetter) || strings.ContainsAny(name, "@0123456789") {
		return nil, invalidMemberName, nil
	}
	members, err := m.VisibleMembers(ctx, 0)
	if err != nil {
		return nil, "", err
	}
	var match *models.FamilyMembership
	for i := range members {
		if !nameInQuestion(name, members[i].DisplayName()) {
			continue
		}
		if match != nil {
			return nil, "👥 *More than one match*\n\nPlease use the full name shown in this family. If the names are identical, check Contributions in FamilyFund.", nil
		}
		match = &members[i]
	}
	if match == nil {
		return nil, "🔎 *No matching member*\n\nCheck the name and selected family. Send *FAMILIES* to switch.", nil
	}
	return match, "", nil
}

func (m *WhatsAppMember) LookupMember(ctx context.Context, name string, id int64) (*models.FamilyMembership, string, error) {
	if id == 0 {
		return m.FindMember(ctx, name)
	}
	members, err := m.VisibleMembers(ctx, id)
	if err != nil || len(members) != 1 {
		return nil, "🔎 *No matching member*\n\nPlease check the name and selected family.", err
	}
	return &members[0], "", nil
}

func (m *WhatsAppMember) memberContributions(ctx context.Context, q WhatsAppQuestion, match *models.FamilyMembership) (string, error) {
	rows, err := m.ScheduledContributions(ctx, q, []int64{match.UserID})
	if err != nil {
		return "", err
	}
	heading := "👤 *" + WhatsAppLabel(match.DisplayName()) + "*\nScheduled contributions" + q.period() + branchNote(m.branches)
	if len(rows) == 0 {
		return heading + "\n\n_No scheduled contributions found for this period._", nil
	}
	var expected, paid, balance int64
	var unpaid []string
	for _, row := range rows {
		expected += row.ExpectedAmount
		paid += row.TotalPaid()
		balance += row.RemainingAmount()
		if row.RemainingAmount() > 0 {
			unpaid = append(unpaid, row.PeriodLabel())
		}
	}
	lines := []string{heading, "\nExpected · " + m.Money(expected), "Paid · " + m.Money(paid), "Outstanding · *" + m.Money(balance) + "*"}
	if balance == 0 {
		lines = append(lines, "✅ *Fully paid*")
	} else if q.Month == 0 {
		lines = append(lines, "📅 *Unpaid months* · "+strings.Join(unpaid[:min(6, len(unpaid))], ", "))
		if len(unpaid) > 6 {
			lines = append(lines, fmt.Sprintf("_Showing the first 6 of %d unpaid months._", len(unpaid)))
		}
	} else {
		lines = append(lines, "Due · "+rows[0].EffectiveDueDate().Format("2 Jan 2006"))
	}
	return strings.Join(lines, "\n"), nil
}

func (m *WhatsAppMember) unpaidMembers(ctx context.Context, q WhatsAppQuestion) (WhatsAppAnswer, error) {
	members, err := m.VisibleMembers(ctx, 0)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	names := make(map[int64]string, len(members))
	ids := make([]int64, 0, len(members))
	for _, member := range members {
		names[member.UserID] = WhatsAppLabel(member.DisplayName())
		ids = append(ids, member.UserID)
	}
	rows, err := m.ScheduledContributions(ctx, q, ids)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	start := time.Date(q.Year, time.Month(q.Month), 1, 0, 0, 0, 0, time.UTC)
	period := start.Format("January 2006")
	heading := "📅 *Unpaid contributions · " + period + "*" + branchNote(m.branches)
	answer := WhatsAppAnswer{FollowUp: "unpaid"}
	if m.branches != nil {
		answer.Spoken = "I checked your assigned branches. "
	}
	if len(rows) == 0 {
		answer.Text = heading + "\n\n_No scheduled contributions found for active members._"
		answer.Spoken += "No active members had contributions scheduled for " + period + "."
		return answer, nil
	}
	var total int64
	var unpaid []models.Contribution
	for _, row := range rows {
		if remaining := row.RemainingAmount(); remaining > 0 {
			total += remaining
			unpaid = append(unpaid, row)
		}
	}
	if len(unpaid) == 0 {
		answer.Text = heading + "\n\n✅ All scheduled contributions for active members are paid."
		answer.Spoken += "Everyone with a scheduled contribution for " + period + " has paid in full."
		return answer, nil
	}
	slices.SortFunc(unpaid, func(a, b models.Contribution) int {
		return cmp.Or(cmp.Compare(b.RemainingAmount(), a.RemainingAmount()), cmp.Compare(names[a.UserID], names[b.UserID]), cmp.Compare(a.ID, b.ID))
	})
	lines := []string{heading, fmt.Sprintf("\nMembers with a balance · *%d*\nOutstanding · *%s*\n", len(unpaid), m.Money(total))}
	const limit = 8
	for _, row := range unpaid[:min(len(unpaid), limit)] {
		name := []rune(names[row.UserID])
		if len(name) > 80 {
			name = append(name[:79], '…')
		}
		lines = append(lines, "• "+string(name)+" · "+m.Money(row.RemainingAmount()))
	}
	if len(unpaid) > limit {
		lines = append(lines, fmt.Sprintf("_Showing the %d largest balances._", limit))
	}
	if m.Transactions.Remind && m.Transactions.Enabled() {
		lines = append(lines, "\n🔔 Reply *Remind them* to preview reminders for eligible members in this month.")
	}
	link, err := urls.Route(ctx, "contributions.index", "current_family", m.Family.Slug, "date_from", start.Format("2006-01-02"),
		"date_to", start.AddDate(0, 1, -1).Format("2006-01-02"), "min_outstanding", 1)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	answer.Text = strings.Join(lines, "\n") + "\n\n🔗 *View contributions due in " + period + "*\n" + link
	if len(unpaid) == 1 {
		answer.Spoken += "One member still owes for " + period + "."
	} else {
		answer.Spoken += fmt.Sprintf("%d members still owe for %s.", len(unpaid), period)
	}
	answer.Spoken += " You can check the list in our chat."
	return answer, nil
}
