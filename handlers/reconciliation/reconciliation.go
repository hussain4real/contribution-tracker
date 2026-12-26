package reconciliation

import (
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/policies"
	"app/reconciliation"
)

const maxStatementBytes = 10 << 20 // 10 MiB

type IndexQuery struct {
	Status        string `json:"status"`
	Direction     string `json:"direction"`
	Search        string `json:"search"`
	PreviewImport *int64 `json:"preview_import"`
}

type StoreImportForm struct {
	Statement *web.Upload `json:"statement"`
}

func (f *StoreImportForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Statement, rule.Required),
	)
}

type CommitImportForm struct {
	Date          string  `json:"date"`
	Description   *string `json:"description"`
	Reference     *string `json:"reference"`
	Amount        *string `json:"amount"`
	Credit        *string `json:"credit"`
	Debit         *string `json:"debit"`
	Direction     *string `json:"direction"`
	SourceAccount *string `json:"source_account"`
}

func (f *CommitImportForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Date, rule.Required, rule.Max(255)),
	)
}

type StoreLinkForm struct {
	TargetType string  `json:"target_type"`
	TargetID   int64   `json:"target_id"`
	Amount     int64   `json:"amount"`
	Notes      *string `json:"notes"`
}

func (f *StoreLinkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TargetType, rule.Required, rule.Max(100)),
		rule.Field(&f.TargetID, rule.Required, rule.Min(1)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.Notes, rule.Max(500)),
	)
}

type UpdateStatusForm struct {
	Status string  `json:"status"`
	Reason *string `json:"reason"`
}

func (f *UpdateStatusForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required),
		rule.Field(&f.Reason, rule.Max(500)),
	)
}

type StorePeriodForm struct {
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
	BranchID *int64 `json:"branch_id"`
}

func (f *StorePeriodForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.StartsAt, rule.Required, rule.Date),
		rule.Field(&f.EndsAt, rule.Required, rule.Date),
	)
}

type ReopenPeriodForm struct {
	Reason string `json:"reason"`
}

func (f *ReopenPeriodForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

type StoreSettlementForm struct {
	TransactionIDs    []int64 `json:"transaction_ids"`
	Reference         string  `json:"reference"`
	SettledAt         string  `json:"settled_at"`
	BankTransactionID *int64  `json:"bank_transaction_id"`
	Notes             *string `json:"notes"`
}

func (f *StoreSettlementForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TransactionIDs, rule.Required, rule.Min(1)),
		rule.Field(&f.Reference, rule.Required, rule.Max(255)),
		rule.Field(&f.SettledAt, rule.Required, rule.Date),
		rule.Field(&f.Notes, rule.Max(500)),
	)
}

// Index renders the reconciliation workspace.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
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

	workspace, err := reconciliation.LoadWorkspace(r, family, reconciliation.WorkspaceFilters{
		Status:    strings.TrimSpace(query.Status),
		Direction: strings.TrimSpace(query.Direction),
		Search:    strings.TrimSpace(query.Search),
	}, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	var preview *models.ReconciliationImport
	if query.PreviewImport != nil && *query.PreviewImport > 0 {
		if imp, err := model.Query[models.ReconciliationImport]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *query.PreviewImport).
			First(r); err == nil {
			preview = &imp
		}
	}

	return inertia.Render("Reconciliation/Index", inertia.Props{
		"filters":        workspace.Filters,
		"transactions":   workspace.Transactions,
		"total":          workspace.Total,
		"summary":        workspace.Summary,
		"imports":        workspace.Imports,
		"periods":        workspace.Periods,
		"preview_import": preview,
		"can_reopen":     can(r, user, policies.ReopenReconciliation()),
	})
}

// ImportStore uploads a CSV bank statement and returns a preview mapping import.
func ImportStore(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreImportForm]()
	if err != nil {
		return web.Fail(err)
	}

	f, err := form.Statement.Open()
	if err != nil {
		return web.Invalid("statement", "Could not read uploaded statement.")
	}
	defer f.Close()

	content, err := io.ReadAll(io.LimitReader(f, maxStatementBytes+1))
	if err != nil {
		return web.Invalid("statement", "Could not read uploaded statement.")
	}
	if len(content) == 0 || len(content) > maxStatementBytes {
		return web.Invalid("statement", "Statement file must be non-empty and at most 10 MB.")
	}

	name := filepath.Base(strings.ReplaceAll(form.Statement.Name, "\\", "/"))
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".csv" && ext != ".txt" {
		return web.Invalid("statement", "Upload a CSV bank statement file.")
	}

	mimeType := http.DetectContentType(content)
	if !strings.HasPrefix(mimeType, "text/") && mimeType != "application/csv" && mimeType != "application/octet-stream" {
		return web.Invalid("statement", "Upload a valid plain-text CSV statement.")
	}

	imp, err := reconciliation.PreviewStatement(r, family, user, name, "text/csv", content)
	if err != nil {
		return web.Invalid("statement", err.Error())
	}

	if urls.Has(r, "reconciliation.index") {
		return web.RedirectRoute("reconciliation.index", "current_family", family.Slug, "preview_import", imp.ID).
			With("success", "Statement uploaded. Confirm the column mapping to import it.")
	}
	return web.Redirect("/"+family.Slug+"/reconciliation?preview_import="+strconv.FormatInt(imp.ID, 10)).
		With("success", "Statement uploaded. Confirm the column mapping to import it.")
}

