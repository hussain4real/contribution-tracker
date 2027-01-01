package assistant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/urls"

	"app/agents"
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

var (
	linkCommand    = regexp.MustCompile(`(?i)^/?link\s+([0-9]{6})$`)
	privateCommand = regexp.MustCompile(`(?i)^/?(link\b.*|unlink|balance|dues|payments|receipt(\s+#?[0-9]+)?|families|switch(\s+[-a-z0-9]+)?|assistant)$|\blink[\s:#-]*[0-9]|^[0-9]{6}$`)
)

type turn struct {
	message    whatsapp.Inbound
	link       models.WhatsAppAssistantLink
	member     *agents.WhatsAppMember
	reply      string
	question   bool
	speechID   int64
	speechSkip string
}

// Handle claims private messages before the shared inbox can save their bodies.
func Handle(ctx context.Context, message whatsapp.Inbound) (bool, error) {
	cfg := services.From(ctx).WhatsApp.Config()
	if (cfg.PhoneNumberID != "" && message.PhoneNumberID != cfg.PhoneNumberID) ||
		(cfg.BusinessAccountID != "" && message.BusinessID != cfg.BusinessAccountID) {
		return true, nil
	}
	message.Text = strings.TrimSpace(message.Text)
	if message.ReplyPending {
		return true, deliver(ctx, message)
	}
	phone := whatsapp.NormalisePhone(message.From)
	links, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("phone", phone).Limit(2).Get(ctx)
	if err != nil {
		return true, err
	}
	now := date.Now(ctx).UTC()
	if len(links) == 0 && !privateCommand.MatchString(message.Text) && !agents.IsTreasurerCommand(message.Text, now) && !privateTransaction(message) {
		return db.Table("whatsapp_assistant_disconnects").WhereEq("phone_hash", phoneHash(phone)).
			WhereGe("private_through", message.SentAt.Unix()).Exists(ctx)
	}
	if cfg.AppSecret == "" || cfg.AccessToken == "" || cfg.PhoneNumberID == "" || message.ID == "" ||
		!phoneDigits.MatchString(message.From) || message.SentAt.After(now.Add(time.Minute)) {
		logSpeechSkip(ctx, message, "invalid_request")
		return true, nil
	}
	if !message.SentAt.After(now.Add(-24 * time.Hour)) {
		logSpeechSkip(ctx, message, "window_closed")
		return true, nil
	}
	t := turn{message: message}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		n, err := db.Table("whatsapp_messages").InsertOrIgnore(ctx, db.Values{
			"wa_message_id": message.ID, "direction": "inbound", "type": models.WhatsAppPrivate,
			"status": "received", "wa_timestamp": message.SentAt, "created_at": now, "updated_at": now,
		})
		if err != nil || n == 0 {
			return err
		}
		t.speechSkip = "link_unavailable"
		if len(links) != 1 {
			return nil
		}
		t.link, err = model.Query[models.WhatsAppAssistantLink]().WhereEq("id", links[0].ID).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		since := t.link.CreatedAt
		if t.link.LinkedAt != nil {
			since = t.link.UpdatedAt
		}
		if message.SentAt.Unix() < since.Unix() {
			t.speechSkip = "stale_message"
			return nil
		}
		if _, err := rate.Attempt(ctx, fmt.Sprintf("wa-assistant:%d", t.link.UserID), rate.PerMinute(12)); err != nil {
			if _, limited := errors.AsType[*rate.TooManyAttemptsError](err); limited {
				t.speechSkip = "rate_limited"
				return nil
			}
			return err
		}
		if err := t.route(ctx, now); err != nil || (!t.question && t.reply == "") {
			return err
		}
		return t.saveReply(ctx)
	})
	if err != nil {
		return true, err
	}
	if !t.question && t.reply == "" {
		logSpeechSkip(ctx, message, t.speechSkip)
		return true, nil
	}
	return true, deliver(ctx, message)
}

