package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/agents"
	"app/enums"
	"app/models"
	"app/policies"
)

var (
	proofCommand = regexp.MustCompile("(?i)^/?(?:proof +#|proofs? +status +#?|status +(?:of +)?(?:my +)?proof +#?)([0-9]+)$")
	proofInquiry = regexp.MustCompile("(?i)^(?:why was|was|has|show|check|track|what is the status of|what’s the status of|what's the status of) (?:my )?(?:payment |contribution )?proof #?([0-9]+)(?: (?:been )?(?:rejected|approved|reviewed))?$")
	privateProof = regexp.MustCompile("(?i)^/?proof(?:s? +status|s\\b| +#)|\\bmy (?:payment |contribution )?proofs?\\b|\\bproof\\s+#?[0-9]")
	unsafeNote   = regexp.MustCompile("(?i)https?[:/]|www\\.|@|[[:alnum:]]\\.[[:alpha:]]{2,}|(?:[0-9][ .-]?){6,}|\\b(?:confirm|unlink|link|read sc-|tx-|sc-|passw[0o]rd|card number|account number)\\b")
)

const proofHint = "📎 *Which proof?*\n\nAsk “Show my proofs”, then “Has my proof #42 been reviewed?” with the number shown."

func (p *pendingReply) proofQuestion(text string, topic lookupTopic) (agents.WhatsAppQuestion, bool) {
	q := agents.WhatsAppQuestion{Intent: "proofs"}
	text = strings.TrimPrefix(text, "/")
	for _, scope := range []string{"campaign", "contribution"} {
		if strings.Contains(text, scope+" proof") {
			p.ProofScope = scope
			text = strings.Replace(text, scope+" proof", "proof", 1)
			break
		}
	}
	match := proofCommand.FindStringSubmatch(text)
	if match == nil {
		match = proofInquiry.FindStringSubmatch(text)
	}
	if match != nil {
		id, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil || id < 1 {
			q.Intent = "which_proof"
		} else {
			p.ProofID = id
		}
		return q, true
	}
	switch text {
	case "proofs", "my proofs", "my payment proofs", "proof status", "proofs status", "show my proofs", "show me my proofs", "show my payment proofs", "track my proofs":
	case "my proof", "my latest proof", "what is the status of my proof", "what's the status of my proof", "what’s the status of my proof", "was my proof approved", "has my proof been approved", "has my proof been reviewed", "check my proof", "track my proof", "was my payment proof approved":
		q.Intent = "latest_proof"
	case "why was my proof rejected", "why was my payment proof rejected", "why did they reject my proof", "why was my proof declined":
		q.Intent = "rejected_proof"
	case "why was it rejected", "why was that rejected", "was it approved", "what about that proof", "has it been reviewed":
		if topic.Intent != "proofs" || topic.ProofID == 0 {
			q.Intent = "which_proof"
		} else {
			p.ProofID = topic.ProofID
		}
	default:
		if agents.WhatsAppProse(text) {
			return agents.WhatsAppQuestion{}, false
		}
		if p.ProofScope == "campaign" {
			q.Intent = "campaign_proof_help"
			return q, true
		}
		if !privateProof.MatchString(text) {
			return agents.WhatsAppQuestion{}, false
		}
		q.Intent = "which_proof"
	}
	return q, true
}

func (p pendingReply) personalProofs(m *agents.WhatsAppMember) *model.Builder[models.PaymentProof] {
	query := model.Query[models.PaymentProof]().WhereEq("family_id", m.FamilyID).
		WhereEq("family_membership_id", m.ID).WhereEq("submitted_by", m.UserID).WhereEq("ready", true).
		WhereIn("status", []string{"pending", "approved", "rejected"}).OrderByDesc("created_at").OrderByDesc("id")
	contributions := func(q *model.Builder[models.PaymentProof]) *model.Builder[models.PaymentProof] {
		return q.WhereEq("target_type", "contribution").WhereNull("campaign_obligation_id")
	}
	if !m.CanViewCampaigns || p.ProofScope == "contribution" {
		return contributions(query)
	}
	query = query.With("campaign_obligation.campaign")
	campaigns := func(q *model.Builder[models.PaymentProof]) *model.Builder[models.PaymentProof] {
		return q.WhereEq("target_type", "campaign_obligation").WhereIn("campaign_obligation_id", m.CampaignPayer.OwnedInstallmentIDs())
	}
	if p.ProofScope == "campaign" {
		return campaigns(query)
	}
	return query.WhereGroup(func(q *model.Builder[models.PaymentProof]) *model.Builder[models.PaymentProof] {
		return contributions(q).OrWhereGroup(campaigns)
	})
}

