package deliveryretries

import (
	"context"
	"net/http"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/jobs"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}
	if !user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) &&
		!user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family) {
		return web.Abort(http.StatusForbidden)
	}

	delivery, err := model.FromRoute[models.PaymentReceiptDelivery](r, "delivery")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &delivery, "payment_batch.membership.user"); err != nil {
		return web.Fail(err)
	}
	batch := delivery.PaymentBatch
	if batch == nil || batch.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}

	isReversed, _ := model.Query[models.FinancialReversal]().
		WhereEq("reversible_type", audit.MorphPaymentBatch).
		WhereEq("reversible_id", batch.ID).
		Exists(r)
	providerStatus := ""
	if delivery.ProviderMessageID != nil && *delivery.ProviderMessageID != "" {
		if msg, err := model.Query[models.WhatsAppMessage]().WhereEq("wa_message_id", *delivery.ProviderMessageID).First(r); err == nil {
			providerStatus = msg.Status
		}
	}

	membership := batch.Membership
	displayStatus := delivery.DisplayStatus(providerStatus)
	if membership == nil || membership.User == nil || membership.IsArchived() || isReversed ||
		!slices.Contains([]string{"mail", "whatsapp"}, delivery.Channel) ||
		!slices.Contains([]string{"failed", "unconfirmed"}, displayStatus) {
		return web.Back().With("error", "This delivery cannot currently be retried.")
	}

	queued := false
	err = db.Transaction(r, func(ctx context.Context) error {
		q := db.Table("payment_receipt_deliveries").
			WhereEq("id", delivery.ID).
			WhereEq("status", delivery.Status)
		if delivery.ProviderMessageID == nil {
			q = q.WhereNull("provider_message_id")
		} else {
			q = q.WhereEq("provider_message_id", *delivery.ProviderMessageID)
		}
		if delivery.Status == "accepted" {
			q = q.WhereRaw("provider_message_id IN (SELECT wa_message_id FROM whatsapp_messages WHERE status = 'failed')")
		}
		affected, err := q.Update(ctx, db.Values{
			"status":              "queued",
			"provider_message_id": nil,
			"attempted_at":        nil,
			"accepted_at":         nil,
			"failed_at":           nil,
			"updated_at":          date.Now(ctx).UTC(),
		})
		if err != nil {
			return err
		}
		if affected != 1 {
			return nil
		}
		if _, err := queue.Dispatch(ctx, jobs.SendPaymentReceipt{
			PaymentBatchID: batch.ID,
			Channel:        delivery.Channel,
		}); err != nil {
			return err
		}
		queued = true
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}

	if queued {
		return web.Back().With("success", "Receipt delivery queued again. The payment was not changed.")
	}
	return web.Back().With("error", "Delivery status changed. Refresh and check it before retrying.")
}
