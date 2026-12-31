package assistant

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/urls"

	"app/agents"
	"app/enums"
	"app/whatsapp"
)

type transactionInput struct {
	Kind         string
	Amount       int64
	Day          string
	Method       enums.PaymentMethod
	Detail       string
	Record       int64
	ObligationID int64
	Year, Month  int
	AllMembers   bool
	Invitation   inviteRequest
	Scanned      bool
	Code         string
	Media        whatsapp.Media
}

var (
	campaignNumber      = regexp.MustCompile(`^#[1-9][0-9]*$`)
	campaignWord        = regexp.MustCompile(`(?i)\bcampaigns?\b`)
	privateCampaign     = regexp.MustCompile(`(?i)^/?(?:proof|scan)\s+campaign\b|\bcampaign\s+(?:proofs?|receipt)\b|\bproofs?\s+(?:for\s+)?(?:my\s+)?campaigns?\b`)
	privateAction       = regexp.MustCompile(`(?i)^/?(?:(?:transactions|pending|cancel|confirm|approve|reject|post|proof|payment|expense|scan)$|read\s+sc-|(?:approve|reject|post)\s+(?:proof|expense)\b|confirm\s+tx-|(?:receipt|proof|payment|expense)\s+(?:[[:alpha:]]{3}\s*)?[\p{Sc}\s+\-]*[0-9])`)
	confirmationMention = regexp.MustCompile(`(?i)\b(?:tx|sc)-[a-z2-7]{8}`)
	differentAmount     = regexp.MustCompile(`(?i)(?:[-−+/]\s*[\p{Sc}]?\s*[0-9]|(?:^|\s)[.,][0-9]|[0-9](?:[\p{L}/]|\s*%)|\b(?:minus|negative|hundred|thousand|million|kobo|cents?|percent|dollars?|pounds?|euros?)\b)`)
	currencyMarker      = regexp.MustCompile(`(?i)\p{Sc}|\b(?:ngn|naira|usd|qar|eur|gbp|ghs|kes|cad|aud|aed|zar|sar|inr)\b`)
	cashMention         = regexp.MustCompile(`(?i)\bcash\b`)
	amountPattern       = regexp.MustCompile(`^(?:[1-9][0-9]{0,8}|[1-9][0-9]{0,2}(?:,[0-9]{3}){1,2})(?:\.00)?$`)
	datePattern         = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	scanPermission      = regexp.MustCompile(`(?i)^/?read[ \t]+(sc-[a-z2-7]{8})$`)
	confirmation        = regexp.MustCompile(`(?i)^/?confirm[ \t]+(tx-[a-z2-7]{8})$`)
	digits              = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)*`)
	otherDate           = regexp.MustCompile(`(?i)\b(yesterday|tomorrow|last|next|monday|tuesday|wednesday|thursday|friday|saturday|sunday|jan(uary)?|feb(ruary)?|mar(ch)?|apr(il)?|may|jun(e)?|jul(y)?|aug(ust)?|sep(t(ember)?)?|oct(ober)?|nov(ember)?|dec(ember)?)\b`)
)

func privateTransaction(m whatsapp.Inbound) bool {
	if m.Type == "contacts" {
		return true
	}
	for _, raw := range []string{m.Text, m.Caption} {
		text := strings.TrimSpace(raw)
		if invitationMention.MatchString(text) || privateCampaign.MatchString(text) || privateStatus.MatchString(text) || privatePayment.MatchString(text) ||
			privateProof.MatchString(text) || reminderCommand.MatchString(text) || privateAction.MatchString(text) || confirmationMention.MatchString(text) {
			return true
		}
	}
	return false
}

func amount(text, currency string) int64 {
	token := strings.ToUpper(text)
	if currency == "₦" || strings.EqualFold(currency, "NGN") || currency == "" {
		if !strings.HasPrefix(token, "₦") {
			token = strings.TrimPrefix(token, "NGN")
		} else {
			token = strings.TrimPrefix(token, "₦")
		}
	} else {
		token = strings.TrimPrefix(token, strings.ToUpper(currency))
	}
	if !amountPattern.MatchString(token) {
		return 0
	}
	n, _ := strconv.ParseInt(strings.ReplaceAll(strings.TrimSuffix(token, ".00"), ",", ""), 10, 64)
	return n
}

// Confirmation is parsed exclusively from the sender's entire text, never a caption or AI result.
func transactionCommand(m whatsapp.Inbound, currency, country string) (transactionInput, bool) {
	invalid := transactionInput{Kind: "invalid"}
	if m.Type == "contacts" || (m.Type == "text" && invitationMention.MatchString(m.Text)) {
		return invitationCommand(m, country), true
	}
	text := m.Text
	media := m.Type == "image" || m.Type == "document"
	if media {
		if !m.Media.Valid() || (m.Type == "image" && !strings.HasPrefix(m.Media.MimeType, "image/")) {
			return transactionInput{Kind: "bad_file"}, true
		}
		text = strings.TrimSpace(m.Caption)
		if text == "" {
			return transactionInput{Kind: "attachment", Media: m.Media}, true
		}
		if utf8.RuneCountInString(text) > 120 {
			return invalid, true
		}
	} else if m.Type == "text" {
		if match := scanPermission.FindStringSubmatch(text); match != nil {
			return transactionInput{Kind: "read", Code: strings.ToUpper(match[1])}, true
		}
		if match := confirmation.FindStringSubmatch(text); match != nil {
			return transactionInput{Kind: "confirm", Code: strings.ToUpper(match[1])}, true
		}
	} else {
		return transactionInput{}, false
	}
	if confirmationMention.MatchString(text) {
		return invalid, true
	}
	fields := strings.Fields(strings.TrimPrefix(text, "/"))
	if len(fields) == 0 {
		return transactionInput{}, false
	}
	kind := strings.ToLower(fields[0])
	args := fields[1:]
	if media && kind != "proof" && kind != "scan" {
		return invalid, true
	}
	var obligationID int64
	if (kind == "proof" || kind == "scan") && len(args) > 0 && strings.EqualFold(args[0], "campaign") {
		if len(args) < 2 || !campaignNumber.MatchString(args[1]) {
			return transactionInput{Kind: "campaign_proof_help"}, true
		}
		id, err := strconv.ParseInt(args[1][1:], 10, 64)
		if err != nil {
			return transactionInput{Kind: "campaign_proof_help"}, true
		}
		obligationID, args = id, args[2:]
		invalid.Kind = "campaign_proof_help"
	}
	switch kind {
	case "scan":
		if media && m.Media.MimeType != "application/pdf" && len(args) == 0 {
			return transactionInput{Kind: "scan", Media: m.Media, ObligationID: obligationID}, true
		}
		if obligationID > 0 {
			return transactionInput{Kind: "campaign_proof_help"}, true
		}
		return transactionInput{Kind: "scan_help"}, true
	case "cancel":
		return invalid, true
	case "transactions", "pending":
		if agents.WhatsAppProse(text) {
			return transactionInput{}, false
		}
		if len(args) == 0 {
			return transactionInput{Kind: kind}, true
		}
		return invalid, true
	case "confirm":
		return transactionInput{Kind: "confirm"}, true
	case "approve", "reject", "post":
		if len(args) < 2 {
			return invalid, true
		}
		resource := strings.ToLower(args[0])
		if (resource != "proof" && resource != "expense") || (kind == "post" && resource != "expense") {
			return invalid, true
		}
		id, err := strconv.ParseInt(strings.TrimPrefix(args[1], "#"), 10, 64)
		reason := strings.Join(args[2:], " ")
		if err != nil || id <= 0 || (kind != "reject" && reason != "") ||
			(kind == "reject" && (utf8.RuneCountInString(reason) < 3 || utf8.RuneCountInString(reason) > 500 || agents.SensitiveWhatsAppInput(reason))) {
			return invalid, true
		}
		return transactionInput{Kind: kind + "_" + resource, Record: id, Detail: reason}, true
	case "proof", "payment", "expense":
		if !media && obligationID == 0 && len(args) > 0 && !strings.EqualFold(args[0], currency) && agents.WhatsAppProse(text) {
			return transactionInput{}, false
		}
		if kind == "payment" && len(args) > 0 && (strings.EqualFold(strings.TrimRight(args[0], ".?!"), "link") || strings.EqualFold(strings.TrimRight(args[0], ".?!"), "status")) {
			return transactionInput{}, false
		}
		if !media && obligationID == 0 && kind == "proof" && len(args) > 0 && (strings.HasPrefix(args[0], "#") || strings.EqualFold(args[0], "status")) {
			return transactionInput{}, false
		}
		if len(args) == 0 {
			return invalid, true
		}
		if len(args) > 1 && (strings.EqualFold(args[0], currency) || (args[0] == "₦" && currency == "NGN")) {
			args = args[1:]
		}
		in := transactionInput{Kind: kind, ObligationID: obligationID, Amount: amount(args[0], currency), Day: m.SentAt.UTC().Format(time.DateOnly), Media: m.Media}
		if in.Amount == 0 {
			return invalid, true
		}
		args = args[1:]
		if len(args) > 0 && datePattern.MatchString(args[0]) {
			in.Day = args[0]
			args = args[1:]
		}
		if kind != "expense" {
			in.Method = enums.PaymentMethodBankTransfer
			if len(args) > 0 {
				switch strings.ToLower(args[0]) {
				case "cash":
					if obligationID > 0 {
						return invalid, true
					}
					in.Method = enums.PaymentMethodCash
					args = args[1:]
				case "transfer", "bank_transfer":
					args = args[1:]
				}
			}
		}
		if kind == "payment" && len(args) > 1 && strings.EqualFold(args[0], "from") {
			args = args[1:]
		}
		in.Detail = strings.Join(args, " ")
		if (kind == "proof") != (in.Detail == "") || agents.SensitiveWhatsAppInput(in.Detail) ||
			(kind == "expense" && (digits.MatchString(in.Detail) || !sameCurrency(in.Detail, currency) || differentAmount.MatchString(in.Detail) || strings.ContainsAny(text, "\n\r;"))) {
			return invalid, true
		}
		return in, true
	}
	return transactionInput{}, false
}

func suggestedAction(q agents.WhatsAppQuestion, m whatsapp.Inbound, currency string) (transactionInput, bool) {
	in := transactionInput{Day: m.SentAt.UTC().Format(time.DateOnly)}
	invalid := transactionInput{Kind: "invalid"}
	switch q.Intent {
	case "transactions", "pending", "campaign_proof_help":
		return transactionInput{Kind: q.Intent}, true
	case "submit_proof":
		in.Kind = "proof"
	case "record_payment":
		in.Kind = "payment"
		in.Detail = strings.TrimSpace(q.Member)
	case "record_expense":
		in.Kind = "expense"
		in.Detail = strings.TrimSpace(q.Description)
	default:
		return transactionInput{}, false
	}
	if (in.Kind == "proof" || in.Kind == "payment") && campaignWord.MatchString(m.Text) {
		return transactionInput{Kind: "campaign_proof_help"}, true
	}
	// The provider cannot supply a different amount, invent a name or infer a date.
	text := strings.Join(strings.Fields(m.Text), " ")
	numbers := digits.FindAllString(text, -1)
	if len(numbers) != 1 || numbers[0] != q.Amount || q.Year != 0 || q.Month != 0 || q.Receipt != 0 ||
		otherDate.MatchString(text) || differentAmount.MatchString(text) || !sameCurrency(text, currency) ||
		strings.ContainsAny(m.Text, "\n\r;") ||
		(in.Kind != "proof" && !exactPhrase(text, in.Detail)) {
		return invalid, true
	}
	in.Amount = amount(q.Amount, currency)
	if in.Amount == 0 {
		return invalid, true
	}
	if in.Kind != "expense" {
		in.Method = enums.PaymentMethodBankTransfer
		if cashMention.MatchString(text) {
			in.Method = enums.PaymentMethodCash
		}
	}
	return in, true
}

func sameCurrency(text, currency string) bool {
	for _, marker := range currencyMarker.FindAllString(text, -1) {
		if strings.EqualFold(marker, currency) {
			continue
		}
		if (strings.EqualFold(currency, "NGN") || currency == "₦") && (marker == "₦" || strings.EqualFold(marker, "naira") || strings.EqualFold(marker, "NGN")) {
			continue
		}
		return false
	}
	return true
}

func exactPhrase(text, phrase string) bool {
	if phrase == "" || len(phrase) > len(text) || !strings.ContainsFunc(phrase, unicode.IsLetter) {
		return false
	}
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pN\pM])` + regexp.QuoteMeta(phrase) + `(?:$|[^\pL\pN\pM])`).MatchString(text)
}

