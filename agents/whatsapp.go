package agents

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/models"
	"app/plans"
)

const WhatsAppAssistantName = "whatsapp_assistant"

const personalHelp = `💬 *How can I help?*
Ask in your own words, by text or voice. Try “What do I owe?” or “Did I pay last month?” You can follow up with “What about November?”

🎙️ *Voice notes*
Send a short note (up to 60 seconds) for private AI transcription. I’ll reply in text. Enable spoken replies in your profile to hear short answers and summaries too. Always type confirmation codes.

💰 *Optional shortcuts*
• *BALANCE* · What you owe
• *DUES* · Unpaid months
• *PAYMENTS* · Recent payments. Try “Show me the second receipt”
• *RECEIPT* · Latest receipt, or *RECEIPT 42* for a specific one`

const chatHelp = `⚙️ *Manage this chat*
• *FAMILIES* · Switch family
• *HUMAN* · Ask a family officer to contact you
• *UNLINK* · Disconnect`

var (
	receiptCommand = regexp.MustCompile(`^receipt\s+#?([0-9]{1,18})$`)
	sensitiveInput = regexp.MustCompile(`(?i)\b(pin|otp|password|passcode|verification code|cvv)\b|\blink[\s:#-]*[0-9]|\b[0-9]{6}\b|(?:[0-9][ -]?){12,}`)
	whatsAppMarkup = strings.NewReplacer("*", "＊", "_", "＿", "~", "～", "`", "｀")
)

// Keep family-provided names and currencies on one line, outside WhatsApp formatting.
func WhatsAppLabel(value string) string {
	line := strings.Join(strings.Fields(value), " ")
	return whatsAppMarkup.Replace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, line))
}

type WhatsAppQuestion struct {
	Intent      string `json:"intent" ai:"enum=balance|dues|pay|campaigns|online_status|latest_online|payments|receipt|proofs|latest_proof|rejected_proof|fund|summary|unpaid|member|report|participation|chat|pending|follow_up|which_balance|clarify|invite|remind|remind_all|remind_previous|remind_scope|submit_proof|record_payment|payment_details|record_expense|expense_details|pending_proofs|pending_expenses|review_proof|review_expense|approve_proof|approve_expense|reject_proof|reject_expense|post_expense|transactions|confirmation_help"`
	Reply       string `json:"reply" ai:"max_len=800" description:"Your natural WhatsApp response for chat only. Empty for every lookup and action."`
	Topic       string `json:"topic" description:"Optional safe topic label for a chat follow-up. No names or details. Empty for all lookups and actions."`
	Year        int    `json:"year" description:"Four-digit year, or 0 for all dates."`
	Month       int    `json:"month" description:"Month 1 to 12, or 0 for all months."`
	Receipt     int64  `json:"receipt" description:"Explicit receipt number, otherwise 0."`
	Member      string `json:"member" description:"For a member enquiry, reminder to one named person or payment, copy the exact name as written. Otherwise use an empty string."`
	Amount      string `json:"amount" description:"For a new payment, expense or proof only, copy the single numeric amount verbatim without a currency symbol. Otherwise empty."`
	PaidOn      string `json:"paid_on" description:"For record_payment or record_expense only, copy an explicit payment or spending date verbatim, e.g. yesterday, 2026-03-12 or 12 March 2026. Otherwise empty."`
	Description string `json:"description" description:"For a new expense only, copy the exact description from the message. Otherwise empty."`
}

// A sentence can start with a command word. Keep numeric arguments and payment references on the command path.
var questionWords = regexp.MustCompile(`^(?:[\pL\pM\p{So}\p{Sk}\s,.'’?!]|\s(?:20[0-9]{2}|2100)\b)+$`)

func WhatsAppProse(text string) bool {
	words := strings.Fields(text)
	return len(words) > 1 && strings.ContainsFunc(words[1], unicode.IsLetter) && questionWords.MatchString(text)
}

// A follow-up can reference a topic and period. Identities, results and previous messages stay local.
type WhatsAppTopic struct {
	Intent      string
	Year, Month int
}

