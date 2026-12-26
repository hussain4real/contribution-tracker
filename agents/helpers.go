package agents

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/model"

	"app/enums"
	"app/features"
	"app/models"
)

const (
	PlanFeatureBasicContributions = "basic_contributions"
	PlanFeatureManualPayments     = "manual_payments"
	PlanFeatureOnlinePayments     = "online_payments"
	PlanFeatureEmailReminders     = "email_reminders"
	PlanFeatureWebPushReminders   = "web_push_reminders"
	PlanFeatureReports            = "reports"
	PlanFeatureExports            = "exports"
	PlanFeatureReconciliation     = "reconciliation"
	PlanFeatureCampaigns          = "campaigns"
	PlanFeaturePaymentProofs      = "payment_proofs"
	PlanFeatureDisputes           = "disputes"
	PlanFeatureAutopay            = "autopay"
	PlanFeatureExpenseApprovals   = "expense_approvals"
	PlanFeatureAiAssistant        = "ai_assistant"
	PlanFeatureWhatsappReminders  = "whatsapp_reminders"
	PlanFeatureWhatsappMessaging  = "whatsapp_messaging"
)

var (
	currencyCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)
	numericIDPattern    = regexp.MustCompile(`^[0-9]{1,20}$`)
	dateYMDPattern      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	e164PhonePattern    = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)
	emailPattern        = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// StatusError is an error carrying an HTTP status code compatible with web.Fail.
type StatusError struct {
	Code    int
	Message string
	Err     error
}

func (e *StatusError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("http %d", e.Code)
}

func (e *StatusError) StatusCode() int { return e.Code }
func (e *StatusError) Unwrap() error   { return e.Err }

func newStatusError(code int, message string) error {
	return &StatusError{Code: code, Message: message}
}

func activeFamilyAndMembership(ctx context.Context, user *models.User) (*models.Family, *models.FamilyMembership, error) {
	if user == nil {
		return nil, nil, newStatusError(403, "Authentication required.")
	}

	familyID, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil, nil, nil
	}

	family, err := model.Query[models.Family]().
		WhereEq("id", familyID).
		WhereNull("archived_at").
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}

	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		With("family_category", "family_role").
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}

	membership.Family = &family
	membership.User = user
	return &family, &membership, nil
}

func freshMembershipForFamily(ctx context.Context, user *models.User, familyID int64) (*models.Family, *models.FamilyMembership, error) {
	if user == nil || familyID <= 0 {
		return nil, nil, nil
	}

	family, err := model.Query[models.Family]().
		WhereEq("id", familyID).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}

	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		With("family_category", "family_role").
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return &family, nil, nil
		}
		return nil, nil, err
	}

	membership.Family = &family
	membership.User = user
	return &family, &membership, nil
}

func membershipHasPermission(membership *models.FamilyMembership, permission enums.FamilyPermission) bool {
	if membership == nil || membership.IsArchived() {
		return false
	}
	if membership.FamilyRole != nil {
		return membership.FamilyRole.HasPermission(permission)
	}
	switch membership.Role {
	case enums.RoleAdmin:
		return true
	case enums.RoleFinancialSecretary:
		switch permission {
		case enums.FamilyPermissionMembersView,
			enums.FamilyPermissionPaymentsRecord,
			enums.FamilyPermissionExpensesRecord,
			enums.FamilyPermissionExpensesApprove,
			enums.FamilyPermissionReportsView,
			enums.FamilyPermissionExportsDownload,
			enums.FamilyPermissionReconciliationManage,
			enums.FamilyPermissionCampaignsManage,
			enums.FamilyPermissionSchedulesManage,
			enums.FamilyPermissionAuditsView:
			return true
		}
	}
	return false
}

func isOfficer(membership *models.FamilyMembership) bool {
	return membershipHasPermission(membership, enums.FamilyPermissionMembersView)
}

func canViewTotals(family *models.Family, membership *models.FamilyMembership) bool {
	if isOfficer(membership) {
		return true
	}
	if family == nil {
		return false
	}
	return family.MemberFinancialVisibility == "summary" || family.MemberFinancialVisibility == "transactions"
}

func canViewTransactions(family *models.Family, membership *models.FamilyMembership) bool {
	if isOfficer(membership) {
		return true
	}
	if family == nil {
		return false
	}
	return family.MemberFinancialVisibility == "transactions"
}

func canRecordPayments(membership *models.FamilyMembership) bool {
	return membershipHasPermission(membership, enums.FamilyPermissionPaymentsRecord) ||
		membershipHasPermission(membership, enums.FamilyPermissionExpensesRecord)
}