func (t *turn) route(ctx context.Context, now time.Time) error {
	user, err := verifiedOwner(ctx, t.message.From)
	if err != nil || !matches(&t.link, user) {
		return err
	}
	command := strings.ToLower(strings.TrimPrefix(t.message.Text, "/"))
	if t.message.Type == "text" && command == "unlink" {
		t.reply = "🔓 *WhatsApp Assistant disconnected*\n\nRegular messages now go to the family inbox. Your reminder preferences are unchanged."
		return Disconnect(ctx, user.ID)
	}
	if codeExpired(&t.link, now) {
		t.reply = "⏳ *Link code expired*\n\nGet a new code in your profile, or send *UNLINK* to return to the family inbox.\n" + urls.To(ctx, "/settings/profile")
		return nil
	}
	// A linked sender can discard a draft even if the family can no longer send replies.
	cancel := t.message.Type == "text" && command == "cancel" && t.link.LinkedAt != nil
	if cancel {
		if err := clearDraft(ctx, t.link.ID); err != nil {
			return err
		}
	}
	t.member, err = access(ctx, user, t.link.FamilyID)
	if err != nil {
		return err
	}
	if t.member == nil {
		t.reply = "⏸️ *WhatsApp Assistant paused*\n\nThis family doesn’t currently have access. Check your profile or send *UNLINK* to disconnect.\n" + urls.To(ctx, "/settings/profile")
		return nil
	}
	// A successful switch uses only the destination family's allowance.
	if t.link.LinkedAt != nil && t.message.Type == "text" && strings.HasPrefix(command, "switch ") {
		return t.familyCommand(ctx, user, strings.TrimSpace(strings.TrimPrefix(command, "switch ")))
	}
	quota, err := plans.WhatsAppQuotaError(ctx, t.member.Family)
	if err != nil || quota != nil {
		t.speechSkip = "whatsapp_quota"
		return err
	}
	if t.link.LinkedAt == nil {
		err = t.connect(ctx, now)
		if t.link.LinkedAt == nil {
			t.member = nil
		}
		return err
	}
	switch {
	case cancel:
		t.reply = "🗑️ *Draft cleared*\n\nThere is no pending confirmation. Posted records are unchanged."
	case t.message.Type == "audio":
		if !t.message.VoiceNote {
			t.reply = "🎙️ *Record a voice note here*\n\nPlease use the WhatsApp microphone directly in this chat. I can’t use forwarded recordings or attached audio files."
			return nil
		}
		t.question = true
		if speechAvailable(ctx) {
			t.speechID, err = db.Table("whatsapp_spoken_replies").
				WhereEq("link_id", t.link.ID).WhereEq("membership_id", t.member.ID).
				WhereLe("enabled_at", t.message.SentAt).Value[int64](ctx, "id")
			if err != nil && !db.IsNotFound(err) {
				return err
			}
		}
	case t.message.Type == "image" || t.message.Type == "document" || t.message.Type == "contacts":
		t.question = true
	case t.message.Type != "text":
		t.reply = "💬 *Unsupported attachment*\n\nType a message, record a short voice note or send a receipt as a JPG, PNG or PDF. Send *HELP* for commands."
	case linkCommand.MatchString(t.message.Text) || command == "link" || strings.HasPrefix(command, "link "):
		t.reply = "✅ *You’re already linked*\n\nSend *HELP* for commands or *UNLINK* to disconnect."
	case command == "families" || command == "switch":
		return t.familyCommand(ctx, user, "")
	case command == "human":
		t.reply = "🤝 *Contact requested*\n\nI asked a family officer to contact you. Your questions and my replies stayed private."
		_, err = db.Table("whatsapp_messages").WhereEq("wa_message_id", t.message.ID).Update(ctx, db.Values{
			"type": "text", "from": t.message.From, "to": t.message.PhoneNumberID,
			"user_id": user.ID, "family_id": t.member.FamilyID,
			"body": "This member asked a family officer to contact them through WhatsApp Assistant.",
		})
		return err
	case invitePrefix.MatchString(t.message.Text):
		// A local invitation list can exceed the limit for AI questions.
		if utf8.RuneCountInString(t.message.Text) > 3000 {
			t.reply = "✏️ *Shorten your invitation list*\n\nSend fewer contacts so you can review every destination before confirming."
		} else {
			t.question = true
		}
	case utf8.RuneCountInString(t.message.Text) > 600:
		t.reply = "✏️ *Please shorten your message*\n\nAsk one question at a time, up to 600 characters."
	default:
		t.question = true
	}
	return nil
}

func (t *turn) connect(ctx context.Context, now time.Time) error {
	parts := linkCommand.FindStringSubmatch(t.message.Text)
	if parts == nil {
		t.reply = "🔗 *Connect WhatsApp Assistant*\n\nSend *LINK* followed by the six-digit code from your FamilyFund profile."
		return nil
	}
	if !hash.Check(parts[1], *t.link.CodeHash) {
		t.reply = "⚠️ *That code didn’t match*\n\nCheck the code in your FamilyFund profile and try again."
		updates := db.Values{"attempts": t.link.Attempts + 1}
		if t.link.Attempts+1 >= maxAttempts {
			updates["code_hash"] = nil
			updates["expires_at"] = now
			t.reply = "🔒 *Too many attempts*\n\nGet a new code in your FamilyFund profile.\n" + urls.To(ctx, "/settings/profile")
		}
		return model.Update(ctx, &t.link, updates)
	}
	t.reply = "✅ *WhatsApp Assistant connected*\n\nYou’ll stay connected until you send *UNLINK*, disconnect in your profile or change your WhatsApp number. Your questions stay out of the family inbox.\n\n" + t.member.Welcome()
	return model.Update(ctx, &t.link, db.Values{
		"code_hash": nil, "linked_at": now, "expires_at": nil,
	})
}

func (t *turn) familyCommand(ctx context.Context, user *models.User, requested string) error {
	memberships, err := model.Query[models.FamilyMembership]().WhereEq("user_id", user.ID).
		WhereNull("archived_at").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	lines := []string{"👥 *Your families*\n\nTo switch this chat, send one of these commands.\n"}
	for _, membership := range memberships {
		member, err := access(ctx, user, membership.FamilyID)
		if err != nil {
			return err
		}
		if member == nil {
			continue
		}
		if requested != "" && requested == member.Family.Slug {
			if quota, err := plans.WhatsAppQuotaError(ctx, member.Family); err != nil {
				return err
			} else if quota != nil {
				t.reply = "⏸️ *Switch unavailable*\n\nThat family has reached its monthly WhatsApp limit."
				return nil
			}
			t.member = member
			t.reply = "✅ *Family switched*\n\nThis chat now uses " + agents.WhatsAppLabel(member.Family.Name) + ". Your selection in the app is unchanged. Send *HELP* for the commands available here."
			return model.Update(ctx, &t.link, db.Values{"family_id": member.FamilyID, "pending_transaction": nil, "transaction_expires_at": nil})
		}
		lines = append(lines, "• "+agents.WhatsAppLabel(member.Family.Name)+" · *SWITCH "+member.Family.Slug+"*")
	}
	t.reply = strings.Join(lines, "\n")
	return nil
}
