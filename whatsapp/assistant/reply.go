package assistant

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/agents"
	"app/finance"
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

// Commit the routing decision alongside any state change. A retry must never
// consume another code attempt, switch families again or repeat a handoff.
type pendingReply struct {
	ProofScope                                            string
	UserID, LinkID, FamilyID, MembershipID                int64
	VerifiedAt                                            time.Time
	Notice                                                string
	Question                                              *agents.WhatsAppQuestion
	Guard                                                 *transactionGuard
	SpeechID, SubjectID, ProofID, ObligationID, AttemptID int64
	ReviewID, ReviewGrantID                               int64
	CampaignPage                                          int
	Receipts                                              []int64
	VoiceDraft                                            *transactionInput
	Invitation                                            *inviteRequest
}

func (t *turn) saveReply(ctx context.Context) error {
	reply := pendingReply{UserID: t.link.UserID, LinkID: t.link.ID, VerifiedAt: t.link.VerifiedAt, Notice: t.reply, SpeechID: t.speechID}
	if t.member != nil {
		reply.FamilyID, reply.MembershipID = t.member.FamilyID, t.member.ID
	}
	return reply.save(ctx, t.message.ID)
}

func (p pendingReply) save(ctx context.Context, messageID string) error {
	encrypted, err := crypt.Encrypt(ctx, p)
	if err != nil {
		return err
	}
	_, err = db.Table("whatsapp_messages").WhereEq("wa_message_id", messageID).
		Update(ctx, db.Values{"pending_assistant_reply": encrypted})
	return err
}

func deliver(ctx context.Context, message whatsapp.Inbound) error {
	if message.Type == "audio" {
		ctx = agents.WithWhatsAppVoiceNote(ctx, message.ID)
	}
	var spoken *spokenReply
	acquired, err := cache.Lock("wa-assistant-reply:"+message.ID, 90*time.Second).Run(ctx, func(ctx context.Context) error {
		row, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", message.ID).
			WhereNotNull("pending_assistant_reply").First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		reply, err := crypt.Decrypt[pendingReply](ctx, *row.PendingReply)
		if err != nil {
			return err
		}
		spoken, err = reply.send(ctx, message)
		if err != nil {
			return err
		}
		_, err = db.Table("whatsapp_messages").WhereEq("id", row.ID).Update(ctx, db.Values{"pending_assistant_reply": nil})
		return err
	})
	if err == nil && !acquired {
		return errors.New("WhatsApp private reply already in progress")
	}
	// Speech is optional. Clear the pending text first so an audio failure never repeats it.
	if err == nil && spoken != nil && message.Type == "audio" {
		logSpeechSkip(ctx, message, spoken.send(ctx, message))
	}
	return err
}

func (p *pendingReply) send(ctx context.Context, message whatsapp.Inbound) (*spokenReply, error) {
	client := services.From(ctx).WhatsApp
	cfg := client.Config()
	if cfg.AppSecret == "" || cfg.AccessToken == "" || cfg.PhoneNumberID == "" {
		return &spokenReply{skipped: "configuration_unavailable"}, nil
	}
	if !message.SentAt.After(date.Now(ctx).Add(-24 * time.Hour)) {
		return &spokenReply{skipped: "window_closed"}, nil
	}
	var spoken *spokenReply
	var answer agents.WhatsAppAnswer
	body := p.Notice
	var familyID *int64
	if p.MembershipID == 0 {
		user, err := verifiedOwner(ctx, message.From)
		if err != nil || user == nil || user.ID != p.UserID || !p.VerifiedAt.Equal(*user.WhatsappVerifiedAt) {
			return &spokenReply{skipped: "access_changed"}, err
		}
	} else {
		member, reason, err := p.checkMember(ctx, message.From)
		if err != nil || member == nil {
			return &spokenReply{skipped: reason}, err
		}
		if body == "" {
			answer, err = p.answer(ctx, member, message)
			body = answer.Text
			if err != nil || body == "" {
				return &spokenReply{skipped: "no_authorized_answer"}, err
			}
			// The link, permissions or branch assignments can change during classification and lookup.
			fresh, reason, err := p.checkMember(ctx, message.From)
			if err != nil || fresh == nil {
				return &spokenReply{skipped: reason}, err
			}
			if !member.SameAccess(fresh) {
				return &spokenReply{skipped: "access_changed"}, nil
			}
			member = fresh
			if message.Type == "audio" && p.SpeechID > 0 && answer.Spoken != "" {
				spoken = &spokenReply{pending: p, member: member, summary: answer.Spoken}
			}
		}
		if p.Guard != nil {
			ok, err := p.Guard.valid(ctx, member, p.LinkID)
			if err != nil || !ok {
				return &spokenReply{skipped: "action_unavailable"}, err
			}
		}
		if p.Guard != nil && p.Guard.Invitation != nil {
			body, err = p.deliverInvitation(ctx, member, message.ID)
			if err != nil || body == "" {
				return &spokenReply{skipped: "action_unavailable"}, err
			}
		}
		familyID = &member.FamilyID
		body = "🏠 *" + agents.WhatsAppLabel(member.Family.Name) + "*\n\n" + body
	}
	if !message.SentAt.After(date.Now(ctx).Add(-24 * time.Hour)) {
		return &spokenReply{skipped: "window_closed"}, nil
	}
	if result := client.SendPrivateText(ctx, message.From, body, familyID); !result.Success {
		return nil, errors.New("WhatsApp private reply failed")
	}
	p.rememberLookup(ctx, answer, message.SentAt)
	if message.Type == "audio" && spoken == nil {
		return &spokenReply{skipped: p.textOnlyReason(ctx, message)}, nil
	}
	return spoken, nil
}