// ImportCommit imports rows from a previewed statement using the selected column mapping.
func ImportCommit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	imp, err := model.FromRoute[models.ReconciliationImport](r, "reconciliation_import")
	if err != nil {
		return web.Fail(err)
	}
	if imp.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[CommitImportForm]()
	if err != nil {
		return web.Fail(err)
	}

	result, err := reconciliation.CommitImport(r, &imp, user, reconciliation.ColumnMapping{
		Date:          form.Date,
		Description:   form.Description,
		Reference:     form.Reference,
		Amount:        form.Amount,
		Credit:        form.Credit,
		Debit:         form.Debit,
		Direction:     form.Direction,
		SourceAccount: form.SourceAccount,
	})
	if err != nil {
		return web.Invalid("date", err.Error())
	}

	msg := "Imported " + strconv.Itoa(result.Imported) + " rows; " + strconv.Itoa(result.Duplicates) + " duplicates were safely skipped."
	if urls.Has(r, "reconciliation.index") {
		return web.RedirectRoute("reconciliation.index", "current_family", family.Slug).With("success", msg)
	}
	return web.Redirect("/"+family.Slug+"/reconciliation").With("success", msg)
}

// LinkStore attaches a ledger target to a bank transaction.
func LinkStore(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	bt, err := model.FromRoute[models.BankTransaction](r, "bank_transaction")
	if err != nil {
		return web.Fail(err)
	}
	if bt.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreLinkForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := reconciliation.Link(r, &bt, form.TargetType, form.TargetID, form.Amount, user, form.Notes); err != nil {
		return web.Invalid("target_id", err.Error())
	}

	return web.Back().With("success", "Reconciliation link saved.")
}

// LinkDestroy removes an existing reconciliation link.
func LinkDestroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	link, err := model.FromRoute[models.ReconciliationLink](r, "reconciliation_link")
	if err != nil {
		return web.Fail(err)
	}
	if link.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	if err := reconciliation.Unlink(r, &link, user); err != nil {
		return web.Invalid("link", err.Error())
	}

	return web.Back().With("success", "Reconciliation link removed.")
}

// TransactionStatusUpdate updates a bank transaction's reconciliation status.
func TransactionStatusUpdate(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	bt, err := model.FromRoute[models.BankTransaction](r, "bank_transaction")
	if err != nil {
		return web.Fail(err)
	}
	if bt.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[UpdateStatusForm]()
	if err != nil {
		return web.Fail(err)
	}
	status := enums.ReconciliationStatus(form.Status)
	if !status.Valid() {
		return web.Invalid("status", "Select a valid reconciliation status.")
	}

	if _, err := reconciliation.UpdateTransactionStatus(r, &bt, status, user, form.Reason); err != nil {
		return web.Invalid("status", err.Error())
	}

	return web.Back().With("success", "Transaction status updated.")
}

// PeriodStore opens a new reconciliation period.
func PeriodStore(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StorePeriodForm]()
	if err != nil {
		return web.Fail(err)
	}
	branchID, err := finance.ResolveWriteBranchID(r, user, family, form.BranchID, nil)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := reconciliation.CreatePeriod(r, family.ID, form.StartsAt, form.EndsAt, branchID); err != nil {
		return web.Invalid("starts_at", err.Error())
	}

	return web.Back().With("success", "Reconciliation period opened.")
}

// PeriodClose closes a reconciliation period with an immutable snapshot.
func PeriodClose(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	period, err := model.FromRoute[models.ReconciliationPeriod](r, "reconciliation_period")
	if err != nil {
		return web.Fail(err)
	}
	if period.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}
	if err := finance.EnsureBranchAccessible(r, user, family, period.BranchID, false); err != nil {
		return web.Fail(err)
	}
	if _, err := reconciliation.ClosePeriod(r, &period, user); err != nil {
		return web.Invalid("period", err.Error())
	}

	return web.Back().With("success", "Reconciliation period closed with an immutable snapshot.")
}

// PeriodReopen reopens a closed reconciliation period with an audit reason.
func PeriodReopen(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ReopenReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	period, err := model.FromRoute[models.ReconciliationPeriod](r, "reconciliation_period")
	if err != nil {
		return web.Fail(err)
	}
	if period.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}
	if err := finance.EnsureBranchAccessible(r, user, family, period.BranchID, false); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ReopenPeriodForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := reconciliation.ReopenPeriod(r, &period, user, form.Reason); err != nil {
		return web.Invalid("reason", err.Error())
	}

	return web.Back().With("success", "Reconciliation period reopened. Its closed snapshot remains preserved.")
}

// SettlementStore groups Paystack transactions into a reconciled settlement batch.
func SettlementStore(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageReconciliation()); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreSettlementForm]()
	if err != nil {
		return web.Fail(err)
	}

	var bankTx *models.BankTransaction
	if form.BankTransactionID != nil && *form.BankTransactionID > 0 {
		bt, err := model.Query[models.BankTransaction]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *form.BankTransactionID).
			First(r)
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		bankTx = &bt
	}

	settledAt, err := date.Parse(form.SettledAt)
	if err != nil {
		return web.Invalid("settled_at", "Enter a valid settlement date.")
	}
	if _, err := reconciliation.CreateSettlementGroup(r, family.ID, form.TransactionIDs, form.Reference, settledAt, user, bankTx, form.Notes); err != nil {
		return web.Invalid("reference", err.Error())
	}

	return web.Back().With("success", "Paystack settlement group created and reconciled.")
}

func currentFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user == nil {
		return nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	return user.Family
}

func can(r *web.Request, user *models.User, ability auth.Ability[models.User]) bool {
	ok, err := auth.Allows(r, user, ability)
	return err == nil && ok
}