func (topic WhatsAppTopic) instructions() string {
	switch topic.Intent {
	case "confirm_preview":
		return " The user just received a transaction preview. For any agreement, request to proceed or question about confirming it, select confirmation_help with every other field empty. Never recreate the draft or interpret agreement as authorization."
	case "review_proof":
		return " The officer just inspected one pending contribution proof. For an explicit follow-up referring to it, use the corresponding proof intent. Do not infer a decision."
	case "review_expense":
		return " The officer just inspected one expense request. For an explicit follow-up referring to it, use the corresponding expense intent. Do not infer a decision."
	case "which_balance":
		return " You just asked which balance they meant. A personal answer means balance. A shared family balance means fund."
	case "balance", "dues", "payments", "pay", "member", "unpaid", "summary", "report", "participation":
		period := WhatsAppQuestion{Year: topic.Year, Month: topic.Month}.period()
		return " The previous lookup was " + topic.Intent + period + ". Only use this context for a clear follow-up. " +
			"Use follow_up for the same lookup in a different period, including a pronoun referring to that same member. " +
			"Resolve relative periods from that lookup if explicitly referenced. For a different question about that period, choose its intent and copy the period. " +
			"If a different person is named, use member with the exact new name. Use remind_previous only for an explicit request to nudge that member or the unpaid list. Never carry over a name to a payment or invitation."
	}
	return topic.chatInstructions()
}

// The model can reply or request an operation. Only the app can look up records or validate a typed confirmation.
func InterpretWhatsApp(ctx context.Context, member *WhatsAppMember, text string, previous WhatsAppTopic) (WhatsAppQuestion, error) {
	command := strings.ToLower(strings.TrimPrefix(strings.TrimRight(strings.TrimSpace(text), "?.!"), "/"))
	switch command {
	case "hi", "hello", "hey", "":
		return WhatsAppQuestion{Intent: "welcome"}, nil
	case "help", "menu", "commands":
		return WhatsAppQuestion{Intent: "help"}, nil
	case "balance", "dues", "payments", "receipt":
		return WhatsAppQuestion{Intent: command}, nil
	}
	if parts := receiptCommand.FindStringSubmatch(command); parts != nil {
		number, _ := strconv.ParseInt(parts[1], 10, 64)
		if number == 0 {
			return WhatsAppQuestion{Intent: "invalid_receipt"}, nil
		}
		return WhatsAppQuestion{Intent: "receipt", Receipt: number}, nil
	}
	if sensitiveInput.MatchString(text) {
		return WhatsAppQuestion{Intent: "privacy"}, nil
	}
	now := date.Now(ctx).UTC()
	if question, ok := treasurerCommand(text, now); ok && (question.Intent != "invalid_period" || !WhatsAppProse(text)) {
		return question.withDefaultPeriod(now), nil
	}
	quota, err := plans.AIQuotaError(ctx, member.Family)
	if err != nil {
		return WhatsAppQuestion{}, err
	}
	if quota != nil {
		return WhatsAppQuestion{Intent: "quota"}, nil
	}
	question, err := askWhatsApp(ctx, member, text, previous)
	if err != nil {
		// Provider errors can contain the question or reply. Only log their category and status.
		status := 0
		if provider, ok := errors.AsType[*ai.ProviderError](err); ok {
			status = provider.Status
		}
		slog.WarnContext(ctx, "WhatsApp assistant unavailable", "kind", fmt.Sprintf("%T", err), "status", status)
		return WhatsAppQuestion{Intent: "unavailable"}, nil
	}
	if question.Intent == "chat" || question.Reply != "" || question.Topic != "" {
		return question.conversation(), nil
	}
	if question.PaidOn != "" && question.Intent != "record_payment" && question.Intent != "record_expense" {
		return WhatsAppQuestion{Intent: "clarify"}, nil
	}
	switch question.Intent {
	case "help":
		return WhatsAppQuestion{Intent: "clarify"}, nil
	case "pay", "campaigns", "online_status", "latest_online", "proofs", "latest_proof", "rejected_proof", "pending", "pending_proofs", "pending_expenses", "follow_up", "invite":
		if question.Receipt != 0 || question.Amount != "" || question.Description != "" || question.Member != "" {
			return WhatsAppQuestion{Intent: "clarify"}, nil
		}
		if question.Intent == "pay" || question.Intent == "follow_up" {
			if question.Year != 0 && (question.Year < 2000 || question.Year > 2100) {
				return WhatsAppQuestion{Intent: "clarify"}, nil
			}
		} else if question.Month != 0 || question.Year != 0 {
			return WhatsAppQuestion{Intent: "clarify"}, nil
		}
	}
	if question.Intent == "member" && !nameInQuestion(question.Member, text) {
		return WhatsAppQuestion{Intent: "invalid_member"}, nil
	}
	if question.Intent != "member" && question.Intent != "remind" && question.Intent != "record_payment" && question.Intent != "payment_details" && question.Member != "" {
		return WhatsAppQuestion{Intent: "clarify"}, nil
	}
	return question.withDefaultPeriod(now), nil
}

