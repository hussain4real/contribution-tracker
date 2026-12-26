package finance

import (
	"context"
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

	member, err := model.Query[models.User]().WhereEq("id", memberID).First(ctx)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "Member not found.")
	}

	method := enums.PaymentMethod(payloadString(payload, "method"))
	if !method.Valid() {
		method = enums.PaymentMethodCash
	}

	batch, err := CreateBatch(ctx, CreateBatchInput{
		Member:         &member,
		Family:         family,
		RecordedBy:     user,
		Amount:         amount,
		PaidAt:         paidAt,
		Method:         method,
		Source:         enums.PaymentSourceManual,
		Reference:      payloadOptString(payload, "reference"),
		Notes:          payloadOptString(payload, "notes"),
		IdempotencyKey: reqID,
	})
	if err != nil {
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

	existing, err := model.Query[models.Expense]().
		WhereEq("family_id", family.ID).
		WhereEq("idempotency_key", parsedUUID).
		First(ctx)
	if err == nil {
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
		catID = &id
	}
	var reqBranch *int64
	if id, ok := payloadInt64(payload, "branch_id"); ok && id > 0 {
		reqBranch = &id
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

func syncFundAdjustment(ctx context.Context, user *models.User, family *models.Family, m *models.FamilyMembership, reqID string, payload map[string]any) OfflineSyncResult {
	if !membershipHasPerm(m, enums.FamilyPermissionPaymentsRecord) && !membershipHasPerm(m, enums.FamilyPermissionExpensesRecord) {
		return offlineConflict(http.StatusForbidden, "forbidden", "You do not have permission to record fund adjustments.")
	}

	parsedUUID, err := uuid.Parse(reqID)
	if err != nil {
		return offlineConflict(http.StatusUnprocessableEntity, "validation_error", "A valid UUID client_request_id is required.")
	}

	existing, err := model.Query[models.FundAdjustment]().
		WhereEq("family_id", family.ID).
		WhereEq("idempotency_key", parsedUUID).
		First(ctx)
	if err == nil {
		return OfflineSyncResult{
			HTTPStatus: http.StatusOK,
			Body: OfflineSyncBody{
				Status:    "completed",
				Duplicate: true,
				Record: &OfflineSyncRecord{
					ID:     existing.ID,
					Type:   audit.MorphFundAdjustment,
					Label:  existing.Description,
					Amount: existing.Amount,
				},
			},
		}
	}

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

	if err := reconciliation.EnsureDateIsWritable(ctx, family.ID, recordedAt); err != nil {
		return offlineConflict(http.StatusConflict, "closed_period", err.Error())
	}

	var reqBranch *int64
	if id, ok := payloadInt64(payload, "branch_id"); ok && id > 0 {
		reqBranch = &id
	}
	branchID, err := ResolveWriteBranchID(ctx, user, family, reqBranch, nil)
	if err != nil {
		return offlineConflict(http.StatusForbidden, "forbidden", err.Error())
	}

	var created *models.FundAdjustment
	err = db.Transaction(ctx, func(ctx context.Context) error {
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
		return offlineConflict(http.StatusConflict, "validation_error", err.Error())
	}

	return OfflineSyncResult{
		HTTPStatus: http.StatusOK,
		Body: OfflineSyncBody{
			Status: "completed",
			Record: &OfflineSyncRecord{
				ID:     created.ID,
				Type:   audit.MorphFundAdjustment,
				Label:  created.Description,
				Amount: created.Amount,
			},
		},
	}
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
