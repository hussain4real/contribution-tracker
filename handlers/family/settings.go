package family

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/expenses"
	"app/finance"
	"app/jobs"
	"app/models"
	"app/services"
)

type UpdateSettingsForm struct {
	Name          string  `json:"name"`
	Currency      string  `json:"currency"`
	DueDay        int64   `json:"due_day"`
	BankName      *string `json:"bank_name"`
	AccountName   *string `json:"account_name"`
	AccountNumber *string `json:"account_number"`
	BankCode      *string `json:"bank_code"`
}

func (f *UpdateSettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Currency, rule.Required, rule.Max(10)),
		rule.Field(&f.DueDay, rule.Required, rule.Min(1), rule.Max(31)),
		rule.Field(&f.BankName, rule.Max(255)),
		rule.Field(&f.AccountName, rule.Max(255)),
		rule.Field(&f.AccountNumber, rule.Max(50)),
		rule.Field(&f.BankCode, rule.Max(10)),
	)
}

type ReminderSettingsForm struct {
	ReminderDay int      `json:"reminder_day"`
	FollowUpDay int      `json:"follow_up_day"`
	Time        string   `json:"time"`
	Channels    []string `json:"channels"`
}

func (f *ReminderSettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ReminderDay, rule.Required, rule.Min(1), rule.Max(28)),
		rule.Field(&f.FollowUpDay, rule.Required, rule.Min(1), rule.Max(28)),
		rule.Field(&f.Time, rule.Required, rule.Regex(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)),
		rule.Field(&f.Channels, rule.Required, rule.Min(1)),
	)
}

type CategoryForm struct {
	Name          string `json:"name"`
	MonthlyAmount int64  `json:"monthly_amount"`
}

func (f *CategoryForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.MonthlyAmount, rule.Required, rule.Min(0)),
	)
}

type bankOption struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// SettingsEdit displays family configuration, categories, governance, and reminder settings.
func SettingsEdit(r *web.Request) *web.Response {
	user, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	cats, err := model.Query[models.FamilyCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("sort_order").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	catItems := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		count, _ := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereEq("family_category_id", c.ID).
			WhereNull("archived_at").
			Count(r)
		catItems = append(catItems, map[string]any{
			"id":             c.ID,
			"name":           c.Name,
			"monthly_amount": c.MonthlyAmount,
			"sort_order":     c.SortOrder,
			"members_count":  count,
		})
	}

	var approvalSettings any = map[string]any{"enabled": false, "threshold": 1, "approvers": 1}
	if family.ExpenseApprovalSettings != nil && family.ExpenseApprovalSettings.V != nil {
		approvalSettings = family.ExpenseApprovalSettings.V
	}
	var reminderSettings any = models.DefaultFamilyReminderSettings()
	if family.ReminderSettings != nil && family.ReminderSettings.V != nil {
		reminderSettings = family.ReminderSettings.V
	}
	supportsApprovals, _ := expenses.SupportsApprovals(r, family)

	return inertia.Render("Family/Settings", inertia.Props{
		"family": map[string]any{
			"id":                      family.ID,
			"name":                    family.Name,
			"slug":                    family.Slug,
			"currency":                family.Currency,
			"due_day":                 family.DueDay,
			"bank_name":               family.BankName,
			"account_name":            family.AccountName,
			"account_number":          family.AccountNumber,
			"bank_code":               family.BankCode,
			"has_paystack_subaccount": family.HasPaystackSubaccount(),
		},
		"financialGovernance": map[string]any{
			"member_financial_visibility": family.MemberFinancialVisibility,
			"settings":                    approvalSettings,
			"can_configure_approvals":     family.CreatedBy != nil && *family.CreatedBy == user.ID,
			"organization":                supportsApprovals,
		},
		"categories":       catItems,
		"reminderSettings": reminderSettings,
	})
}

