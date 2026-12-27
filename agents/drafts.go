package agents

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/str"

	"app/enums"
	"app/models"
)

const (
	DraftLifetime       = 10 * time.Minute
	draftCacheKeyPrefix = "ai-action-draft:"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var (
	ErrDraftForbidden = newStatusError(http.StatusForbidden, "You do not have permission to prepare or view this draft.")
	ErrDraftNotFound  = newStatusError(http.StatusNotFound, "This AI draft could not be found.")
	ErrDraftExpired   = newStatusError(http.StatusGone, "This AI draft expired. Return to the assistant to prepare a new draft.")
)

// DraftResult is returned by financial draft tools so the user can review and
// submit the form manually in FamilyFund. Chat confirmation never posts records.
type DraftResult struct {
	Status    string         `json:"status"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details"`
	ReviewURL string         `json:"review_url"`
	ExpiresAt string         `json:"expires_at"`
}

// DraftPayload is returned when reading a valid encrypted draft token back on
// its review screen.
type DraftPayload struct {
	Key    string         `json:"key"`
	Values map[string]any `json:"values"`
}

type storedDraft struct {
	UserID    int64          `json:"user_id"`
	FamilyID  int64          `json:"family_id"`
	Action    string         `json:"action"`
	Values    map[string]any `json:"values"`
	ExpiresAt int64          `json:"expires_at"`
}

// AiActionDrafts creates and reads encrypted, short-lived financial action
// drafts stored in cache.
type AiActionDrafts struct {
	Now func() time.Time
}

// NewAiActionDrafts returns a default AiActionDrafts service.
func NewAiActionDrafts() *AiActionDrafts {
	return &AiActionDrafts{}
}

func (d *AiActionDrafts) now(ctx context.Context) time.Time {
	if d != nil && d.Now != nil {
		return d.Now()
	}
	return date.Now(ctx)
}

// Allowed reports whether user is permitted to prepare a financial draft of
// kind in family.
func (d *AiActionDrafts) Allowed(ctx context.Context, user *models.User, family *models.Family, kind enums.AiActionKind) bool {
	if user == nil || family == nil || !kind.Valid() {
		return false
	}
	fresh, membership, err := freshMembershipForFamily(ctx, user, family.ID)
	if err != nil || fresh == nil || fresh.IsArchived() || membership == nil {
		return false
	}
	if kind == enums.AiActionKindContributions {
		return isAdmin(membership)
	}
	return canRecordPayments(membership)
}

func (d *AiActionDrafts) authorize(ctx context.Context, user *models.User, family *models.Family, kind enums.AiActionKind) (*models.Family, error) {
	if user == nil || family == nil || !kind.Valid() {
		return nil, ErrDraftForbidden
	}
	fresh, membership, err := freshMembershipForFamily(ctx, user, family.ID)
	if err != nil {
		return nil, err
	}
	if fresh == nil || fresh.IsArchived() || membership == nil {
		return nil, ErrDraftForbidden
	}
	if kind == enums.AiActionKindContributions {
		if !isAdmin(membership) {
			return nil, ErrDraftForbidden
		}
	} else if !canRecordPayments(membership) {
		return nil, ErrDraftForbidden
	}
	return fresh, nil
}

// Create validates and encrypts a draft financial action into cache, returning
// the exact review_url for human confirmation in FamilyFund.
func (d *AiActionDrafts) Create(ctx context.Context, user *models.User, family *models.Family, kind enums.AiActionKind, values map[string]any) (DraftResult, error) {
	fresh, err := d.authorize(ctx, user, family, kind)
	if err != nil {
		return DraftResult{}, err
	}

	normalized, err := d.normalize(kind, values)
	if err != nil {
		return DraftResult{}, err
	}

	key := str.UUID7()
	expiry := d.now(ctx).Add(DraftLifetime)
	payload := storedDraft{
		UserID:    user.ID,
		FamilyID:  fresh.ID,
		Action:    string(kind),
		Values:    normalized,
		ExpiresAt: expiry.Unix(),
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return DraftResult{}, err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return DraftResult{}, fmt.Errorf("encrypting ai draft: %w", err)
	}
	if err := cache.Put(ctx, draftCacheKeyPrefix+key, sealed, DraftLifetime); err != nil {
		return DraftResult{}, err
	}

	reviewURL := draftReviewURL(fresh.Slug, kind, key, normalized)
	summary := draftSummary(fresh, kind, normalized)

	return DraftResult{
		Status:    "confirmation_required",
		Message:   "Draft: " + summary + ". Review and submit the form in FamilyFund to confirm. Nothing has been recorded.",
		Details:   normalized,
		ReviewURL: reviewURL,
		ExpiresAt: expiry.UTC().Format(time.RFC3339),
	}, nil
}

// Read decrypts, validates, and returns the draft identified by draftKey for
// user, family, and kind. Returns nil, nil when draftKey is empty.
func (d *AiActionDrafts) Read(ctx context.Context, draftKey string, user *models.User, family *models.Family, kind enums.AiActionKind) (*DraftPayload, error) {
	if strings.TrimSpace(draftKey) == "" {
		return nil, nil
	}
	if _, err := d.authorize(ctx, user, family, kind); err != nil {
		return nil, err
	}
	if !uuidPattern.MatchString(draftKey) {
		return nil, ErrDraftNotFound
	}

	sealed, ok, err := cache.Get[string](ctx, draftCacheKeyPrefix+draftKey)
	if err != nil {
		return nil, err
	}
	if !ok || sealed == "" {
		return nil, ErrDraftExpired
	}

	plain, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return nil, ErrDraftNotFound
	}

	var payload storedDraft
	if err := json.Unmarshal([]byte(plain), &payload); err != nil || payload.Values == nil || payload.ExpiresAt == 0 {
		return nil, ErrDraftNotFound
	}
	if payload.UserID != user.ID || payload.FamilyID != family.ID || payload.Action != string(kind) {
		return nil, ErrDraftForbidden
	}
	if payload.ExpiresAt <= d.now(ctx).Unix() {
		return nil, ErrDraftExpired
	}

	normalized, err := d.normalize(kind, payload.Values)
	if err != nil {
		return nil, err
	}

	return &DraftPayload{
		Key:    draftKey,
		Values: normalized,
	}, nil
}

