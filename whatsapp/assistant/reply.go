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
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

// Commit the routing decision alongside any state change. A retry must never
// consume another code attempt, switch families again or repeat a handoff.
type pendingReply struct {
	UserID, LinkID, FamilyID, MembershipID int64
	VerifiedAt                             time.Time
	Notice                                 string
	Question                               *agents.WhatsAppQuestion
}

func (t *turn) saveReply(ctx context.Context) error {
	reply := pendingReply{UserID: t.link.UserID, LinkID: t.link.ID, VerifiedAt: t.link.VerifiedAt, Notice: t.reply}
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
	acquired, err := cache.Lock("wa-assistant-reply:"+message.ID, time.Minute).Run(ctx, func(ctx context.Context) error {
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
		if err := reply.send(ctx, message); err != nil {
			return err
		}
		_, err = db.Table("whatsapp_messages").WhereEq("id", row.ID).Update(ctx, db.Values{"pending_assistant_reply": nil})
		return err
	})
	if err == nil && !acquired {
		return errors.New("WhatsApp private reply already in progress")
	}
	return err
}

func (p pendingReply) send(ctx context.Context, message whatsapp.Inbound) error {
	client := services.From(ctx).WhatsApp
	cfg := client.Config()
	if cfg.AppSecret == "" || cfg.AccessToken == "" || cfg.PhoneNumberID == "" ||
		!message.SentAt.After(date.Now(ctx).Add(-24*time.Hour)) {
		return nil
	}
	body := p.Notice
	var familyID *int64
	if p.MembershipID == 0 {
		user, err := verifiedOwner(ctx, message.From)
		if err != nil || user == nil || user.ID != p.UserID || !p.VerifiedAt.Equal(*user.WhatsappVerifiedAt) {
			return err
		}
	} else {
		member, err := p.currentMember(ctx, message.From)
		if err != nil || member == nil {
			return err
		}
		if body == "" {
			if p.Question == nil {
				question, err := agents.InterpretWhatsApp(ctx, member, message.Text)
				if err != nil {
					return err
				}
				// Retry the lookup against fresh data without charging a second AI request.
				p.Question = &question
				if err := p.save(ctx, message.ID); err != nil {
					return err
				}
			}
			body, err = p.Question.Answer(ctx, member)
			if err != nil {
				return err
			}
			// The link, permissions or branch assignments can change during classification and lookup.
			fresh, err := p.currentMember(ctx, message.From)
			if err != nil || fresh == nil || !member.SameAccess(fresh) {
				return err
			}
			member = fresh
		}
		familyID = &member.FamilyID
		body = "🏠 *" + agents.WhatsAppLabel(member.Family.Name) + "*\n\n" + body
	}
	if !message.SentAt.After(date.Now(ctx).Add(-24 * time.Hour)) {
		return nil
	}
	if result := client.SendPrivateText(ctx, message.From, body, familyID); !result.Success {
		return errors.New("WhatsApp private reply failed")
	}
	return nil
}

func (p pendingReply) currentMember(ctx context.Context, from string) (*agents.WhatsAppMember, error) {
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", p.LinkID).
		WhereEq("family_id", p.FamilyID).WhereNotNull("linked_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user, err := verifiedOwner(ctx, from)
	if err != nil || !matches(&link, user) {
		return nil, err
	}
	member, err := access(ctx, user, link.FamilyID)
	if err != nil || member == nil || member.ID != p.MembershipID {
		return nil, err
	}
	quota, err := plans.WhatsAppQuotaError(ctx, member.Family)
	if err != nil || quota != nil {
		return nil, err
	}
	return member, nil
}