func transactionHelp(ctx context.Context, m *agents.WhatsAppMember) string {
	a := m.Transactions
	lines := []string{"🧾 *Transactions*"}
	if a.Proof {
		lines = append(lines, "\n📎 *Submit your own proof*\nCaption a JPG, PNG or PDF up to 10 MB with *PROOF 4000*. Or send the command first, then attach the file. A family officer reviews it before any payment is recorded.",
			"\n📷 *SCAN* · Caption a JPG or PNG transfer receipt. Type the *READ* code to let FamilyFund read the amount and date, then check your preview before confirming.",
			"\n🔎 *PROOFS* · Your five latest submissions. Use *PROOF #42* to check one proof and any rejection reason.")
	}
	if a.Proof && m.CanViewCampaigns {
		lines = append(lines, "\n"+campaignProofHint)
	}
	if a.Eligible() && !a.Enabled() {
		lines = append(lines, "\n🔒 *Officer actions are off*\nChoose *Enable transactions* for this family in your signed-in profile.\n"+urls.To(ctx, "/settings/profile"))
	}
	if a.Enabled() {
		if a.Invite {
			lines = append(lines, "\n👥 *Invite family members*\nShare up to 20 contact cards together or type *INVITE* followed by numbers or emails separated by commas. Check the full numbers before confirming. The default role is Member.")
		}
		if a.Remind {
			lines = append(lines, "\n🔔 *Preview WhatsApp reminders*\n*REMIND 2026-03* for unpaid members or *REMIND Ada Okafor 2026-03* for one person. After *UNPAID*, try “Remind them”. Check the recipients and balances, then type the confirmation to queue each message.")
		}
		if a.Payment {
			lines = append(lines, "\n💳 *Record a payment*\n*PAYMENT 4000 Ada Okafor* or *PAYMENT 4000 2026-03-01 CASH Ada Okafor*. Check the payment allocation before confirming.")
		}
		if a.Expense {
			lines = append(lines, "\n🧾 *Record an expense*\n*EXPENSE 1500 Transport* or *EXPENSE 1500 2026-03-01 Transport*. Family approval rules apply.")
		}
		if a.Decide || a.Requests || a.ReviewProof {
			lines = append(lines, "\n📋 *PENDING* · Items to review")
			if a.ReviewProof {
				lines = append(lines, "*APPROVE PROOF 42* or *REJECT PROOF 42 Wrong amount*")
			}
			if a.Decide {
				lines = append(lines, "*APPROVE EXPENSE 7* or *REJECT EXPENSE 7 Missing invoice*")
			}
			if a.Requests {
				lines = append(lines, "*POST EXPENSE 7* · Record an approved expense as paid")
			}
		}
	}
	if len(lines) == 1 {
		return restricted
	}
	lines = append(lines, "\nUse whole amounts. The date defaults to today (UTC). Payments and proofs default to bank transfer. Add *CASH* after the amount or date for cash.",
		"\nReview the details, then use the exact confirmation shown within 10 minutes. *CANCEL* discards your latest draft. FamilyFund never moves money through this chat.")
	return strings.Join(lines, "\n")
}
