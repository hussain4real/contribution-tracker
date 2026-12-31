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

var (
	reminderClause = regexp.MustCompile(`(?i)\b(?:everyone|everybody|anyone|who|whose|owes?|owing|missed|about|outstanding|dues|overdue|behind|still|yet|payments?|pay|paid|contributions?|with|please|regarding|their|his|her|for|to|that|from|a|in)\b`)
	groupAudience  = regexp.MustCompile(`(?i)\b(?:everyone|everybody|anyone|all (?:the )?(?:unpaid |owing |outstanding )?(?:people|members|those|who)|those (?:who|with)|the whole family)\b`)
	previousMember = regexp.MustCompile(`(?i)\b(?:them|him|her|that member)\b`)
	previousGroup  = regexp.MustCompile(`(?i)\b(?:them|those members|those people)\b`)
	unpaidClause   = regexp.MustCompile(`(?i)\b(?:has|have)(?: not|n['’]t) (?:yet )?paid\b`)
	// A qualifier we cannot account for might narrow the recipients. Ask before widening the scope.
	reminderFraming = regexp.MustCompile(`(?i)\b(?:hi|hello|hey|please|kindly|abeg|can|could|would|will|you|we|i|want|like|help|just|send|give|remind|prepare|preview|queue|notify|ask|follow[ -]up|reach out|chase|message|ping|whatsapp)\b`)
	audienceDetail  = regexp.MustCompile(`(?i)\b(?:who|who['’]s|is|are|still|yet|to|pay|settle|owes?|owing|unpaid|missed|behind|late|overdue|outstanding|with|their|dues|contributions?|payments?|balances?|about|on|in|the|month|of|for|this|me|a|gentle|friendly|nudge|reminders?|today|up)\b`)
)

// A model can propose whom to remind, but cannot supply a missing name, period or group.
func (p *pendingReply) suggestedReminder(text string, q agents.WhatsAppQuestion, topic lookupTopic, now time.Time) agents.WhatsAppQuestion {
	ask := agents.WhatsAppQuestion{Intent: "remind_scope"}
	if q.Amount != "" || q.Description != "" || q.Receipt != 0 || q.PaidOn != "" || unclearAction.MatchString(unpaidClause.ReplaceAllString(text, "unpaid")) || campaignWord.MatchString(text) {
		return agents.WhatsAppQuestion{Intent: "clarify"}
	}
	periodText := text
	if q.Intent == "remind" {
		if !exactPhrase(text, q.Member) || !looksLikeName(strings.ToLower(q.Member)) ||
			previousMember.MatchString(q.Member) || groupAudience.MatchString(text) {
			return ask
		}
		periodText = strings.Replace(text, strings.ToLower(q.Member), " ", 1)
	}
	year, month, rest, ok := reminderPeriod(periodText, now)
	if !ok || (year != 0 && (q.Month != 0 && q.Month != month || q.Year != 0 && q.Year != year)) {
		return agents.WhatsAppQuestion{Intent: "remind_period"}
	}
	q.Year, q.Month = year, month
	ask.Year, ask.Month = year, month
	switch q.Intent {
	case "remind":
		if strings.Contains(text, " and ") || strings.Contains(text, " or ") || strings.ContainsAny(text, ";&") {
			return ask
		}
	case "remind_all":
		if !clearReminderAudience(rest, groupAudience) {
			return ask
		}
	case "remind_previous":
		if topic.Intent == "member" && topic.SubjectID > 0 && clearReminderAudience(rest, previousMember) {
			q.Intent, p.SubjectID = "remind", topic.SubjectID
		} else if topic.Intent == "unpaid" && clearReminderAudience(rest, previousGroup) {
			q.Intent = "remind_all"
		} else {
			return ask
		}
		if q.Year == 0 {
			q.Year, q.Month = topic.Year, topic.Month
		}
	default:
		return ask
	}
	return q
}

func clearReminderAudience(text string, audience *regexp.Regexp) bool {
	where := audience.FindStringIndex(text)
	if where == nil {
		return false
	}
	rest := strings.TrimPrefix(text[:where[0]]+" "+text[where[1]:], "and ")
	rest = unpaidClause.ReplaceAllString(rest, "unpaid")
	rest = reminderFraming.ReplaceAllString(rest, "")
	rest = audienceDetail.ReplaceAllString(rest, "")
	return strings.Trim(rest, " .,!?'’") == ""
}

func reminderPeriod(text string, now time.Time) (int, int, string, bool) {
	words := strings.Fields(strings.NewReplacer("’s", "", "'s", "", "?", " ", ",", " ", ".", " ").Replace(text))
	var year, month int
	for i := 0; i < len(words); i++ {
		for n := min(2, len(words)-i); n > 0; n-- {
			y, m, ok := agents.WhatsAppPeriod(strings.Join(words[i:i+n], " "), now)
			if !ok {
				continue
			}
			if year != 0 {
				return 0, 0, "", false
			}
			year, month = y, m
			clear(words[i : i+n])
			i += n - 1
			break
		}
	}
	return year, month, strings.Join(words, " "), true
}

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
	case "":
		// Preserve REMIND [period] as a shortcut. A sentence with no recipient needs clarification.
		if strings.TrimPrefix(text, "/") == strings.TrimSpace("remind "+match[2]) && !strings.HasPrefix(match[2], "for ") && !strings.HasPrefix(match[2], "to ") {
			q.Intent = "remind_all"
		}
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
	case "all", "everyone", "all members", "unpaid members", "all unpaid members", "outstanding members", "members with unpaid contributions", "everyone who hasn't paid", "everyone who hasn’t paid", "everyone who has not paid", "those who haven't paid", "those who haven’t paid", "those who have not paid":
		q.Intent = "remind_all"
	default:
		if reminderClause.MatchString(args) {
			return agents.WhatsAppQuestion{}, false
		}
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
		return agents.WhatsAppAnswer{Text: transactionHelp(ctx, m)}, nil
	}
	q := p.Question
	if q.Intent == "remind_period" {
		return agents.WhatsAppAnswer{Text: "📅 *Check the contribution month*\n\nPlease ask for one month at a time, like “Nudge Ada Okafor about March 2026.” Nothing was queued."}, nil
	}
	if q.Intent == "remind_scope" {
		return agents.WhatsAppAnswer{Text: "👥 *Who should I remind?*\n\nReply with the member’s full name, or say “everyone who owes” for all eligible members. I’ll show a preview first.", FollowUp: "remind_name"}, nil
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
