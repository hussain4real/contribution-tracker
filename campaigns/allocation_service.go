package campaigns

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
	"app/reconciliation"
)

// PaymentReceiptDispatcher queues a payment receipt delivery job after a campaign payment commits.
type PaymentReceiptDispatcher func(ctx context.Context, paymentBatchID int64, channel string) error

var paymentReceiptDispatcher PaymentReceiptDispatcher

// RegisterPaymentReceiptDispatcher registers the queue dispatcher used after campaign payment recording.
func RegisterPaymentReceiptDispatcher(fn PaymentReceiptDispatcher) {
	paymentReceiptDispatcher = fn
}

// RecordPaymentInput holds parameters for recording a campaign obligation payment.
type RecordPaymentInput struct {
	Obligation       *models.CampaignObligation
	Amount           int64
	PaidAt           date.Date
	RecordedBy       *models.User
	Method           enums.PaymentMethod
	Source           enums.PaymentSource
	Reference        *string
	Notes            *string
	IdempotencyKey   *uuid.UUID
	PayingMembership *models.FamilyMembership
}

// RecordPayment posts an immutable PaymentBatch and CampaignPaymentAllocation against an active campaign obligation.
func RecordPayment(ctx context.Context, input RecordPaymentInput) (*models.PaymentBatch, error) {
	if input.Amount < 1 {
		return nil, errors.New("payment amount must be at least 1")
	}
	if input.Method == "" {
		input.Method = enums.PaymentMethodCash
	}
	if input.Source == "" {
		input.Source = enums.PaymentSourceManual
	}
	idemKey := uuid.New()
	if input.IdempotencyKey != nil && *input.IdempotencyKey != (uuid.UUID{}) {
		idemKey = *input.IdempotencyKey
	}

	var result *models.PaymentBatch
	var receiptBatchID int64
	var receiptChannels []string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		family, err := model.Query[models.Family]().WhereEq("id", input.Obligation.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		existing, err := model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", idemKey.String()).
			LockForUpdate().
			First(ctx)
		if err == nil {
			result = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		lockedOb, err := model.Query[models.CampaignObligation]().WhereEq("id", input.Obligation.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		campaign, err := model.Query[models.Campaign]().WhereEq("id", lockedOb.CampaignID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if campaign.Status != enums.CampaignStatusActive {
			return errors.New("payments can only be recorded for active campaigns")
		}

		if err := reconciliation.EnsureDateIsWritable(ctx, family.ID, input.PaidAt); err != nil {
			return err
		}

		remaining, err := ObligationRemainingAmount(ctx, &lockedOb)
		if err != nil {
			return err
		}
		if input.Amount > remaining {
			return fmt.Errorf("payment amount cannot exceed the remaining balance (%d)", remaining)
		}

		resolvedMembership := resolvePayerMembership(ctx, &lockedOb, input.PayingMembership)
		var payerMembershipID *int64
		if resolvedMembership != nil {
			id := resolvedMembership.ID
			payerMembershipID = &id
		}

		var maxReceipt int64
		lastBatch, err := model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			OrderByDesc("receipt_number").
			LockForUpdate().
			First(ctx)
		if err == nil {
			maxReceipt = lastBatch.ReceiptNumber
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		actorID := input.RecordedBy.ID
		batch := models.PaymentBatch{
			FamilyID:           family.ID,
			FamilyMembershipID: payerMembershipID,
			MemberName:         lockedOb.SubjectName,
			TotalAmount:        input.Amount,
			PaidAt:             input.PaidAt,
			Method:             input.Method,
			Source:             input.Source,
			Reference:          input.Reference,
			RecordedBy:         &actorID,
			Notes:              input.Notes,
			ReceiptNumber:      maxReceipt + 1,
			IdempotencyKey:     idemKey.String(),
		}
		if err := model.Create(ctx, &batch); err != nil {
			return err
		}
		if _, err := audit.RecordPaymentBatchPosted(ctx, &batch); err != nil {
			return err
		}

		alloc := models.CampaignPaymentAllocation{
			FamilyID:             family.ID,
			CampaignID:           campaign.ID,
			CampaignObligationID: lockedOb.ID,
			PaymentBatchID:       batch.ID,
			Amount:               input.Amount,
			PaidAt:               input.PaidAt,
			RecordedBy:           &actorID,
			Notes:                input.Notes,
		}
		if err := model.Create(ctx, &alloc); err != nil {
			return err
		}

		if resolvedMembership != nil && resolvedMembership.User != nil && input.Source != enums.PaymentSourceBackfill {
			waStatus := "unavailable"
			if resolvedMembership.User.HasVerifiedWhatsApp() {
				waStatus = "queued"
			}
			for _, ch := range []struct {
				channel string
				status  string
			}{
				{"mail", "queued"},
				{"whatsapp", waStatus},
			} {
				del := models.PaymentReceiptDelivery{
					PaymentBatchID: batch.ID,
					Channel:        ch.channel,
					Status:         ch.status,
				}
				if err := model.Create(ctx, &del); err != nil {
					return err
				}
			}
			receiptBatchID = batch.ID
			receiptChannels = []string{"mail"}
			if resolvedMembership.User.HasVerifiedWhatsApp() {
				receiptChannels = append(receiptChannels, "whatsapp")
			}
		}

		fid := family.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "campaign_payment.recorded",
			AuditableType: "campaign_payment_allocation",
			AuditableID:   alloc.ID,
			After: map[string]any{
				"campaign_id":            campaign.ID,
				"campaign_obligation_id": lockedOb.ID,
				"payment_batch_id":       batch.ID,
				"amount":                 input.Amount,
			},
		}); err != nil {
			return err
		}

		result = &batch
		return nil
	})
	if err != nil {
		return nil, err
	}

	if receiptBatchID > 0 && paymentReceiptDispatcher != nil {
		for _, ch := range receiptChannels {
			if dispatchErr := paymentReceiptDispatcher(ctx, receiptBatchID, ch); dispatchErr != nil {
				slog.WarnContext(ctx, "failed to dispatch campaign payment receipt job", "payment_batch_id", receiptBatchID, "channel", ch, "error", dispatchErr)
				now := date.Now(ctx).UTC()
				_, _ = db.Table("payment_receipt_deliveries").
					WhereEq("payment_batch_id", receiptBatchID).
					WhereEq("channel", ch).
					WhereEq("status", "queued").
					Update(ctx, db.Values{
						"status":     "failed",
						"failed_at":  now,
						"updated_at": now,
					})
			}
		}
	}

	return result, nil
}

func resolvePayerMembership(ctx context.Context, ob *models.CampaignObligation, paying *models.FamilyMembership) *models.FamilyMembership {
	if ob.FamilyMembershipID != nil {
		if m, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", ob.FamilyID).
			WhereEq("id", *ob.FamilyMembershipID).
			With("user").
			First(ctx); err == nil {
			return &m
		}
	}
	if paying != nil && paying.FamilyID == ob.FamilyID {
		_ = model.LoadMissing(ctx, paying, "user")
		return paying
	}
	if ob.HouseholdID != nil {
		household, err := model.Query[models.Household]().
			WhereEq("family_id", ob.FamilyID).
			WhereEq("id", *ob.HouseholdID).
			First(ctx)
		if err != nil {
			return nil
		}
		if household.PrimaryPayerMembershipID != nil {
			if primary, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", ob.FamilyID).
				WhereEq("id", *household.PrimaryPayerMembershipID).
				WhereNull("archived_at").
				With("user").
				First(ctx); err == nil {
				return &primary
			}
		}
		links, err := model.Query[models.HouseholdMembership]().
			WhereEq("household_id", household.ID).
			OrderBy("id").
			Get(ctx)
		if err == nil {
			for _, hm := range links {
				if m, err := model.Query[models.FamilyMembership]().
					WhereEq("family_id", ob.FamilyID).
					WhereEq("id", hm.FamilyMembershipID).
					WhereNull("archived_at").
					With("user").
					First(ctx); err == nil {
					return &m
				}
			}
		}
	}
	return nil
}

// ObligationRemainingAmount returns expected - effective paid - waived (clamped >= 0).
func ObligationRemainingAmount(ctx context.Context, ob *models.CampaignObligation) (int64, error) {
	paid, err := db.Table("campaign_payment_allocations").
		WhereEq("campaign_obligation_id", ob.ID).
		WhereRaw("NOT EXISTS (SELECT 1 FROM financial_reversals WHERE reversible_type = ? AND reversible_id = campaign_payment_allocations.payment_batch_id)", audit.MorphPaymentBatch).
		Sum[int64](ctx, "amount")
	if err != nil {
		return 0, err
	}
	waived, err := db.Table("campaign_obligation_waivers").
		WhereEq("campaign_obligation_id", ob.ID).
		Sum[int64](ctx, "amount")
	if err != nil {
		return 0, err
	}
	rem := ob.ExpectedAmount - paid - waived
	if rem < 0 {
		return 0, nil
	}
	return rem, nil
}
