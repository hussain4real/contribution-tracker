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
	invitePrefix      = regexp.MustCompile(`(?i)^/?(?:(?:please|can you|could you|i want to|help me) )?(?:invite|send (?:an? )?invit(?:e|ation) to)[ \t\n]+`)
	inviteRole        = regexp.MustCompile(`(?i) as (?:an? )?(member|admin|administrator|financial[ _-]secretary)$`)
	inviteSeparator   = regexp.MustCompile(`(?i)[,;][ \t]*\n?|\n|[ \t]+and[ \t]+`)
	inviteName        = regexp.MustCompile(`^[\pL\pM'’ .-]{1,80}$`)
	roleOrGroup       = regexp.MustCompile(`(?i)\b(?:as|admin|administrator|secretary|and|or|except|not|everyone|all)\b`)
)

type inviteRequest struct {
	Contact        string
	Contacts       []string
	Role           enums.Role
	InvalidContact int
}

func invitationCommand(msg whatsapp.Inbound, country string) transactionInput {
	help := transactionInput{Kind: "invite_help"}
	req := inviteRequest{Role: enums.RoleMember}
	var contacts []string
	if msg.Type == "contacts" {
		if len(msg.Contacts) > finance.MaxInvitationBatch {
			return help
		}
		for _, card := range msg.Contacts {
			contact := ""
			if len(card.Phones)+len(card.Emails) == 1 {
				if len(card.Phones) == 1 {
					phone := card.Phones[0]
					contact = finance.SharedInvitationPhone(phone.Phone, phone.ID, country)
				} else if strings.Contains(card.Emails[0], "@") {
					contact = strings.TrimSpace(card.Emails[0])
				}
			}
			contacts = append(contacts, contact)
		}
	} else {
		if confirmationMention.MatchString(msg.Text) {
			return help
		}
		text := strings.TrimSpace(strings.ReplaceAll(msg.Text, "\r\n", "\n"))
		if !invitePrefix.MatchString(text) {
			return help
		}
		text = strings.TrimRight(invitePrefix.ReplaceAllString(text, ""), "?.!")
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
		parts := strings.Split(inviteSeparator.ReplaceAllString(text, ","), ",")
		if len(parts) > finance.MaxInvitationBatch {
			return help
		}
		for _, part := range parts {
			contacts = append(contacts, typedInvitationContact(strings.TrimSpace(part), country))
		}
	}
	if len(contacts) == 0 {
		return help
	}
	for index, contact := range contacts {
		if contact == "" || len(contact) > 255 || strings.ContainsRune(contact, 96) ||
			strings.ContainsFunc(contact, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) {
			help.Invitation.InvalidContact = index + 1
			return help
		}
		contacts[index] = strings.ToLower(contact)
	}
	if len(contacts) == 1 {
		req.Contact = contacts[0]
	} else {
		req.Contacts = contacts
	}
	return transactionInput{Kind: "invite", Invitation: req}
}

func typedInvitationContact(text, country string) string {
	var name, contact string
	if strings.Contains(text, "@") {
		at := strings.LastIndexByte(text, ' ') + 1
		name, contact = text[:at], text[at:]
		if !strings.Contains(contact, "@") || strings.Contains(strings.ToLower(name), "whatsapp") {
			return ""
		}
	} else if start := strings.IndexAny(text, "+0123456789("); start >= 0 {
		name = text[:start]
		if strings.Contains(strings.ToLower(name), "email") {
			return ""
		}
		contact = finance.LocalInvitationPhone(text[start:], country)
	}
	if name != "" && (!inviteName.MatchString(name) || roleOrGroup.MatchString(name) || unclearAction.MatchString(name) || !strings.HasSuffix(name, " ")) {
		return ""
	}
	return contact
}

