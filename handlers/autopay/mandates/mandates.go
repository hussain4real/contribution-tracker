package mandates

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
	"app/paystack"
	"app/policies"
)

func Update(active bool) web.Handler {
	return func(r *web.Request) *web.Response {
		if active {
			return transitionMandate(r, "resume")
		}
		return transitionMandate(r, "pause")
	}
}

func Destroy(r *web.Request) *web.Response {
	return transitionMandate(r, "revoke")
}

func transitionMandate(r *web.Request, action string) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}
	mandate, err := model.FromRoute[models.AutopayMandate](r, "autopay_mandate")
	if err != nil {
		return web.Fail(err)
	}
	if err := policies.ManageAutopayMandate(&mandate)(r, user); err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	ip := r.IP()
	ua := autopay.ConsentUserAgent(r)
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.AutopayMandate]().WhereEq("id", mandate.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status == enums.AutopayStatusCancelled {
			return nil
		}

		var updates db.Values
		var eventType, auditAction string
		switch action {
		case "pause":
			updates = db.Values{"status": string(enums.AutopayStatusPaused), "paused_at": now, "updated_at": now}
			eventType, auditAction = "paused", "autopay_mandate.paused"
		case "resume":
			next := paystack.NewAutopayChargeCalculator().NextMonthlyAttemptAt(locked.ChargeDayOfMonth, now)
			updates = db.Values{"status": string(enums.AutopayStatusActive), "paused_at": nil, "next_attempt_at": next, "updated_at": now}
			eventType, auditAction = "resumed", "autopay_mandate.resumed"
		default:
			updates = db.Values{"status": string(enums.AutopayStatusCancelled), "cancelled_at": now, "updated_at": now}
			eventType, auditAction = "revoked", "autopay_mandate.revoked"
		}

		if err := model.Update(ctx, &locked, updates); err != nil {
			return err
		}
		ev := models.AutopayConsentEvent{
			AutopayMandateID: locked.ID,
			FamilyID:         locked.FamilyID,
			ActorID:          &user.ID,
			EventType:        eventType,
			IPAddress:        &ip,
			UserAgent:        &ua,
		}
		if err := model.Create(ctx, &ev); err != nil {
			return err
		}
		fid := locked.FamilyID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &user.ID,
			Action:        auditAction,
			AuditableType: models.AutopayMandateMorphType,
			AuditableID:   locked.ID,
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	msg := "Autopay consent revoked immediately."
	if action == "pause" {
		msg = "Autopay paused."
	} else if action == "resume" {
		msg = "Autopay resumed."
	}
	return web.Back().With("success", msg)
}
