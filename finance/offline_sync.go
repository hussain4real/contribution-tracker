package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/enums"
	"app/expenses"
	"app/models"
	"app/reconciliation"
)

// OfflineSyncRecord describes the synced record returned to the offline client queue.
type OfflineSyncRecord struct {
	ID     int64  `json:"id"`
	Type   string `json:"type"`
	Label  string `json:"label"`
	Amount int64  `json:"amount"`
}

// OfflineSyncBody is the response JSON body for an offline mutation sync attempt.
type OfflineSyncBody struct {
	Status    string              `json:"status"`
	Duplicate bool                `json:"duplicate,omitempty"`
	Code      string              `json:"code,omitempty"`
	Message   string              `json:"message,omitempty"`
	Errors    map[string][]string `json:"errors,omitempty"`
	Record    *OfflineSyncRecord  `json:"record,omitempty"`
}

// OfflineSyncResult bundles HTTP status code and response body.
type OfflineSyncResult struct {
	HTTPStatus int             `json:"http_status"`
	Body       OfflineSyncBody `json:"body"`
}

// SyncOfflineMutation executes one offline manual mutation with membership checks, idempotency, and period guards.
func SyncOfflineMutation(ctx context.Context, user *models.User, family *models.Family, clientRequestID string, mutType enums.OfflineMutationType, payload map[string]any) OfflineSyncResult {
	m, err := activeMembership(ctx, user, family.ID)
	if err != nil || m == nil {
		return offlineConflict(http.StatusForbidden, "forbidden", "You are no longer an active member of this family.")
	}

	switch mutType {
	case enums.OfflineMutationTypeManualPayment:
		return syncManualPayment(ctx, user, family, m, clientRequestID, payload)
	case enums.OfflineMutationTypeExpense:
		return syncExpense(ctx, user, family, m, clientRequestID, payload)
	case enums.OfflineMutationTypeFundAdjustment:
		return syncFundAdjustment(ctx, user, family, m, clientRequestID, payload)
	default:
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", fmt.Sprintf("Unsupported offline mutation type %q.", mutType))
	}
}

var (
	errOfflineIdempotencyMismatch = errors.New("offline idempotency mismatch")
	errOfflineForbidden           = errors.New("offline forbidden")
)

func syncManualPayment(ctx context.Context, user *models.User, family *models.Family, m *models.FamilyMembership, reqID string, payload map[string]any) OfflineSyncResult {
	if !membershipHasPerm(m, enums.FamilyPermissionPaymentsRecord) {
		return offlineConflict(http.StatusForbidden, "forbidden", "You do not have permission to record payments.")
	}

	memberID, ok := payloadInt64(payload, "member_id")
	amount, okAmt := payloadInt64(payload, "amount")
	paidAtStr := payloadString(payload, "paid_at")
	if !ok || !okAmt || amount < 1 || paidAtStr == "" {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "member_id, positive amount, and paid_at are required.")
	}
	paidAt, err := date.Parse(paidAtStr)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Invalid paid_at date.")
	}

	method := enums.PaymentMethodCash
	if rawMethod := strings.TrimSpace(payloadString(payload, "method")); rawMethod != "" {
		method = enums.PaymentMethod(rawMethod)
		if !method.Valid() {
			return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Invalid payment method.")
		}
	}
	ref := payloadOptString(payload, "reference")
	notes := payloadOptString(payload, "notes")
	var targetYear, targetMonth *int64
	if y, ok := payloadInt64(payload, "target_year"); ok {
		targetYear = &y
	}
	if mo, ok := payloadInt64(payload, "target_month"); ok {
		targetMonth = &mo
	}

	existing, err := model.Query[models.PaymentBatch]().
		WhereEq("family_id", family.ID).
		WhereEq("idempotency_key", reqID).
		With("membership").
		First(ctx)
	if err == nil {
		matches := existing.Membership != nil && existing.Membership.UserID == memberID &&
			existing.TotalAmount == amount &&
			existing.PaidAt.String() == paidAt.String() &&
			existing.RecordedBy != nil && *existing.RecordedBy == user.ID &&
			existing.Method == method &&
			equalStrPtr(existing.Reference, ref) &&
			equalStrPtr(existing.Notes, notes)
		if !matches {
			return offlineConflict(http.StatusConflict, "idempotency_mismatch", "This offline request ID was already used for a different payment.")
		}
		return OfflineSyncResult{
			HTTPStatus: http.StatusOK,
			Body: OfflineSyncBody{
				Status:    "completed",
				Duplicate: true,
				Record: &OfflineSyncRecord{
					ID:     existing.ID,
					Type:   audit.MorphPaymentBatch,
					Label:  fmt.Sprintf("Receipt #%d", existing.ReceiptNumber),
					Amount: existing.TotalAmount,
				},
			},
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}

	member, memberErr := model.Query[models.User]().WhereEq("id", memberID).First(ctx)
	memberMembership, memErr := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", memberID).
		WhereNull("archived_at").
		First(ctx)
	if memberErr != nil || memErr != nil {
		return offlineConflict(http.StatusConflict, "archived_member", "The selected member is archived or no longer active in this family.")
	}

	if err := EnsureBranchAccessible(ctx, user, family, memberMembership.PrimaryBranchID, false); err != nil {
		return offlineConflict(http.StatusForbidden, "forbidden", "You do not have permission to record payments for members in this branch.")
	}

	batch, err := CreateBatch(ctx, CreateBatchInput{
		Member:         &member,
		Family:         family,
		RecordedBy:     user,
		Amount:         amount,
		PaidAt:         paidAt,
		Method:         method,
		Source:         enums.PaymentSourceManual,
		Reference:      ref,
		Notes:          notes,
		TargetYear:     targetYear,
		TargetMonth:    targetMonth,
		IdempotencyKey: reqID,
	})
	if err != nil {
		if errors.Is(err, ErrPaymentIdempotencyMismatch) {
			return offlineConflict(http.StatusConflict, "idempotency_mismatch", "This offline request ID was already used for a different payment.")
		}
		if errors.Is(err, reconciliation.ErrClosedFinancialPeriod) {
			return offlineConflict(http.StatusConflict, "closed_period", err.Error())
		}
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}

	return OfflineSyncResult{
		HTTPStatus: http.StatusOK,
		Body: OfflineSyncBody{
			Status: "completed",
			Record: &OfflineSyncRecord{
				ID:     batch.ID,
				Type:   audit.MorphPaymentBatch,
				Label:  fmt.Sprintf("Receipt #%d", batch.ReceiptNumber),
				Amount: batch.TotalAmount,
			},
		},
	}
}