func canAddMembers(membership *models.FamilyMembership) bool {
	return membershipHasPermission(membership, enums.FamilyPermissionMembersManage) ||
		membershipHasPermission(membership, enums.FamilyPermissionPaymentsRecord)
}

func isAdmin(membership *models.FamilyMembership) bool {
	return membership != nil && !membership.IsArchived() && membership.Role == enums.RoleAdmin
}

func canManageRoles(membership *models.FamilyMembership) bool {
	return membershipHasPermission(membership, enums.FamilyPermissionRolesManage)
}

func isAiAssistantActive(ctx context.Context) (bool, error) {
	return feature.For(feature.Global{}).Active(ctx, features.AiAssistant)
}

type planAccess struct {
	Features   []string
	Configured bool
	Inactive   bool
}

func familyPlanAccess(ctx context.Context, family *models.Family) (planAccess, error) {
	if family == nil {
		return planAccess{}, nil
	}

	if family.PlatformPlanOverrideID != nil {
		plan, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanOverrideID).First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return planAccess{}, nil
			}
			return planAccess{}, err
		}
		var feats []string
		if plan.Features != nil {
			feats = plan.Features.V
		}
		return planAccess{Features: feats, Configured: true, Inactive: false}, nil
	}

	if family.PlatformPlanID == nil {
		return planAccess{Configured: false}, nil
	}

	plan, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanID).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return planAccess{Configured: false}, nil
		}
		return planAccess{}, err
	}

	var feats []string
	if plan.Features != nil {
		feats = plan.Features.V
	}

	now := time.Now()
	inTrial := family.TrialEndsAt != nil && family.TrialEndsAt.After(now)
	activeSub := family.HasActiveSubscription() && (family.CurrentPeriodEnd == nil || family.CurrentPeriodEnd.After(now))
	inactive := !plan.IsFree() && !activeSub && !inTrial

	return planAccess{
		Features:   feats,
		Configured: true,
		Inactive:   inactive,
	}, nil
}

func familyAllowsPlanFeature(ctx context.Context, family *models.Family, feat string) (bool, error) {
	if feat == "" {
		return true, nil
	}
	access, err := familyPlanAccess(ctx, family)
	if err != nil {
		return false, err
	}
	if !access.Configured {
		return true, nil
	}
	if access.Inactive {
		return false, nil
	}
	return slices.Contains(access.Features, feat), nil
}

func memberLimitError(ctx context.Context, family *models.Family) (string, error) {
	if family == nil {
		return "", nil
	}
	var limit *int64
	if family.MaxMembers != nil {
		limit = family.MaxMembers
	} else if family.PlatformPlanOverrideID != nil {
		if plan, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanOverrideID).First(ctx); err == nil {
			limit = plan.MaxMembers
		}
	} else if family.PlatformPlanID != nil {
		if plan, err := model.Query[models.PlatformPlan]().WhereEq("id", *family.PlatformPlanID).First(ctx); err == nil {
			limit = plan.MaxMembers
		}
	}
	if limit == nil {
		return "", nil
	}

	count, err := db.Table("family_members").
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		Count(ctx)
	if err != nil {
		return "", err
	}
	if int64(count) >= *limit {
		return fmt.Sprintf("This family has reached its active member limit of %d.", *limit), nil
	}
	return "", nil
}

func requiredExpenseApprovals(family *models.Family, amount int64) (int, error) {
	if family == nil || family.ExpenseApprovalSettings == nil || family.ExpenseApprovalSettings.V == nil {
		return 0, nil
	}
	settings := family.ExpenseApprovalSettings.V
	enabled, hasEnabled := settings["enabled"].(bool)
	if !hasEnabled || !enabled {
		if hasEnabled && !enabled {
			return 0, nil
		}
		return 0, errors.New("Expense approval settings need the family owner's review.")
	}

	threshold, okT := toInt64(settings["threshold"])
	approvers, okA := toInt64(settings["approvers"])
	if !okT || threshold < 1 || !okA || approvers < 1 || approvers > 10 {
		return 0, errors.New("Expense approval settings need the family owner's review.")
	}

	if amount >= threshold {
		return int(approvers), nil
	}
	return 0, nil
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.Trunc(n) != n {
			return 0, false
		}
		return int64(n), true
	}
	return 0, false
}

// Effective ledger queries (excluding reversed entries in financial_reversals).

