package assistant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/agents"
	"app/audit"
	"app/enums"
	"app/finance"
	"app/models"
	"app/services"
	"app/whatsapp"
)

var (
	invitationMention = regexp.MustCompile(`(?i)\b(?:invite|inviting|invitations?)\b`)
	invitePrefix      = regexp.MustCompile(`(?i)^/?(?:(?:please|can you|could you|i want to|help me) )?(?:invite|send (?:an? )?invit(?:e|ation) to) +`)
	inviteRole        = regexp.MustCompile(`(?i) as (?:an? )?(member|admin|administrator|financial[ _-]secretary)$`)
	inviteName        = regexp.MustCompile(`^[\pL\pM'’ .-]{1,80}$`)
	roleOrGroup       = regexp.MustCompile(`(?i)\b(?:as|admin|administrator|secretary|and|or|except|not|everyone|all)\b`)
)

type inviteRequest struct {
	Contact string
	Role    enums.Role
}

func invitationCommand(msg whatsapp.Inbound) transactionInput {
	help := transactionInput{Kind: "invite_help"}
	req := inviteRequest{Role: enums.RoleMember}
	if msg.Type == "contacts" {
		card := msg.Contact
		if card == nil || len(card.Phones)+len(card.Emails) != 1 {
			return help
		}
		if len(card.Phones) == 1 {
			req.Contact = finance.InvitationPhone(card.Phones[0])
		} else if strings.Contains(card.Emails[0], "@") {
			req.Contact = strings.TrimSpace(card.Emails[0])
		}
	} else {
		if strings.ContainsAny(msg.Text, "\r\n;") || confirmationMention.MatchString(msg.Text) {
			return help
		}
		text := strings.Join(strings.Fields(msg.Text), " ")
		if !invitePrefix.MatchString(text) {
			return help
		}
		text = strings.TrimSuffix(invitePrefix.ReplaceAllString(text, ""), "?")
		if role := inviteRole.FindStringSubmatch(text); role != nil {
			switch strings.ToLower(role[1]) {
			case "admin", "administrator":
				req.Role = enums.RoleAdmin
			case "member":
				req.Role = enums.RoleMember
			default:
				req.Role = enums.RoleFinancialSecretary
			}
			text = strings.TrimSuffix(text, role[0])
		}
		// Only a literal address or international number can be the destination.
		var name string
		if strings.Contains(text, "@") {
			at := strings.LastIndexByte(text, ' ') + 1
			name, req.Contact = text[:at], text[at:]
			if !strings.Contains(req.Contact, "@") || strings.Contains(strings.ToLower(name), "whatsapp") {
				return help
			}
		} else if start := strings.IndexAny(text, "+0123456789"); start >= 0 {
			name = text[:start]
			if strings.Contains(strings.ToLower(name), "email") {
				return help
			}
			req.Contact = finance.InvitationPhone(text[start:])
		}
		if name != "" && (!inviteName.MatchString(name) || roleOrGroup.MatchString(name) || !strings.HasSuffix(name, " ")) {
			return help
		}
	}
	if req.Contact == "" || len(req.Contact) > 255 || strings.ContainsRune(req.Contact, 96) ||
		strings.ContainsFunc(req.Contact, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) {
		return help
	}
	req.Contact = strings.ToLower(req.Contact)
	return transactionInput{Kind: "invite", Invitation: req}
}

func invitationHelp(ctx context.Context, m *agents.WhatsAppMember) string {
	if !m.Transactions.Invite {
		return restricted
	}
	if !m.Transactions.Enabled() {
		return "🔒 *Invitations are off*\n\nChoose *Enable transactions* for this family in your profile, then send *INVITE*.\n" + urls.To(ctx, "/settings/profile")
	}
	help := "👥 *Invite a family member*\n\nShare one contact with a single number or email, or type one destination. Include the country code for WhatsApp.\n\n• *INVITE +2348012345678*\n• *INVITE ada@example.com*\n\nThe role defaults to *Member*. You can assign a contribution tier later."
	if m.Transactions.InviteOfficers {
		help += " To choose a different role, add *as admin* or *as financial secretary*."
	}
	return help + "\n\nCheck the family, contact and role before confirming. Nothing has been sent."
}

func (i inviteRequest) input(m *agents.WhatsAppMember) finance.CreateInvitationInput {
	in := finance.CreateInvitationInput{Family: m.Family, InvitedBy: m.User, Role: i.Role}
	if strings.Contains(i.Contact, "@") {
		in.DeliveryMethod, in.Email = enums.InvitationDeliveryMethodEmail, &i.Contact
	} else {
		in.DeliveryMethod, in.WhatsappPhone = enums.InvitationDeliveryMethodWhatsApp, &i.Contact
	}
	return in
}

func (i inviteRequest) allowance(ctx context.Context, m *agents.WhatsAppMember, replies int) error {
	if !strings.Contains(i.Contact, "@") {
		replies++
	}
	return checkWhatsAppAllowance(ctx, m.Family, replies, "⏸️ *WhatsApp limit*\n\nThere aren’t enough messages left for this invitation and its confirmation. Nothing was sent.")
}

