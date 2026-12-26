package enums

type PaymentRiskAdvisoryBand string

const (
	PaymentRiskAdvisoryBandRoutineReview  PaymentRiskAdvisoryBand = "routine_review"
	PaymentRiskAdvisoryBandPriorityReview PaymentRiskAdvisoryBand = "priority_review"
)

func AllPaymentRiskAdvisoryBands() []PaymentRiskAdvisoryBand {
	return []PaymentRiskAdvisoryBand{
		PaymentRiskAdvisoryBandRoutineReview,
		PaymentRiskAdvisoryBandPriorityReview,
	}
}

func (b PaymentRiskAdvisoryBand) Valid() bool {
	switch b {
	case PaymentRiskAdvisoryBandRoutineReview, PaymentRiskAdvisoryBandPriorityReview:
		return true
	default:
		return false
	}
}

func (b PaymentRiskAdvisoryBand) String() string {
	return string(b)
}

func (b PaymentRiskAdvisoryBand) Label() string {
	switch b {
	case PaymentRiskAdvisoryBandRoutineReview:
		return "Routine review"
	case PaymentRiskAdvisoryBandPriorityReview:
		return "Priority review"
	default:
		return string(b)
	}
}
