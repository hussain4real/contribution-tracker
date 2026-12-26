package enums

type AutopayAmountPolicy string

const (
	AutopayAmountPolicyMonthlyDue         AutopayAmountPolicy = "monthly_due"
	AutopayAmountPolicyFixedAmount        AutopayAmountPolicy = "fixed_amount"
	AutopayAmountPolicyOutstandingUpToMax AutopayAmountPolicy = "outstanding_up_to_max"
)

func AllAutopayAmountPolicies() []AutopayAmountPolicy {
	return []AutopayAmountPolicy{
		AutopayAmountPolicyMonthlyDue,
		AutopayAmountPolicyFixedAmount,
		AutopayAmountPolicyOutstandingUpToMax,
	}
}

func (p AutopayAmountPolicy) Valid() bool {
	switch p {
	case AutopayAmountPolicyMonthlyDue, AutopayAmountPolicyFixedAmount, AutopayAmountPolicyOutstandingUpToMax:
		return true
	default:
		return false
	}
}

func (p AutopayAmountPolicy) String() string {
	return string(p)
}

func (p AutopayAmountPolicy) Label() string {
	switch p {
	case AutopayAmountPolicyMonthlyDue:
		return "Current monthly due"
	case AutopayAmountPolicyFixedAmount:
		return "Fixed recurring amount"
	case AutopayAmountPolicyOutstandingUpToMax:
		return "Total outstanding up to max cap"
	default:
		return string(p)
	}
}