func (question WhatsAppQuestion) Answer(ctx context.Context, member *WhatsAppMember, voice bool, subjectID int64) (WhatsAppAnswer, error) {
	if question.Year < 0 || question.Year > 9998 || (question.Year > 0 && question.Year < 1900) ||
		question.Month < 0 || question.Month > 12 || (question.Month != 0 && question.Year == 0) || question.Receipt < 0 {
		return WhatsAppAnswer{Text: member.clarification().Text}, nil
	}
	switch question.Intent {
	case "balance", "dues", "pay":
		return personalContributions(ctx, member, question, voice)
	case "payments", "receipt":
		return personalPayments(ctx, member.FamilyMembership, question, voice)
	case "fund", "summary", "participation", "unpaid", "member", "report", "invalid_period", "invalid_member":
		return member.treasurerAnswer(ctx, question, subjectID)
	case "which_balance":
		if !member.fund {
			return member.clarification(), nil
		}
		return WhatsAppAnswer{
			Text:     "💬 *Which balance do you mean?*\n\nWhat you owe personally, or how much is in the family fund?",
			Spoken:   "Do you mean what you owe personally, or how much is in the family fund?",
			FollowUp: "which_balance",
		}, nil
	case "confirmation_help":
		return WhatsAppAnswer{Text: "⌨️ To go ahead, check the details in your latest preview and type the full *CONFIRM* message shown there, including the code. A “yes” or voice note won’t submit it. Type *CANCEL* to discard the draft."}, nil
	case "chat":
		return question.chatAnswer(voice), nil
	case "unsafe_chat":
		return WhatsAppAnswer{Text: "I couldn’t safely answer that as written. Could you rephrase it without private details? I haven’t made any changes."}, nil
	case "welcome":
		return WhatsAppAnswer{
			Text:   "👋 Hi! What’s on your mind? Ask in your own words, like “What do I owe?” or “Did I pay last month?”",
			Spoken: "Hi! What's on your mind? You can ask me in your own words.",
		}, nil
	case "help":
		return WhatsAppAnswer{
			Text:   member.Help(),
			Spoken: "I can check your contributions or help you write a message to your family. What would you like to do?",
		}, nil
	case "clarify":
		return member.clarification(), nil
	case "clarify_period":
		return WhatsAppAnswer{
			Text:   "📅 *Which records should I check?*\n\nAsk a full question like “What did I pay in March?” or “Did I owe anything last month?”",
			Spoken: "Which records should I check? You can ask me something like, what did I pay in March?",
		}, nil
	case "invalid_receipt":
		return WhatsAppAnswer{Text: "🧾 *Check the receipt number*\n\nTry “Can I see receipt 42?” using the number on your receipt."}, nil
	case "privacy":
		return WhatsAppAnswer{Text: "🔒 *Protect your privacy*\n\nKeep codes, passwords and card numbers out of chat. Ask your question again without them."}, nil
	case "quota":
		return WhatsAppAnswer{Text: "⏸️ *AI paused*\n\nYour family has reached its monthly AI limit. You can still use these commands.\n\n" + member.Help()}, nil
	case "unavailable":
		return WhatsAppAnswer{Text: "💬 I couldn’t understand that just now. Please try again in a moment. For a quick lookup, *BALANCE* shows what you owe and *PAYMENTS* shows recent payments."}, nil
	default:
		return WhatsAppAnswer{Text: member.clarification().Text}, nil
	}
}

