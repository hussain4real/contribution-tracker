package authorizations

import (
	"context"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/handlers/autopay"
	"app/models"
	"app/policies"
)

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}
	authRow, err := model.FromRoute[models.PaystackAuthorization](r, "paystack_authorization")
	if err != nil {
		return web.Fail(err)
	}
	if err := policies.DeletePaystackAuthorization(&authRow)(r, user); err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	ip := r.IP()
	ua := autopay.ConsentUserAgent(r)
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.PaystackAuthorization]().WhereEq("id", authRow.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &locked, db.Values{
			"revoked_at": now,
			"reusable":   false,
			"updated_at": now,
		}); err != nil {
			return err
		}

		mandates, err := model.Query[models.AutopayMandate]().
			WhereEq("paystack_authorization_id", locked.ID).
			WhereIn("status", []string{string(enums.AutopayStatusActive), string(enums.AutopayStatusPaused)}).
			LockForUpdate().
			Get(ctx)
		if err != nil {
			return err
		}
		for i := range mandates {
			m := &mandates[i]
			if err := model.Update(ctx, m, db.Values{
				"status":       string(enums.AutopayStatusCancelled),
				"cancelled_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
			ev := models.AutopayConsentEvent{
				AutopayMandateID: m.ID,
				FamilyID:         m.FamilyID,
				ActorID:          &user.ID,
				EventType:        "authorization_revoked",
				IPAddress:        &ip,
				UserAgent:        &ua,
			}
			if err := model.Create(ctx, &ev); err != nil {
				return err
			}
			fid := m.FamilyID
			if _, err := audit.Record(ctx, audit.Entry{
				FamilyID:      &fid,
				ActorID:       &user.ID,
				Action:        "autopay_mandate.authorization_revoked",
				AuditableType: models.AutopayMandateMorphType,
				AuditableID:   m.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Saved card removed and linked autopay cancelled.")
}
