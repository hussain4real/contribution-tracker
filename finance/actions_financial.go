package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/campaigns"
	"app/enums"
	"app/models"
	"app/reconciliation"
)

// ReversePaymentBatch records an append-only FinancialReversal for a PaymentBatch.
func ReversePaymentBatch(ctx context.Context, batch *models.PaymentBatch, actor *models.User, reason string, replacement *models.PaymentBatch) (*models.FinancialReversal, error) {
	trimmed := strings.TrimSpace(reason)
	var result *models.FinancialReversal

	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.PaymentBatch]().WhereEq("id", batch.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		existing, err := model.Query[models.FinancialReversal]().
			WhereEq("reversible_type", audit.MorphPaymentBatch).
			WhereEq("reversible_id", locked.ID).
			First(ctx)
		if err == nil {
			result = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if trimmed == "" {
			return errors.New("a reversal reason is required")
		}
		if err := reconciliation.EnsureDateIsWritable(ctx, locked.FamilyID, locked.PaidAt); err != nil {
			return err
		}

		linked, err := model.Query[models.ReconciliationLink]().
			WhereEq("reconcilable_type", audit.MorphPaymentBatch).
			WhereEq("reconcilable_id", locked.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if linked {
			return errors.New("remove reconciliation links before reversing this payment receipt")
		}

		ptx, ptxErr := model.Query[models.PaystackTransaction]().
			WhereEq("payment_batch_id", locked.ID).
			LockForUpdate().
			First(ctx)
		if ptxErr == nil {
			settled, err := model.Query[models.ProviderSettlementItem]().
				WhereEq("paystack_transaction_id", ptx.ID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if settled {
				return errors.New("a settled Paystack receipt cannot be reversed")
			}
		} else if !errors.Is(ptxErr, sql.ErrNoRows) {
			return ptxErr
		}

		var replType *string
		var replID *int64
		if replacement != nil {
			if replacement.FamilyID != locked.FamilyID {
				return errors.New("a replacement receipt must belong to the same family")
			}
			rt := audit.MorphPaymentBatch
			rid := replacement.ID
			replType = &rt
			replID = &rid
		}

		actorID := actor.ID
		rev := models.FinancialReversal{
			FamilyID:        locked.FamilyID,
			ReversibleType:  audit.MorphPaymentBatch,
			ReversibleID:    locked.ID,
			ReplacementType: replType,
			ReplacementID:   replID,
			Reason:          trimmed,
			ReversedBy:      &actorID,
			RequestID:       audit.RequestID(ctx),
		}
		if err := model.Create(ctx, &rev); err != nil {
			return err
		}
		if _, err := audit.RecordFinancialReversal(ctx, &rev); err != nil {
			return err
		}

		if ptxErr == nil {
			if err := model.Update(ctx, &ptx, db.Values{
				"status":     enums.TransactionStatusReversed,
				"updated_at": date.Now(ctx).UTC(),
			}); err != nil {
				return err
			}
		}

		result = &rev
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CorrectPaymentBatch creates a replacement batch and reverses the original in one transaction.
func CorrectPaymentBatch(ctx context.Context, original *models.PaymentBatch, actor *models.User, reason string, amount int64, paidAt date.Date, method enums.PaymentMethod, reference, notes *string, targetYear, targetMonth *int64, idempotencyKey string) (*models.PaymentBatch, error) {
	var replacement *models.PaymentBatch
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if original.FamilyMembershipID == nil {
			return errors.New("the original receipt has no member available for correction")
		}
		membership, err := model.Query[models.FamilyMembership]().
			WhereEq("id", *original.FamilyMembershipID).
			With("user").
			First(ctx)
		if err != nil || membership.User == nil {
			return errors.New("the original receipt has no member available for correction")
		}
		family, err := model.Query[models.Family]().WhereEq("id", original.FamilyID).First(ctx)
		if err != nil {
			return err
		}

		rep, err := CreateBatch(ctx, CreateBatchInput{
			Member:         membership.User,
			Family:         &family,
			RecordedBy:     actor,
			Amount:         amount,
			PaidAt:         paidAt,
			Method:         method,
			Source:         enums.PaymentSourceCorrection,
			Reference:      reference,
			Notes:          notes,
			TargetYear:     targetYear,
			TargetMonth:    targetMonth,
			IdempotencyKey: idempotencyKey,
			Replaces:       original,
		})
		if err != nil {
			return err
		}
		if _, err := ReversePaymentBatch(ctx, original, actor, reason, rep); err != nil {
			return err
		}
		replacement = rep
		return nil
	})
	if err != nil {
		return nil, err
	}
	return replacement, nil
}

// ReverseFundAdjustment creates an append-only FinancialReversal for an immutable FundAdjustment.
func ReverseFundAdjustment(ctx context.Context, adj *models.FundAdjustment, actor *models.User, reason string, replacement *models.FundAdjustment) (*models.FinancialReversal, error) {
	trimmed := strings.TrimSpace(reason)
	var result *models.FinancialReversal

	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.FundAdjustment]().WhereEq("id", adj.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.FamilyID == nil {
			return errors.New("fund adjustment family_id is required")
		}
		familyID := *locked.FamilyID

		existing, err := model.Query[models.FinancialReversal]().
			WhereEq("reversible_type", audit.MorphFundAdjustment).
			WhereEq("reversible_id", locked.ID).
			First(ctx)
		if err == nil {
			result = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if trimmed == "" {
			return errors.New("a reversal reason is required")
		}
		if err := reconciliation.EnsureDateIsWritable(ctx, familyID, locked.RecordedAt); err != nil {
			return err
		}

		linked, err := model.Query[models.ReconciliationLink]().
			WhereEq("reconcilable_type", audit.MorphFundAdjustment).
			WhereEq("reconcilable_id", locked.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if linked {
			return errors.New("remove reconciliation links before reversing this fund adjustment")
		}

		var replType *string
		var replID *int64
		if replacement != nil {
			if replacement.FamilyID == nil || *replacement.FamilyID != familyID {
				return errors.New("a replacement adjustment must belong to the same family")
			}
			rt := audit.MorphFundAdjustment
			rid := replacement.ID
			replType = &rt
			replID = &rid
		}

		actorID := actor.ID
		rev := models.FinancialReversal{
			FamilyID:        familyID,
			ReversibleType:  audit.MorphFundAdjustment,
			ReversibleID:    locked.ID,
			ReplacementType: replType,
			ReplacementID:   replID,
			Reason:          trimmed,
			ReversedBy:      &actorID,
			RequestID:       audit.RequestID(ctx),
		}
		if err := model.Create(ctx, &rev); err != nil {
			return err
		}
		if _, err := audit.RecordFinancialReversal(ctx, &rev); err != nil {
			return err
		}
		result = &rev
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CorrectFundAdjustment posts a replacement FundAdjustment and reverses the original in one transaction.
func CorrectFundAdjustment(ctx context.Context, original *models.FundAdjustment, actor *models.User, reason string, amount int64, description string, recordedAt date.Date) (*models.FundAdjustment, error) {
	var replacement *models.FundAdjustment
	err := db.Transaction(ctx, func(ctx context.Context) error {
		actorID := actor.ID
		rep := models.FundAdjustment{
			FamilyID:    original.FamilyID,
			BranchID:    original.BranchID,
			Amount:      amount,
			Description: description,
			RecordedAt:  recordedAt,
			RecordedBy:  &actorID,
		}
		if err := model.Create(ctx, &rep); err != nil {
			return err
		}
		if _, err := audit.RecordFundAdjustmentPosted(ctx, &rep); err != nil {
			return err
		}
		if _, err := ReverseFundAdjustment(ctx, original, actor, reason, &rep); err != nil {
			return err
		}
		replacement = &rep
		return nil
	})
	if err != nil {
		return nil, err
	}
	return replacement, nil
}

// ApprovePaymentProof approves a pending payment proof, creates its PaymentBatch (or campaign allocation), and audits it.
func ApprovePaymentProof(ctx context.Context, proof *models.PaymentProof, reviewer *models.User) (*models.PaymentBatch, error) {
	return approvePaymentProof(ctx, proof, reviewer, nil)
}

// ApproveReviewedProof also checks the contribution allocation shown before confirmation.
func ApproveReviewedProof(ctx context.Context, proof *models.PaymentProof, reviewer *models.User, allocations []AllocationLine) (*models.PaymentBatch, error) {
	if len(allocations) == 0 {
		return nil, errors.New("review the allocation before approving this proof")
	}
	return approvePaymentProof(ctx, proof, reviewer, allocations)
}

func approvePaymentProof(ctx context.Context, proof *models.PaymentProof, reviewer *models.User, allocations []AllocationLine) (*models.PaymentBatch, error) {
	var result *models.PaymentBatch
	err := db.Transaction(ctx, func(ctx context.Context) error {
		lockedProof, err := model.Query[models.PaymentProof]().
			WhereEq("id", proof.ID).
			With("submitter").
			With("membership").
			LockForUpdate().
			First(ctx)
		if err != nil {
			return err
		}
		if allocations != nil && (lockedProof.TargetType != "contribution" || lockedProof.CampaignObligationID != nil || lockedProof.SubmittedBy == reviewer.ID || lockedProof.FamilyID != proof.FamilyID) {
			return errors.New("the proof is not eligible for this review")
		}
		if lockedProof.Status == enums.PaymentProofStatusApproved && lockedProof.PaymentBatchID != nil {
			batch, err := model.Query[models.PaymentBatch]().WhereEq("id", *lockedProof.PaymentBatchID).First(ctx)
			if err != nil {
				return err
			}
			result = &batch
			return nil
		}
		if lockedProof.Status != enums.PaymentProofStatusPending {
			return errors.New("only pending payment proofs can be approved")
		}
		if !lockedProof.Ready {
			return errors.New("the uploaded proof document is not ready")
		}

		family, err := model.Query[models.Family]().WhereEq("id", lockedProof.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if family.IsArchived() {
			return errors.New("cannot approve payment proofs for an archived family")
		}
		if err := reconciliation.EnsureDateIsWritable(ctx, family.ID, lockedProof.PaidAt); err != nil {
			return err
		}

		notes := lockedProof.Notes
		if notes == nil {
			n := fmt.Sprintf("Approved payment proof #%d", lockedProof.ID)
			notes = &n
		}

		var batch *models.PaymentBatch
		if lockedProof.TargetType == "campaign_obligation" && lockedProof.CampaignObligationID != nil {
			ob, err := model.Query[models.CampaignObligation]().
				WhereEq("family_id", family.ID).
				WhereEq("id", *lockedProof.CampaignObligationID).
				First(ctx)
			if err != nil {
				return err
			}
			idKey := uuid.New()
			batch, err = campaigns.RecordPayment(ctx, campaigns.RecordPaymentInput{
				Obligation:       &ob,
				Amount:           lockedProof.Amount,
				PaidAt:           lockedProof.PaidAt,
				RecordedBy:       reviewer,
				Method:           lockedProof.Method,
				Source:           enums.PaymentSourceManual,
				Reference:        lockedProof.Reference,
				Notes:            notes,
				IdempotencyKey:   &idKey,
				PayingMembership: lockedProof.Membership,
			})
			if err != nil {
				return err
			}
		} else {
			if lockedProof.Submitter == nil {
				return errors.New("payment proof submitter could not be resolved")
			}
			batch, err = CreateBatch(ctx, CreateBatchInput{
				Member:              lockedProof.Submitter,
				Family:              &family,
				RecordedBy:          reviewer,
				Amount:              lockedProof.Amount,
				PaidAt:              lockedProof.PaidAt,
				Method:              lockedProof.Method,
				Source:              enums.PaymentSourceManual,
				Reference:           lockedProof.Reference,
				Notes:               notes,
				IdempotencyKey:      fmt.Sprintf("proof:%d", lockedProof.ID),
				ExpectedAllocations: allocations,
			})
			if err != nil {
				return err
			}
		}

		now := date.Now(ctx).UTC()
		reviewerID := reviewer.ID
		if err := model.Update(ctx, &lockedProof, db.Values{
			"status":           enums.PaymentProofStatusApproved,
			"reviewed_by":      reviewerID,
			"reviewed_at":      now,
			"payment_batch_id": batch.ID,
			"updated_at":       now,
		}); err != nil {
			return err
		}

		fid := family.ID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &reviewerID,
			Action:        "payment_proof.approved",
			AuditableType: "payment_proof",
			AuditableID:   lockedProof.ID,
			Before:        map[string]any{"status": string(enums.PaymentProofStatusPending)},
			After: map[string]any{
				"status":           string(enums.PaymentProofStatusApproved),
				"payment_batch_id": batch.ID,
			},
		}); err != nil {
			return err
		}

		result = batch
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RejectPaymentProof marks a pending payment proof rejected with a reason and audit event.
func RejectPaymentProof(ctx context.Context, proof *models.PaymentProof, reviewer *models.User, reason string) (*models.PaymentProof, error) {
	var result *models.PaymentProof
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.PaymentProof]().WhereEq("id", proof.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status != enums.PaymentProofStatusPending {
			return errors.New("only pending payment proofs can be rejected")
		}

		cleanReason := strings.TrimSpace(reason)
		now := date.Now(ctx).UTC()
		reviewerID := reviewer.ID
		if err := model.Update(ctx, &locked, db.Values{
			"status":           enums.PaymentProofStatusRejected,
			"reviewed_by":      reviewerID,
			"reviewed_at":      now,
			"rejection_reason": cleanReason,
			"updated_at":       now,
		}); err != nil {
			return err
		}

		fid := locked.FamilyID
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &reviewerID,
			Action:        "payment_proof.rejected",
			AuditableType: "payment_proof",
			AuditableID:   locked.ID,
			Before:        map[string]any{"status": string(enums.PaymentProofStatusPending)},
			After: map[string]any{
				"status":           string(enums.PaymentProofStatusRejected),
				"rejection_reason": cleanReason,
			},
		}); err != nil {
			return err
		}

		result = &locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