func askWhatsApp(ctx context.Context, member *WhatsAppMember, text string, previous WhatsAppTopic) (WhatsAppQuestion, error) {
	ctx = WithWhatsAppUsage(ctx, member)
	instructions := conversationInstructions + "Chat topics: " + strings.Join(chatTopics, ", ") + ".\nToday is " + date.Now(ctx).UTC().Format("2006-01-02") + `.
- balance: my outstanding amount or whether I am up to date ("Am I all caught up?", "How much do I still owe?").
- dues: which months I missed or whether I paid for a particular contribution month ("Which months I never settle?", "Did I pay for May?").
- payments: my posted payments by date, history or most recent payment ("When last did I send money?", "What did I pay in May?").
- receipt: show my receipt, latest by default. Use a receipt number only when explicitly supplied.
- online_status: list my online payment attempts. latest_online: whether my last checkout went through.
- pay: how to pay or open a payment link for my contributions. campaigns: my personal or household campaign balances and links. A request to pay never records a payment.
- proofs: my submitted transfer proofs. latest_proof: status of my latest submission. rejected_proof: reason my proof was declined. A submitted proof is different from a posted receipt or an online checkout.
- pending: list items awaiting officer review ("Is there anything waiting for me to approve?"). Use pending_expenses for open expense requests only, pending_proofs for other members' payment proofs awaiting review. Keep my own proof questions personal.
- For a vague, unsupported or multi-part request choose chat. Address the user’s goal briefly, or ask a focused question about what they mean. Never turn negation or a status question into an action.
Use year/month only for requested periods on balance, dues, payments, receipt, pay, summary, report, participation, unpaid, member, reminders or follow_up. A month without a year defaults to this year. "Last month" means the previous calendar month. Don't supply names except for member, remind and record_payment. ` +
		member.treasurerInstructions() + member.Transactions.instructions() + previous.instructions()
	response, err := ai.AgentOf[WhatsAppQuestion](WhatsAppAssistantName).
		Instructions(instructions).Timeout(12 * time.Second).Prompt(text).Run(ctx)
	if err != nil {
		return WhatsAppQuestion{}, err
	}
	return response.Output, nil
}

func (q WhatsAppQuestion) period() string {
	if q.Month != 0 {
		return fmt.Sprintf(" in %s %d", time.Month(q.Month), q.Year)
	}
	if q.Year != 0 {
		return fmt.Sprintf(" in %d", q.Year)
	}
	return ""
}

