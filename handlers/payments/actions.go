package payments

import (
	"context"
	"io"
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/jobs"
	"app/models"
	"app/policies"
	"app/reports"
)

type ReversalInput struct {
	Reason string `json:"reason"`
}

func (f *ReversalInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Min(5), rule.Max(1000)),
	)
}

func Reverse(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	batch, err := model.FromRoute[models.PaymentBatch](r, "payment_batch")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ReversePaymentBatch(&batch)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ReversalInput]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := finance.ReversePaymentBatch(r, &batch, user, form.Reason, nil); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Payment receipt reversed. The original record remains in the audit trail.")
}

func Receipt(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	batch, err := model.FromRoute[models.PaymentBatch](r, "payment_batch")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &batch, "family", "membership"); err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewPaymentBatch(&batch)); err != nil {
		return web.Fail(err)
	}
	if batch.Family == nil {
		return web.Abort(http.StatusNotFound)
	}

	if batch.Membership == nil || batch.Membership.UserID != user.ID {
		if err := finance.EnsureBranchAccessible(r, user, batch.Family, batch.BranchID, false); err != nil {
			return web.Abort(http.StatusForbidden)
		}
	}

	artifact, err := reports.NewReportArtifactService().Receipt(r, batch.Family, &batch, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamDownload(artifact.Filename, func(w io.Writer) error {
		stream, err := storage.Use(artifact.Disk).ReadStream(r, artifact.Path)
		if err != nil {
			return err
		}
		defer stream.Close()
		_, err = io.Copy(w, stream)
		return err
	}).WithHeader("Content-Type", artifact.MimeType)
}

func RetryReceiptDelivery(r *web.Request) *web.Response {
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
