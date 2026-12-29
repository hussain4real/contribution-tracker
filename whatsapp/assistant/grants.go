package assistant

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/models"
	"app/whatsapp"
)

var ErrPreferenceUnavailable = errors.New("refresh your profile and check your linked family and permissions")

// Preferences apply only to this verification, link and family membership.
func UpdatePreference(ctx context.Context, userID, linkID, familyID int64, action string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		user, err := model.Query[models.User]().WhereEq("id", userID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", linkID).
			WhereEq("user_id", userID).WhereEq("family_id", familyID).WhereNotNull("linked_at").LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return ErrPreferenceUnavailable
		}
		if err != nil {
			return err
		}
		if !matches(&link, &user) {
			return ErrPreferenceUnavailable
		}
		owner, err := verifiedOwner(ctx, whatsapp.NormalisePhone(link.Phone))
		if err != nil {
			return err
		}
		if !matches(&link, owner) {
			return ErrPreferenceUnavailable
		}
		if action == "disable_spoken_replies" {
			_, err = db.Table("whatsapp_spoken_replies").WhereEq("link_id", linkID).
				WhereRaw("membership_id IN (SELECT id FROM family_members WHERE user_id = ? AND family_id = ?)", userID, familyID).Delete(ctx)
			return err
		}
		member, err := access(ctx, owner, familyID)
		if err != nil {
			return err
		}
		if member == nil {
			return ErrPreferenceUnavailable
		}
		if action == "enable_spoken_replies" {
			if !speechAvailable(ctx) {
				return ErrPreferenceUnavailable
			}
			_, err = db.Table("whatsapp_spoken_replies").InsertOrIgnore(ctx, db.Values{
				"link_id": linkID, "membership_id": member.ID, "enabled_at": date.Now(ctx).UTC(),
			})
			return err
		}
		enable := action == "enable"
		if (!enable && action != "disable") || (enable && !member.Transactions.Eligible()) {
			return ErrPreferenceUnavailable
		}
		if (member.Transactions.GrantID != 0) == enable {
			return nil
		}
		action = "whatsapp.transactions_disabled"
		if enable {
			action = "whatsapp.transactions_enabled"
			err = db.Table("whatsapp_transaction_grants").Insert(ctx, db.Values{
				"link_id": link.ID, "membership_id": member.ID, "enabled_at": date.Now(ctx).UTC(),
			})
		} else {
			_, err = db.Table("whatsapp_transaction_grants").WhereEq("id", member.Transactions.GrantID).Delete(ctx)
		}
		if err != nil {
			return err
		}
		if err := clearDraft(ctx, link.ID); err != nil {
			return err
		}
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID: &familyID, ActorID: &userID, AuditableType: audit.MorphFamilyMembership,
			AuditableID: member.ID, Action: action,
		})
		return err
	})
}

func clearDraft(ctx context.Context, linkID int64) error {
	_, err := db.Table("whatsapp_assistant_links").WhereEq("id", linkID).
		Update(ctx, db.Values{"pending_transaction": nil, "transaction_expires_at": nil})
	return err
}

func PruneDrafts(ctx context.Context) error {
	_, err := db.Table("whatsapp_assistant_links").WhereLe("transaction_expires_at", date.Now(ctx).UTC()).
		Update(ctx, db.Values{"pending_transaction": nil, "transaction_expires_at": nil})
	return err
}