func (p *pendingReply) proofStatus(ctx context.Context, m *agents.WhatsAppMember) (agents.WhatsAppAnswer, error) {
	reply := func(body string) agents.WhatsAppAnswer { return agents.WhatsAppAnswer{Text: body} }
	if !m.Transactions.Proof || (p.ProofScope == "campaign" && !m.CanViewCampaigns) {
		return reply(restricted), nil
	}
	if p.Question.Intent == "which_proof" {
		return agents.WhatsAppAnswer{Text: proofHint, Spoken: "Which proof do you mean? You can ask me to show your proofs first."}, nil
	}
	// Reviewers have a separate inbox. Their own status lookup is never widened by that role.
	query := p.personalProofs(m)
	list := p.Question.Intent == "proofs" && p.ProofID == 0
	if p.ProofID > 0 {
		query = query.WhereEq("id", p.ProofID)
	}
	if p.Question.Intent == "rejected_proof" {
		query = query.WhereEq("status", enums.PaymentProofStatusRejected)
	}
	limit := 1
	if list {
		limit = 5
	}
	proofs, err := query.Limit(limit).Get(ctx)
	if err != nil {
		return agents.WhatsAppAnswer{}, err
	}
	if len(proofs) == 0 {
		if p.ProofID > 0 {
			return reply("📎 *Proof unavailable*\n\nI couldn’t find that number among your submitted proofs in this family. Try “Show my proofs” to check the list."), nil
		}
		if p.ProofScope == "campaign" {
			if p.Question.Intent == "rejected_proof" {
				return reply("📎 I found no rejected campaign proofs. Try “Show my campaign proofs” for current statuses."), nil
			}
			return reply("📎 *No campaign proofs yet*\n\n" + campaignProofHint), nil
		}
		if p.Question.Intent == "rejected_proof" {
			return reply("📎 I found no rejected payment proofs in this family. Try “Show my proofs” for current statuses."), nil
		}
		return reply("📎 *No payment proofs yet*\n\nSend your own receipt with the caption *SCAN* for a photo preview or *PROOF 4000* with your amount to start a draft."), nil
	}
	link, err := urls.Route(ctx, "payment-proofs.index", m.Family.Slug)
	if err != nil {
		return agents.WhatsAppAnswer{}, err
	}
	lines := []string{"📎 *Your payment proofs*"}
	for i := range proofs {
		proof := &proofs[i]
		allowed, err := auth.Allows(ctx, m.User, policies.ViewPaymentProof(proof))
		if err != nil {
			return agents.WhatsAppAnswer{}, err
		}
		if !allowed {
			return reply(restricted), nil
		}
		icon := map[enums.PaymentProofStatus]string{enums.PaymentProofStatusPending: "⏳", enums.PaymentProofStatusApproved: "✅", enums.PaymentProofStatusRejected: "❌"}[proof.Status]
		label := "Contribution"
		if proof.CampaignObligationID != nil {
			ob := proof.CampaignObligation
			if ob == nil || ob.FamilyID != m.FamilyID || ob.Campaign == nil || ob.Campaign.FamilyID != m.FamilyID {
				return reply(restricted), nil
			}
			label = installmentLabel(ob.Campaign.Name, ob.ID, ob.InstallmentNumber, ob.HouseholdID != nil)
		}
		lines = append(lines, fmt.Sprintf("%s *Proof #%d* · %s\n%s\n%s · %s", icon, proof.ID, proof.Status.Label(), label, m.Money(proof.Amount), proof.PaidAt.Format("2 Jan 2006")))
	}
	if list {
		lines = append(lines, fmt.Sprintf("Showing up to five recent submissions. Ask “Has my proof #%d been reviewed?” or use the number of another proof.", proofs[0].ID))
	} else {
		switch proofs[0].Status {
		case enums.PaymentProofStatusPending:
			lines = append(lines, "Awaiting officer review. This submission hasn’t changed your balance.")
		case enums.PaymentProofStatusApproved:
			lines = append(lines, "An officer approved your proof. Ask “When did I last pay?” or use *PAYMENTS* to see your recorded payments.")
		case enums.PaymentProofStatusRejected:
			lines = append(lines, rejectionNote(proofs[0].RejectionReason), "No payment was recorded from this proof. Check the details before submitting a corrected receipt.")
		}
	}
	if len(proofs) == 1 {
		p.ProofID = proofs[0].ID
	}
	return agents.WhatsAppAnswer{Text: strings.Join(lines, "\n\n") + "\n\n🔗 *Payment Proofs*\n" + link, FollowUp: "proofs"}, nil
}

func rejectionNote(reason *string) string {
	if reason != nil {
		note := agents.WhatsAppLabel(*reason)
		if note != "" && utf8.RuneCountInString(note) <= 300 && !agents.SensitiveWhatsAppInput(note) && !unsafeNote.MatchString(note) {
			return "💬 *Officer’s reason* · “" + note + "”"
		}
	}
	return "🔒 Check the review details in FamilyFund or ask a family officer for help."
}
