package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/date"

	"app/agents"
	"app/whatsapp"
)

const conversationTTL = 5 * time.Minute

// Store only references to a successfully delivered answer. Re-query under current access on every turn.
type lookupTopic struct {
	FamilyID, MembershipID, SubjectID, ProofID int64
	ReviewID, GrantID                          int64
	Intent                                     string
	Year, Month                                int
	Receipts, Obligations, Attempts            []int64
	SentAt                                     time.Time
}

func (p pendingReply) topicKey() string {
	return fmt.Sprintf("wa-conversation:%d", p.LinkID)
}

func (p pendingReply) rememberLookup(ctx context.Context, answer agents.WhatsAppAnswer, sentAt time.Time) {
	topic := lookupTopic{FamilyID: p.FamilyID, MembershipID: p.MembershipID, SentAt: sentAt}
	switch {
	case p.Guard != nil && p.Guard.AwaitingConfirmation:
		topic.Intent, topic.GrantID = "confirm_preview", p.Guard.Access.GrantID
	case p.Question != nil && answer.FollowUp != "":
		topic.Intent, topic.Year, topic.Month = answer.FollowUp, p.Question.Year, p.Question.Month
		topic.SubjectID, topic.ProofID = answer.MemberID, p.ProofID
		topic.ReviewID, topic.GrantID = p.ReviewID, p.ReviewGrantID
		topic.Receipts, topic.Obligations, topic.Attempts = answer.Receipts, answer.Obligations, answer.Attempts
	default:
		_ = cache.Forget(ctx, p.topicKey())
		return
	}
	if sealed, err := crypt.Encrypt(ctx, topic); err == nil {
		_ = cache.Put(ctx, p.topicKey(), sealed, conversationTTL)
	}
}

func (p pendingReply) recentTopic(ctx context.Context, sent time.Time) lookupTopic {
	sealed, found, err := cache.Get[string](ctx, p.topicKey())
	if err != nil || !found {
		return lookupTopic{}
	}
	topic, err := crypt.Decrypt[lookupTopic](ctx, sealed)
	if err != nil || topic.FamilyID != p.FamilyID || topic.MembershipID != p.MembershipID ||
		sent.Before(topic.SentAt) || sent.Sub(topic.SentAt) >= conversationTTL || date.Now(ctx).Sub(topic.SentAt) >= conversationTTL {
		return lookupTopic{}
	}
	return topic
}

// A bare month continues the year just discussed. Relative dates always use today.
func (t lookupTopic) yearFor(text string, year, month int) int {
	if month != 0 && t.Year != 0 && !strings.ContainsAny(text, "0123456789") && !strings.HasSuffix(text, " month") {
		return t.Year
	}
	return year
}

var (
	conversationalName = regexp.MustCompile(`^[\pL\pM][\pL\pM '’.-]{0,99}$`)
	anotherMember      = regexp.MustCompile(`^(?:and|what about|how about) (.+)$`)
	receiptChoice      = regexp.MustCompile(`^(?:(?:show|send|get)(?: me)? )?(?:the )?(first|second|third|fourth|fifth|[1-5])(?: one| payment| receipt)?$`)
)

func (p *pendingReply) interpret(ctx context.Context, member *agents.WhatsAppMember, msg whatsapp.Inbound) (agents.WhatsAppQuestion, error) {
	text := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(msg.Text, ".?!")), " "))
	topic := p.recentTopic(ctx, msg.SentAt)
	if topic.Intent == "confirm_preview" && topic.GrantID != member.Transactions.GrantID {
		topic = lookupTopic{}
	}
	if question, handled, err := p.reviewQuestion(ctx, member, msg, topic); handled {
		return question, err
	}
	if question, handled, err := p.contactQuestion(ctx, member, msg, topic); handled {
		return question, err
	}
	if agents.SensitiveWhatsAppInput(msg.Text) && !proofCommand.MatchString(text) && !campaignItem.MatchString(text) && !statusNumber.MatchString(text) {
		return agents.InterpretWhatsApp(ctx, member, msg.Text, agents.WhatsAppTopic{})
	}
	now := date.Now(ctx).UTC()
	if q, ok := p.paymentQuestion(text, topic, now); ok {
		return q, nil
	}
	if q, ok := p.proofQuestion(text, topic); ok {
		return q, nil
	}
	if q, ok := p.onlineQuestion(text, topic); ok {
		return q, nil
	}
	if q, ok := p.reminderQuestion(text, topic, now); ok {
		return q, nil
	}
	chat := strings.HasPrefix(topic.Intent, "chat:")
	if q, ok := p.receiptQuestion(text, topic); ok && !chat {
		return q, nil
	}
	if year, month, ok := agents.WhatsAppFollowUpPeriod(text, now); ok && !chat {
		q := agents.WhatsAppQuestion{Year: topic.yearFor(text, year, month), Month: month}
		switch topic.Intent {
		case "remind_month":
			q.Intent, p.SubjectID = "remind", topic.SubjectID
		case "remind_all_month":
			q.Intent = "remind_all"
		default:
			return p.repeatLookup(topic, q), nil
		}
		return q, nil
	}
	q := agents.WhatsAppQuestion{Year: topic.Year, Month: topic.Month}
	switch topic.Intent {
	case "summary", "report", "participation", "unpaid", "member":
		switch text {
		case "who still owes", "who owes", "who hasn't paid", "who hasn’t paid", "who has not paid", "who is left", "who's left", "who is unpaid", "show unpaid members":
			q.Intent = "unpaid"
			if q.Year == 0 {
				q.Year = now.Year()
			}
			return q, nil
		case "show the report", "show me the report", "and the report", "what about the report":
			if q.Year != 0 {
				q.Intent = "report"
				return q, nil
			}
		}
		if match := anotherMember.FindStringSubmatch(text); match != nil && looksLikeName(match[1]) && !privateOfficerRequest.MatchString(text) {
			q.Intent, q.Member = "member", match[1]
			return q, nil
		}
	case "member_name", "remind_name":
		if topic.Intent == "remind_name" && (text == "everyone" || text == "everyone who owes" || text == "all unpaid members") {
			q.Intent = "remind_all"
			return q, nil
		}
		if looksLikeName(text) && !privateOfficerRequest.MatchString(text) {
			q.Intent, q.Member = strings.TrimSuffix(topic.Intent, "_name"), text
			return q, nil
		}
	case "balance", "dues", "pay", "payments":
		switch text {
		case "and my payments", "show my payments", "what did i pay then", "how much did i pay then":
			q.Intent = "payments"
			return q, nil
		case "and my balance", "what did i owe then", "what was my balance then":
			q.Intent = "balance"
			return q, nil
		}
	}
	previous := agents.WhatsAppTopic{Intent: topic.Intent, Year: topic.Year, Month: topic.Month}
	question, err := agents.InterpretWhatsApp(ctx, member, msg.Text, previous)
	if err != nil {
		return agents.WhatsAppQuestion{}, err
	}
	switch question.Intent {
	case "remind", "remind_all", "remind_previous", "remind_scope":
		return p.suggestedReminder(text, question, topic, now), nil
	case "follow_up":
		return p.repeatLookup(topic, question), nil
	case "proofs", "latest_proof", "rejected_proof":
		if campaignWord.MatchString(text) {
			p.ProofScope = "campaign"
		}
	}
	return question, nil
}

