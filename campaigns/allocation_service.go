package campaigns

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
	"app/reconciliation"
)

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
	err := db.Transaction(ctx, func(ctx context.Context) error {
		family, err := model.Query[models.Family]().WhereEq("id", input.Obligation.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		existing, err := model.Query[models.PaymentBatch]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", idemKey).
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

		var payerMembershipID *int64
		if input.PayingMembership != nil && input.PayingMembership.FamilyID == family.ID {
			id := input.PayingMembership.ID
			payerMembershipID = &id
		} else if lockedOb.FamilyMembershipID != nil {
			payerMembershipID = lockedOb.FamilyMembershipID
		} else if lockedOb.HouseholdID != nil {
			hm, err := model.Query[models.HouseholdMembership]().
				WhereEq("household_id", *lockedOb.HouseholdID).
				OrderBy("id").
				First(ctx)
			if err == nil {
				id := hm.FamilyMembershipID
				payerMembershipID = &id
			}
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
	return result, nil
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
