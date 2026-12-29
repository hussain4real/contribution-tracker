package jobs

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"

	"app/campaigns"
	"app/finance"
	"app/mails"
	"app/models"
	"app/paystack"
	"app/reports"
	"app/services"
	"app/whatsapp"
)

func init() {
	dispatch := func(ctx context.Context, paymentBatchID int64, channel string) error {
		_, err := queue.Dispatch(ctx, SendPaymentReceipt{
			PaymentBatchID: paymentBatchID,
			Channel:        channel,
		})
		return err
	}
	paystack.RegisterPaymentReceiptDispatcher(dispatch)
	campaigns.RegisterPaymentReceiptDispatcher(dispatch)
	finance.RegisterPaymentReceiptDispatcher(dispatch)
}

type SendPaymentReceipt struct {
	PaymentBatchID int64
	Channel        string // "mail" | "whatsapp"
}

func (j SendPaymentReceipt) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{30 * time.Second, 120 * time.Second, 300 * time.Second},
	}
}

func (j SendPaymentReceipt) Handle(ctx context.Context) error {
	markUnavailable := func() error {
		now := date.Now(ctx).UTC()
		_, err := db.Table("payment_receipt_deliveries").
			WhereEq("payment_batch_id", j.PaymentBatchID).
			WhereEq("channel", j.Channel).
			WhereIn("status", []string{"queued", "pending"}).
			Update(ctx, db.Values{
				"status":     "unavailable",
				"updated_at": now,
			})
		return err
	}

	batch, err := model.Find[models.PaymentBatch](ctx, j.PaymentBatchID)
	if err != nil {
		return markUnavailable()
	}
	if err := model.Load(ctx, &batch, "family", "membership"); err != nil || batch.Family == nil || batch.Membership == nil {
		return markUnavailable()
	}
	if batch.Family.IsArchived() || batch.Membership.IsArchived() {
		return markUnavailable()
	}
	reversed, err := model.Query[models.FinancialReversal]().
		WhereEq("family_id", batch.FamilyID).
		WhereEq("reversible_type", models.PaymentBatchMorphType).
		WhereEq("reversible_id", batch.ID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if reversed {
		return markUnavailable()
	}

	member, err := model.Find[models.User](ctx, batch.Membership.UserID)
	if err != nil {
		return markUnavailable()
	}

	delivery, _, err := model.FirstOrCreate[models.PaymentReceiptDelivery](ctx,
		db.Values{"payment_batch_id": batch.ID, "channel": j.Channel},
		db.Values{"status": "pending"},
	)
	if err != nil {
		return err
	}
	if delivery.Status == "accepted" {
		return nil
	}

	receiptURL := urls.To(ctx, fmt.Sprintf("/f/%s/payment-batches/%d/receipt", batch.Family.Slug, batch.ID))
	if receiptURL == "" {
		receiptURL = fmt.Sprintf("/f/%s/payment-batches/%d/receipt", batch.Family.Slug, batch.ID)
	}
	now := date.Now(ctx).UTC()

	if j.Channel == "mail" {
		artifact, err := reports.NewReportArtifactService().Receipt(ctx, batch.Family, &batch, &member)
		if err != nil {
			return err
		}
		err = mail.To(&member).Send(ctx, mails.PaymentReceiptMail{
			Batch:        batch,
			FamilyName:   batch.Family.Name,
			Amount:       fmt.Sprintf("%s %d.00", batch.Family.Currency, batch.TotalAmount),
			PaidAt:       batch.PaidAt.Format("Jan 2, 2006"),
			MethodLabel:  batch.Method.Label(),
			ArtifactDisk: artifact.Disk,
			ArtifactPath: artifact.Path,
			ArtifactName: artifact.Filename,
			ArtifactMime: artifact.MimeType,
			ReceiptURL:   receiptURL,
		})
		if err != nil {
			_, _ = db.Table("payment_receipt_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
				"status":      "failed",
				"accepted_at": nil,
				"failed_at":   now,
				"updated_at":  now,
			})
			return err
		}
		_, err = db.Table("payment_receipt_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
			"status":      "accepted",
			"accepted_at": now,
			"failed_at":   nil,
			"updated_at":  now,
		})
		return err
	}

	if member.WhatsappPhone == nil || *member.WhatsappPhone == "" {
		_, err = db.Table("payment_receipt_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
			"status":     "unavailable",
			"updated_at": now,
		})
		return err
	}

	wa := services.From(ctx).WhatsApp
	if wa == nil {
		wa = whatsapp.NewClient()
	}
	cfg := wa.Config()
	res := wa.SendTemplate(
		ctx,
		whatsapp.NormalisePhone(*member.WhatsappPhone),
		cfg.PaymentReceipt.Name,
		[]string{
			batch.MemberName,
			itoa(batch.ReceiptNumber),
			fmt.Sprintf("%s %d.00", batch.Family.Currency, batch.TotalAmount),
			batch.Family.Name,
			batch.PaidAt.Format("Jan 2, 2006"),
			receiptURL,
		},
		cfg.PaymentReceipt.Language,
		&batch.FamilyID,
		&member.ID,
	)
	if !res.Success || res.WAMessageID == "" {
		msg := res.Error
		if msg == "" {
			msg = "No provider message ID was returned"
		}
		return fmt.Errorf("WhatsApp payment receipt delivery failed: %s", msg)
	}

	_, err = db.Table("payment_receipt_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
		"status":              "accepted",
		"provider_message_id": res.WAMessageID,
		"accepted_at":         now,
		"failed_at":           nil,
		"updated_at":          now,
	})
	return err
}

func (j SendPaymentReceipt) Failed(ctx context.Context, _ error) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("payment_receipt_deliveries").
		WhereEq("payment_batch_id", j.PaymentBatchID).
		WhereEq("channel", j.Channel).
		WhereNe("status", "accepted").
		Update(ctx, db.Values{
			"status":      "failed",
			"accepted_at": nil,
			"failed_at":   now,
			"updated_at":  now,
		})
	return err
}
