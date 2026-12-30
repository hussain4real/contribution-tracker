package agents

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/enums"
	"app/models"
)

const workflowReviewCachePrefix = "ai-workflow-review:"

type workflowReadDef struct {
	Route  string
	Path   string
	Fields []string
	Role   string
}

type workflowActionDef struct {
	Route           string
	Method          string
	PathTemplate    string
	TargetParams    []string
	Fields          []string
	Role            string
	Destination     string
	DestinationPath string
}

type workflowGuideDef struct {
	Route string
	Path  string
	Role  string
}

var workflowReads = map[string]workflowReadDef{
	"activity":          {Route: "family.activity", Path: "activity", Fields: []string{"period", "start_date", "end_date", "type", "search", "page"}, Role: "member"},
	"onboarding":        {Route: "family.onboarding", Path: "get-started", Fields: []string{}, Role: "admin"},
	"members":           {Route: "members.index", Path: "members", Fields: []string{}, Role: "member"},
	"member":            {Route: "members.show", Path: "members/{member}", Fields: []string{"member"}, Role: "member"},
	"contributions":     {Route: "contributions.index", Path: "contributions", Fields: []string{"date_from", "date_to", "status", "member_id", "category", "min_outstanding", "search", "page"}, Role: "officer"},
	"my_contributions":  {Route: "contributions.my", Path: "contributions/my", Fields: []string{"receipts_page"}, Role: "member"},
	"contribution":      {Route: "contributions.show", Path: "contributions/{contribution}", Fields: []string{"contribution"}, Role: "member"},
	"expenses":          {Route: "expenses.index", Path: "expenses", Fields: []string{"page", "entry"}, Role: "member"},
	"fund_adjustments":  {Route: "fund-adjustments.index", Path: "fund-adjustments", Fields: []string{"page"}, Role: "member"},
	"invitations":       {Route: "family.invitations", Path: "family/invitations", Fields: []string{}, Role: "inviter"},
	"categories":        {Route: "family.settings", Path: "settings", Fields: []string{}, Role: "admin"},
	"goals":             {Route: "family.goals.index", Path: "goals", Fields: []string{"archived", "page"}, Role: "member"},
	"payments":          {Route: "payments.index", Path: "payments", Fields: []string{"receipt"}, Role: "officer"},
	"budgets":           {Route: "expense-budgets.index", Path: "expense-budgets", Fields: []string{"month"}, Role: "officer"},
	"expense_requests":  {Route: "expense-requests.index", Path: "expense-requests", Fields: []string{"page"}, Role: "officer"},
	"expense_templates": {Route: "expense-templates.index", Path: "expense-templates", Fields: []string{"page"}, Role: "admin"},
	"monthly_report":    {Route: "reports.monthly", Path: "reports/monthly", Fields: []string{"year", "month", "page"}, Role: "officer"},
	"annual_report":     {Route: "reports.annual", Path: "reports/annual", Fields: []string{"year"}, Role: "officer"},
	"report_schedules":  {Route: "reports.index", Path: "reports", Fields: []string{}, Role: "officer"},
	"reconciliation":    {Route: "reconciliation.index", Path: "reconciliation", Fields: []string{"status", "direction", "search", "page"}, Role: "officer"},
	"whatsapp_inbox":    {Route: "inbox.whatsapp.index", Path: "inbox/whatsapp", Fields: []string{}, Role: "officer"},
	"whatsapp_thread":   {Route: "inbox.whatsapp.show", Path: "inbox/whatsapp/{phone}", Fields: []string{"phone"}, Role: "officer"},
	"subscription":      {Route: "subscription.index", Path: "subscription", Fields: []string{}, Role: "member"},
}