func (d *AiActionDrafts) normalize(kind enums.AiActionKind, values map[string]any) (map[string]any, error) {
	switch kind {
	case enums.AiActionKindPayment:
		memberID, ok := toInt64(values["member_id"])
		if !ok || memberID < 1 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "A valid member_id is required.")
		}
		memberName, _ := values["member"].(string)
		memberName = strings.TrimSpace(memberName)
		if memberName == "" || len(memberName) > 255 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "A valid member name is required.")
		}
		amount, ok := toInt64(values["amount"])
		if !ok || amount < 1 || amount > 999_999_999 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Amount must be between 1 and 999999999.")
		}
		paidAt, _ := values["paid_at"].(string)
		if _, err := parseDateYMD(paidAt); err != nil {
			return nil, newStatusError(http.StatusUnprocessableEntity, "paid_at must be in YYYY-MM-DD format.")
		}

		var notes any
		if rawNotes, ok := values["notes"].(string); ok && strings.TrimSpace(rawNotes) != "" {
			if len(rawNotes) > 1000 {
				return nil, newStatusError(http.StatusUnprocessableEntity, "notes must be 1000 characters or fewer.")
			}
			notes = rawNotes
		}

		var targetYear any
		var targetMonth any
		hasYear := values["target_year"] != nil
		hasMonth := values["target_month"] != nil
		if hasYear != hasMonth {
			return nil, newStatusError(http.StatusUnprocessableEntity, "target_year and target_month must be provided together.")
		}
		if hasYear {
			y, okY := toInt64(values["target_year"])
			m, okM := toInt64(values["target_month"])
			if !okY || y < 2020 || y > 2030 {
				return nil, newStatusError(http.StatusUnprocessableEntity, "target_year must be between 2020 and 2030.")
			}
			if !okM || m < 1 || m > 12 {
				return nil, newStatusError(http.StatusUnprocessableEntity, "target_month must be between 1 and 12.")
			}
			targetYear = y
			targetMonth = m
		}

		return map[string]any{
			"member_id":    memberID,
			"member":       memberName,
			"amount":       amount,
			"paid_at":      paidAt,
			"notes":        notes,
			"target_year":  targetYear,
			"target_month": targetMonth,
		}, nil

	case enums.AiActionKindExpense:
		amount, ok := toInt64(values["amount"])
		if !ok || amount < 1 || amount > 999_999_999 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Amount must be between 1 and 999999999.")
		}
		desc, _ := values["description"].(string)
		desc = strings.TrimSpace(desc)
		if desc == "" || len(desc) > 1000 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "A description of up to 1000 characters is required.")
		}
		spentAt, _ := values["spent_at"].(string)
		if _, err := parseDateYMD(spentAt); err != nil {
			return nil, newStatusError(http.StatusUnprocessableEntity, "spent_at must be in YYYY-MM-DD format.")
		}
		return map[string]any{
			"amount":      amount,
			"description": desc,
			"spent_at":    spentAt,
		}, nil

	case enums.AiActionKindAdjustment:
		amount, ok := toInt64(values["amount"])
		if !ok || amount == 0 || amount < -999_999_999 || amount > 999_999_999 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Amount must be a non-zero integer between -999999999 and 999999999.")
		}
		desc, _ := values["description"].(string)
		desc = strings.TrimSpace(desc)
		if desc == "" || len(desc) > 1000 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "A description of up to 1000 characters is required.")
		}
		recordedAt, _ := values["recorded_at"].(string)
		if _, err := parseDateYMD(recordedAt); err != nil {
			return nil, newStatusError(http.StatusUnprocessableEntity, "recorded_at must be in YYYY-MM-DD format.")
		}
		return map[string]any{
			"amount":      amount,
			"description": desc,
			"recorded_at": recordedAt,
		}, nil

	case enums.AiActionKindContributions:
		year, okY := toInt64(values["year"])
		month, okM := toInt64(values["month"])
		if !okY || year < 2020 || year > 2030 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "year must be between 2020 and 2030.")
		}
		if !okM || month < 1 || month > 12 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "month must be between 1 and 12.")
		}
		return map[string]any{
			"year":  year,
			"month": month,
		}, nil

	default:
		return nil, newStatusError(http.StatusUnprocessableEntity, "Unsupported draft action kind.")
	}
}

