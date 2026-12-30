package assistant

import (
	"context"
	"regexp"
	"strings"
	"time"

	"app/agents"
	"app/whatsapp"
)

var reminderCommand = regexp.MustCompile(`(?i)^/?(?:(?:can|could|would) you\s+)?(?:please\s+)?(remind|(?:(?:prepare|preview|send|queue)\s+)?(?:a\s+)?(?:whatsapp\s+)?(?:contribution\s+)?reminders?)(?:\s+(.+))?$`)

// Only an explicit request can start a preview. An unresolved person never means everyone.
func (p *pendingReply) reminderQuestion(text string, topic lookupTopic, now time.Time) (agents.WhatsAppQuestion, bool) {
	match := reminderCommand.FindStringSubmatch(text)
	if match == nil {
		return agents.WhatsAppQuestion{}, false
	}
	q := agents.WhatsAppQuestion{Intent: "remind_scope"}
	args := strings.TrimPrefix(match[2], "to ")
	args = strings.TrimPrefix(args, "for ")
	parts := strings.Fields(args)
	for n := min(2, len(parts)); n > 0; n-- {
		end := len(parts) - n
		period := strings.Join(parts[end:], " ")
		if year, month, ok := agents.WhatsAppPeriod(period, now); ok {
			q.Year, q.Month = year, month
			// "Remind May" could name a person. Require an explicit group before widening the scope.
			if end == 0 && n == 1 && month != 0 && match[1] == "remind" && !strings.ContainsAny(period, "0123456789") {
				return q, true
			}
			args = strings.TrimSuffix(strings.TrimSuffix(strings.Join(parts[:end], " "), " for"), " in")
			break
		}
	}
	switch args {
	case "them", "him", "her", "that member", "those members":
		if topic.Intent == "member" && topic.SubjectID != 0 && args != "those members" {
			q.Intent, p.SubjectID = "remind", topic.SubjectID
		} else if topic.Intent == "unpaid" && (args == "them" || args == "those members") {
			q.Intent = "remind_all"
		} else {
			return q, true
		}
		if q.Year == 0 {
			q.Year, q.Month = topic.Year, topic.Month
		} else {
			q.Year = topic.yearFor(text, q.Year, q.Month)
		}
	case "", "all", "everyone", "all members", "unpaid members", "all unpaid members", "outstanding members", "members with unpaid contributions", "everyone who hasn't paid", "everyone who hasn’t paid", "everyone who has not paid", "those who haven't paid", "those who haven’t paid", "those who have not paid":
		q.Intent = "remind_all"
	default:
		if !looksLikeName(args) {
			return q, true
		}
		q.Intent, q.Member = "remind", args
	}
	return q, true
}

func (p *pendingReply) reminderAnswer(ctx context.Context, m *agents.WhatsAppMember, msg whatsapp.Inbound) (agents.WhatsAppAnswer, error) {
	if !m.Transactions.Remind {
		return agents.WhatsAppAnswer{Text: restricted}, nil
	}
	if !m.Transactions.Enabled() {
		return agents.WhatsAppAnswer{Text: transactionHelp(ctx, m.Transactions)}, nil
	}
	q := p.Question
	if q.Intent == "remind_scope" {
		return agents.WhatsAppAnswer{Text: "👥 *Who should I remind?*\n\nReply with the member’s full name or use *REMIND ALL 2026-03* for all eligible members in a month. I’ll show a preview first.", FollowUp: "remind_name"}, nil
	}
	in := transactionInput{Kind: "remind", Year: q.Year, Month: q.Month, AllMembers: q.Intent == "remind_all"}
	target := "all eligible members"
	if !in.AllMembers {
		member, hint, err := m.LookupMember(ctx, q.Member, p.SubjectID)
		if err != nil || member == nil {
			return agents.WhatsAppAnswer{Text: hint + " Reply with the full name for a reminder preview.", FollowUp: "remind_name"}, err
		}
		in.Record = member.ID
		target = agents.WhatsAppLabel(member.DisplayName())
	}
	if in.Month == 0 {
		return agents.WhatsAppAnswer{Text: "📅 *Which contribution month?*\n\nFor a reminder preview for " + target + ", reply with *this month*, *last month* or a month like *2026-03*.", FollowUp: q.Intent + "_month", MemberID: in.Record}, nil
	}
	body, err := p.transaction(ctx, m, msg, in)
	return agents.WhatsAppAnswer{Text: body}, err
}
