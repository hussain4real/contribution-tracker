package expenses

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
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/expenses"
	"app/models"
)

type RequestIndexQuery struct {
	Entry *int64 `json:"entry"`
}

type ApprovalForm struct {
	Decision string  `json:"decision"`
	Reason   *string `json:"reason"`
}

func (f *ApprovalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Decision, rule.Required, rule.In("approved", "rejected")),
		rule.Field(&f.Reason, rule.Max(500)),
	)
}

// RequestIndex lists expense requests and approval statuses.
func RequestIndex(r *web.Request) *web.Response {
	user, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	query, err := r.Query[RequestIndexQuery]()
	if err != nil {
		return web.Fail(err)
	}

	canSubmit, _ := expenses.SupportsApprovals(r, family)
	q := model.Query[models.ExpenseRequest]().
		WhereEq("family_id", family.ID).
		With("category").
		With("approvals").
		With("documents").
		With("expense").
		OrderByDesc("id")
	if query.Entry != nil && *query.Entry > 0 {
		q = q.WhereEq("id", *query.Entry)
	}

	page, err := q.Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	items := page.Items()
	userIDs := make([]int64, 0, len(items))
	expIDs := make([]int64, 0, len(items))
	for _, er := range items {
		if er.RequestedBy != nil {
			userIDs = append(userIDs, *er.RequestedBy)
		}
		for _, a := range er.Approvals {
			userIDs = append(userIDs, a.UserID)
		}
		if er.Expense != nil {
			expIDs = append(expIDs, er.Expense.ID)
		}
	}
	names := usersNameMap(r, userIDs)
	revs := reversalsMap(r, family.ID, audit.MorphExpense, expIDs)

	rows := page.Map(func(er models.ExpenseRequest) map[string]any {
		isDraft := er.Status == "draft"
		required := 0
		if !isDraft {
			required, _ = expenses.RequiredForRequest(family, &er)
		}
		approved := 0
		decidedByMe := false
		decisions := make([]map[string]any, 0, len(er.Approvals))
		for _, a := range er.Approvals {
			if a.Decision == "approved" && (er.RequestedBy == nil || a.UserID != *er.RequestedBy) {
				approved++
			}
			if a.UserID == user.ID {
				decidedByMe = true
			}
			by := names[a.UserID]
			if by == "" {
				by = "Former member"
			}
			decisions = append(decisions, map[string]any{
				"by":       by,
				"decision": a.Decision,
				"reason":   a.Reason,
			})
		}

		open := (er.Status == "submitted" || er.Status == "approved") && er.Expense == nil
		status := er.Status
		if open {
			if approved >= required {
				status = "approved"
			} else {
				status = "submitted"
			}
		}

		requester := "Former member"
		if isDraft {
			requester = "Recurring template"
		} else if er.RequestedBy != nil && names[*er.RequestedBy] != "" {
			requester = names[*er.RequestedBy]
		}

		catName := "Uncategorized"
		if er.Category != nil {
			catName = er.Category.Name
		}

		docs := make([]map[string]any, 0)
		for _, d := range er.Documents {
			if d.Ready {
				docs = append(docs, map[string]any{"id": d.ID, "filename": d.Filename})
			}
		}

		var advisory any
		if open || isDraft {
			advisory, _ = computeAdvisory(r, family, er.ExpenseCategoryID, er.SpentAt.String()[:7], er.Amount, open && approved >= required)
		}

		var expenseID *int64
		isReversed := false
		if er.Expense != nil {
			id := er.Expense.ID
			expenseID = &id
			_, isReversed = revs[id]
		}

		return map[string]any{
			"id":               er.ID,
			"amount":           er.Amount,
			"description":      er.Description,
			"spent_at":         er.SpentAt.String(),
			"requester":        requester,
			"status":           status,
			"required":         required,
			"approved":         approved,
			"can_decide":       open && (er.RequestedBy == nil || *er.RequestedBy != user.ID) && !decidedByMe,
			"can_pay":          open && approved >= required,
			"can_submit_draft": isDraft && canSubmit,
			"category":         catName,
			"budget_advisory":  advisory,
			"expense_id":       expenseID,
			"is_reversed":      isReversed,
			"decisions":        decisions,
			"documents":        docs,
		}
	})

	cats, _ := model.Query[models.ExpenseCategory]().WhereEq("family_id", family.ID).OrderBy("name").Get(r)
	catOptions := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		catOptions = append(catOptions, map[string]any{"id": c.ID, "name": c.Name})
	}

	return inertia.Render("Expenses/Requests", inertia.Props{
		"requests":             rows,
		"can_submit":           canSubmit,
		"can_manage_templates": canSubmit && user.IsAdmin(),
		"categories":           catOptions,
		"idempotencyKey":       uuid.New().String(),
		"idempotencyScope":     fmt.Sprintf("expense-request-%d-%d", family.ID, user.ID),
	})
}