func syncExpense(ctx context.Context, user *models.User, family *models.Family, m *models.FamilyMembership, reqID string, payload map[string]any) OfflineSyncResult {
	if !membershipHasPerm(m, enums.FamilyPermissionExpensesRecord) {
		return offlineConflict(http.StatusForbidden, "forbidden", "You do not have permission to record expenses.")
	}

	parsedUUID, err := uuid.Parse(reqID)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "A valid UUID client_request_id is required.")
	}
	keyStr := parsedUUID.String()

	amount, okAmt := payloadInt64(payload, "amount")
	desc := strings.TrimSpace(payloadString(payload, "description"))
	spentAtStr := payloadString(payload, "spent_at")
	if !okAmt || amount < 1 || desc == "" || spentAtStr == "" {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Positive amount, description, and spent_at are required.")
	}
	spentAt, err := date.Parse(spentAtStr)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Invalid spent_at date.")
	}

	var catID *int64
	if id, ok := payloadInt64(payload, "expense_category_id"); ok && id > 0 {
		exists, err := model.Query[models.ExpenseCategory]().
			WhereEq("family_id", family.ID).
			WhereEq("id", id).
			Exists(ctx)
		if err != nil {
			return offlineConflict(http.StatusConflict, "validation_error", err.Error())
		}
		if !exists {
			return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "The selected expense category does not belong to this family.")
		}
		catID = &id
	}
	var reqBranch *int64
	if id, ok := payloadInt64(payload, "branch_id"); ok && id > 0 {
		reqBranch = &id
	}

	existing, err := model.Query[models.Expense]().
		WhereEq("family_id", family.ID).
		WhereEq("idempotency_key", keyStr).
		First(ctx)
	if err == nil {
		return expenseReplayResult(&existing, user.ID, amount, catID, desc, spentAt)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}

	reserved, err := model.Query[models.ExpenseRequest]().
		WhereEq("family_id", family.ID).
		WhereEq("idempotency_key", keyStr).
		Exists(ctx)
	if err != nil {
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}
	if reserved {
		return offlineConflict(http.StatusConflict, "idempotency_mismatch", "This offline request ID already belongs to an expense request.")
	}

	branchID, err := ResolveWriteBranchID(ctx, user, family, reqBranch, nil)
	if err != nil {
		return offlineConflict(http.StatusForbidden, "forbidden", err.Error())
	}

	fid := family.ID
	actorID := user.ID
	exp := models.Expense{
		FamilyID:          &fid,
		BranchID:          branchID,
		ExpenseCategoryID: catID,
		Amount:            amount,
		Description:       desc,
		SpentAt:           spentAt,
		RecordedBy:        &actorID,
		IdempotencyKey:    &parsedUUID,
	}
	posted, err := expenses.PostExpense(ctx, &exp)
	if err != nil {
		if errors.Is(err, reconciliation.ErrClosedFinancialPeriod) {
			return offlineConflict(http.StatusConflict, "closed_period", err.Error())
		}
		if concurrent, lookupErr := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyStr).
			First(ctx); lookupErr == nil {
			return expenseReplayResult(&concurrent, user.ID, amount, catID, desc, spentAt)
		}
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}

	return OfflineSyncResult{
		HTTPStatus: http.StatusOK,
		Body: OfflineSyncBody{
			Status: "completed",
			Record: &OfflineSyncRecord{
				ID:     posted.ID,
				Type:   audit.MorphExpense,
				Label:  posted.Description,
				Amount: posted.Amount,
			},
		},
	}
}

