package enums

type AiActionKind string

const (
	AiActionKindPayment       AiActionKind = "payment"
	AiActionKindExpense       AiActionKind = "expense"
	AiActionKindAdjustment    AiActionKind = "adjustment"
	AiActionKindContributions AiActionKind = "contributions"
)

func AllAiActionKinds() []AiActionKind {
	return []AiActionKind{
		AiActionKindPayment,
		AiActionKindExpense,
		AiActionKindAdjustment,
		AiActionKindContributions,
	}
}

func (k AiActionKind) Valid() bool {
	switch k {
	case AiActionKindPayment, AiActionKindExpense, AiActionKindAdjustment, AiActionKindContributions:
		return true
	default:
		return false
	}
}

func (k AiActionKind) String() string {
	return string(k)
}

func (k AiActionKind) Label() string {
	switch k {
	case AiActionKindPayment:
		return "Payment"
	case AiActionKindExpense:
		return "Expense"
	case AiActionKindAdjustment:
		return "Adjustment"
	case AiActionKindContributions:
		return "Contributions"
	default:
		return string(k)
	}
}

func (k AiActionKind) Destination() string {
	switch k {
	case AiActionKindPayment:
		return "payments.create"
	case AiActionKindExpense:
		return "expenses.create"
	case AiActionKindAdjustment:
		return "fund-adjustments.index"
	case AiActionKindContributions:
		return "contributions.index"
	default:
		return ""
	}
}
