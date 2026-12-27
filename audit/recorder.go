package audit

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

type requestIDKey struct{}

// Morph types matching cac58cf Relation::morphMap.
const (
	MorphExpense                  = "expense"
	MorphFamilyMembership         = "family_membership"
	MorphFamilyGoal               = "family_goal"
	MorphFamilyCategoryAssignment = "family_category_assignment"
	MorphFinancialReversal        = "financial_reversal"
	MorphFundAdjustment           = "fund_adjustment"
	MorphPaymentBatch             = "payment_batch"
	MorphPaystackTransaction      = "paystack_transaction"
	MorphProviderSettlementGroup  = "provider_settlement_group"
)

// WithRequestID attaches a correlation request UUID to ctx so all audit and reversal rows share it.
func WithRequestID(ctx context.Context, id uuid.UUID) context.Context {
	if id == (uuid.UUID{}) {
		id = uuid.New()
	}
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the correlation UUID bound to ctx, or generates a fresh UUID when unset.
func RequestID(ctx context.Context) uuid.UUID {
	if id, ok := ctx.Value(requestIDKey{}).(uuid.UUID); ok && id != (uuid.UUID{}) {
		return id
	}
	return uuid.New()
}

// Entry specifies the fields for an append-only audit event.
type Entry struct {
	FamilyID      *int64
	ActorID       *int64
	Action        string
	AuditableType string
	AuditableID   int64
	Before        map[string]any
	After         map[string]any
	Metadata      map[string]any
}

// Record inserts an immutable AuditEvent row. If ActorID is nil, it falls back to the authenticated user in ctx.
func Record(ctx context.Context, entry Entry) (*models.AuditEvent, error) {
	actorID := entry.ActorID
	if actorID == nil && auth.ID(ctx) != "" {
		if user := auth.User[models.User](ctx); user != nil {
			id := user.ID
			actorID = &id
		}
	}

	ev := models.AuditEvent{
		FamilyID:      entry.FamilyID,
		ActorID:       actorID,
		Action:        entry.Action,
		AuditableType: entry.AuditableType,
		AuditableID:   entry.AuditableID,
		RequestID:     RequestID(ctx),
		Before:        wrapJSONMap(entry.Before),
		After:         wrapJSONMap(entry.After),
		Metadata:      wrapJSONMap(entry.Metadata),
		CreatedAt:     time.Now().UTC(),
	}

	if err := model.Create(ctx, &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

// RecordPaymentBatchPosted mirrors PaymentBatchObserver::created.
func RecordPaymentBatchPosted(ctx context.Context, batch *models.PaymentBatch) (*models.AuditEvent, error) {
	fid := batch.FamilyID
	return Record(ctx, Entry{
		FamilyID:      &fid,
		ActorID:       batch.RecordedBy,
		Action:        "payment.posted",
		AuditableType: MorphPaymentBatch,
		AuditableID:   batch.ID,
		After: map[string]any{
			"family_membership_id": batch.FamilyMembershipID,
			"total_amount":         batch.TotalAmount,
			"paid_at":              batch.PaidAt.String(),
			"method":               string(batch.Method),
			"source":               string(batch.Source),
			"reference":            batch.Reference,
			"receipt_number":       batch.ReceiptNumber,
		},
	})
}

// RecordExpensePosted mirrors ExpenseObserver::created.
func RecordExpensePosted(ctx context.Context, expense *models.Expense) (*models.AuditEvent, error) {
	return Record(ctx, Entry{
		FamilyID:      expense.FamilyID,
		ActorID:       expense.RecordedBy,
		Action:        "expense.posted",
		AuditableType: MorphExpense,
		AuditableID:   expense.ID,
		After: map[string]any{
			"expense_category_id": expense.ExpenseCategoryID,
			"amount":              expense.Amount,
			"description":         expense.Description,
			"spent_at":            expense.SpentAt.String(),
		},
	})
}

// RecordFundAdjustmentPosted mirrors FundAdjustmentObserver::created.
func RecordFundAdjustmentPosted(ctx context.Context, adjustment *models.FundAdjustment) (*models.AuditEvent, error) {
	return Record(ctx, Entry{
		FamilyID:      adjustment.FamilyID,
		ActorID:       adjustment.RecordedBy,
		Action:        "fund_adjustment.posted",
		AuditableType: MorphFundAdjustment,
		AuditableID:   adjustment.ID,
		After: map[string]any{
			"amount":      adjustment.Amount,
			"description": adjustment.Description,
			"recorded_at": adjustment.RecordedAt.String(),
		},
	})
}

// RecordFinancialReversal mirrors FinancialReversalObserver::created.
func RecordFinancialReversal(ctx context.Context, reversal *models.FinancialReversal) (*models.AuditEvent, error) {
	action := "financial.reversed"
	if reversal.ReplacementID != nil {
		action = "financial.corrected"
	}
	fid := reversal.FamilyID
	return Record(ctx, Entry{
		FamilyID:      &fid,
		ActorID:       reversal.ReversedBy,
		Action:        action,
		AuditableType: MorphFinancialReversal,
		AuditableID:   reversal.ID,
		After: map[string]any{
			"reversible_type":  reversal.ReversibleType,
			"reversible_id":    reversal.ReversibleID,
			"replacement_type": reversal.ReplacementType,
			"replacement_id":   reversal.ReplacementID,
			"reason":           reversal.Reason,
		},
	})
}

// RecordMembershipCreated mirrors FamilyMembershipObserver::created.
func RecordMembershipCreated(ctx context.Context, m *models.FamilyMembership) (*models.AuditEvent, error) {
	fid := m.FamilyID
	return Record(ctx, Entry{
		FamilyID:      &fid,
		Action:        "membership.created",
		AuditableType: MorphFamilyMembership,
		AuditableID:   m.ID,
		After:         membershipSnapshot(m),
	})
}

// RecordMembershipUpdated mirrors FamilyMembershipObserver::updated.
func RecordMembershipUpdated(ctx context.Context, before, after *models.FamilyMembership) (*models.AuditEvent, error) {
	action := "membership.updated"
	beforeArchived := before != nil && before.ArchivedAt != nil
	afterArchived := after.ArchivedAt != nil
	if !beforeArchived && afterArchived {
		action = "membership.archived"
	} else if beforeArchived && !afterArchived {
		action = "membership.restored"
	}

	fid := after.FamilyID
	var beforeSnap map[string]any
	if before != nil {
		beforeSnap = membershipSnapshot(before)
	}

	return Record(ctx, Entry{
		FamilyID:      &fid,
		Action:        action,
		AuditableType: MorphFamilyMembership,
		AuditableID:   after.ID,
		Before:        beforeSnap,
		After:         membershipSnapshot(after),
	})
}

// RecordCategoryAssigned mirrors FamilyMembershipCategoryAssignmentObserver::created.
func RecordCategoryAssigned(ctx context.Context, familyID int64, a *models.FamilyMembershipCategoryAssignment) (*models.AuditEvent, error) {
	var effectiveUntil *string
	if a.EffectiveUntil != nil {
		s := a.EffectiveUntil.String()
		effectiveUntil = &s
	}
	return Record(ctx, Entry{
		FamilyID:      &familyID,
		ActorID:       a.AssignedBy,
		Action:        "membership.category_assigned",
		AuditableType: MorphFamilyCategoryAssignment,
		AuditableID:   a.ID,
		After: map[string]any{
			"family_membership_id": a.FamilyMembershipID,
			"family_category_id":   a.FamilyCategoryID,
			"effective_from":       a.EffectiveFrom.String(),
			"effective_until":      effectiveUntil,
		},
	})
}

// RecordPaystackInitiated mirrors PaystackTransactionObserver::created.
func RecordPaystackInitiated(ctx context.Context, tx *models.PaystackTransaction) (*models.AuditEvent, error) {
	fid := tx.FamilyID
	uid := tx.UserID
	return Record(ctx, Entry{
		FamilyID:      &fid,
		ActorID:       &uid,
		Action:        "paystack.initiated",
		AuditableType: MorphPaystackTransaction,
		AuditableID:   tx.ID,
		After:         paystackSnapshot(tx),
	})
}

// RecordPaystackStateChanged mirrors PaystackTransactionObserver::updated.
func RecordPaystackStateChanged(ctx context.Context, prevStatus string, prevBatchID *int64, tx *models.PaystackTransaction) (*models.AuditEvent, error) {
	fid := tx.FamilyID
	return Record(ctx, Entry{
		FamilyID:      &fid,
		Action:        "paystack.state_changed",
		AuditableType: MorphPaystackTransaction,
		AuditableID:   tx.ID,
		Before: map[string]any{
			"status":           prevStatus,
			"payment_batch_id": prevBatchID,
		},
		After: paystackSnapshot(tx),
	})
}

func membershipSnapshot(m *models.FamilyMembership) map[string]any {
	return map[string]any{
		"display_name":       m.DisplayNameValue,
		"role":               string(m.Role),
		"family_category_id": m.FamilyCategoryID,
		"archived_at":        formatTimePtr(m.ArchivedAt),
		"archived_by":        m.ArchivedBy,
		"archive_reason":     m.ArchiveReason,
	}
}

func paystackSnapshot(tx *models.PaystackTransaction) map[string]any {
	return map[string]any{
		"reference":         tx.Reference,
		"status":            string(tx.Status),
		"amount":            tx.Amount,
		"gross_amount_kobo": tx.GrossAmountKobo,
		"payment_batch_id":  tx.PaymentBatchID,
		"fee_expense_id":    tx.FeeExpenseID,
		"verified_at":       formatTimePtr(tx.VerifiedAt),
		"allocated_at":      formatTimePtr(tx.AllocatedAt),
		"failed_at":         formatTimePtr(tx.FailedAt),
		"failure_reason":    tx.FailureReason,
	}
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func wrapJSONMap(m map[string]any) *db.JSON[map[string]any] {
	if m == nil {
		return nil
	}
	return &db.JSON[map[string]any]{V: m}
}
