package enums

type ReportType string

const (
	ReportTypeContributionRegister ReportType = "contribution_register"
	ReportTypeContributionAging    ReportType = "contribution_aging"
	ReportTypeMemberStatement      ReportType = "member_statement"
	ReportTypeCategoryPerformance  ReportType = "category_performance"
	ReportTypeFundStatement        ReportType = "fund_statement"
	ReportTypeCashFlow             ReportType = "cash_flow"
	ReportTypeExpenseTotals        ReportType = "expense_totals"
	ReportTypeReversals            ReportType = "reversals"
	ReportTypeAuditActivity        ReportType = "audit_activity"
	ReportTypeReceipt              ReportType = "receipt"
)

func AllReportTypes() []ReportType {
	return []ReportType{
		ReportTypeContributionRegister,
		ReportTypeContributionAging,
		ReportTypeMemberStatement,
		ReportTypeCategoryPerformance,
		ReportTypeFundStatement,
		ReportTypeCashFlow,
		ReportTypeExpenseTotals,
		ReportTypeReversals,
		ReportTypeAuditActivity,
		ReportTypeReceipt,
	}
}

func (t ReportType) Valid() bool {
	switch t {
	case ReportTypeContributionRegister,
		ReportTypeContributionAging,
		ReportTypeMemberStatement,
		ReportTypeCategoryPerformance,
		ReportTypeFundStatement,
		ReportTypeCashFlow,
		ReportTypeExpenseTotals,
		ReportTypeReversals,
		ReportTypeAuditActivity,
		ReportTypeReceipt:
		return true
	default:
		return false
	}
}

func (t ReportType) String() string {
	return string(t)
}

func (t ReportType) Label() string {
	switch t {
	case ReportTypeContributionRegister:
		return "Contribution Register"
	case ReportTypeContributionAging:
		return "Contribution Aging"
	case ReportTypeMemberStatement:
		return "Member Statement"
	case ReportTypeCategoryPerformance:
		return "Category Performance"
	case ReportTypeFundStatement:
		return "Fund Statement"
	case ReportTypeCashFlow:
		return "Cash Flow"
	case ReportTypeExpenseTotals:
		return "Expense & Category Totals"
	case ReportTypeReversals:
		return "Reversals"
	case ReportTypeAuditActivity:
		return "Audit Activity"
	case ReportTypeReceipt:
		return "Payment Receipt"
	default:
		return string(t)
	}
}
