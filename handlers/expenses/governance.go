package expenses

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/expenses"
	"app/models"
)

type GovernanceForm struct {
	MemberFinancialVisibility string `json:"member_financial_visibility"`
	Enabled                   *bool  `json:"enabled"`
	Threshold                 *int64 `json:"threshold"`
	Approvers                 *int   `json:"approvers"`
}

func (f *GovernanceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MemberFinancialVisibility, rule.Required, rule.In("personal", "summary", "transactions")),
		rule.Field(&f.Threshold, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.Approvers, rule.Min(1), rule.Max(10)),
	)
}

// GovernanceUpdate updates member financial visibility and owner-only expense approval rules.
func GovernanceUpdate(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.IsAdmin() {
		return web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[GovernanceForm]()
	if err != nil {
		return web.Fail(err)
	}

	var fieldErrKey, fieldErrMsg string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		current := map[string]any{"enabled": false, "threshold": int64(1), "approvers": int64(1)}
		if locked.ExpenseApprovalSettings != nil && locked.ExpenseApprovalSettings.V != nil {
			current = locked.ExpenseApprovalSettings.V
		}
		curEnabled, _ := current["enabled"].(bool)
		curThreshold := toInt64Default(current["threshold"], 1)
		curApprovers := int(toInt64Default(current["approvers"], 1))

		newEnabled := curEnabled
		if form.Enabled != nil {
			newEnabled = *form.Enabled
		}
		newThreshold := curThreshold
		if form.Threshold != nil {
			newThreshold = *form.Threshold
		}
		newApprovers := curApprovers
		if form.Approvers != nil {
			newApprovers = *form.Approvers
		}

		changed := curEnabled != newEnabled || curThreshold != newThreshold || curApprovers != newApprovers
		if changed {
			if locked.CreatedBy == nil || *locked.CreatedBy != user.ID {
				return errForbidden
			}
			if newEnabled {
				ok, err := expenses.SupportsApprovals(ctx, &locked)
				if err != nil {
					return err
				}
				if !ok {
					fieldErrKey, fieldErrMsg = "enabled", "Approval workflows require an active Organization plan."
					return errValidation
				}
				eligible, err := model.Query[models.FamilyMembership]().
					WhereEq("family_id", locked.ID).
					WhereNull("archived_at").
					WhereIn("role", []string{"admin", "financial_secretary"}).
					Count(ctx)
				if err != nil {
					return err
				}
				if eligible <= newApprovers {
					fieldErrKey, fieldErrMsg = "approvers", "Add enough family officers for the requester and distinct independent approvers."
					return errValidation
				}
			}
		}

		before := map[string]any{
			"member_financial_visibility": locked.MemberFinancialVisibility,
			"expense_approval_settings":   locked.ExpenseApprovalSettings,
		}

		nextSettings := locked.ExpenseApprovalSettings
		if changed {
			nextSettings = &db.JSON[map[string]any]{
				V: map[string]any{
					"enabled":   newEnabled,
					"threshold": newThreshold,
					"approvers": newApprovers,
				},
			}
		}

		if err := model.Update(ctx, &locked, db.Values{
			"member_financial_visibility": form.MemberFinancialVisibility,
			"expense_approval_settings":   nextSettings,
			"updated_at":                  date.Now(ctx),
		}); err != nil {
			return err
		}

		fid, uid := family.ID, user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "family.financial_settings_updated",
			AuditableType: "family",
			AuditableID:   locked.ID,
			Before:        before,
			After: map[string]any{
				"member_financial_visibility": form.MemberFinancialVisibility,
				"expense_approval_settings":   nextSettings,
			},
		})
		return err
	})
	if errors.Is(err, errForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, errValidation) {
		return web.Invalid(fieldErrKey, fieldErrMsg)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Financial visibility and approval settings saved.")
}

func toInt64Default(v any, fallback int64) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	default:
		return fallback
	}
}

var errValidation = errors.New("validation error")