func (p *pendingReply) answer(ctx context.Context, member *agents.WhatsAppMember, message whatsapp.Inbound) (agents.WhatsAppAnswer, error) {
	transaction := func(action transactionInput) (agents.WhatsAppAnswer, error) {
		text, err := p.transaction(ctx, member, message, action)
		return agents.WhatsAppAnswer{Text: text}, err
	}
	if action, ok := transactionCommand(message, member.Family.Currency, finance.InvitationCountry(member.Family, member.User)); ok {
		return transaction(action)
	}
	if p.Question == nil && p.VoiceDraft == nil {
		if message.Type == "audio" {
			if err := p.interpretVoice(ctx, member, message); err != nil {
				return agents.WhatsAppAnswer{}, err
			}
		} else {
			question, err := p.interpret(ctx, member, message)
			if err != nil {
				return agents.WhatsAppAnswer{}, err
			}
			p.Question = &question
		}
		// Retries repeat only the authorized lookup, never transcription or classification.
		if err := p.save(ctx, message.ID); err != nil {
			return agents.WhatsAppAnswer{}, err
		}
	}
	if p.Notice != "" {
		return agents.WhatsAppAnswer{Text: p.Notice}, nil
	}
	if p.VoiceDraft != nil {
		return transaction(*p.VoiceDraft)
	}
	if p.Question == nil {
		return agents.WhatsAppAnswer{}, nil
	}
	if action, ok := suggestedAction(*p.Question, message, member.Family.Currency); ok {
		return transaction(action)
	}
	if p.Question.Intent == "remind" || p.Question.Intent == "remind_all" || p.Question.Intent == "remind_scope" || p.Question.Intent == "remind_period" {
		return p.reminderAnswer(ctx, member, message)
	}
	switch p.Question.Intent {
	case "typed_action":
		return agents.WhatsAppAnswer{Text: typedAction}, nil
	case "review_help":
		return agents.WhatsAppAnswer{Text: reviewHint}, nil
	case "review_proof", "review_expense", "approve_proof", "reject_proof", "approve_expense", "reject_expense", "post_expense":
		return p.officerReview(ctx, member, message)
	case "invite":
		if message.Type != "text" {
			return agents.WhatsAppAnswer{Text: typeInvitation}, nil
		}
		if p.Invitation != nil {
			return transaction(transactionInput{Kind: "invite", Invitation: *p.Invitation})
		}
		reply := agents.WhatsAppAnswer{Text: invitationHelp(ctx, member, 0)}
		if member.Transactions.Enabled() && member.Transactions.Invite {
			reply.Text = "👥 *Who would you like to invite?*\n\nReply with their number or email, or share up to 20 contact cards. The default role is *Member*. I’ll show a preview before sending."
			if member.Transactions.InviteOfficers {
				reply.Text += " For a different role, include “as admin” or “as financial secretary” after the number or email."
			}
			reply.FollowUp = "invite_contact"
		}
		return reply, nil
	case "invite_help":
		return agents.WhatsAppAnswer{Text: invitationHelp(ctx, member, 0)}, nil
	case "online_status", "latest_online", "which_status":
		return p.onlineStatus(ctx, member)
	case "campaigns":
		return p.campaignBalance(ctx, member)
	case "which_payment":
		return agents.WhatsAppAnswer{Text: payHint, Spoken: "What would you like to pay? You can tell me the month or ask about your campaigns."}, nil
	case "proofs", "latest_proof", "rejected_proof", "which_proof":
		return p.proofStatus(ctx, member)
	}
	if p.Question.Intent == "choose_receipt" || p.Question.Intent == "missing_receipt" {
		return p.receiptAnswer(), nil
	}
	return p.Question.Answer(ctx, member, message.Type == "audio", p.SubjectID)
}

func (p pendingReply) currentMember(ctx context.Context, from string) (*agents.WhatsAppMember, error) {
	member, _, err := p.checkMember(ctx, from)
	return member, err
}

func (p pendingReply) checkMember(ctx context.Context, from string) (*agents.WhatsAppMember, string, error) {
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", p.LinkID).
		WhereEq("family_id", p.FamilyID).WhereNotNull("linked_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, "link_unavailable", nil
	}
	if err != nil {
		return nil, "access_check_failed", err
	}
	user, err := verifiedOwner(ctx, from)
	if err != nil || !matches(&link, user) || !p.VerifiedAt.Equal(link.VerifiedAt) {
		return nil, "access_changed", err
	}
	member, err := access(ctx, user, link.FamilyID)
	if err != nil || member == nil || member.ID != p.MembershipID {
		return nil, "access_changed", err
	}
	quota, err := plans.WhatsAppQuotaError(ctx, member.Family)
	if err != nil || quota != nil {
		return nil, "whatsapp_quota", err
	}
	return member, "", nil
}
