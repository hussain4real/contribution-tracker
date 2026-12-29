package assistant

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"

	"app/agents"
	"app/whatsapp"
)

// Only the category of the last successful lookup can carry over to a date question.
type lookupTopic struct {
	MembershipID int64
	Intent       string
	SentAt       time.Time
}

func (p pendingReply) topicKey() string {
	return fmt.Sprintf("wa-lookup:%d", p.LinkID)
}

func (p pendingReply) rememberLookup(ctx context.Context, intent string, sentAt time.Time) {
	switch intent {
	case "balance", "dues", "payments", "summary", "report":
		topic := lookupTopic{MembershipID: p.MembershipID, Intent: intent, SentAt: sentAt}
		_ = cache.Put(ctx, p.topicKey(), topic, 5*time.Minute)
		return
	}
	_ = cache.Forget(ctx, p.topicKey())
}

func (p pendingReply) interpret(ctx context.Context, member *agents.WhatsAppMember, msg whatsapp.Inbound) (agents.WhatsAppQuestion, error) {
	year, month, ok := agents.WhatsAppFollowUpPeriod(msg.Text, date.Now(ctx).UTC())
	if !ok {
		return agents.InterpretWhatsApp(ctx, member, msg.Text)
	}
	topic, found, err := cache.Get[lookupTopic](ctx, p.topicKey())
	if err != nil || !found || topic.MembershipID != p.MembershipID || msg.SentAt.Before(topic.SentAt) || msg.SentAt.Sub(topic.SentAt) > 5*time.Minute {
		return agents.WhatsAppQuestion{Intent: "clarify_period"}, nil
	}
	return agents.WhatsAppQuestion{Intent: topic.Intent, Year: year, Month: month}, nil
}