// SettingsUpdate updates core family settings and queues Paystack subaccount sync when bank details change.
func SettingsUpdate(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[UpdateSettingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	bankCode := form.BankCode
	if (bankCode == nil || strings.TrimSpace(*bankCode) == "") && form.BankName != nil && strings.TrimSpace(*form.BankName) != "" {
		if resolved := lookupBankCode(r, *form.BankName); resolved != "" {
			bankCode = &resolved
		}
	}
	if form.BankName != nil && strings.TrimSpace(*form.BankName) != "" &&
		form.AccountNumber != nil && strings.TrimSpace(*form.AccountNumber) != "" &&
		(bankCode == nil || strings.TrimSpace(*bankCode) == "") {
		return web.Invalid("bank_name", "Please select a bank from the list so Paystack can identify the bank code.")
	}

	bankChanged := !equalStrPtr(family.BankCode, bankCode) || !equalStrPtr(family.AccountNumber, form.AccountNumber)
	if err := model.Update(r, family, db.Values{
		"name":           strings.TrimSpace(form.Name),
		"currency":       strings.TrimSpace(form.Currency),
		"due_day":        form.DueDay,
		"bank_name":      form.BankName,
		"account_name":   form.AccountName,
		"account_number": form.AccountNumber,
		"bank_code":      bankCode,
		"updated_at":     date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}

	family.BankCode = bankCode
	family.AccountNumber = form.AccountNumber
	if bankChanged && family.HasBankDetails() {
		if _, err := queue.Dispatch(r, jobs.SyncPaystackSubaccount{FamilyID: family.ID}); err != nil {
			r.Report(err)
		}
	}

	return web.Back().With("success", "Family settings updated.")
}

// ReminderSettingsUpdate schedules next-month contribution reminder settings with history preservation.
func ReminderSettingsUpdate(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[ReminderSettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.FollowUpDay <= form.ReminderDay {
		return web.Invalid("follow_up_day", "Follow-up day must be after the reminder day.")
	}
	for _, ch := range form.Channels {
		if ch != "mail" && ch != "whatsapp" && ch != "webpush" {
			return web.Invalid("channels", "Select valid reminder delivery channels.")
		}
	}

	now := date.Now(r).UTC()
	effective := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	var history []any
	if family.ReminderSettings != nil && family.ReminderSettings.V != nil {
		existing := family.ReminderSettings.V
		if rawHist, ok := existing["history"].([]any); ok {
			history = append(history, rawHist...)
		}
		if effFrom, ok := existing["effective_from"].(string); ok && effFrom < effective {
			copyMap := make(map[string]any, len(existing))
			for k, v := range existing {
				if k != "history" {
					copyMap[k] = v
				}
			}
			history = append(history, copyMap)
		}
	}
	if history == nil {
		history = []any{}
	}

	next := &db.JSON[map[string]any]{
		V: map[string]any{
			"reminder_day":   form.ReminderDay,
			"follow_up_day":  form.FollowUpDay,
			"time":           form.Time,
			"channels":       form.Channels,
			"effective_from": effective,
			"history":        history,
		},
	}
	if err := model.Update(r, family, db.Values{
		"reminder_settings": next,
		"updated_at":        now,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Contribution reminder settings updated.")
}

// CategoryStore creates a contribution category for the family.
func CategoryStore(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[CategoryForm]()
	if err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(form.Name)
	cats, err := model.Query[models.FamilyCategory]().WhereEq("family_id", family.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	var maxOrder int64 = -1
	for _, c := range cats {
		if c.SortOrder > maxOrder {
			maxOrder = c.SortOrder
		}
	}

	cat := models.FamilyCategory{
		FamilyID:      family.ID,
		Name:          name,
		Slug:          slugify(name),
		MonthlyAmount: form.MonthlyAmount,
		SortOrder:     maxOrder + 1,
	}
	if err := model.Create(r, &cat); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Category added.")
}

// CategoryUpdate updates a contribution category and propagates historical assignments.
func CategoryUpdate(r *web.Request) *web.Response {
	user, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	cat, err := model.FromRoute[models.FamilyCategory](r, "category")
	if err != nil {
		return web.Fail(err)
	}
	if cat.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[CategoryForm]()
	if err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(form.Name)

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("family_category_id", cat.ID).
		WhereNull("archived_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &cat, db.Values{
		"name":           name,
		"slug":           slugify(name),
		"monthly_amount": form.MonthlyAmount,
		"updated_at":     date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}
	cat.Name = name
	cat.Slug = slugify(name)
	cat.MonthlyAmount = form.MonthlyAmount

	for i := range memberships {
		if _, err := finance.AssignFamilyCategory(r, &memberships[i], &cat, user, false); err != nil {
			r.Report(err)
		}
	}

	return web.Back().With("success", "Category updated.")
}

// CategoryDestroy deletes an unreferenced contribution category.
func CategoryDestroy(r *web.Request) *web.Response {
	_, family, resp := adminFamily(r)
	if resp != nil {
		return resp
	}

	cat, err := model.FromRoute[models.FamilyCategory](r, "category")
	if err != nil {
		return web.Fail(err)
	}
	if cat.FamilyID != family.ID {
		return web.Abort(http.StatusForbidden)
	}

	hasMembers, _ := model.Query[models.FamilyMembership]().WhereEq("family_category_id", cat.ID).Exists(r)
	hasAssigns, _ := model.Query[models.FamilyMembershipCategoryAssignment]().WhereEq("family_category_id", cat.ID).Exists(r)
	hasContribs, _ := model.Query[models.Contribution]().WhereEq("family_category_id", cat.ID).Exists(r)
	if hasMembers || hasAssigns || hasContribs {
		return web.Back().With("error", "Cannot delete a category that is referenced by member or contribution history.")
	}

	if err := model.Delete(r, &cat); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Category deleted.")
}

// Banks returns Paystack bank options cached for 24 hours.
func Banks(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !user.IsAdmin() {
		return web.Abort(http.StatusForbidden)
	}

	return web.JSON(cachedBankOptions(r))
}

func cachedBankOptions(ctx context.Context) []bankOption {
	banks, err := cache.Remember[[]bankOption](ctx, "paystack_banks", 24*time.Hour, func(ctx context.Context) ([]bankOption, error) {
		resp, err := services.From(ctx).Paystack.ListBanks(ctx, "NGN")
		if err != nil {
			return []bankOption{}, nil
		}
		if ok, _ := resp["status"].(bool); !ok {
			return []bankOption{}, nil
		}
		raw, _ := resp["data"].([]any)
		out := make([]bankOption, 0, len(raw))
		for _, item := range raw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name, _ := m["name"].(string)
			code, _ := m["code"].(string)
			if name != "" && code != "" {
				out = append(out, bankOption{Name: name, Code: code})
			}
		}
		return out, nil
	})
	if err != nil || banks == nil {
		return []bankOption{}
	}
	return banks
}

func lookupBankCode(ctx context.Context, bankName string) string {
	target := strings.ToLower(strings.Join(strings.Fields(bankName), " "))
	for _, b := range cachedBankOptions(ctx) {
		if strings.ToLower(strings.Join(strings.Fields(b.Name), " ")) == target {
			return b.Code
		}
	}
	return ""
}

func equalStrPtr(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