// RequestStore submits a new expense request for approval.
func RequestStore(r *web.Request) *web.Response {
	user, family, resp := officerFamily(r, nil)
	if resp != nil {
		return resp
	}

	supported, err := expenses.SupportsApprovals(r, family)
	if err != nil {
		return web.Fail(err)
	}
	if !supported {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreExpenseForm]()
	if err != nil {
		return web.Fail(err)
	}
	spentAt, err := date.Parse(form.SpentAt)
	if err != nil {
		return web.Invalid("spent_at", "Enter a valid expense date.")
	}
	keyUUID, err := uuid.Parse(form.IdempotencyKey)
	if err != nil {
		return web.Invalid("idempotency_key", "Enter a valid idempotency key.")
	}
	desc := strings.TrimSpace(form.Description)

	var fieldErr string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		ok, err := expenses.SupportsApprovals(ctx, &locked)
		if err != nil {
			return err
		}
		if !ok {
			return errForbidden
		}
		if form.ExpenseCategoryID != nil {
			if *form.ExpenseCategoryID <= 0 {
				return errCategoryNotFound
			}
			catExists, err := model.Query[models.ExpenseCategory]().
				WhereEq("family_id", family.ID).
				WhereEq("id", *form.ExpenseCategoryID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !catExists {
				return errCategoryNotFound
			}
		}

		existing, err := model.Query[models.ExpenseRequest]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			First(ctx)
		if err == nil {
			reqMatch := existing.RequestedBy != nil && *existing.RequestedBy == user.ID
			catMatch := equalInt64Ptr(existing.ExpenseCategoryID, form.ExpenseCategoryID)
			if !reqMatch || existing.Amount != form.Amount || !catMatch ||
				existing.Description != desc || existing.SpentAt.String() != spentAt.String() {
				fieldErr = "This request key was already used."
				return errIdempotencyConflict
			}
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		posted, err := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			WhereEq("idempotency_key", keyUUID.String()).
			Exists(ctx)
		if err != nil {
			return err
		}
		if posted {
			fieldErr = "This key already belongs to a posted expense."
			return errIdempotencyConflict
		}

		required, err := expenses.RequiredApprovals(&locked, form.Amount)
		if err != nil {
			return err
		}
		status := "submitted"
		if required == 0 {
			status = "approved"
		}
		uid := user.ID
		req := models.ExpenseRequest{
			FamilyID:          family.ID,
			RequestedBy:       &uid,
			ExpenseCategoryID: form.ExpenseCategoryID,
			Amount:            form.Amount,
			Description:       desc,
			SpentAt:           spentAt,
			Status:            status,
			RequiredApprovals: required,
			IdempotencyKey:    keyUUID,
		}
		if err := model.Create(ctx, &req); err != nil {
			return err
		}
		fid := family.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "expense_request.submitted",
			AuditableType: "expense_request",
			AuditableID:   req.ID,
		})
		return err
	})
	if errors.Is(err, errForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, errCategoryNotFound) {
		return web.Invalid("expense_category_id", "The selected expense category does not belong to this family.")
	}
	if errors.Is(err, errIdempotencyConflict) {
		return web.Invalid("idempotency_key", fieldErr)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Expense request submitted. The family balance changes only when payment is recorded.")
}

// RequestSubmitDraft promotes a recurring draft request into approval review.
func RequestSubmitDraft(r *web.Request) *web.Response {
	req, err := model.FromRoute[models.ExpenseRequest](r, "expense_request")
	if err != nil {
		return web.Fail(err)
	}
	user, _, resp := officerFamily(r, &req.FamilyID)
	if resp != nil {
		return resp
	}
	if err := expenses.SubmitDraft(r, &req, user); err != nil {
		return web.Invalid("request", err.Error())
	}
	return web.Back().With("success", "Expense draft submitted for review.")
}

// RequestDecide records an independent officer approval or rejection decision.
func RequestDecide(r *web.Request) *web.Response {
	req, err := model.FromRoute[models.ExpenseRequest](r, "expense_request")
	if err != nil {
		return web.Fail(err)
	}
	user, _, resp := officerFamily(r, &req.FamilyID)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[ApprovalForm]()
	if err != nil {
		return web.Fail(err)
	}
	var reason *string
	if form.Reason != nil && strings.TrimSpace(*form.Reason) != "" {
		t := strings.TrimSpace(*form.Reason)
		reason = &t
	}
	if err := expenses.Decide(r, &req, user, form.Decision, reason); err != nil {
		return web.Invalid("decision", err.Error())
	}
	return web.Back().With("success", "Expense decision recorded.")
}

// RequestPay posts the approved expense request to the immutable ledger.
func RequestPay(r *web.Request) *web.Response {
	req, err := model.FromRoute[models.ExpenseRequest](r, "expense_request")
	if err != nil {
		return web.Fail(err)
	}
	user, _, resp := officerFamily(r, &req.FamilyID)
	if resp != nil {
		return resp
	}
	if _, err := expenses.Pay(r, &req, user); err != nil {
		return web.Invalid("request", err.Error())
	}
	return web.Back().With("success", "Expense payment recorded.")
}

var errForbidden = errors.New("forbidden")
