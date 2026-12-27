package fundadjustments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/policies"
	"app/reconciliation"
	"app/services"
)

type IndexQuery struct {
	BranchID *int64 `json:"branch_id"`
	AiDraft  string `json:"ai_draft"`
}

type StoreForm struct {
	Amount         int64  `json:"amount"`
	Description    string `json:"description"`
	RecordedAt     string `json:"recorded_at"`
	IdempotencyKey string `json:"idempotency_key"`
	BranchID       *int64 `json:"branch_id"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Required, rule.NotIn(int64(0)), rule.Min(-999_999_999), rule.Max(999_999_999)),
		rule.Field(&f.Description, rule.Required, rule.Max(1000)),
		rule.Field(&f.RecordedAt, rule.Required, rule.Date),
		rule.Field(&f.IdempotencyKey, rule.Required, rule.UUID),
	)
}

type ReversalForm struct {
	Reason string `json:"reason"`
}

func (f *ReversalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

type adjustmentRow struct {
	ID             int64   `json:"id"`
	Amount         int64   `json:"amount"`
	Description    string  `json:"description"`
	RecordedAt     string  `json:"recorded_at"`
	RecordedBy     *string `json:"recorded_by"`
	CreatedAt      string  `json:"created_at"`
	IsReversed     bool    `json:"is_reversed"`
	ReversalReason *string `json:"reversal_reason"`
	CanReverse     bool    `json:"can_reverse"`
}

// Index lists fund adjustments for the active family.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewAnyFundAdjustment()); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	query, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}

	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, query.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	var draftValues map[string]any
	idempotencyKey := uuid.New().String()
	idempotencyScope := fmt.Sprintf("adjustment-%d-%d", family.ID, user.ID)
	if strings.TrimSpace(query.AiDraft) != "" {
		draft, err := services.From(r).AiDrafts.Read(r, query.AiDraft, user, family, enums.AiActionKindAdjustment)
		if err != nil {
			return web.Fail(err)
		}
		if draft != nil {
			draftValues = draft.Values
			idempotencyKey = draft.Key
			idempotencyScope += "-" + draft.Key
		}
	}

	q := model.Query[models.FundAdjustment]().
		WhereEq("family_id", family.ID).
		With("recorder").
		OrderByDesc("recorded_at").
		OrderByDesc("id")
	if branchIDs != nil {
		if len(branchIDs) == 0 {
			q = q.WhereRaw("1 = 0")
		} else {
			q = q.WhereIn("branch_id", branchIDs)
		}
	}

	page, err := q.Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	items := page.Items()
	adjIDs := make([]int64, 0, len(items))
	for _, a := range items {
		adjIDs = append(adjIDs, a.ID)
	}
	reversalsByID := make(map[int64]models.FinancialReversal, len(adjIDs))
	if len(adjIDs) > 0 {
		revs, err := model.Query[models.FinancialReversal]().
			WhereEq("family_id", family.ID).
			WhereEq("reversible_type", audit.MorphFundAdjustment).
			WhereIn("reversible_id", adjIDs).
			Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, rev := range revs {
			reversalsByID[rev.ReversibleID] = rev
		}
	}

	rows := page.Map(func(a models.FundAdjustment) adjustmentRow {
		var recorder *string
		if a.Recorder != nil {
			name := a.Recorder.Name
			recorder = &name
		}
		rev, isReversed := reversalsByID[a.ID]
		var revReason *string
		if isReversed {
			rs := rev.Reason
			revReason = &rs
		}
		canReverse := !isReversed && can(r, user, policies.DeleteFundAdjustment(&a))
		return adjustmentRow{
			ID:             a.ID,
			Amount:         a.Amount,
			Description:    a.Description,
			RecordedAt:     a.RecordedAt.String(),
			RecordedBy:     recorder,
			CreatedAt:      a.CreatedAt.UTC().Format("2006-01-02"),
			IsReversed:     isReversed,
			ReversalReason: revReason,
			CanReverse:     canReverse,
		}
	})

	var aiDraftProp any
	if len(draftValues) > 0 {
		aiDraftProp = draftValues
	}

	return inertia.Render("FundAdjustments/Index", inertia.Props{
		"adjustments":      rows,
		"can_create":       can(r, user, policies.CreateFundAdjustment()),
		"aiDraft":          aiDraftProp,
		"idempotencyKey":   idempotencyKey,
		"idempotencyScope": idempotencyScope,
	})
}

// Store records a new immutable fund adjustment idempotently.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.CreateFundAdjustment()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	recordedAt, err := date.Parse(form.RecordedAt)
	if err != nil {
		return web.Invalid("recorded_at", "Enter a valid recorded date.")
	}
	keyUUID, err := uuid.Parse(form.IdempotencyKey)
	if err != nil {
		return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
	}

	branchID, err := finance.ResolveWriteBranchID(r, user, family, form.BranchID, nil)
	if err != nil {
		return web.Fail(err)
	}

	desc := strings.TrimSpace(form.Description)
	var wasReversed bool
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}

		existing, err := model.Query[models.FundAdjustment]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			First(ctx)
		if err == nil {
			recordedByMatch := existing.RecordedBy != nil && *existing.RecordedBy == user.ID
			if !recordedByMatch || existing.Amount != form.Amount || existing.Description != desc || existing.RecordedAt.String() != recordedAt.String() {
				return errIdempotencyConflict
			}
			reversed, err := model.Query[models.FinancialReversal]().
				WhereEq("family_id", family.ID).
				WhereEq("reversible_type", audit.MorphFundAdjustment).
				WhereEq("reversible_id", existing.ID).
				Exists(ctx)
			if err != nil {
				return err
			}
			wasReversed = reversed
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if err := reconciliation.EnsureDateIsWritable(ctx, family.ID, recordedAt); err != nil {
			return err
		}

		fid := family.ID
		uid := user.ID
		adj := models.FundAdjustment{
			FamilyID:       &fid,
			BranchID:       branchID,
			Amount:         form.Amount,
			Description:    desc,
			RecordedAt:     recordedAt,
			RecordedBy:     &uid,
			IdempotencyKey: &keyUUID,
		}
		if err := model.Create(ctx, &adj); err != nil {
			return err
		}
		_, err = audit.RecordFundAdjustmentPosted(ctx, &adj)
		return err
	})
	if errors.Is(err, errIdempotencyConflict) {
		return web.Invalid("idempotency_key", "This request was already used for a different adjustment. Check the adjustment list before starting a new adjustment.")
	}
	if errors.Is(err, reconciliation.ErrClosedFinancialPeriod) {
		return web.Invalid("recorded_at", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	msg := fmt.Sprintf("Fund adjustment of %s %d recorded successfully.", family.Currency, form.Amount)
	if wasReversed {
		msg = "This fund adjustment was already recorded and later reversed."
	}

	if urls.Has(r, "fund-adjustments.index") {
		return web.RedirectRoute("fund-adjustments.index", "current_family", family.Slug).With("success", msg)
	}
	return web.Redirect("/f/"+family.Slug+"/fund-adjustments").With("success", msg)
}

// Reverse appends an immutable reversal record for a fund adjustment.
func Reverse(r *web.Request) *web.Response {
	adj, err := model.FromRoute[models.FundAdjustment](r, "fund_adjustment")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteFundAdjustment(&adj)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ReversalForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if _, err := finance.ReverseFundAdjustment(r, &adj, user, form.Reason, nil); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Fund adjustment reversed. The original record remains in the audit trail.")
}

var errIdempotencyConflict = errors.New("idempotency conflict")

func currentFamily(r *web.Request, _ *models.User) *models.Family {
	family, err := familymw.RequireFamily(r)
	if err != nil {
		return nil
	}
	return family
}

func can(r *web.Request, user *models.User, ability auth.Ability[models.User]) bool {
	ok, err := auth.Allows(r, user, ability)
	return err == nil && ok
}