func draftReviewURL(slug string, kind enums.AiActionKind, key string, values map[string]any) string {
	query := map[string]string{"ai_draft": key}
	switch kind {
	case enums.AiActionKindPayment:
		memberID, _ := toInt64(values["member_id"])
		return familyRouteURL(slug, fmt.Sprintf("members/%d/payments/create", memberID), query)
	case enums.AiActionKindExpense:
		return familyRouteURL(slug, "expenses/create", query)
	case enums.AiActionKindAdjustment:
		return familyRouteURL(slug, "fund-adjustments", query)
	case enums.AiActionKindContributions:
		return familyRouteURL(slug, "contributions", query)
	default:
		return familyRouteURL(slug, "", query)
	}
}

func draftSummary(family *models.Family, kind enums.AiActionKind, values map[string]any) string {
	if kind == enums.AiActionKindContributions {
		year, _ := toInt64(values["year"])
		month, _ := toInt64(values["month"])
		return monthLabel(int(year), int(month)) + " contributions"
	}

	amount, _ := toInt64(values["amount"])
	label, _ := values["member"].(string)
	if label == "" {
		label, _ = values["description"].(string)
	}
	summary := formatCurrency(amount, familyCurrency(family)) + " — " + label
	if kind == enums.AiActionKindPayment && values["target_year"] != nil && values["target_month"] != nil {
		y, _ := toInt64(values["target_year"])
		m, _ := toInt64(values["target_month"])
		summary += " for " + monthLabel(int(y), int(m))
	}
	return summary
}