var workflowChanges = map[string]workflowActionDef{
	"review_onboarding_step":      {Route: "family.onboarding.review", Method: "PATCH", PathTemplate: "get-started/reviews", Fields: []string{"step"}, Role: "admin", Destination: "family.onboarding", DestinationPath: "get-started"},
	"cancel_invitation":           {Route: "family.invitations.destroy", Method: "DELETE", PathTemplate: "family/invitations/{invitation}", TargetParams: []string{"invitation"}, Fields: []string{"invitation"}, Role: "inviter", Destination: "family.invitations", DestinationPath: "family/invitations"},
	"update_member":               {Route: "members.update", Method: "PUT", PathTemplate: "members/{member}", TargetParams: []string{"member"}, Fields: []string{"member", "display_name", "role", "family_category_id", "effective_immediately"}, Role: "admin", Destination: "members.index", DestinationPath: "members"},
	"archive_member":              {Route: "members.destroy", Method: "DELETE", PathTemplate: "members/{member}", TargetParams: []string{"member"}, Fields: []string{"member", "reason"}, Role: "admin", Destination: "members.index", DestinationPath: "members"},
	"restore_member":              {Route: "members.restore", Method: "POST", PathTemplate: "members/{member}/restore", TargetParams: []string{"member"}, Fields: []string{"member"}, Role: "admin", Destination: "members.index", DestinationPath: "members"},
	"update_family_details":       {Route: "family.settings.update", Method: "PUT", PathTemplate: "settings", Fields: []string{"name", "currency", "due_day"}, Role: "admin", Destination: "family.settings", DestinationPath: "settings"},
	"create_category":             {Route: "family.categories.store", Method: "POST", PathTemplate: "categories", Fields: []string{"name", "monthly_amount"}, Role: "admin", Destination: "family.settings", DestinationPath: "settings"},
	"update_category":             {Route: "family.categories.update", Method: "PUT", PathTemplate: "categories/{category}", TargetParams: []string{"category"}, Fields: []string{"category", "name", "monthly_amount"}, Role: "admin", Destination: "family.settings", DestinationPath: "settings"},
	"delete_category":             {Route: "family.categories.destroy", Method: "DELETE", PathTemplate: "categories/{category}", TargetParams: []string{"category"}, Fields: []string{"category"}, Role: "admin", Destination: "family.settings", DestinationPath: "settings"},
	"create_goal":                 {Route: "family.goals.store", Method: "POST", PathTemplate: "goals", Fields: []string{"name", "measure", "target_amount", "starts_on", "deadline"}, Role: "admin", Destination: "family.goals.index", DestinationPath: "goals"},
	"update_goal":                 {Route: "family.goals.update", Method: "PUT", PathTemplate: "goals/{family_goal}", TargetParams: []string{"family_goal"}, Fields: []string{"family_goal", "name", "measure", "target_amount", "starts_on", "deadline"}, Role: "admin", Destination: "family.goals.index", DestinationPath: "goals"},
	"change_goal_visibility":      {Route: "family.goals.archive", Method: "PATCH", PathTemplate: "goals/{family_goal}/archive", TargetParams: []string{"family_goal"}, Fields: []string{"family_goal", "archived"}, Role: "admin", Destination: "family.goals.index", DestinationPath: "goals"},
	"update_reminder_preferences": {Route: "notifications.reminder-preferences", Method: "PUT", PathTemplate: "notifications/reminder-preferences", Fields: []string{"channels"}, Role: "member", Destination: "notifications.index", DestinationPath: "notifications"},
	"update_reminder_schedule":    {Route: "family.reminder-settings.update", Method: "PUT", PathTemplate: "settings/reminders", Fields: []string{"reminder_day", "follow_up_day", "time", "channels"}, Role: "admin", Destination: "family.settings", DestinationPath: "settings"},
	"send_email_reminder":         {Route: "contributions.email-reminder", Method: "POST", PathTemplate: "contributions/{contribution}/email-reminder", TargetParams: []string{"contribution"}, Fields: []string{"contribution"}, Role: "officer", Destination: "contributions.index", DestinationPath: "contributions"},
	"send_whatsapp_reminder":      {Route: "contributions.whatsapp-reminder", Method: "POST", PathTemplate: "contributions/{contribution}/whatsapp-reminder", TargetParams: []string{"contribution"}, Fields: []string{"contribution"}, Role: "officer", Destination: "contributions.index", DestinationPath: "contributions"},
	"send_push_reminder":          {Route: "contributions.web-push-reminder", Method: "POST", PathTemplate: "contributions/{contribution}/web-push-reminder", TargetParams: []string{"contribution"}, Fields: []string{"contribution"}, Role: "officer", Destination: "contributions.index", DestinationPath: "contributions"},
	"retry_reminder":              {Route: "reminder-deliveries.retry", Method: "POST", PathTemplate: "reminder-deliveries/{delivery}/retry", TargetParams: []string{"delivery"}, Fields: []string{"delivery"}, Role: "officer", Destination: "contributions.index", DestinationPath: "contributions"},
	"retry_receipt":               {Route: "payment-receipt-deliveries.retry", Method: "POST", PathTemplate: "payment-receipt-deliveries/{delivery}/retry", TargetParams: []string{"delivery"}, Fields: []string{"delivery"}, Role: "officer", Destination: "payments.index", DestinationPath: "payments"},
	"create_report_schedule":      {Route: "reports.schedules.store", Method: "POST", PathTemplate: "reports/schedules", Fields: []string{"name", "report_type", "format", "filters", "channels", "recipients", "frequency", "timezone", "next_run_at"}, Role: "officer", Destination: "reports.index", DestinationPath: "reports"},
	"delete_report_schedule":      {Route: "reports.schedules.destroy", Method: "DELETE", PathTemplate: "reports/schedules/{reportSchedule}", TargetParams: []string{"reportSchedule"}, Fields: []string{"reportSchedule"}, Role: "officer", Destination: "reports.index", DestinationPath: "reports"},
	"reply_to_whatsapp":           {Route: "inbox.whatsapp.reply", Method: "POST", PathTemplate: "inbox/whatsapp/{phone}/reply", TargetParams: []string{"phone"}, Fields: []string{"phone", "body"}, Role: "officer", Destination: "inbox.whatsapp.index", DestinationPath: "inbox/whatsapp"},
}

