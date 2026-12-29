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
	message  whatsapp.Inbound
	link     models.WhatsAppAssistantLink
	member   *models.FamilyMembership
	reply    string
	question bool
}

// Handle claims private messages before the shared inbox can save their bodies.
func Handle(ctx context.Context, message whatsapp.Inbound) (bool, error) {
	client := services.From(ctx).WhatsApp
	cfg := client.Config()
	if (cfg.PhoneNumberID != "" && message.PhoneNumberID != cfg.PhoneNumberID) ||
		(cfg.BusinessAccountID != "" && message.BusinessID != cfg.BusinessAccountID) {
		return true, nil
	}
	message.Text = strings.TrimSpace(message.Text)
	phone := whatsapp.NormalisePhone(message.From)
	links, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("phone", phone).Limit(2).Get(ctx)
	if err != nil {
		return true, err
	}
	if len(links) == 0 && !privateCommand.MatchString(message.Text) {
		return false, nil
	}
	now := date.Now(ctx).UTC()
	if cfg.AppSecret == "" || cfg.AccessToken == "" || cfg.PhoneNumberID == "" || message.ID == "" ||
		!phoneDigits.MatchString(message.From) || message.SentAt.After(now.Add(time.Minute)) ||
		!message.SentAt.After(now.Add(-24*time.Hour)) {
		return true, nil
	}
	t := turn{message: message}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		n, err := db.Table("whatsapp_messages").InsertOrIgnore(ctx, db.Values{
			"wa_message_id": message.ID, "direction": "inbound", "type": models.WhatsAppPrivate,
			"status": "received", "wa_timestamp": message.SentAt, "created_at": now, "updated_at": now,
		})
		if err != nil || n == 0 || len(links) != 1 {
			return err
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
			return nil
		}
		if _, err := rate.Attempt(ctx, fmt.Sprintf("wa-assistant:%d", t.link.UserID), rate.PerMinute(12)); err != nil {
			if _, limited := errors.AsType[*rate.TooManyAttemptsError](err); limited {
				return nil
			}
			return err
		}
		return t.route(ctx, now)
	})
	if err != nil {
		return true, err
	}

	if t.question {
		t.reply, err = agents.WhatsAppAnswer(ctx, t.member, message.Text)
		if err != nil {
			return true, err
		}
	}
	if t.reply == "" || !message.SentAt.After(date.Now(ctx).Add(-24*time.Hour)) {
		return true, nil
	}
	var familyID *int64
	if t.member != nil {
		// Permission, verification or workspace may have changed while waiting on AI.
		current, err := t.stillAuthorized(ctx)
		if err != nil || !current {
			return true, err
		}
		familyID = &t.member.FamilyID
		t.reply = t.member.Family.Name + "\n\n" + t.reply
	}
	result := client.SendPrivateText(ctx, message.From, t.reply, familyID)
	if !result.Success {
		return true, errors.New("WhatsApp private reply failed")
	}
	return true, nil
}

