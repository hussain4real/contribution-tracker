package assistant

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/agents"
	"app/whatsapp"
)

const (
	reviewHint    = "📋 *Which item should I review?*\n\nAsk “What’s waiting for review?” Then include the type and number of one item, like “Show me payment proof #42” or “Please approve expense request #7.”"
	rejectionHint = "✏️ *What’s the reason?*\n\nInclude the item number and the reason in one message, like “Decline payment proof #42 because the amount doesn’t match.” The sender may see your reason."
)

var (
	reviewReference = regexp.MustCompile(`(?i)\b(proof(?: of payment)?|expense(?: request)?)(?:\s+(?:(?:number|no\.?|id)\s*)?#?|#)\s*([0-9]+)\b`)
	reviewSentence  = regexp.MustCompile(`(?i)^(?:approve|reject|post)\s+(?:(?:it|this|that|the|my|payment|campaign|contribution|an?)\b|(?:proof|expense)#|expense request\b|(?:proof|expense)\s+(?:number|no\.?|id)\b|(?:proof|expense)\s+#?[0-9]+(?:[.?!]| (?:please|because|due to|as paid)\b))`)
	privateReview   = regexp.MustCompile(`(?i)\b(?:expense requests?|pending (?:payment )?proofs?|review\b.*\b(?:expenses?|proofs?)|(?:approve|decline|reject|sign off|post)\b.*\b(?:expense|proof|it|this|that)|(?:log|record|add|spent|paid)\b.*\bexpenses?|(?:we|i) spent\s+\p{Sc}?[0-9]+)\b`)
	campaignReview  = regexp.MustCompile(`(?i)\b(?:review|pending|awaiting|approval|need to check)\b`)
	proofMention    = regexp.MustCompile(`(?i)\bproofs?\b`)
	personalProof   = regexp.MustCompile(`(?i)\bmy (?:payment |contribution |campaign )?proof\b`)
	inspectItem     = regexp.MustCompile(`(?i)\b(?:inspect|see|review|open|view|show|look|details|check|display|pending)\b`)
	reviewDecision  = regexp.MustCompile(`(?i)\b(approve|accept|authori[sz]e|sign[ -]off|give (?:my |the )?(?:approval|go[ -]ahead)|green[ -]?light|decline|reject|deny|turn down|post|mark)\b`)
	declineItem     = regexp.MustCompile(`(?i)^(?:decline|reject|deny|turn down)$`)
	postItem        = regexp.MustCompile(`(?i)^(?:post|mark\b)`)
	reviewPronoun   = regexp.MustCompile(`(?i)^(?:(?:on|to|for) )?(?:it|(?:this|that)(?: one| (?:payment )?proof| expense(?: request)?| request)?)(?: as paid)?(?:,? (?:please|now|for me|thanks))*$`)
	reviewConflict  = regexp.MustCompile(`(?i)\b(?:all|both|each|every|other|first|last|second|third|or|and|but|then|unless|only if|whether|without|also|another|bulk|others|confirm|undo|should|could I|can I|may I|do I|how to|how do|is it|was it|has it)\b|[;&\r\n]`)
	reasonSeparator = regexp.MustCompile(`(?i)\s+(?:because|due to|reason:?|since)\s+|(?:\s+-|:)\s+`)
)

