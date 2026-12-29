package expenses

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/models"
	"app/plans"
	"app/reconciliation"
)

// ErrForbidden is returned when the actor is not allowed to manage an expense request.
var ErrForbidden = errors.New("you are not authorized to perform this action on the expense request")

// SupportsApprovals returns true when the family is on an active Organization plan (or overridden to it).
func SupportsApprovals(ctx context.Context, family *models.Family) (bool, error) {
	if family == nil {
		return false, nil
	}
	if family.PlatformPlanOverride != nil {
		return family.PlatformPlanOverride.Slug == plans.Organization, nil
	}
	if family.PlatformPlanOverrideID != nil {
		p, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanOverrideID).First(ctx)
		if err == nil {
			return p.Slug == plans.Organization, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}

	var plan *models.PlatformPlan
	if family.PlatformPlan != nil {
		plan = family.PlatformPlan
	} else if family.PlatformPlanID != nil {
		p, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanID).First(ctx)
		if err == nil {
			plan = &p
		} else if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}

	if plan == nil || plan.Slug != plans.Organization || !family.HasActiveSubscription() {
		return false, nil
	}
	return family.CurrentPeriodEnd == nil || family.CurrentPeriodEnd.After(date.Now(ctx).UTC()), nil
}

// RequiredApprovals parses family expense_approval_settings and returns the number of independent approvals required for amount.
func RequiredApprovals(family *models.Family, amount int64) (int, error) {
	if family == nil || family.ExpenseApprovalSettings == nil || family.ExpenseApprovalSettings.V == nil {
		return 0, nil
	}
	settings := family.ExpenseApprovalSettings.V
	enabledRaw, hasEnabled := settings["enabled"]
	if hasEnabled {
		if b, ok := enabledRaw.(bool); ok && !b {
			return 0, nil
		}
	}
	enabled, okEnabled := enabledRaw.(bool)
	threshold, okThreshold := asPositiveInt64(settings["threshold"])
	approvers, okApprovers := asPositiveInt64(settings["approvers"])
	if !okEnabled || !enabled || !okThreshold || threshold < 1 || !okApprovers || approvers < 1 || approvers > 10 {
		return 0, errors.New("expense approval settings need the family owner's review")
	}

	if amount >= threshold {
		return int(approvers), nil
	}
	return 0, nil
}

// RequiredForRequest returns the maximum of the request's snapshotted requirement and current family policy.
func RequiredForRequest(family *models.Family, req *models.ExpenseRequest) (int, error) {
	policyReq, err := RequiredApprovals(family, req.Amount)
	if err != nil {
		return 0, err
	}
	if req.RequiredApprovals > policyReq {
		return req.RequiredApprovals, nil
	}
	return policyReq, nil
}

// ApprovedCount returns the count of independent approvals (excluding the requester).
func ApprovedCount(ctx context.Context, req *models.ExpenseRequest) (int, error) {
	q := model.Query[models.ExpenseApproval]().
		WhereEq("expense_request_id", req.ID).
		WhereEq("decision", "approved")
	if req.RequestedBy != nil {
		q = q.Where("user_id", "!=", *req.RequestedBy)
	} else {
		q = q.WhereNotNull("user_id")
	}
	return q.Count(ctx)
}