func invitationError(err error) error {
	if errors.Is(err, finance.ErrCannotInvite) {
		return refusal(restricted)
	}
	if invalid, ok := errors.AsType[*finance.InvitationError](err); ok {
		return refusal("✋ *Invitation not sent*\n\n" + invalid.Message)
	}
	return err
}

func (i inviteRequest) preview(ctx context.Context, m *agents.WhatsAppMember) (review, error) {
	if !m.Transactions.Invite || !m.Transactions.Enabled() || !m.CanInvite(i.Role) {
		return review{}, refusal(restricted)
	}
	in, err := finance.CheckInvitation(ctx, i.input(m))
	if err != nil {
		return review{}, invitationError(err)
	}
	if in.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp && services.From(ctx).WhatsApp.Config().Invitation.Name == "" {
		return review{}, refusal("📧 *WhatsApp invitations unavailable*\n\nTry *INVITE* with an email address instead. Nothing was sent.")
	}
	body := fmt.Sprintf("👥 *Review invitation*\n\n%s · ```%s```\nRole · *%s*\nContribution tier · Assign later\n\nThe invitation is valid for seven days.", in.DeliveryMethod.Label(), i.Contact, i.Role.Label())
	if i.Role != enums.RoleMember {
		body += "\n⚠️ This role grants officer permissions."
	}
	return review{Body: body, Version: m.Family.Name}, nil
}

type pendingInvitation struct {
	ID         int64
	Request    inviteRequest
	FamilyName string
	Expires    time.Time
}

func (i inviteRequest) create(ctx context.Context, m *agents.WhatsAppMember, guard *transactionGuard) (string, error) {
	if err := i.allowance(ctx, m, 1); err != nil {
		return "", err
	}
	inv, err := finance.CreateInvitation(ctx, i.input(m))
	if err != nil {
		return "", invitationError(err)
	}
	guard.Invitation = &pendingInvitation{ID: inv.ID, Request: i, FamilyName: m.Family.Name, Expires: date.Now(ctx).UTC().Add(draftTTL)}
	_, err = audit.Record(ctx, audit.Entry{
		FamilyID: &m.FamilyID, ActorID: &m.UserID, AuditableType: audit.MorphFamilyMembership, AuditableID: m.ID,
		Action: "whatsapp.invitation_created", Metadata: map[string]any{"invitation_id": inv.ID, "role": inv.Role, "channel": inv.DeliveryMethod},
	})
	return "📨 *Invitation created*\n\nI couldn’t confirm delivery. Check Family Invitations before trying again.\n" + urls.To(ctx, "/f/"+m.Family.Slug+"/family/invitations"), err
}

func (p *pendingReply) deliverInvitation(ctx context.Context, m *agents.WhatsAppMember, messageID string) (string, error) {
	pending := p.Guard.Invitation
	if !m.Transactions.Enabled() || !m.Transactions.Invite || !m.CanInvite(pending.Request.Role) {
		return "", nil
	}
	now := date.Now(ctx).UTC()
	inv, err := model.Query[models.FamilyInvitation]().WhereEq("id", pending.ID).WhereEq("family_id", m.FamilyID).
		WhereEq("invited_by", m.UserID).WhereNull("accepted_at").WhereGt("expires_at", now).First(ctx)
	if db.IsNotFound(err) {
		return "⌛ *Invitation no longer pending*\n\nCheck Family Invitations before trying again.", nil
	}
	if err != nil {
		return "", err
	}
	if !pending.Expires.After(now) || m.Family.Name != pending.FamilyName || inv.Contact() != pending.Request.Contact ||
		inv.Role != pending.Request.Role || inv.DeliveryMethod != pending.Request.input(m).DeliveryMethod {
		return p.Notice, nil
	}
	if err := pending.Request.allowance(ctx, m, 1); err != nil {
		if _, ok := errors.AsType[refusal](err); ok {
			return p.Notice, nil
		}
		return "", err
	}
	// Commit the claim before contacting the provider. A timeout can also mean acceptance.
	claimed := false
	err = db.Transaction(ctx, func(ctx context.Context) error {
		row, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", messageID).LockForUpdate().First(ctx)
		if err != nil || row.PendingReply == nil {
			return err
		}
		saved, err := crypt.Decrypt[pendingReply](ctx, *row.PendingReply)
		if err != nil || saved.Guard == nil || saved.Guard.Invitation == nil || saved.Guard.Invitation.ID != pending.ID {
			return err
		}
		p.Guard.Invitation = nil
		claimed = true
		return p.save(ctx, messageID)
	})
	if err != nil || !claimed {
		return "", err
	}
	if err := finance.DeliverInvitation(ctx, m.Family, &inv, services.From(ctx).WhatsApp); err != nil {
		return p.Notice, nil
	}
	p.Notice = fmt.Sprintf("✅ *Invitation sent* via %s\n\nRole · *%s*\nThey have seven days to join. Track acceptance in Family Invitations.\n%s", inv.DeliveryMethod.Label(), inv.Role.Label(), urls.To(ctx, "/f/"+m.Family.Slug+"/family/invitations"))
	return p.Notice, p.save(ctx, messageID)
}
