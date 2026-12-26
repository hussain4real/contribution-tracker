package paystack

import (
	"time"

	"app/enums"
	"app/models"
)

type AutopayChargeCalculator struct{}

func NewAutopayChargeCalculator() *AutopayChargeCalculator {
	return &AutopayChargeCalculator{}
}

func (AutopayChargeCalculator) ComputeAmount(mandate models.AutopayMandate, monthlyDue, totalOutstanding int64) int64 {
	maxAmount := max(int64(0), mandate.MaxChargeAmount)
	monthly := max(int64(0), monthlyDue)
	outstanding := max(int64(0), totalOutstanding)

	switch mandate.AmountPolicy {
	case enums.AutopayAmountPolicyMonthlyDue:
		return min(monthly, maxAmount)
	case enums.AutopayAmountPolicyFixedAmount:
		if outstanding <= 0 {
			return 0
		}
		fixed := int64(0)
		if mandate.FixedAmount != nil {
			fixed = max(int64(0), *mandate.FixedAmount)
		}
		return min(fixed, min(outstanding, maxAmount))
	case enums.AutopayAmountPolicyOutstandingUpToMax:
		return min(outstanding, maxAmount)
	default:
		return 0
	}
}

func (AutopayChargeCalculator) NextMonthlyAttemptAt(chargeDayOfMonth int, from time.Time) time.Time {
	base := from.UTC()
	nextMonth := time.Date(base.Year(), base.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	daysInMonth := time.Date(nextMonth.Year(), nextMonth.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := max(1, min(chargeDayOfMonth, daysInMonth))

	return time.Date(nextMonth.Year(), nextMonth.Month(), day, 8, 0, 0, 0, time.UTC)
}