// Only repeat a previous read. The model cannot expand a follow-up into a reminder or a transaction.
func (p *pendingReply) repeatLookup(topic lookupTopic, question agents.WhatsAppQuestion) agents.WhatsAppQuestion {
	if question.Year == 0 || question.Month < 0 || question.Month > 12 {
		return agents.WhatsAppQuestion{Intent: "clarify_period"}
	}
	switch topic.Intent {
	case "balance", "dues", "payments", "pay", "summary", "report", "participation", "unpaid":
		question.Intent = topic.Intent
	case "unpaid_month":
		question.Intent = "unpaid"
	case "member":
		if topic.SubjectID == 0 {
			return agents.WhatsAppQuestion{Intent: "clarify_period"}
		}
		question.Intent, p.SubjectID = "member", topic.SubjectID
	default:
		return agents.WhatsAppQuestion{Intent: "clarify_period"}
	}
	return question
}

func looksLikeName(text string) bool {
	if !conversationalName.MatchString(text) {
		return false
	}
	switch strings.Fields(text)[0] {
	case "help", "hi", "hello", "menu", "balance", "dues", "pay", "campaigns", "campaign", "payments", "receipt", "fund", "summary", "report", "member", "unpaid", "my", "me", "i", "the", "our", "what", "how", "did", "show", "who", "and", "is", "am", "can", "could", "will", "do", "does", "have", "has", "are", "please", "when", "where", "why", "she", "he", "they":
		return false
	}
	return true
}

func choiceIndex(choice string) int {
	return map[string]int{"first": 1, "second": 2, "third": 3, "fourth": 4, "fifth": 5, "1": 1, "2": 2, "3": 3, "4": 4, "5": 5}[choice]
}

func receiptPosition(text string) (int, bool) {
	if match := receiptChoice.FindStringSubmatch(text); match != nil {
		return choiceIndex(match[1]), true
	}
	switch text {
	case "show me the receipt", "get the receipt", "send me the receipt", "the receipt", "receipt for that one", "show me that receipt", "that receipt":
		return 0, true
	}
	return 0, false
}

func (p *pendingReply) receiptQuestion(text string, topic lookupTopic) (agents.WhatsAppQuestion, bool) {
	q := agents.WhatsAppQuestion{Intent: "missing_receipt", Year: topic.Year, Month: topic.Month}
	index, ok := receiptPosition(text)
	if !ok {
		return agents.WhatsAppQuestion{}, false
	}
	if topic.Intent != "payments" && topic.Intent != "choose_receipt" {
		return q, true
	}
	if index == 0 && len(topic.Receipts) == 1 {
		index = 1
	}
	if index > 0 && index <= len(topic.Receipts) {
		if number := topic.Receipts[index-1]; number > 0 {
			q.Intent, q.Receipt = "receipt", number
		}
	} else if len(topic.Receipts) > 0 {
		p.Receipts = topic.Receipts
		q.Intent = "choose_receipt"
	}
	return q, true
}

func (p pendingReply) receiptAnswer() agents.WhatsAppAnswer {
	if len(p.Receipts) == 0 {
		return agents.WhatsAppAnswer{
			Text:   "🧾 *Which receipt?*\n\nAsk “When did I last pay?” to check your recent payments, then ask for a receipt using its number. Older payments may have no digital receipt.",
			Spoken: "Which receipt do you need? You can ask me when you last paid.",
		}
	}
	return agents.WhatsAppAnswer{
		Text:     fmt.Sprintf("🧾 *Which payment?*\n\nReply with its position in the list, from *1* to *%d*. You can say “Show me the first one”.", len(p.Receipts)),
		Spoken:   "Which payment did you mean? You can say, show me the first one.",
		FollowUp: "choose_receipt",
		Receipts: p.Receipts,
	}
}
