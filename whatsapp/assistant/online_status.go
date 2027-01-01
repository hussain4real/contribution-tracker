package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/urls"

	"app/agents"
	"app/enums"
	"app/models"
)

var (
	statusNumber  = regexp.MustCompile(`^/?(?:(?:online )?payment )?status #([1-9][0-9]*)$`)
	privateStatus = regexp.MustCompile(`(?i)^/?(?:(?:online )?payment\s+)?status\b|\b(?:payment status|my online payments|(?:did|was|check|status of) my (?:last |latest )?(?:online |paystack )?payment|check my checkout)\b`)
)

const statusHint = "🔎 *Which online payment?*\n\nAsk “Show my online payments”, then choose a payment by position, like “the second one” or use *STATUS #42* with its number. Keep bank and card details out of chat."

func (p *pendingReply) onlineQuestion(text string, topic lookupTopic) (agents.WhatsAppQuestion, bool) {
	text = strings.TrimPrefix(text, "/")
	list := agents.WhatsAppQuestion{Intent: "online_status"}
	hint := agents.WhatsAppQuestion{Intent: "which_status"}
	if match := statusNumber.FindStringSubmatch(text); match != nil {
		id, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			return hint, true
		}
		p.AttemptID = id
		return list, true
	}
	switch text {
	case "status", "payment status", "online payment status", "my online payments", "show my online payments", "check payment status":
		return list, true
	case "did my payment go through", "did my online payment go through", "did my last payment go through", "did my paystack payment go through", "was my payment successful", "was my online payment successful", "check my payment", "check my payment status", "my payment status", "what is the status of my payment":
		return agents.WhatsAppQuestion{Intent: "latest_online"}, true
	}
	if (strings.HasPrefix(text, "status ") || strings.HasPrefix(text, "payment status ") || strings.HasPrefix(text, "online payment status ")) && !agents.WhatsAppProse(text) {
		return hint, true
	}
	if topic.Intent != "online_status" {
		return agents.WhatsAppQuestion{}, false
	}
	index, follow := receiptPosition(text)
	if !follow && text != "check again" && text != "did it go through" {
		return agents.WhatsAppQuestion{}, false
	}
	if index == 0 && len(topic.Attempts) == 1 {
		index = 1
	}
	if index < 1 || index > len(topic.Attempts) {
		return hint, true
	}
	p.AttemptID = topic.Attempts[index-1]
	return list, true
}

type onlineAttempt struct {
	ID          int64                   `db:"id"`
	Type        enums.TransactionType   `db:"type"`
	Status      enums.TransactionStatus `db:"status"`
	Amount      int64                   `db:"amount"`
	CreatedAt   time.Time               `db:"created_at"`
	AllocatedAt *time.Time              `db:"allocated_at"`
	BatchID     *int64                  `db:"batch_id"`
	Receipt     *int64                  `db:"receipt_number"`
	Reversed    bool                    `db:"reversed"`
}