func personalContributions(ctx context.Context, member *WhatsAppMember, question WhatsAppQuestion, voice bool) (WhatsAppAnswer, error) {
	contributions, err := model.Query[models.Contribution]().
		WhereEq("family_id", member.FamilyID).WhereEq("user_id", member.UserID).
		WhereEqIf(question.Year != 0, "year", question.Year).
		WhereEqIf(question.Month != 0, "month", question.Month).
		With("payments").OrderBy("year").OrderBy("month").OrderBy("id").Get(ctx)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	if len(contributions) == 0 {
		notice := "I couldn’t find any contributions scheduled for you" + question.period() + "."
		return WhatsAppAnswer{Text: "📅 *No contributions scheduled*\n\n" + notice, Spoken: notice, FollowUp: question.Intent}, nil
	}
	now := date.Now(ctx).UTC()
	currency := WhatsAppLabel(familyCurrency(member.Family))
	var outstanding, overdue, paid, payable int64
	var target, label string
	unpaid := 0
	var lines []string
	for _, c := range contributions {
		paid += c.TotalPaid()
		remaining := c.RemainingAmount()
		if remaining == 0 {
			continue
		}
		outstanding += remaining
		if c.WithinOnlinePaymentWindow(now) {
			if payable == 0 {
				target, label = strconv.FormatInt(c.ID, 10), c.PeriodLabel()
			} else {
				target, label = "choose", "Choose months"
			}
			payable += remaining
		}
		unpaid++
		if c.IsOverdue(now) {
			overdue += remaining
		}
		if question.Intent == "dues" && len(lines) < 6 {
			lines = append(lines, fmt.Sprintf("• %s · *%s*\n  Due %s", c.PeriodLabel(), formatCurrency(remaining, currency), c.EffectiveDueDate().Format("2 Jan 2006")))
		}
	}
	spoken := contributionSpeech(question, currency, paid, outstanding, unpaid)
	if outstanding == 0 {
		return WhatsAppAnswer{Text: fmt.Sprintf("✅ *Fully paid*\n\nYour contributions%s are paid in full.\nTotal paid · *%s*", question.period(), formatCurrency(paid, currency)), Spoken: spoken, FollowUp: question.Intent}, nil
	}
	summary := fmt.Sprintf("💰 *Your contributions%s*\n\nOutstanding · *%s*\nOverdue · %s\nPaid · %s", question.period(), formatCurrency(outstanding, currency), formatCurrency(overdue, currency), formatCurrency(paid, currency))
	if voice {
		summary = fmt.Sprintf("💰 *Your contributions%s*\n\nYou have *%s* left to pay.", question.period(), formatCurrency(outstanding, currency))
		if paid > 0 {
			summary += " You’ve paid " + formatCurrency(paid, currency) + " so far."
		}
		if overdue > 0 {
			summary += "\n⏰ Overdue · *" + formatCurrency(overdue, currency) + "*"
		}
	}
	if len(lines) > 0 {
		summary += "\n\n📅 *Unpaid months*\n" + strings.Join(lines, "\n")
		if unpaid > len(lines) {
			summary += fmt.Sprintf("\n_Showing %d of %d unpaid periods._", len(lines), unpaid)
		}
	}
	switch {
	case member.CanPayOnline && payable > 0:
		checkout, err := urls.Route(ctx, "pay.index", "current_family", member.Family.Slug, "contribution", target)
		if err != nil {
			return WhatsAppAnswer{}, err
		}
		summary += fmt.Sprintf("\n\n🔗 *Pay online · %s*\n%s available to pay. Sign in to review fees and confirm.\n%s", label, member.Money(payable), checkout)
	case question.Intent == "pay" && !member.CanPayOnline:
		summary += "\n\nOnline payments are unavailable for this family. Ask your family officer how to pay."
	case question.Intent == "pay":
		summary += "\n\nYou can pay up to six months in advance. These months aren’t open for online payment yet."
	}
	if question.Intent == "pay" {
		spoken = ""
	}
	link, err := urls.Route(ctx, "contributions.my", member.Family.Slug)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	return WhatsAppAnswer{Text: summary + "\n\n🔗 *View my contributions*\n" + link, Spoken: spoken, FollowUp: question.Intent}, nil
}