func (t *turn) route(ctx context.Context, now time.Time) error {
	user, err := verifiedOwner(ctx, t.message.From)
	if err != nil || !matches(&t.link, user) {
		return err
	}
	command := strings.ToLower(strings.TrimPrefix(t.message.Text, "/"))
	if command == "unlink" {
		t.reply = "WhatsApp Assistant disconnected. Future ordinary messages go to the family inbox. Your reminder preferences are unchanged."
		return Disconnect(ctx, user.ID)
	}
	if !t.link.ExpiresAt.After(now) {
		t.reply = "Your link has expired. Send UNLINK to return to the family inbox or get a new code in your profile.\n" + urls.To(ctx, "/settings/profile")
		return nil
	}
	t.member, err = access(ctx, user, t.link.FamilyID)
	if err != nil {
		return err
	}
	if t.member == nil {
		t.reply = "WhatsApp Assistant is no longer available for this family. Check your profile settings.\n" + urls.To(ctx, "/settings/profile")
		return model.Update(ctx, &t.link, db.Values{"code_hash": nil, "expires_at": now})
	}
	quota, err := plans.WhatsAppQuotaError(ctx, t.member.Family)
	if err != nil || quota != nil {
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
	case t.message.Type != "text":
		t.reply = "I can only read text messages. Send HELP to see what I can do."
	case linkCommand.MatchString(t.message.Text) || command == "link" || strings.HasPrefix(command, "link "):
		t.reply = "Your account is already linked. Send HELP to see what I can do."
	case command == "families" || command == "switch":
		return t.familyCommand(ctx, user, "")
	case strings.HasPrefix(command, "switch "):
		return t.familyCommand(ctx, user, strings.TrimSpace(strings.TrimPrefix(command, "switch ")))
	case command == "human":
		t.reply = "I asked a family officer to contact you. Your private questions and answers were not shared."
		_, err = db.Table("whatsapp_messages").WhereEq("wa_message_id", t.message.ID).Update(ctx, db.Values{
			"type": "text", "from": t.message.From, "to": t.message.PhoneNumberID,
			"user_id": user.ID, "family_id": t.member.FamilyID,
			"body": "This member asked a family officer to contact them through WhatsApp Assistant.",
		})
		return err
	case utf8.RuneCountInString(t.message.Text) > 600:
		t.reply = "Please ask one short question at a time, up to 600 characters."
	default:
		t.question = true
	}
	return nil
}

func (t *turn) connect(ctx context.Context, now time.Time) error {
	parts := linkCommand.FindStringSubmatch(t.message.Text)
	if parts == nil {
		t.reply = "To connect, send LINK followed by the six-digit code from your FamilyFund profile."
		return nil
	}
	if t.link.CodeHash == nil || t.link.Attempts >= maxAttempts {
		t.reply = "Get a new code in your FamilyFund profile before trying again."
		return nil
	}
	if !hash.Check(parts[1], *t.link.CodeHash) {
		t.reply = "That code didn't match. Check your FamilyFund profile and try again."
		updates := db.Values{"attempts": t.link.Attempts + 1}
		if t.link.Attempts+1 >= maxAttempts {
			updates["code_hash"] = nil
			updates["expires_at"] = now
			t.reply = "Too many attempts. Get a new code in your FamilyFund profile."
		}
		return model.Update(ctx, &t.link, updates)
	}
	t.reply = "WhatsApp Assistant connected for 30 days. Your questions stay out of the family inbox.\n\n" + agents.WhatsAppHelp
	return model.Update(ctx, &t.link, db.Values{
		"code_hash": nil, "linked_at": now, "expires_at": now.Add(linkTTL),
	})
}

func (t *turn) familyCommand(ctx context.Context, user *models.User, requested string) error {
	memberships, err := model.Query[models.FamilyMembership]().WhereEq("user_id", user.ID).
		WhereNull("archived_at").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	lines := []string{"To change the family for this chat, send one of these commands."}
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
				t.reply = "That family has reached its monthly WhatsApp limit."
				return nil
			}
			t.member = member
			t.reply = "This chat now uses " + member.Family.Name + ". Your selection in the app is unchanged."
			return model.Update(ctx, &t.link, db.Values{"family_id": member.FamilyID})
		}
		lines = append(lines, member.Family.Name+" · SWITCH "+member.Family.Slug)
	}
	t.reply = strings.Join(lines, "\n")
	return nil
}

func (t *turn) stillAuthorized(ctx context.Context) (bool, error) {
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", t.link.ID).
		WhereEq("family_id", t.member.FamilyID).WhereNotNull("linked_at").WhereGt("expires_at", date.Now(ctx)).First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	user, err := verifiedOwner(ctx, t.message.From)
	if err != nil || !matches(&link, user) {
		return false, err
	}
	member, err := access(ctx, user, link.FamilyID)
	return member != nil && member.ID == t.member.ID, err
}