func invitationHelp(ctx context.Context, m *agents.WhatsAppMember, invalid int) string {
	if !m.Transactions.Invite {
		return restricted
	}
	if !m.Transactions.Enabled() {
		return "🔒 *Invitations are off*\n\nChoose *Enable transactions* for this family in your profile, then ask me to invite someone.\n" + urls.To(ctx, "/settings/profile")
	}
	help := "👥 *Invite family members*\n\nShare up to 20 contacts together, each with a single number or email. You can also ask “Please invite +2348012345678 and ada@example.com”.\n\nCheck each suggested country code. Use + and the country code for a different country. The default role is *Member*. Assign tiers later."
	if invalid > 0 {
		help = fmt.Sprintf("✏️ *Check contact %d*\nUse one clear number with its country code or an email address for this person, then resend the list.\n\n", invalid) + help
	}
	if m.Transactions.InviteOfficers {
		help += " To change the role for everyone in the list, add *as admin* or *as financial secretary*."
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
	contacts := i.Contacts
	if len(contacts) == 0 {
		contacts = []string{i.Contact}
	}
	for _, c := range contacts {
		if !strings.Contains(c, "@") {
			replies++
		}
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

func (i inviteRequest) batchReview(cards []whatsapp.Contact, nameLimit int) string {
	var body strings.Builder
	fmt.Fprintf(&body, "👥 *Review %d invitations*\n\n", len(i.Contacts))
	for j, c := range i.Contacts {
		label := "WhatsApp"
		if strings.Contains(c, "@") {
			label = "Email"
		}
		if len(cards) == len(i.Contacts) && nameLimit > 0 {
			name := agents.WhatsAppLabel(cards[j].DisplayName)
			if name != "" && !confirmationMention.MatchString(name) {
				if runes := []rune(name); len(runes) > nameLimit {
					name = string(runes[:nameLimit-1]) + "…"
				}
				fmt.Fprintf(&body, "%d. %s · *%s*\n   ```%s```\n", j+1, label, name, c)
				continue
			}
		}
		fmt.Fprintf(&body, "%d. %s · ```%s```\n", j+1, label, c)
	}
	fmt.Fprintf(&body, "\nEveryone joins as *%s* · Assign tier later\nEach invitation is private and valid for seven days. Check the full numbers, including country codes.", i.Role.Label())
	if i.Role != enums.RoleMember {
		body.WriteString("\n⚠️ Everyone listed will have officer permissions.")
	}
	return body.String()
}

func (i inviteRequest) preview(ctx context.Context, m *agents.WhatsAppMember) (review, error) {
	if !m.Transactions.Invite || !m.Transactions.Enabled() || !m.CanInvite(i.Role) {
		return review{}, refusal(restricted)
	}
	if len(i.Contacts) > 0 {
		batch := finance.InvitationBatch{Base: i.input(m), Contacts: i.Contacts}
		if err := batch.Check(ctx, services.From(ctx).WhatsApp); err != nil {
			return review{}, invitationError(err)
		}
		return review{Body: i.batchReview(nil, 0), Version: m.Family.Name}, nil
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

func (i inviteRequest) create(ctx context.Context, m *agents.WhatsAppMember, guard *transactionGuard, linkID int64) (string, error) {
	if err := i.allowance(ctx, m, 1); err != nil {
		return "", err
	}
	if len(i.Contacts) > 0 {
		batch := finance.InvitationBatch{Base: i.input(m), Contacts: i.Contacts, LinkID: linkID, GrantID: m.Transactions.GrantID}
		if err := batch.Queue(ctx, services.From(ctx).WhatsApp); err != nil {
			return "", invitationError(err)
		}
		_, err := audit.Record(ctx, audit.Entry{
			FamilyID: &m.FamilyID, ActorID: &m.UserID, AuditableType: audit.MorphFamilyMembership, AuditableID: m.ID,
			Action: "whatsapp.invitations_queued", Metadata: map[string]any{"count": len(i.Contacts), "role": i.Role},
		})
		return fmt.Sprintf("📨 *%d invitations queued*\n\nEach person gets a private invitation. Track sending and acceptance in Family Invitations.\n%s", len(i.Contacts), urls.To(ctx, "/f/"+m.Family.Slug+"/family/invitations")), err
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

func CanSendInvitation(ctx context.Context, a finance.InvitationAuthorization) (bool, error) {
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", a.LinkID).WhereEq("user_id", a.ActorID).
		WhereEq("family_id", a.FamilyID).WhereNotNull("linked_at").First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// The officer's last WhatsApp reply can use the final allowance. Check delivery quota only for phone recipients.
	user, err := verifiedOwner(ctx, link.Phone)
	if err != nil || !matches(&link, user) {
		return false, err
	}
	m, err := access(ctx, user, a.FamilyID)
	if err != nil || m == nil || m.ID != a.MembershipID {
		return false, err
	}
	return m.Transactions.Enabled() && m.Transactions.GrantID == a.GrantID && m.Transactions.Invite && m.CanInvite(a.Role), nil
}