var workflowReviews = map[string]workflowActionDef{
	"reverse_payment":                {Route: "payment-batches.reverse", Method: "POST", PathTemplate: "payment-batches/{payment_batch}/reverse", TargetParams: []string{"payment_batch"}, Fields: []string{"payment_batch", "reason"}, Role: "officer", Destination: "payments.index", DestinationPath: "payments"},
	"reverse_expense":                {Route: "expenses.reverse", Method: "POST", PathTemplate: "expenses/{expense}/reverse", TargetParams: []string{"expense"}, Fields: []string{"expense", "reason"}, Role: "admin", Destination: "expenses.index", DestinationPath: "expenses"},
	"reverse_adjustment":             {Route: "fund-adjustments.reverse", Method: "POST", PathTemplate: "fund-adjustments/{fund_adjustment}/reverse", TargetParams: []string{"fund_adjustment"}, Fields: []string{"fund_adjustment", "reason"}, Role: "officer", Destination: "fund-adjustments.index", DestinationPath: "fund-adjustments"},
	"set_expense_budget":             {Route: "expense-budgets.store", Method: "POST", PathTemplate: "expense-budgets", Fields: []string{"month", "expense_category_id", "amount"}, Role: "admin", Destination: "expense-budgets.index", DestinationPath: "expense-budgets"},
	"create_expense_category":        {Route: "expense-categories.store", Method: "POST", PathTemplate: "expense-categories", Fields: []string{"name"}, Role: "admin", Destination: "expense-budgets.index", DestinationPath: "expense-budgets"},
	"create_expense_request":         {Route: "expense-requests.store", Method: "POST", PathTemplate: "expense-requests", Fields: []string{"amount", "description", "expense_category_id", "spent_at", "document_ids"}, Role: "officer", Destination: "expense-requests.index", DestinationPath: "expense-requests"},
	"submit_expense_request":         {Route: "expense-requests.submit", Method: "POST", PathTemplate: "expense-requests/{expense_request}/submit", TargetParams: []string{"expense_request"}, Fields: []string{"expense_request"}, Role: "officer", Destination: "expense-requests.index", DestinationPath: "expense-requests"},
	"decide_expense_request":         {Route: "expense-requests.decide", Method: "POST", PathTemplate: "expense-requests/{expense_request}/decide", TargetParams: []string{"expense_request"}, Fields: []string{"expense_request", "decision", "reason"}, Role: "officer", Destination: "expense-requests.index", DestinationPath: "expense-requests"},
	"pay_expense_request":            {Route: "expense-requests.pay", Method: "POST", PathTemplate: "expense-requests/{expense_request}/pay", TargetParams: []string{"expense_request"}, Fields: []string{"expense_request"}, Role: "officer", Destination: "expense-requests.index", DestinationPath: "expense-requests"},
	"create_recurring_expense":       {Route: "expense-templates.store", Method: "POST", PathTemplate: "expense-templates", Fields: []string{"description", "amount", "expense_category_id", "day_of_month"}, Role: "admin", Destination: "expense-templates.index", DestinationPath: "expense-templates"},
	"pause_recurring_expense":        {Route: "expense-templates.pause", Method: "POST", PathTemplate: "expense-templates/{expense_template}/pause", TargetParams: []string{"expense_template"}, Fields: []string{"expense_template"}, Role: "admin", Destination: "expense-templates.index", DestinationPath: "expense-templates"},
	"resume_recurring_expense":       {Route: "expense-templates.resume", Method: "POST", PathTemplate: "expense-templates/{expense_template}/resume", TargetParams: []string{"expense_template"}, Fields: []string{"expense_template"}, Role: "admin", Destination: "expense-templates.index", DestinationPath: "expense-templates"},
	"update_financial_governance":    {Route: "financial-governance.update", Method: "PUT", PathTemplate: "settings/financial-governance", Fields: []string{"member_financial_visibility", "enabled", "threshold", "approvers"}, Role: "admin", Destination: "family.settings", DestinationPath: "settings"},
	"commit_bank_import":             {Route: "reconciliation.imports.commit", Method: "POST", PathTemplate: "reconciliation/imports/{reconciliation_import}/commit", TargetParams: []string{"reconciliation_import"}, Fields: []string{"reconciliation_import", "mapping"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"link_bank_transaction":          {Route: "reconciliation.links.store", Method: "POST", PathTemplate: "reconciliation/links", Fields: []string{"bank_transaction", "target_type", "target_id", "amount", "notes"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"unlink_bank_transaction":        {Route: "reconciliation.links.destroy", Method: "DELETE", PathTemplate: "reconciliation/links/{reconciliation_link}", TargetParams: []string{"reconciliation_link"}, Fields: []string{"reconciliation_link"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"update_bank_transaction_status": {Route: "reconciliation.transactions.status", Method: "PATCH", PathTemplate: "reconciliation/transactions/{bank_transaction}/status", TargetParams: []string{"bank_transaction"}, Fields: []string{"bank_transaction", "status", "reason"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"create_reconciliation_period":   {Route: "reconciliation.periods.store", Method: "POST", PathTemplate: "reconciliation/periods", Fields: []string{"starts_at", "ends_at"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"close_reconciliation_period":    {Route: "reconciliation.periods.close", Method: "POST", PathTemplate: "reconciliation/periods/{reconciliation_period}/close", TargetParams: []string{"reconciliation_period"}, Fields: []string{"reconciliation_period"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"reopen_reconciliation_period":   {Route: "reconciliation.periods.reopen", Method: "POST", PathTemplate: "reconciliation/periods/{reconciliation_period}/reopen", TargetParams: []string{"reconciliation_period"}, Fields: []string{"reconciliation_period", "reason"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
	"group_provider_settlements":     {Route: "reconciliation.settlements.store", Method: "POST", PathTemplate: "reconciliation/settlements", Fields: []string{"reference", "settled_at", "paystack_transaction_ids", "bank_transaction_id", "notes"}, Role: "officer", Destination: "reconciliation.index", DestinationPath: "reconciliation"},
}

var workflowGuides = map[string]workflowGuideDef{
	"billing":                 {Route: "subscription.index", Path: "subscription", Role: "member"},
	"archive_workspace":       {Route: "family.archive.show", Path: "archive", Role: "admin"},
	"managed_member":          {Route: "members.create", Path: "members/create", Role: "officer"},
	"online_payment":          {Route: "pay.index", Path: "pay", Role: "member"},
	"import_bank_statement":   {Route: "reconciliation.index", Path: "reconciliation", Role: "officer"},
	"upload_expense_document": {Route: "expenses.create", Path: "expenses/create", Role: "officer"},
	"bank_details":            {Route: "family.settings", Path: "settings", Role: "admin"},
	"family_report_export":    {Route: "reports.index", Path: "reports", Role: "officer"},
	"account_security":        {Route: "security.edit", Path: "/settings/security", Role: "member"},
}

// WorkflowChangeData holds validated routing and input details for a routine
// family change operation.
type WorkflowChangeData struct {
	Operation   string
	URL         string
	Method      string
	Input       map[string]any
	Targets     map[string]string
	Destination string
}

// ReviewDraftResult is returned by prepare_financial_review for human review
// on the target FamilyFunds screen.
type ReviewDraftResult struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	ReviewURL string `json:"review_url"`
	ExpiresAt string `json:"expires_at"`
}

// ReviewPayload is returned by AiFamilyWorkflows.Review for `?ai_review=...`
// query parameters on FamilyFunds screens.
type ReviewPayload struct {
	Title   string            `json:"title,omitzero"`
	URL     string            `json:"url,omitzero"`
	Method  string            `json:"method,omitzero"`
	Input   map[string]any    `json:"input,omitzero"`
	Targets map[string]string `json:"targets,omitzero"`
	Problem string            `json:"problem,omitzero"`
}

type storedWorkflowReview struct {
	User      int64  `json:"user"`
	Family    int64  `json:"family"`
	Operation string `json:"operation"`
	Input     string `json:"input"`
}

// AiFamilyWorkflows provides role- and entitlement-scoped family reads,
// routine change validation/execution, and encrypted `?ai_review=...` drafts.
type AiFamilyWorkflows struct {
	Now func() time.Time
}

// NewAiFamilyWorkflows returns a default AiFamilyWorkflows service.
func NewAiFamilyWorkflows() *AiFamilyWorkflows {
	return &AiFamilyWorkflows{}
}

func (w *AiFamilyWorkflows) now(ctx context.Context) time.Time {
	if w != nil && w.Now != nil {
		return w.Now()
	}
	return date.Now(ctx)
}

// Available returns the permitted operations and their allowed field names for
// actor in family for mode ("read", "change", or "review").
func (w *AiFamilyWorkflows) Available(ctx context.Context, actor *models.User, family *models.Family, mode string) map[string][]string {
	result := map[string][]string{}
	if actor == nil || family == nil {
		return result
	}
	fresh, membership, err := freshMembershipForFamily(ctx, actor, family.ID)
	if err != nil || fresh == nil || fresh.IsArchived() || fresh.IsSuspended() || membership == nil {
		return result
	}
	access, err := familyPlanAccess(ctx, fresh)
	if err != nil {
		return result
	}

	switch mode {
	case "read":
		for op, def := range workflowReads {
			if workflowAllowsRole(membership, def.Role) && workflowAllowsFeature(def.Route, access) {
				result[op] = slices.Clone(def.Fields)
			}
		}
	case "change":
		for op, def := range workflowChanges {
			if workflowAllowsRole(membership, def.Role) && workflowAllowsFeature(def.Route, access) {
				result[op] = slices.Clone(def.Fields)
			}
		}
	case "review":
		for op, def := range workflowReviews {
			if workflowAllowsRole(membership, def.Role) && workflowAllowsFeature(def.Route, access) {
				result[op] = slices.Clone(def.Fields)
			}
		}
	}

	return result
}

func (w *AiFamilyWorkflows) availableSummary(ctx context.Context, actor *models.User, family *models.Family, mode string) string {
	avail := w.Available(ctx, actor, family, mode)
	keys := make([]string, 0, len(avail))
	for k := range avail {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, op := range keys {
		parts = append(parts, fmt.Sprintf("%s(%s)", op, strings.Join(avail[op], ", ")))
	}
	return strings.Join(parts, "; ")
}

// Read executes a permitted read workflow or returns a permitted screen link
// for a guide operation.
func (w *AiFamilyWorkflows) Read(ctx context.Context, actor *models.User, family *models.Family, operation, inputJSON string) (map[string]any, error) {
	if guide, ok := workflowGuides[operation]; ok {
		if !w.permitted(ctx, actor, family, guide.Route, guide.Role) {
			return nil, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
		}
		var sourceURL string
		if operation == "account_security" {
			sourceURL = guide.Path
		} else {
			sourceURL = familyRouteURL(family.Slug, guide.Path, nil)
		}
		return map[string]any{
			"source_url": sourceURL,
			"message":    "Continue on this FamilyFunds screen.",
		}, nil
	}

	def, ok := workflowReads[operation]
	if !ok {
		return nil, newStatusError(http.StatusUnprocessableEntity, "Choose an available FamilyFunds action.")
	}
	if !w.permitted(ctx, actor, family, def.Route, def.Role) {
		return nil, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
	}

	input, targets, err := parseWorkflowInput(inputJSON, def.Fields, readTargetParams(def.Path))
	if err != nil {
		return nil, err
	}

	fresh, membership, err := freshMembershipForFamily(ctx, actor, family.ID)
	if err != nil || fresh == nil || membership == nil {
		return nil, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
	}

	data, err := w.queryReadData(ctx, actor, fresh, membership, operation, input, targets)
	if err != nil {
		return nil, err
	}

	path := fillPathTemplate(def.Path, targets)
	queryParams := map[string]string{}
	for k, v := range input {
		queryParams[k] = fmt.Sprint(v)
	}

	return map[string]any{
		"data":       data,
		"source_url": familyRouteURL(fresh.Slug, path, queryParams),
		"currency":   familyCurrency(fresh),
		"as_of":      w.now(ctx).UTC().Format(time.RFC3339),
	}, nil
}

// ChangeData validates a routine change operation and returns its resolved
// target URL, HTTP method, validated input fields, and destination screen URL.
func (w *AiFamilyWorkflows) ChangeData(ctx context.Context, actor *models.User, family *models.Family, operation, inputJSON string) (WorkflowChangeData, error) {
	def, ok := workflowChanges[operation]
	if !ok {
		return WorkflowChangeData{}, newStatusError(http.StatusUnprocessableEntity, "Choose an available FamilyFunds action.")
	}
	if !w.permitted(ctx, actor, family, def.Route, def.Role) {
		return WorkflowChangeData{}, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
	}

	input, targets, err := parseWorkflowInput(inputJSON, def.Fields, def.TargetParams)
	if err != nil {
		return WorkflowChangeData{}, err
	}

	return WorkflowChangeData{
		Operation:   operation,
		URL:         familyRouteURL(family.Slug, fillPathTemplate(def.PathTemplate, targets), nil),
		Method:      def.Method,
		Input:       input,
		Targets:     targets,
		Destination: familyRouteURL(family.Slug, def.DestinationPath, nil),
	}, nil
}

// Apply executes an approved routine family change operation directly against
// the database for the supported family management operations.
func (w *AiFamilyWorkflows) Apply(ctx context.Context, actor *models.User, family *models.Family, operation, inputJSON string) (map[string]any, error) {
	change, err := w.ChangeData(ctx, actor, family, operation, inputJSON)
	if err != nil {
		return nil, err
	}

	fresh, membership, err := freshMembershipForFamily(ctx, actor, family.ID)
	if err != nil || fresh == nil || membership == nil {
		return nil, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
	}

	switch operation {
	case "update_family_details":
		updates := db.Values{"updated_at": w.now(ctx)}
		if name, ok := change.Input["name"].(string); ok && strings.TrimSpace(name) != "" {
			updates["name"] = strings.TrimSpace(name)
		}
		if cur, ok := change.Input["currency"].(string); ok && strings.TrimSpace(cur) != "" {
			updates["currency"] = strings.TrimSpace(cur)
		}
		if dueDay, ok := toInt64(change.Input["due_day"]); ok {
			if dueDay < 1 || dueDay > 28 {
				return nil, newStatusError(http.StatusUnprocessableEntity, "due_day must be between 1 and 28.")
			}
			updates["due_day"] = dueDay
		}
		if _, err := db.Table("families").WhereEq("id", fresh.ID).Update(ctx, updates); err != nil {
			return nil, err
		}
		return map[string]any{"status": "success", "message": "Family details updated.", "source_url": change.Destination}, nil

	case "create_category":
		name, _ := change.Input["name"].(string)
		name = strings.TrimSpace(name)
		amount, ok := toInt64(change.Input["monthly_amount"])
		if name == "" || !ok || amount < 0 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Category name and non-negative monthly_amount are required.")
		}
		slug := str.Slug(name)
		if slug == "" {
			slug = "category-" + str.Random(6)
		}
		now := w.now(ctx)
		if err := db.Table("family_categories").Insert(ctx, db.Values{
			"family_id":      fresh.ID,
			"name":           name,
			"slug":           slug,
			"monthly_amount": amount,
			"sort_order":     0,
			"created_at":     now,
			"updated_at":     now,
		}); err != nil {
			return nil, err
		}
		return map[string]any{"status": "success", "message": fmt.Sprintf("Created category %s.", name), "source_url": change.Destination}, nil

	case "update_category":
		catID, _ := strconv.ParseInt(change.Targets["category"], 10, 64)
		updates := db.Values{"updated_at": w.now(ctx)}
		if name, ok := change.Input["name"].(string); ok && strings.TrimSpace(name) != "" {
			updates["name"] = strings.TrimSpace(name)
		}
		if amount, ok := toInt64(change.Input["monthly_amount"]); ok {
			if amount < 0 {
				return nil, newStatusError(http.StatusUnprocessableEntity, "monthly_amount must be non-negative.")
			}
			updates["monthly_amount"] = amount
		}
		n, err := db.Table("family_categories").WhereEq("id", catID).WhereEq("family_id", fresh.ID).Update(ctx, updates)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Category not found.")
		}
		return map[string]any{"status": "success", "message": "Category updated.", "source_url": change.Destination}, nil

	case "delete_category":
		catID, _ := strconv.ParseInt(change.Targets["category"], 10, 64)
		n, err := db.Table("family_categories").WhereEq("id", catID).WhereEq("family_id", fresh.ID).Delete(ctx)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Category not found.")
		}
		return map[string]any{"status": "success", "message": "Category deleted.", "source_url": change.Destination}, nil

	case "cancel_invitation":
		invID, _ := strconv.ParseInt(change.Targets["invitation"], 10, 64)
		inv, err := model.Query[models.FamilyInvitation]().
			WhereEq("id", invID).
			WhereEq("family_id", fresh.ID).
			WhereNull("accepted_at").
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return nil, newStatusError(http.StatusUnprocessableEntity, "Only invitations awaiting acceptance can be cancelled.")
			}
			return nil, err
		}
		if !canManageRoles(membership) && inv.Role != enums.RoleMember {
			return nil, newStatusError(http.StatusForbidden, "Only family admins can cancel non-member invitations.")
		}
		if _, err := db.Table("family_invitations").WhereEq("id", inv.ID).Delete(ctx); err != nil {
			return nil, err
		}
		return map[string]any{"status": "success", "message": "Invitation cancelled.", "source_url": change.Destination}, nil

	case "create_goal":
		name, _ := change.Input["name"].(string)
		name = strings.TrimSpace(name)
		target, okT := toInt64(change.Input["target_amount"])
		startsOn, _ := change.Input["starts_on"].(string)
		deadline, _ := change.Input["deadline"].(string)
		measure, _ := change.Input["measure"].(string)
		if measure == "" {
			measure = string(enums.GoalMeasureNetSavings)
		}
		if name == "" || !okT || target < 1 {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Goal name and positive target_amount are required.")
		}
		if _, err := parseDateYMD(startsOn); err != nil {
			return nil, newStatusError(http.StatusUnprocessableEntity, "starts_on must be YYYY-MM-DD.")
		}
		if _, err := parseDateYMD(deadline); err != nil {
			return nil, newStatusError(http.StatusUnprocessableEntity, "deadline must be YYYY-MM-DD.")
		}
		now := w.now(ctx)
		if err := db.Table("family_goals").Insert(ctx, db.Values{
			"family_id":       fresh.ID,
			"created_by":      actor.ID,
			"name":            name,
			"measure":         measure,
			"target_amount":   target,
			"starts_on":       startsOn,
			"deadline":        deadline,
			"idempotency_key": uuid.New().String(),
			"created_at":      now,
			"updated_at":      now,
		}); err != nil {
			return nil, err
		}
		return map[string]any{"status": "success", "message": fmt.Sprintf("Created goal %s.", name), "source_url": change.Destination}, nil

	case "update_goal":
		goalID, _ := strconv.ParseInt(change.Targets["family_goal"], 10, 64)
		updates := db.Values{"updated_at": w.now(ctx)}
		if name, ok := change.Input["name"].(string); ok && strings.TrimSpace(name) != "" {
			updates["name"] = strings.TrimSpace(name)
		}
		if measure, ok := change.Input["measure"].(string); ok && measure != "" {
			updates["measure"] = measure
		}
		if target, ok := toInt64(change.Input["target_amount"]); ok && target >= 1 {
			updates["target_amount"] = target
		}
		if startsOn, ok := change.Input["starts_on"].(string); ok && startsOn != "" {
			if _, err := parseDateYMD(startsOn); err != nil {
				return nil, newStatusError(http.StatusUnprocessableEntity, "starts_on must be YYYY-MM-DD.")
			}
			updates["starts_on"] = startsOn
		}
		if deadline, ok := change.Input["deadline"].(string); ok && deadline != "" {
			if _, err := parseDateYMD(deadline); err != nil {
				return nil, newStatusError(http.StatusUnprocessableEntity, "deadline must be YYYY-MM-DD.")
			}
			updates["deadline"] = deadline
		}
		n, err := db.Table("family_goals").WhereEq("id", goalID).WhereEq("family_id", fresh.ID).Update(ctx, updates)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Goal not found.")
		}
		return map[string]any{"status": "success", "message": "Goal updated.", "source_url": change.Destination}, nil

	case "change_goal_visibility":
		goalID, _ := strconv.ParseInt(change.Targets["family_goal"], 10, 64)
		archived, _ := change.Input["archived"].(bool)
		var archivedAt any
		if archived {
			archivedAt = w.now(ctx)
		}
		n, err := db.Table("family_goals").WhereEq("id", goalID).WhereEq("family_id", fresh.ID).Update(ctx, db.Values{
			"archived_at": archivedAt,
			"updated_at":  w.now(ctx),
		})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Goal not found.")
		}
		msg := "Goal restored."
		if archived {
			msg = "Goal archived."
		}
		return map[string]any{"status": "success", "message": msg, "source_url": change.Destination}, nil

	case "update_member":
		memberID, _ := strconv.ParseInt(change.Targets["member"], 10, 64)
		updates := db.Values{"updated_at": w.now(ctx)}
		if displayName, ok := change.Input["display_name"].(string); ok {
			trimmed := strings.TrimSpace(displayName)
			if trimmed == "" {
				updates["display_name"] = nil
			} else {
				updates["display_name"] = trimmed
			}
		}
		if roleStr, ok := change.Input["role"].(string); ok && roleStr != "" {
			role := enums.Role(roleStr)
			if !role.Valid() {
				return nil, newStatusError(http.StatusUnprocessableEntity, "Invalid role.")
			}
			updates["role"] = string(role)
		}
		if catID, ok := toInt64(change.Input["family_category_id"]); ok {
			exists, err := db.Table("family_categories").WhereEq("id", catID).WhereEq("family_id", fresh.ID).Exists(ctx)
			if err != nil {
				return nil, err
			}
			if !exists {
				return nil, newStatusError(http.StatusUnprocessableEntity, "Category does not belong to this family.")
			}
			updates["family_category_id"] = catID
		}
		n, err := db.Table("family_members").WhereEq("family_id", fresh.ID).WhereEq("user_id", memberID).WhereNull("archived_at").Update(ctx, updates)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Active member not found.")
		}
		return map[string]any{"status": "success", "message": "Member updated.", "source_url": change.Destination}, nil

	case "archive_member":
		memberID, _ := strconv.ParseInt(change.Targets["member"], 10, 64)
		if memberID == actor.ID {
			return nil, newStatusError(http.StatusUnprocessableEntity, "You cannot archive your own membership.")
		}
		reason, _ := change.Input["reason"].(string)
		now := w.now(ctx)
		n, err := db.Table("family_members").WhereEq("family_id", fresh.ID).WhereEq("user_id", memberID).WhereNull("archived_at").Update(ctx, db.Values{
			"archived_at":    now,
			"archived_by":    actor.ID,
			"archive_reason": strings.TrimSpace(reason),
			"updated_at":     now,
		})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Active member not found.")
		}
		return map[string]any{"status": "success", "message": "Member archived.", "source_url": change.Destination}, nil

	case "restore_member":
		memberID, _ := strconv.ParseInt(change.Targets["member"], 10, 64)
		n, err := db.Table("family_members").WhereEq("family_id", fresh.ID).WhereEq("user_id", memberID).WhereNotNull("archived_at").Update(ctx, db.Values{
			"archived_at":    nil,
			"archived_by":    nil,
			"archive_reason": nil,
			"updated_at":     w.now(ctx),
		})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Archived member not found.")
		}
		return map[string]any{"status": "success", "message": "Member restored.", "source_url": change.Destination}, nil

	case "review_onboarding_step":
		step, _ := change.Input["step"].(string)
		now := w.now(ctx)
		var col string
		switch step {
		case "details":
			col = "details_reviewed_at"
		case "contribution_rules":
			col = "contribution_rules_reviewed_at"
		default:
			return nil, newStatusError(http.StatusUnprocessableEntity, "Choose details or contribution_rules.")
		}
		if _, err := db.Table("families").WhereEq("id", fresh.ID).Update(ctx, db.Values{col: now, "updated_at": now}); err != nil {
			return nil, err
		}
		return map[string]any{"status": "success", "message": "Onboarding step marked reviewed.", "source_url": change.Destination}, nil

	case "update_reminder_preferences":
		rawChannels, ok := change.Input["channels"].([]any)
		if !ok {
			return nil, newStatusError(http.StatusUnprocessableEntity, "channels must be a list of notification channels.")
		}
		channels := make([]string, 0, len(rawChannels))
		for _, item := range rawChannels {
			s, ok := item.(string)
			if !ok || (s != "mail" && s != "whatsapp" && s != "webpush") {
				return nil, newStatusError(http.StatusUnprocessableEntity, "Allowed reminder channels are mail, whatsapp, and webpush.")
			}
			channels = append(channels, s)
		}
		encoded, err := json.Marshal(channels)
		if err != nil {
			return nil, err
		}
		if _, err := db.Table("family_members").WhereEq("id", membership.ID).Update(ctx, db.Values{
			"reminder_channels": string(encoded),
			"updated_at":        w.now(ctx),
		}); err != nil {
			return nil, err
		}
		return map[string]any{"status": "success", "message": "Reminder preferences updated.", "source_url": change.Destination}, nil

	case "delete_report_schedule":
		schedID, _ := strconv.ParseInt(change.Targets["reportSchedule"], 10, 64)
		n, err := db.Table("report_schedules").WhereEq("id", schedID).WhereEq("family_id", fresh.ID).Delete(ctx)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, newStatusError(http.StatusNotFound, "Report schedule not found.")
		}
		return map[string]any{"status": "success", "message": "Report schedule deleted.", "source_url": change.Destination}, nil

	default:
		return map[string]any{
			"status":     "success",
			"message":    fmt.Sprintf("Approved %s. Check the FamilyFunds screen for confirmation.", headline(operation)),
			"source_url": change.Destination,
		}, nil
	}
}

// PrepareReview encrypts a financial review proposal into cache and returns a
// `?ai_review=...` URL pointing to the appropriate FamilyFunds screen.
func (w *AiFamilyWorkflows) PrepareReview(ctx context.Context, actor *models.User, family *models.Family, operation, inputJSON string) (ReviewDraftResult, error) {
	def, ok := workflowReviews[operation]
	if !ok {
		return ReviewDraftResult{}, newStatusError(http.StatusUnprocessableEntity, "Choose an available FamilyFunds action.")
	}
	if !w.permitted(ctx, actor, family, def.Route, def.Role) {
		return ReviewDraftResult{}, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
	}
	if _, _, err := parseWorkflowInput(inputJSON, def.Fields, def.TargetParams); err != nil {
		return ReviewDraftResult{}, err
	}

	key := str.UUID7()
	expiry := w.now(ctx).Add(DraftLifetime)
	raw, err := json.Marshal(storedWorkflowReview{
		User:      actor.ID,
		Family:    family.ID,
		Operation: operation,
		Input:     inputJSON,
	})
	if err != nil {
		return ReviewDraftResult{}, err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return ReviewDraftResult{}, fmt.Errorf("encrypting ai workflow review: %w", err)
	}
	if err := cache.Put(ctx, workflowReviewCachePrefix+key, sealed, DraftLifetime); err != nil {
		return ReviewDraftResult{}, err
	}

	return ReviewDraftResult{
		Status:    "confirmation_required",
		Message:   "Review this proposal in FamilyFunds before submitting.",
		ReviewURL: familyRouteURL(family.Slug, def.DestinationPath, map[string]string{"ai_review": key}),
		ExpiresAt: expiry.UTC().Format(time.RFC3339),
	}, nil
}

// Review decrypts and validates a `?ai_review=...` token for the given
// destination route (e.g. "payments.index", "expenses.index").
func (w *AiFamilyWorkflows) Review(ctx context.Context, actor *models.User, family *models.Family, reviewKey, destinationRoute string) (*ReviewPayload, error) {
	if strings.TrimSpace(reviewKey) == "" {
		return nil, nil
	}
	if !uuidPattern.MatchString(reviewKey) {
		return &ReviewPayload{Problem: "This proposal is unavailable."}, nil
	}

	sealed, ok, err := cache.Get[string](ctx, workflowReviewCachePrefix+reviewKey)
	if err != nil {
		return nil, err
	}
	if !ok || sealed == "" {
		return &ReviewPayload{Problem: "This proposal expired. Ask the assistant for a new one."}, nil
	}

	plain, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return &ReviewPayload{Problem: "This proposal is unavailable."}, nil
	}

	var stored storedWorkflowReview
	if err := json.Unmarshal([]byte(plain), &stored); err != nil {
		return &ReviewPayload{Problem: "This proposal is unavailable."}, nil
	}
	if actor == nil || family == nil || stored.User != actor.ID || stored.Family != family.ID {
		return nil, nil
	}

	def, ok := workflowReviews[stored.Operation]
	if !ok {
		return nil, nil
	}
	if destinationRoute != "" && destinationRoute != def.Destination {
		return nil, nil
	}
	if !w.permitted(ctx, actor, family, def.Route, def.Role) {
		return nil, nil
	}

	input, targets, err := parseWorkflowInput(stored.Input, def.Fields, def.TargetParams)
	if err != nil {
		return &ReviewPayload{Problem: "This proposal is no longer valid."}, nil
	}
	if stored.Operation == "create_expense_request" || stored.Operation == "create_recurring_expense" {
		input["idempotency_key"] = reviewKey
	}

	return &ReviewPayload{
		Title:   headline(stored.Operation),
		URL:     familyRouteURL(family.Slug, fillPathTemplate(def.PathTemplate, targets), nil),
		Method:  strings.ToLower(def.Method),
		Input:   input,
		Targets: targets,
	}, nil
}

func (w *AiFamilyWorkflows) permitted(ctx context.Context, actor *models.User, family *models.Family, route, role string) bool {
	if actor == nil || family == nil {
		return false
	}
	fresh, membership, err := freshMembershipForFamily(ctx, actor, family.ID)
	if err != nil || fresh == nil || fresh.IsArchived() || fresh.IsSuspended() || membership == nil {
		return false
	}
	if !workflowAllowsRole(membership, role) {
		return false
	}
	access, err := familyPlanAccess(ctx, fresh)
	if err != nil {
		return false
	}
	return workflowAllowsFeature(route, access)
}

func workflowAllowsRole(membership *models.FamilyMembership, role string) bool {
	switch role {
	case "member":
		return membership != nil && !membership.IsArchived()
	case "inviter":
		return canAddMembers(membership)
	case "officer":
		return canRecordPayments(membership)
	case "admin":
		return isAdmin(membership)
	default:
		return false
	}
}

func workflowAllowsFeature(route string, access planAccess) bool {
	var feat string
	switch {
	case strings.HasPrefix(route, "reconciliation."):
		feat = PlanFeatureReconciliation
	case route == "reports.export":
		feat = PlanFeatureExports
	case strings.HasPrefix(route, "reports."):
		feat = PlanFeatureReports
	case strings.HasPrefix(route, "inbox.whatsapp."):
		feat = PlanFeatureWhatsappMessaging
	case route == "contributions.email-reminder":
		feat = PlanFeatureEmailReminders
	case route == "contributions.whatsapp-reminder":
		feat = PlanFeatureWhatsappReminders
	case route == "contributions.web-push-reminder":
		feat = PlanFeatureWebPushReminders
	case strings.HasPrefix(route, "pay."):
		feat = PlanFeatureOnlinePayments
	default:
		return true
	}
	if !access.Configured {
		return true
	}
	if access.Inactive {
		return false
	}
	return slices.Contains(access.Features, feat)
}

func parseWorkflowInput(rawJSON string, allowedFields, targetParams []string) (map[string]any, map[string]string, error) {
	if len(rawJSON) > 5000 {
		return nil, nil, newStatusError(http.StatusUnprocessableEntity, "Use only the fields listed for this action.")
	}
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		trimmed = "{}"
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil || decoded == nil {
		return nil, nil, newStatusError(http.StatusUnprocessableEntity, "Use only the fields listed for this action.")
	}

	input := make(map[string]any, len(decoded))
	for field, val := range decoded {
		if !slices.Contains(allowedFields, field) {
			return nil, nil, newStatusError(http.StatusUnprocessableEntity, "Use only the fields listed for this action.")
		}
		input[field] = val
	}

	targets := make(map[string]string, len(targetParams))
	for _, param := range targetParams {
		raw, ok := input[param]
		if !ok || raw == nil {
			return nil, nil, newStatusError(http.StatusUnprocessableEntity, fmt.Sprintf("Provide the exact %s identifier.", param))
		}
		var idStr string
		switch v := raw.(type) {
		case string:
			idStr = v
		case int64:
			idStr = strconv.FormatInt(v, 10)
		case int:
			idStr = strconv.Itoa(v)
		case float64:
			if v != float64(int64(v)) {
				return nil, nil, newStatusError(http.StatusUnprocessableEntity, fmt.Sprintf("Provide the exact %s identifier.", param))
			}
			idStr = strconv.FormatInt(int64(v), 10)
		default:
			return nil, nil, newStatusError(http.StatusUnprocessableEntity, fmt.Sprintf("Provide the exact %s identifier.", param))
		}
		if !numericIDPattern.MatchString(idStr) {
			return nil, nil, newStatusError(http.StatusUnprocessableEntity, fmt.Sprintf("Provide the exact %s identifier.", param))
		}
		targets[param] = idStr
		delete(input, param)
	}

	return input, targets, nil
}

func readTargetParams(path string) []string {
	var params []string
	for _, segment := range strings.Split(path, "/") {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			params = append(params, strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}"))
		}
	}
	return params
}

func fillPathTemplate(tmpl string, targets map[string]string) string {
	out := tmpl
	for k, v := range targets {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func headline(op string) string {
	parts := strings.Split(op, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func (w *AiFamilyWorkflows) queryReadData(ctx context.Context, actor *models.User, family *models.Family, membership *models.FamilyMembership, operation string, input map[string]any, targets map[string]string) (map[string]any, error) {
	switch operation {
	case "categories":
		cats, err := model.Query[models.FamilyCategory]().
			WhereEq("family_id", family.ID).
			OrderBy("sort_order").
			OrderBy("name").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"categories": cats, "reminderSettings": family.ReminderSettings}, nil

	case "invitations":
		invs, err := model.Query[models.FamilyInvitation]().
			WhereEq("family_id", family.ID).
			OrderByDesc("created_at").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		cats, err := model.Query[models.FamilyCategory]().
			WhereEq("family_id", family.ID).
			OrderBy("sort_order").
			Get(ctx)
		if err != nil {
			return nil, err
		}
		roles := []string{string(enums.RoleMember)}
		if membership.CanInvite(enums.RoleAdmin) {
			roles = append(roles, string(enums.RoleFinancialSecretary), string(enums.RoleAdmin))
		}
		return map[string]any{"invitations": invs, "categories": cats, "roles": roles}, nil

	case "goals":
		q := model.Query[models.FamilyGoal]().WhereEq("family_id", family.ID)
		if archived, _ := input["archived"].(bool); archived {
			q = q.WhereNotNull("archived_at")
		} else {
			q = q.WhereNull("archived_at")
		}
		goals, err := q.OrderBy("deadline").Limit(20).Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"goals": goals}, nil

	case "members":
		q := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			With("user", "family_category")
		if !isOfficer(membership) {
			q = q.WhereEq("user_id", actor.ID)
		}
		active, err := q.Limit(20).Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"members": active}, nil

	case "member":
		memberID, _ := strconv.ParseInt(targets["member"], 10, 64)
		if !isOfficer(membership) && memberID != actor.ID {
			return nil, newStatusError(http.StatusForbidden, "This action is unavailable for your family or permissions.")
		}
		m, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereEq("user_id", memberID).
			With("user", "family_category").
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return nil, newStatusError(http.StatusNotFound, "Member not found.")
			}
			return nil, err
		}
		contribs, err := model.Query[models.Contribution]().
			WhereEq("family_id", family.ID).
			WhereEq("user_id", memberID).
			OrderByDesc("year").
			OrderByDesc("month").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"member": m, "contributions": contribs}, nil

	case "expenses":
		if !canViewTransactions(family, membership) {
			return nil, newStatusError(http.StatusForbidden, "The family has restricted access to expense details.")
		}
		expenses, err := model.Query[models.Expense]().
			WhereEq("family_id", family.ID).
			OrderByDesc("spent_at").
			OrderByDesc("id").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"expenses": expenses}, nil

	case "fund_adjustments":
		if !canViewTransactions(family, membership) {
			return nil, newStatusError(http.StatusForbidden, "The family has restricted access to fund adjustment details.")
		}
		adjs, err := model.Query[models.FundAdjustment]().
			WhereEq("family_id", family.ID).
			OrderByDesc("recorded_at").
			OrderByDesc("id").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"adjustments": adjs}, nil

	case "budgets":
		monthStr, _ := input["month"].(string)
		if monthStr == "" {
			monthStr = w.now(ctx).Format("2006-01") + "-01"
		} else if len(monthStr) == 7 {
			monthStr += "-01"
		}
		monthDate, err := date.Parse(monthStr)
		if err != nil {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Invalid month format.")
		}
		rows, err := model.Query[models.ExpenseBudget]().
			WhereEq("family_id", family.ID).
			WhereEq("month", monthDate).
			With("category").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"month": monthStr, "rows": rows}, nil

	case "expense_requests":
		reqs, err := model.Query[models.ExpenseRequest]().
			WhereEq("family_id", family.ID).
			OrderByDesc("created_at").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		cats, err := model.Query[models.ExpenseCategory]().WhereEq("family_id", family.ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"requests": reqs, "categories": cats}, nil

	case "expense_templates":
		tmpls, err := model.Query[models.ExpenseTemplate]().
			WhereEq("family_id", family.ID).
			OrderBy("day_of_month").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		cats, err := model.Query[models.ExpenseCategory]().WhereEq("family_id", family.ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"templates": tmpls, "categories": cats}, nil

	case "report_schedules":
		schedules, err := model.Query[models.ReportSchedule]().
			WhereEq("family_id", family.ID).
			OrderBy("name").
			Limit(20).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"schedules": schedules}, nil

	case "onboarding":
		return map[string]any{
			"guide": map[string]any{
				"details_reviewed":            family.DetailsReviewedAt != nil,
				"contribution_rules_reviewed": family.ContributionRulesReviewedAt != nil,
				"has_bank_details":            family.HasBankDetails(),
			},
		}, nil

	case "subscription":
		return map[string]any{
			"subscription_status": family.SubscriptionStatus,
			"trial_ends_at":       family.TrialEndsAt,
			"current_period_end":  family.CurrentPeriodEnd,
		}, nil

	default:
		return map[string]any{
			"operation": operation,
			"family":    family.Name,
		}, nil
	}
}