// EnsurePostingAllowed validates category ownership, approval governance, and reconciliation period writability.
func EnsurePostingAllowed(ctx context.Context, expense *models.Expense) error {
	if expense.FamilyID == nil {
		return errors.New("expense family_id is required")
	}
	familyID := *expense.FamilyID

	if expense.ExpenseCategoryID != nil {
		exists, err := model.Query[models.ExpenseCategory]().
			WhereEq("family_id", familyID).
			WhereEq("id", *expense.ExpenseCategoryID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("select an expense category belonging to this family")
		}
	}

	family, err := model.Query[models.Family]().WhereEq("id", familyID).LockForUpdate().First(ctx)
	if err != nil {
		return err
	}

	// Check Paystack provider fee posting path.
	if feeTxID, ok := providerFeeTransactionID(expense); ok {
		tx, err := model.Query[models.PaystackTransaction]().
			WhereEq("family_id", familyID).
			WhereEq("id", feeTxID).
			LockForUpdate().
			First(ctx)
		if err != nil {
			return errors.New("provider fee posting requires a verified contribution settlement")
		}
		respStatus := ""
		if tx.PaystackResponse != nil && tx.PaystackResponse.V != nil {
			if s, ok := tx.PaystackResponse.V["status"].(string); ok {
				respStatus = s
			}
		}
		if tx.Type != enums.TransactionTypeContribution ||
			tx.Status != enums.TransactionStatusVerified ||
			tx.VerifiedAt == nil ||
			tx.FeeExpenseID != nil ||
			tx.SettledAmountKobo == nil ||
			respStatus != "success" {
			return errors.New("provider fee posting requires a verified contribution settlement")
		}
		contribKobo := tx.ContributionAmountKobo()
		shortfall := contribKobo - *tx.SettledAmountKobo
		expectedFee := (shortfall + 99) / 100
		if shortfall <= 0 || expense.Amount != expectedFee ||
			expense.RecordedBy == nil || *expense.RecordedBy != tx.UserID ||
			expense.ExpenseRequestID != nil {
			return errors.New("the provider fee must match the verified settlement shortfall")
		}
		return reconciliation.EnsureDateIsWritable(ctx, familyID, expense.SpentAt)
	}

	required, err := RequiredApprovals(&family, expense.Amount)
	if err != nil {
		return err
	}
	if expense.ExpenseRequestID == nil && required == 0 {
		if expense.IdempotencyKey != nil {
			reserved, err := model.Query[models.ExpenseRequest]().
				WhereEq("family_id", familyID).
				WhereEq("idempotency_key", *expense.IdempotencyKey).
				Exists(ctx)
			if err != nil {
				return err
			}
			if reserved {
				return errors.New("this request is reserved for an expense request; record its payment from the request list")
			}
		}
		return reconciliation.EnsureDateIsWritable(ctx, familyID, expense.SpentAt)
	}

	if expense.ExpenseRequestID == nil {
		return errors.New("submit an expense request and obtain the required independent approvals before recording this expense")
	}

	req, err := model.Query[models.ExpenseRequest]().
		WhereEq("family_id", familyID).
		WhereEq("id", *expense.ExpenseRequestID).
		LockForUpdate().
		First(ctx)
	if err != nil {
		return errors.New("submit an expense request and obtain the required independent approvals before recording this expense")
	}
	if req.Status != "submitted" && req.Status != "approved" {
		return errors.New("submit an expense request and obtain the required independent approvals before recording this expense")
	}
	if !equalInt64Ptr(req.ExpenseCategoryID, expense.ExpenseCategoryID) ||
		req.Amount != expense.Amount ||
		req.Description != expense.Description ||
		req.SpentAt.String() != expense.SpentAt.String() {
		return errors.New("submit an expense request and obtain the required independent approvals before recording this expense")
	}

	approved, err := ApprovedCount(ctx, &req)
	if err != nil {
		return err
	}
	reqNeeded, err := RequiredForRequest(&family, &req)
	if err != nil {
		return err
	}
	if approved < reqNeeded {
		return errors.New("submit an expense request and obtain the required independent approvals before recording this expense")
	}
	alreadyPaid, err := model.Query[models.Expense]().WhereEq("expense_request_id", req.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if alreadyPaid {
		return errors.New("submit an expense request and obtain the required independent approvals before recording this expense")
	}

	return reconciliation.EnsureDateIsWritable(ctx, familyID, expense.SpentAt)
}

// PostExpense validates governance rules, creates the immutable Expense row, and records the audit event inside a transaction.
func PostExpense(ctx context.Context, expense *models.Expense) (*models.Expense, error) {
	var created *models.Expense
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := EnsurePostingAllowed(ctx, expense); err != nil {
			return err
		}
		if err := model.Create(ctx, expense); err != nil {
			return err
		}
		if _, err := audit.RecordExpensePosted(ctx, expense); err != nil {
			return err
		}
		created = expense
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// SubmitRequest snapshots the approval threshold under the caller's family lock.
func SubmitRequest(ctx context.Context, family *models.Family, req *models.ExpenseRequest) error {
	if !db.InTransaction(ctx) || req.FamilyID != family.ID || req.RequestedBy == nil {
		return ErrForbidden
	}
	required, err := RequiredApprovals(family, req.Amount)
	if err != nil {
		return err
	}
	req.RequiredApprovals = required
	req.Status = "submitted"
	if required == 0 {
		req.Status = "approved"
	}
	if err := model.Create(ctx, req); err != nil {
		return err
	}
	_, err = audit.Record(ctx, audit.Entry{
		FamilyID: &family.ID, ActorID: req.RequestedBy, Action: "expense_request.submitted",
		AuditableType: "expense_request", AuditableID: req.ID,
	})
	return err
}

// SubmitDraft submits a recurring expense draft request for approval.
func SubmitDraft(ctx context.Context, req *models.ExpenseRequest, actor *models.User) error {
	if err := authorizeOfficer(ctx, req.FamilyID, actor); err != nil {
		return err
	}
	if req.ExpenseTemplateID == nil {
		return errors.New("only template-generated drafts can be submitted with SubmitDraft")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		family, err := model.Query[models.Family]().WhereEq("id", req.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		ok, err := SupportsApprovals(ctx, &family)
		if err != nil {
			return err
		}
		if !ok {
			return ErrForbidden
		}
		locked, err := model.Query[models.ExpenseRequest]().WhereEq("id", req.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.Status != "draft" {
			return nil
		}
		required, err := RequiredApprovals(&family, locked.Amount)
		if err != nil {
			return err
		}
		status := "submitted"
		if required == 0 {
			status = "approved"
		}
		actorID := actor.ID
		if err := model.Update(ctx, &locked, db.Values{
			"requested_by":       actorID,
			"status":             status,
			"required_approvals": required,
			"updated_at":         date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}
		fid := family.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "expense_request.submitted",
			AuditableType: "expense_request",
			AuditableID:   locked.ID,
		})
		return err
	})
}

// Decide records an independent approval or rejection on an expense request.
func Decide(ctx context.Context, req *models.ExpenseRequest, actor *models.User, decision string, reason *string) error {
	if decision != "approved" && decision != "rejected" {
		return fmt.Errorf("invalid decision %q", decision)
	}
	if err := authorizeOfficer(ctx, req.FamilyID, actor); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		family, err := model.Query[models.Family]().WhereEq("id", req.FamilyID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		locked, err := model.Query[models.ExpenseRequest]().WhereEq("id", req.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if locked.RequestedBy != nil && *locked.RequestedBy == actor.ID {
			return errors.New("you cannot decide your own expense request")
		}

		prev, err := model.Query[models.ExpenseApproval]().
			WhereEq("expense_request_id", locked.ID).
			WhereEq("user_id", actor.ID).
			First(ctx)
		if err == nil {
			if prev.Decision != decision || !equalStrPtr(prev.Reason, reason) {
				return errors.New("your decision has already been recorded")
			}
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if locked.Status != "submitted" && locked.Status != "approved" {
			return errors.New("this request is no longer awaiting a decision")
		}
		alreadyPaid, err := model.Query[models.Expense]().WhereEq("expense_request_id", locked.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if alreadyPaid {
			return errors.New("this request is no longer awaiting a decision")
		}

		actorID := actor.ID
		approval := models.ExpenseApproval{
			FamilyID:         family.ID,
			ExpenseRequestID: locked.ID,
			UserID:           actorID,
			Decision:         decision,
			Reason:           reason,
		}
		if err := model.Create(ctx, &approval); err != nil {
			return err
		}

		nextStatus := "rejected"
		if decision == "approved" {
			cnt, err := ApprovedCount(ctx, &locked)
			if err != nil {
				return err
			}
			needed, err := RequiredForRequest(&family, &locked)
			if err != nil {
				return err
			}
			if cnt >= needed {
				nextStatus = "approved"
			} else {
				nextStatus = "submitted"
			}
		}

		if err := model.Update(ctx, &locked, db.Values{
			"status":     nextStatus,
			"updated_at": date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}

		fid := family.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "expense_request." + decision,
			AuditableType: "expense_approval",
			AuditableID:   approval.ID,
		})
		return err
	})
}

// Pay converts an approved expense request into an immutable posted Expense row.
func Pay(ctx context.Context, req *models.ExpenseRequest, actor *models.User) (*models.Expense, error) {
	if err := authorizeOfficer(ctx, req.FamilyID, actor); err != nil {
		return nil, err
	}

	var result *models.Expense
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", req.FamilyID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		locked, err := model.Query[models.ExpenseRequest]().WhereEq("id", req.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		existing, err := model.Query[models.Expense]().WhereEq("expense_request_id", locked.ID).First(ctx)
		if err == nil {
			result = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		fid := locked.FamilyID
		actorID := actor.ID
		key := locked.IdempotencyKey
		exp := models.Expense{
			FamilyID:          &fid,
			ExpenseRequestID:  &locked.ID,
			ExpenseCategoryID: locked.ExpenseCategoryID,
			Amount:            locked.Amount,
			Description:       locked.Description,
			SpentAt:           locked.SpentAt,
			RecordedBy:        &actorID,
			IdempotencyKey:    &key,
		}
		if err := EnsurePostingAllowed(ctx, &exp); err != nil {
			return err
		}
		if err := model.Create(ctx, &exp); err != nil {
			return err
		}
		if _, err := audit.RecordExpensePosted(ctx, &exp); err != nil {
			return err
		}
		if err := model.Update(ctx, &locked, db.Values{
			"status":     "paid",
			"updated_at": date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}
		if _, err := audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &actorID,
			Action:        "expense_request.paid",
			AuditableType: "expense_request",
			AuditableID:   locked.ID,
		}); err != nil {
			return err
		}

		result = &exp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func authorizeOfficer(ctx context.Context, familyID int64, actor *models.User) error {
	if actor == nil {
		return ErrForbidden
	}
	curFamilyID, ok := actor.CurrentFamilyIDOrDefault()
	if !ok || curFamilyID != familyID {
		return ErrForbidden
	}
	m, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", familyID).
		WhereEq("user_id", actor.ID).
		WhereNull("archived_at").
		First(ctx)
	if err != nil || !m.Role.CanRecordPayments() {
		return ErrForbidden
	}
	return nil
}

const paystackFeeKeyPrefix = "paystack-fee:"

// providerFeeUUIDPrefix marks deterministic 16-byte UUID idempotency keys
// encoding a Paystack transaction ID in the trailing 8 big-endian bytes so
// expenses.idempotency_key stays valid on both SQLite and PostgreSQL.
var providerFeeUUIDPrefix = [8]byte{'p', 'a', 'y', 'f', 'e', 'e', 0x00, 0x01}

// PaystackFeeIdempotencyKey encodes a positive Paystack transaction ID into a
// deterministic uuid.UUID recognized by providerFeeTransactionID.
func PaystackFeeIdempotencyKey(txID int64) uuid.UUID {
	var key uuid.UUID
	if txID <= 0 {
		return key
	}
	copy(key[:8], providerFeeUUIDPrefix[:])
	binary.BigEndian.PutUint64(key[8:], uint64(txID))
	return key
}

func parseProviderFeeKey(key string) (int64, bool) {
	raw, ok := strings.CutPrefix(strings.TrimSpace(key), paystackFeeKeyPrefix)
	if !ok || raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func providerFeeTransactionID(expense *models.Expense) (int64, bool) {
	if expense == nil || expense.IdempotencyKey == nil {
		return 0, false
	}
	key := *expense.IdempotencyKey
	if [8]byte(key[:8]) == providerFeeUUIDPrefix {
		raw := binary.BigEndian.Uint64(key[8:])
		if raw == 0 || raw > math.MaxInt64 {
			return 0, false
		}
		return int64(raw), true
	}
	return parseProviderFeeKey(key.String())
}

func asPositiveInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if n != math.Trunc(n) {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

func equalInt64Ptr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
