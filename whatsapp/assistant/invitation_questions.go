package assistant

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"app/agents"
	"app/finance"
	"app/whatsapp"
)

var (
	inviteLanguage        = regexp.MustCompile(`(?i)\b(?:add|bring|members?)\b`)
	invitationPurpose     = regexp.MustCompile(`(?i)\b(?:join|onboard|sign up|membership|family link)\b`)
	destinationMention    = regexp.MustCompile(`(?i)\b(?:number|contact|phone|whatsapp|email)\b`)
	moneyCue              = regexp.MustCompile(`(?i)\b(?:payment|paid|cash|transfer(?:red)?|deposited|received|record|log|credit|expense|contributed|bank)\b`)
	contactToken          = regexp.MustCompile(`[^\s,;@]+@[^\s,;@]+|(?:\+|\b|\()[0-9](?:[ \t().-]*[0-9]){6,}`)
	onlyContacts          = regexp.MustCompile(`(?i)^\[contact\](?:(?:\s*[,;]\s*|\s+and\s+|\s*\n\s*)\[contact\])*$`)
	unclearInvitation     = regexp.MustCompile(`(?i)\b(?:as|role|admin|administrator|treasurer|secretary|owner|officer|or|remove|revoke|neither|nor)\b`)
	privateOfficerRequest = regexp.MustCompile(`(?i)\b(?:remind|nudge|follow up with|chase up|(?:give|send|prepare|queue)\b.*\breminders?)\b|\b(?:record|log|credit|book|put down|register)\b.*(?:\b(?:contribution|payment|transfer|cash)\b|[0-9])`)
)

func privateActionRequest(text string) bool {
	return privateOfficerRequest.MatchString(text) || (contactToken.MatchString(text) && (inviteLanguage.MatchString(text) || invitationPurpose.MatchString(text)))
}

// Classify only the surrounding request. Contacts and the role always come from the typed message.
func (p *pendingReply) contactQuestion(ctx context.Context, m *agents.WhatsAppMember, msg whatsapp.Inbound, topic lookupTopic) (agents.WhatsAppQuestion, bool, error) {
	text := strings.TrimSpace(strings.TrimRight(msg.Text, ".!?"))
	help := agents.WhatsAppQuestion{Intent: "invite_help"}
	invite := agents.WhatsAppQuestion{Intent: "invite"}
	explicit := invitationMention.MatchString(text)
	if strings.EqualFold(text, "invite") || strings.EqualFold(text, "/invite") {
		return invite, true, nil
	}
	contactRequest := explicit || invitationPurpose.MatchString(text) || destinationMention.MatchString(text)
	mayInvite := contactRequest || inviteLanguage.MatchString(text) || topic.Intent == "invite_contact"
	if !mayInvite && !strings.Contains(text, "@") {
		command := strings.ToLower(strings.TrimPrefix(text, "/"))
		if agents.SensitiveWhatsAppInput(text) || statusNumber.MatchString(command) || campaignItem.MatchString(command) ||
			proofCommand.MatchString(command) || strings.HasPrefix(command, "receipt ") && privateCommand.MatchString(command) {
			return agents.WhatsAppQuestion{}, false, nil
		}
	}
	// A large whole amount can look like a national number, especially after "add" or "member".
	money := !contactRequest && (moneyCue.MatchString(text) || currencyMarker.MatchString(text))
	var targets []string
	masked := contactToken.ReplaceAllStringFunc(text, func(raw string) string {
		if datePattern.MatchString(raw) || ((!mayInvite || money) && amountPattern.MatchString(raw)) {
			return raw
		}
		targets = append(targets, raw)
		return "[contact]"
	})
	if len(targets) == 0 && !strings.Contains(text, "@") {
		if explicit && (strings.ContainsAny(text, "0123456789") || utf8.RuneCountInString(text) > 600) {
			return help, true, nil
		}
		return agents.WhatsAppQuestion{}, false, nil
	}
	if msg.Type != "text" {
		return invite, true, nil
	}
	if !m.Transactions.Enabled() || !m.Transactions.Invite || len(targets) == 0 || len(targets) > finance.MaxInvitationBatch {
		return help, true, nil
	}
	if utf8.RuneCountInString(masked) > 600 || strings.ContainsAny(masked, "@0123456789") ||
		strings.Contains(strings.ToLower(text), "[contact]") || agents.SensitiveWhatsAppInput(masked) || confirmationMention.MatchString(masked) {
		return help, true, nil
	}
	role := inviteRole.FindString(masked)
	masked = strings.TrimSpace(strings.TrimSuffix(masked, role))
	if unclearInvitation.MatchString(masked) || unclearAction.MatchString(masked) {
		return help, true, nil
	}
	local := whatsapp.Inbound{Type: "text", Text: "INVITE " + strings.Join(targets, ", ") + role}
	action := invitationCommand(local, finance.InvitationCountry(m.Family, m.User))
	if action.Kind != "invite" {
		return help, true, nil
	}
	if onlyContacts.MatchString(masked) {
		if topic.Intent != "invite_contact" {
			return help, true, nil
		}
	} else {
		question, err := agents.InterpretWhatsApp(ctx, m, masked, agents.WhatsAppTopic{})
		if err != nil || question.Intent == "quota" || question.Intent == "unavailable" {
			return question, true, err
		}
		if question.Intent != "invite" {
			return help, true, nil
		}
	}
	p.Invitation = &action.Invitation
	return invite, true, nil
}