func personalPayments(ctx context.Context, member *models.FamilyMembership, question WhatsAppQuestion, voice bool) (WhatsAppAnswer, error) {
	legacy := model.Query[models.Payment]().WhereNull("payment_batch_id").
		WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ? AND user_id = ?)", member.FamilyID, member.UserID)
	query := model.Query[models.PaymentBatch]().
		WhereEq("family_id", member.FamilyID).
		WhereEq("family_membership_id", member.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = payment_batches.id)", models.PaymentBatchMorphType)
	if question.Year != 0 {
		start := time.Date(question.Year, time.Month(max(1, question.Month)), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(1, 0, 0)
		if question.Month != 0 {
			end = start.AddDate(0, 1, 0)
		}
		query = query.WhereGe("paid_at", date.Of(start)).WhereLt("paid_at", date.Of(end))
		legacy = legacy.WhereGe("paid_at", date.Of(start)).WhereLt("paid_at", date.Of(end))
	}
	limit := 5
	if question.Intent == "receipt" {
		limit = 1
		query = query.WhereEqIf(question.Receipt > 0, "receipt_number", question.Receipt)
	}
	batches, err := query.OrderByDesc("paid_at").OrderByDesc("id").Limit(limit).Get(ctx)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	currency := WhatsAppLabel(familyCurrency(member.Family))
	if question.Intent == "receipt" {
		if len(batches) == 0 {
			notice := "I couldn't find a matching receipt for you" + question.period() + "."
			return WhatsAppAnswer{Text: "🧾 *Receipt unavailable*\n\n" + notice + " Try asking “What were my recent payments?”", Spoken: notice}, nil
		}
		batch := batches[0]
		link, err := urls.Route(ctx, "payment-batches.receipt", "current_family", member.Family.Slug, "payment_batch", batch.ID)
		if err != nil {
			return WhatsAppAnswer{}, err
		}
		var spoken string
		if amount := spokenAmount(batch.TotalAmount, currency); amount != "" {
			spoken = "I found your receipt. You paid " + amount + " on " + spokenDate(batch.PaidAt) + ". The link is in the chat."
		}
		text := fmt.Sprintf("🧾 *Receipt #%d*\n\n", batch.ReceiptNumber)
		if voice {
			text += fmt.Sprintf("You paid *%s* on %s.", formatCurrency(batch.TotalAmount, currency), batch.PaidAt.Format("2 Jan 2006"))
		} else {
			text += fmt.Sprintf("Amount · *%s*\nPaid on · %s", formatCurrency(batch.TotalAmount, currency), batch.PaidAt.Format("2 Jan 2006"))
		}
		return WhatsAppAnswer{Text: text + "\n\n🔗 *Sign in to download your receipt*\n" + link, Spoken: spoken}, nil
	}
	// Migrated payments can predate receipt batches. Include them once, without inventing a receipt.
	unbatched, err := legacy.OrderByDesc("paid_at").OrderByDesc("id").Limit(limit).Get(ctx)
	if err != nil {
		return WhatsAppAnswer{}, err
	}
	type entry struct {
		date            date.Date
		amount, receipt int64
	}
	var payments []entry
	for _, batch := range batches {
		payments = append(payments, entry{batch.PaidAt, batch.TotalAmount, batch.ReceiptNumber})
	}
	for _, payment := range unbatched {
		payments = append(payments, entry{payment.PaidAt, payment.Amount, 0})
	}
	if len(payments) == 0 {
		notice := "I couldn’t find a posted payment for you" + question.period() + "."
		return WhatsAppAnswer{Text: "💳 *No payments found*\n\n" + notice, Spoken: notice, FollowUp: question.Intent}, nil
	}
	slices.SortStableFunc(payments, func(a, b entry) int { return a.date.DaysUntil(b.date) })
	lines := []string{"💳 *Your recent payments" + question.period() + "*\n"}
	if voice {
		lines = append(lines, "Here’s what I found, starting with your latest payment.")
	}
	var tip string
	var receipts []int64
	for _, payment := range payments[:min(limit, len(payments))] {
		receipts = append(receipts, payment.receipt)
		label := "No digital receipt"
		if payment.receipt > 0 {
			label = fmt.Sprintf("#%d", payment.receipt)
			if tip == "" {
				tip = fmt.Sprintf("\n\n🧾 Ask “Can I see receipt %d?” or use *RECEIPT %d*", payment.receipt, payment.receipt)
			}
		}
		lines = append(lines, fmt.Sprintf("• %s · *%s* · %s", payment.date.Format("2 Jan 2006"), formatCurrency(payment.amount, currency), label))
	}
	var spoken string
	if amount := spokenAmount(payments[0].amount, currency); amount != "" {
		spoken = "The latest payment I found was " + amount + " on " + spokenDate(payments[0].date) + "."
	}
	return WhatsAppAnswer{Text: strings.Join(lines, "\n") + tip, Spoken: spoken, FollowUp: question.Intent, Receipts: receipts}, nil
}