func effectivePaymentsTotal(ctx context.Context, familyID int64) (int64, error) {
	type sumRow struct {
		Total int64 `db:"total"`
	}

	contribRow, err := db.Table("payments").
		SelectRaw("COALESCE(SUM(payments.amount), 0) AS total").
		Join("contributions", "contributions.id", "=", "payments.contribution_id").
		WhereEq("contributions.family_id", familyID).
		WhereRaw(
			"(payments.payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = payments.payment_batch_id))",
			models.PaymentBatchMorphType,
		).
		First[sumRow](ctx)
	if err != nil {
		return 0, err
	}

	campaignRow, err := db.Table("campaign_payment_allocations").
		SelectRaw("COALESCE(SUM(amount), 0) AS total").
		WhereEq("family_id", familyID).
		WhereRaw(
			"NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = campaign_payment_allocations.payment_batch_id)",
			models.PaymentBatchMorphType,
		).
		First[sumRow](ctx)
	if err != nil {
		return 0, err
	}

	return contribRow.Total + campaignRow.Total, nil
}

func effectiveAdjustmentsTotal(ctx context.Context, familyID int64) (int64, error) {
	type sumRow struct {
		Total int64 `db:"total"`
	}

	row, err := db.Table("fund_adjustments").
		SelectRaw("COALESCE(SUM(amount), 0) AS total").
		WhereEq("family_id", familyID).
		WhereRaw(
			"NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = fund_adjustments.id)",
			models.FundAdjustmentMorphType,
		).
		First[sumRow](ctx)
	if err != nil {
		return 0, err
	}
	return row.Total, nil
}

func effectiveExpensesTotal(ctx context.Context, familyID int64) (int64, error) {
	type sumRow struct {
		Total int64 `db:"total"`
	}

	row, err := db.Table("expenses").
		SelectRaw("COALESCE(SUM(amount), 0) AS total").
		WhereEq("family_id", familyID).
		WhereRaw(
			"NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = expenses.id)",
			models.ExpenseMorphType,
		).
		First[sumRow](ctx)
	if err != nil {
		return 0, err
	}
	return row.Total, nil
}

func effectivePaymentsByContribution(ctx context.Context, contributionIDs []int64) (map[int64]int64, error) {
	totals := make(map[int64]int64, len(contributionIDs))
	if len(contributionIDs) == 0 {
		return totals, nil
	}

	ids := make([]any, len(contributionIDs))
	for i, id := range contributionIDs {
		ids[i] = id
	}

	type paidRow struct {
		ContributionID int64 `db:"contribution_id"`
		Paid           int64 `db:"paid"`
	}

	rows, err := db.Table("payments").
		Select("contribution_id").
		SelectRaw("COALESCE(SUM(amount), 0) AS paid").
		WhereIn("contribution_id", ids).
		WhereRaw(
			"(payments.payment_batch_id IS NULL OR NOT EXISTS (SELECT 1 FROM financial_reversals fr WHERE fr.reversible_type = ? AND fr.reversible_id = payments.payment_batch_id))",
			models.PaymentBatchMorphType,
		).
		GroupBy("contribution_id").
		Get[paidRow](ctx)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		totals[row.ContributionID] = row.Paid
	}
	return totals, nil
}

func formatCurrency(amount int64, currency string) string {
	norm := strings.TrimSpace(currency)
	if norm == "" {
		norm = "₦"
	}
	formatted := formatNumber2dp(amount)
	if currencyCodePattern.MatchString(norm) {
		return norm + " " + formatted
	}
	return norm + formatted
}

func formatNumber2dp(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
		if len(s) > lead {
			b.WriteByte(',')
		}
	}
	for i := lead; i < len(s); i += 3 {
		if i > lead {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	b.WriteString(".00")
	return b.String()
}

func familyCurrency(family *models.Family) string {
	if family != nil && strings.TrimSpace(family.Currency) != "" {
		return family.Currency
	}
	return "₦"
}

func familyRouteURL(slug, path string, query map[string]string) string {
	base := "/f/" + url.PathEscape(slug)
	if path != "" {
		base += "/" + strings.TrimPrefix(path, "/")
	}
	if len(query) == 0 {
		return base
	}
	vals := url.Values{}
	for k, v := range query {
		if v != "" {
			vals.Set(k, v)
		}
	}
	if encoded := vals.Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
}

func parseDateYMD(raw string) (time.Time, error) {
	if !dateYMDPattern.MatchString(raw) {
		return time.Time{}, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", raw)
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", raw)
	}
	return t, nil
}

func monthLabel(year, month int) string {
	return time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Format("January 2006")
}

func round1dp(v float64) float64 {
	return math.Round(v*10) / 10
}
