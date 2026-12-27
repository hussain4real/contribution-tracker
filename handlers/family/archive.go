package family

import (
	"bytes"
	"encoding/json"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/finance"
	"app/models"
)

type ArchiveForm struct {
	Reason string `json:"reason"`
}

func (f *ArchiveForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

// ArchiveShow renders the archived family notice and 30-day recovery controls.
func ArchiveShow(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	var archivedAt, purgeAfter *string
	if family.ArchivedAt != nil {
		s := family.ArchivedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
		archivedAt = &s
	}
	if family.PurgeAfter != nil {
		s := family.PurgeAfter.UTC().Format("2006-01-02T15:04:05Z07:00")
		purgeAfter = &s
	}

	return inertia.Render("Family/Archived", inertia.Props{
		"archive": map[string]any{
			"name":           family.Name,
			"slug":           family.Slug,
			"archived_at":    archivedAt,
			"purge_after":    purgeAfter,
			"archive_reason": family.ArchiveReason,
			"legal_hold":     family.IsOnLegalHold(),
		},
	})
}

// ArchiveStore soft-archives the active family with a 30-day grace window.
func ArchiveStore(r *web.Request) *web.Response {
	user, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[ArchiveForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := finance.ArchiveFamily(r, family, user, form.Reason); err != nil {
		return web.Fail(err)
	}

	if urls.Has(r, "family.archive.show") {
		return web.RedirectRoute("family.archive.show", "current_family", family.Slug).
			With("success", "Family archived. Restore and export remain available for 30 days.")
	}
	return web.Redirect("/f/"+family.Slug+"/family/archive").
		With("success", "Family archived. Restore and export remain available for 30 days.")
}

// ArchiveRestore restores an archived family within its 30-day recovery window.
func ArchiveRestore(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	if _, err := finance.RestoreFamily(r, family); err != nil {
		return web.Invalid("family", err.Error())
	}

	if urls.Has(r, "dashboard") {
		return web.RedirectRoute("dashboard", "current_family", family.Slug).With("success", "Family restored.")
	}
	return web.Redirect("/f/"+family.Slug+"/dashboard").With("success", "Family restored.")
}

// ArchiveExport streams a full JSON archive export for family admins.
func ArchiveExport(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	categories, _ := model.Query[models.FamilyCategory]().WhereEq("family_id", family.ID).Get(r)
	memberships, _ := model.Query[models.FamilyMembership]().WhereEq("family_id", family.ID).With("user").Get(r)
	contributions, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		With("all_payments").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	batches, _ := model.Query[models.PaymentBatch]().WhereEq("family_id", family.ID).With("allocations").Get(r)
	expenses, _ := model.Query[models.Expense]().WhereEq("family_id", family.ID).With("documents").Get(r)
	expenseCats, _ := model.Query[models.ExpenseCategory]().WhereEq("family_id", family.ID).Get(r)
	expenseBudgets, _ := model.Query[models.ExpenseBudget]().WhereEq("family_id", family.ID).Get(r)
	expenseTemplates, _ := model.Query[models.ExpenseTemplate]().WhereEq("family_id", family.ID).Get(r)
	expenseRequests, _ := model.Query[models.ExpenseRequest]().WhereEq("family_id", family.ID).With("approvals").With("documents").Get(r)
	goals, _ := model.Query[models.FamilyGoal]().WhereEq("family_id", family.ID).Get(r)
	adjustments, _ := model.Query[models.FundAdjustment]().WhereEq("family_id", family.ID).Get(r)
	schedules, _ := model.Query[models.ReportSchedule]().WhereEq("family_id", family.ID).With("deliveries").Get(r)
	periods, _ := model.Query[models.ReconciliationPeriod]().WhereEq("family_id", family.ID).Get(r)
	reconciliationImports, err := model.Query[models.ReconciliationImport]().
		WhereEq("family_id", family.ID).
		With("transactions.links").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	settlementGroups, err := model.Query[models.ProviderSettlementGroup]().
		WhereEq("family_id", family.ID).
		With("items").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	payload := map[string]any{
		"exported_at": date.Now(r).UTC().Format("2006-01-02T15:04:05Z07:00"),
		"family": map[string]any{
			"meta":                       family,
			"categories":                 categories,
			"memberships":                memberships,
			"contributions":              contributions,
			"payment_batches":            batches,
			"expenses":                   expenses,
			"expense_categories":         expenseCats,
			"expense_budgets":            expenseBudgets,
			"expense_templates":          expenseTemplates,
			"expense_requests":           expenseRequests,
			"goals":                      goals,
			"fund_adjustments":           adjustments,
			"report_schedules":           schedules,
			"reconciliation_imports":     reconciliationImports,
			"reconciliation_periods":     periods,
			"provider_settlement_groups": settlementGroups,
		},
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment(family.Slug+"-archive-export.json", bytes.NewReader(raw)).
		WithHeader("Content-Type", "application/json").
		WithHeader("Cache-Control", "private, no-store")
}