// The classifier sees only the request. Bind a decision to the officer's typed reference
// or a single item we actually showed this officer, never an ID proposed by the model.
func (p *pendingReply) reviewQuestion(ctx context.Context, m *agents.WhatsAppMember, msg whatsapp.Inbound, topic lookupTopic) (agents.WhatsAppQuestion, bool, error) {
	text := strings.TrimSpace(strings.TrimRight(msg.Text, ".?!"))
	var none agents.WhatsAppQuestion
	hint := agents.WhatsAppQuestion{Intent: "review_help"}
	if personalProof.MatchString(text) || proofCommand.MatchString(text) {
		return none, false, nil
	}
	if campaignWord.MatchString(text) {
		if proofMention.MatchString(text) && (reviewDecision.MatchString(text) || campaignReview.MatchString(text)) {
			return agents.WhatsAppQuestion{Intent: "campaign_review"}, true, nil
		}
		return none, false, nil
	}
	request, reason := text, ""
	if sep := reasonSeparator.FindStringIndex(text); sep != nil {
		request, reason = strings.TrimSpace(text[:sep[0]]), strings.TrimSpace(text[sep[1]:])
	}
	verbs := reviewDecision.FindAllString(request, 2)
	match := reviewReference.FindStringSubmatchIndex(request)
	var resource string
	var id int64
	previous := agents.WhatsAppTopic{}
	if match != nil {
		if len(verbs) == 0 && !inspectItem.MatchString(request) && !strings.Contains(strings.ToLower(request), "expense request") {
			return none, false, nil
		}
		resource = strings.ToLower(strings.Fields(request[match[2]:match[3]])[0])
		if resource == "proof" && len(verbs) == 0 && !m.Transactions.ReviewProof && proofInquiry.MatchString(strings.ToLower(request)) {
			return none, false, nil
		}
		var err error
		id, err = strconv.ParseInt(request[match[4]:match[5]], 10, 64)
		if err != nil || id <= 0 {
			return hint, true, nil
		}
		request = request[:match[4]] + "[item]" + request[match[5]:]
	} else {
		if len(verbs) == 0 {
			return none, false, nil
		}
		_, object, _ := strings.Cut(request, verbs[0])
		if !reviewPronoun.MatchString(strings.TrimSpace(object)) {
			if reason != "" && declineItem.MatchString(verbs[0]) || topic.ReviewID > 0 && !digits.MatchString(request) {
				return hint, true, nil
			}
			return none, false, nil
		}
		if topic.ReviewID == 0 || topic.GrantID != m.Transactions.GrantID || (topic.Intent != "review_expense" && topic.Intent != "review_proof") {
			return hint, true, nil
		}
		resource, id = strings.TrimPrefix(topic.Intent, "review_"), topic.ReviewID
		previous.Intent = topic.Intent
	}
	if msg.Type != "text" && len(verbs) > 0 {
		return agents.WhatsAppQuestion{Intent: "typed_action"}, true, nil
	}
	if strings.ContainsAny(text, "[]@") || digits.MatchString(request) || len(verbs) > 1 ||
		(resource == "proof" && strings.Contains(strings.ToLower(request), "expense")) || (resource == "expense" && strings.Contains(strings.ToLower(request), "proof")) {
		return hint, true, nil
	}
	if agents.SensitiveWhatsAppInput(request) || agents.SensitiveWhatsAppInput(reason) {
		return agents.WhatsAppQuestion{Intent: "privacy"}, true, nil
	}
	if len(verbs) > 0 && (unclearAction.MatchString(request) || reviewConflict.MatchString(request)) {
		return hint, true, nil
	}
	decision := "review"
	if len(verbs) == 1 {
		switch {
		case declineItem.MatchString(verbs[0]):
			decision = "reject"
		case postItem.MatchString(verbs[0]):
			if resource != "expense" || strings.EqualFold(verbs[0], "mark") && !strings.Contains(strings.ToLower(request), " as paid") {
				return hint, true, nil
			}
			decision = "post"
		default:
			decision = "approve"
		}
	}
	if reason != "" {
		if decision != "reject" || utf8.RuneCountInString(reason) < 3 || utf8.RuneCountInString(reason) > 500 || unsafeNote.MatchString(reason) || reviewDecision.MatchString(reason) || reviewReference.MatchString(reason) || strings.ContainsAny(reason, "\n\r;") {
			return hint, true, nil
		}
		request += " because [reason]"
	}
	q, err := agents.InterpretWhatsApp(ctx, m, request, previous)
	if err != nil || q.Intent == "quota" || q.Intent == "unavailable" {
		return q, true, err
	}
	if q != (agents.WhatsAppQuestion{Intent: decision + "_" + resource}) {
		return hint, true, nil
	}
	p.ReviewID, p.ReviewGrantID = id, m.Transactions.GrantID
	q.Description = reason
	return q, true, nil
}

func (p *pendingReply) officerReview(ctx context.Context, m *agents.WhatsAppMember, msg whatsapp.Inbound) (agents.WhatsAppAnswer, error) {
	in := transactionInput{Kind: p.Question.Intent, Record: p.ReviewID, Detail: p.Question.Description}
	read := in.Kind == "review_expense" || in.Kind == "review_proof"
	if !read && msg.Type != "text" {
		return agents.WhatsAppAnswer{Text: typedAction}, nil
	}
	if in.Record == 0 || p.ReviewGrantID != m.Transactions.GrantID {
		return agents.WhatsAppAnswer{Text: reviewHint}, nil
	}
	if read {
		item, err := prepare(ctx, m, in)
		if err != nil {
			body, err := actionFailure(err)
			return agents.WhatsAppAnswer{Text: body}, err
		}
		return agents.WhatsAppAnswer{Text: item.Body, FollowUp: in.Kind}, nil
	}
	if strings.HasPrefix(in.Kind, "reject_") && in.Detail == "" {
		return agents.WhatsAppAnswer{Text: rejectionHint}, nil
	}
	body, err := p.transaction(ctx, m, msg, in)
	return agents.WhatsAppAnswer{Text: body}, err
}