func expenseReplayResult(existing *models.Expense, actorID, amount int64, catID *int64, desc string, spentAt date.Date) OfflineSyncResult {
	matches := existing.RecordedBy != nil && *existing.RecordedBy == actorID &&
		existing.Amount == amount &&
		equalOptInt64(existing.ExpenseCategoryID, catID) &&
		existing.Description == desc &&
		existing.SpentAt.String() == spentAt.String()
	if !matches {
		return offlineConflict(http.StatusConflict, "idempotency_mismatch", "This offline request ID was already used for a different expense.")
	}
	return OfflineSyncResult{
		HTTPStatus: http.StatusOK,
		Body: OfflineSyncBody{
			Status:    "completed",
			Duplicate: true,
			Record: &OfflineSyncRecord{
				ID:     existing.ID,
				Type:   audit.MorphExpense,
				Label:  existing.Description,
				Amount: existing.Amount,
			},
		},
	}
}

func syncFundAdjustment(ctx context.Context, user *models.User, family *models.Family, m *models.FamilyMembership, reqID string, payload map[string]any) OfflineSyncResult {
	if !membershipHasPerm(m, enums.FamilyPermissionPaymentsRecord) && !membershipHasPerm(m, enums.FamilyPermissionExpensesRecord) {
		return offlineConflict(http.StatusForbidden, "forbidden", "You do not have permission to record fund adjustments.")
	}

	parsedUUID, err := uuid.Parse(reqID)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "A valid UUID client_request_id is required.")
	}
	keyStr := parsedUUID.String()

	amount, okAmt := payloadInt64(payload, "amount")
	desc := strings.TrimSpace(payloadString(payload, "description"))
	recordedAtStr := payloadString(payload, "recorded_at")
	if !okAmt || amount == 0 || desc == "" || recordedAtStr == "" {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Non-zero amount, description, and recorded_at are required.")
	}
	recordedAt, err := date.Parse(recordedAtStr)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Invalid recorded_at date.")
	}

	var reqBranch *int64
	if id, ok := payloadInt64(payload, "branch_id"); ok && id > 0 {
		reqBranch = &id
	}

	var created *models.FundAdjustment
	var duplicate bool
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}

		existing, err := model.Query[models.FundAdjustment]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyStr).
			First(ctx)
		if err == nil {
			matches := existing.RecordedBy != nil && *existing.RecordedBy == user.ID &&
				existing.Amount == amount &&
				existing.Description == desc &&
				existing.RecordedAt.String() == recordedAt.String()
			if !matches {
				return errOfflineIdempotencyMismatch
			}
			duplicate = true
			created = &existing
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		branchID, err := ResolveWriteBranchID(ctx, user, family, reqBranch, nil)
		if err != nil {
			return fmt.Errorf("%w: %v", errOfflineForbidden, err)
		}

		if err := reconciliation.EnsureDateIsWritable(ctx, family.ID, recordedAt); err != nil {
			return err
		}

		fid := family.ID
		actorID := user.ID
		adj := models.FundAdjustment{
			FamilyID:       &fid,
			BranchID:       branchID,
			Amount:         amount,
			Description:    desc,
			RecordedAt:     recordedAt,
			RecordedBy:     &actorID,
			IdempotencyKey: &parsedUUID,
		}
		if err := model.Create(ctx, &adj); err != nil {
			return err
		}
		if _, err := audit.RecordFundAdjustmentPosted(ctx, &adj); err != nil {
			return err
		}
		created = &adj
		return nil
	})
	if err != nil {
		if errors.Is(err, errOfflineIdempotencyMismatch) {
			return offlineConflict(http.StatusConflict, "idempotency_mismatch", "This offline request ID was already used for a different fund adjustment.")
		}
		if errors.Is(err, errOfflineForbidden) {
			return offlineConflict(http.StatusForbidden, "forbidden", strings.TrimPrefix(err.Error(), errOfflineForbidden.Error()+": "))
		}
		if errors.Is(err, reconciliation.ErrClosedFinancialPeriod) {
			return offlineConflict(http.StatusConflict, "closed_period", err.Error())
		}
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}

	return OfflineSyncResult{
		HTTPStatus: http.StatusOK,
		Body: OfflineSyncBody{
			Status:    "completed",
			Duplicate: duplicate,
			Record: &OfflineSyncRecord{
				ID:     created.ID,
				Type:   audit.MorphFundAdjustment,
				Label:  created.Description,
				Amount: created.Amount,
			},
		},
	}
}

func equalOptInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func offlineConflict(status int, code, message string) OfflineSyncResult {
	return OfflineSyncResult{
		HTTPStatus: status,
		Body: OfflineSyncBody{
			Status:  "conflict",
			Code:    code,
			Message: message,
		},
	}
}

func payloadInt64(m map[string]any, key string) (int64, bool) {
	raw, ok := m[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		return int64(v), v == float64(int64(v))
	default:
		return 0, false
	}
}

func payloadString(m map[string]any, key string) string {
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func payloadOptString(m map[string]any, key string) *string {
	if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
		t := strings.TrimSpace(s)
		return &t
	}
	return nil
}