// Only the settlement service can post a payment. Read its result without calling the provider or replaying a callback.
func (p pendingReply) onlineStatus(ctx context.Context, m *agents.WhatsAppMember) (agents.WhatsAppAnswer, error) {
	reply := func(text string) agents.WhatsAppAnswer { return agents.WhatsAppAnswer{Text: text} }
	if !m.CanCheckPayments {
		return reply(restricted), nil
	}
	if p.Question.Intent == "which_status" {
		return agents.WhatsAppAnswer{Text: statusHint, Spoken: "Which online payment do you mean? You can ask me to show your online payments first."}, nil
	}
	kinds := []string{"contribution", "autopay"}
	if m.CanViewCampaigns {
		kinds = append(kinds, "campaign")
	}
	limit := 5
	if p.Question.Intent == "latest_online" || p.AttemptID > 0 {
		limit = 1
	}
	rows, err := db.Table("paystack_transactions as t").
		WhereEq("t.family_id", m.FamilyID).WhereEq("t.user_id", m.UserID).WhereIn("t.type", kinds).
		WhereEqIf(p.AttemptID > 0, "t.id", p.AttemptID).
		LeftJoinOn("payment_batches as b", func(q *db.Query) *db.Query {
			return q.WhereColumn("b.id", "=", "t.payment_batch_id").WhereColumn("b.family_id", "=", "t.family_id").
				WhereEq("b.family_membership_id", m.ID).WhereEq("b.source", enums.PaymentSourcePaystack).
				WhereColumn("b.reference", "=", "t.reference").WhereColumn("b.total_amount", "=", "t.amount")
		}).
		Select("t.id", "t.type", "t.amount", "t.status", "t.created_at", "t.allocated_at", "b.id as batch_id", "b.receipt_number").
		SelectRaw("EXISTS (SELECT 1 FROM financial_reversals r WHERE r.reversible_type = ? AND r.reversible_id = b.id) AS reversed", models.PaymentBatchMorphType).
		OrderByDesc("t.created_at").OrderByDesc("t.id").Limit(limit).Get[onlineAttempt](ctx)
	if err != nil {
		return agents.WhatsAppAnswer{}, err
	}
	if len(rows) == 0 {
		if p.AttemptID > 0 {
			return reply("🔎 *Payment unavailable*\n\nTry “Show my online payments” to see payments in this family."), nil
		}
		return reply("💳 *No online payments yet*\n\nTry “When did I last pay?” for recorded payments or “Show my proofs” for transfer receipts you submitted."), nil
	}
	answer := agents.WhatsAppAnswer{FollowUp: "online_status"}
	lines := []string{"💳 *Your online payments*"}
	for _, row := range rows {
		label, advice, recorded := row.outcome()
		line := fmt.Sprintf("*#%d* · %s · %s\n%s · %s", row.ID, row.Type.Label(), m.Money(row.Amount), row.CreatedAt.UTC().Format("2 Jan 2006, 15:04 UTC"), label)
		if len(rows) == 1 {
			if recorded {
				link, err := urls.Route(ctx, "payment-batches.receipt", "current_family", m.Family.Slug, "payment_batch", *row.BatchID)
				if err != nil {
					return agents.WhatsAppAnswer{}, err
				}
				line += fmt.Sprintf("\n\n🧾 *Receipt #%d* · Sign in to view\n%s", *row.Receipt, link)
			} else {
				line += "\n\n" + advice
			}
		}
		lines = append(lines, line)
		answer.Attempts = append(answer.Attempts, row.ID)
	}
	if len(rows) > 1 {
		lines = append(lines, fmt.Sprintf("Ask “Show me the first one” or use *STATUS #%d* with a payment number for details and its receipt, if available.", rows[0].ID))
	}
	answer.Text = strings.Join(lines, "\n\n")
	return answer, nil
}

func (a onlineAttempt) outcome() (string, string, bool) {
	if a.Reversed || a.Status == enums.TransactionStatusReversed {
		return "↩️ Reversed", "This payment no longer counts toward your balance. Ask a family officer if you need help.", false
	}
	switch a.Status {
	case enums.TransactionStatusAllocated, enums.TransactionStatusSuccess:
		if a.AllocatedAt != nil && a.BatchID != nil && a.Receipt != nil && *a.Receipt > 0 {
			return "✅ Recorded", "", true
		}
	case enums.TransactionStatusVerified:
		return "⏳ Verified", "FamilyFund hasn’t finished recording this payment. Please check again before paying twice.", false
	case enums.TransactionStatusPending, enums.TransactionStatusInitiated:
		return "⏳ Pending", "FamilyFund hasn’t confirmed this payment yet. If you were debited, check again or ask a family officer before retrying.", false
	case enums.TransactionStatusFailed:
		return "❌ Failed", "FamilyFund couldn’t record this payment. If you were debited, contact a family officer before trying again.", false
	case enums.TransactionStatusAbandoned:
		return "⏸️ Abandoned", "Checkout was left unfinished. If you were debited, contact a family officer before trying again.", false
	}
	return "🔍 Needs review", "I couldn’t confirm a matching receipt. Check with a family officer before paying again.", false
}
