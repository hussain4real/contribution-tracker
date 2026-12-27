package enums

type OfflineMutationType string

const (
	OfflineMutationTypeManualPayment  OfflineMutationType = "manual_payment"
	OfflineMutationTypeExpense        OfflineMutationType = "expense"
	OfflineMutationTypeExpenseRequest OfflineMutationType = "expense_request"
	OfflineMutationTypeFundAdjustment OfflineMutationType = "fund_adjustment"
)

func AllOfflineMutationTypes() []OfflineMutationType {
	return []OfflineMutationType{
		OfflineMutationTypeManualPayment,
		OfflineMutationTypeExpense,
		OfflineMutationTypeExpenseRequest,
		OfflineMutationTypeFundAdjustment,
	}
}

func (t OfflineMutationType) Valid() bool {
	switch t {
	case OfflineMutationTypeManualPayment,
		OfflineMutationTypeExpense,
		OfflineMutationTypeExpenseRequest,
		OfflineMutationTypeFundAdjustment:
		return true
	default:
		return false
	}
}

func (t OfflineMutationType) String() string {
	return string(t)
}

func (t OfflineMutationType) Label() string {
	switch t {
	case OfflineMutationTypeManualPayment:
		return "Manual Payment"
	case OfflineMutationTypeExpense:
		return "Expense"
	case OfflineMutationTypeExpenseRequest:
		return "Expense Request"
	case OfflineMutationTypeFundAdjustment:
		return "Fund Adjustment"
	default:
		return string(t)
	}
}
