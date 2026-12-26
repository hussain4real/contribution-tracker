package enums

type PaymentRiskHistoryTier string

const (
	PaymentRiskHistoryTierUnavailable  PaymentRiskHistoryTier = "unavailable"
	PaymentRiskHistoryTierPooled       PaymentRiskHistoryTier = "pooled"
	PaymentRiskHistoryTierExperimental PaymentRiskHistoryTier = "experimental"
	PaymentRiskHistoryTierStandard     PaymentRiskHistoryTier = "standard"
)

func AllPaymentRiskHistoryTiers() []PaymentRiskHistoryTier {
	return []PaymentRiskHistoryTier{
		PaymentRiskHistoryTierUnavailable,
		PaymentRiskHistoryTierPooled,
		PaymentRiskHistoryTierExperimental,
		PaymentRiskHistoryTierStandard,
	}
}

func PaymentRiskHistoryTierForHistoryCount(periods int) PaymentRiskHistoryTier {
	switch {
	case periods < 3:
		return PaymentRiskHistoryTierUnavailable
	case periods < 6:
		return PaymentRiskHistoryTierPooled
	case periods < 12:
		return PaymentRiskHistoryTierExperimental
	default:
		return PaymentRiskHistoryTierStandard
	}
}

func (t PaymentRiskHistoryTier) Valid() bool {
	switch t {
	case PaymentRiskHistoryTierUnavailable,
		PaymentRiskHistoryTierPooled,
		PaymentRiskHistoryTierExperimental,
		PaymentRiskHistoryTierStandard:
		return true
	default:
		return false
	}
}

func (t PaymentRiskHistoryTier) String() string {
	return string(t)
}

func (t PaymentRiskHistoryTier) Label() string {
	switch t {
	case PaymentRiskHistoryTierUnavailable:
		return "Insufficient history"
	case PaymentRiskHistoryTierPooled:
		return "Pooled baseline"
	case PaymentRiskHistoryTierExperimental:
		return "Experimental"
	case PaymentRiskHistoryTierStandard:
		return "Standard advisory"
	default:
		return string(t)
	}
}

func (t PaymentRiskHistoryTier) Warning() string {
	switch t {
	case PaymentRiskHistoryTierUnavailable:
		return "No score is available because fewer than three mature periods were recorded before the cutoff."
	case PaymentRiskHistoryTierPooled:
		return "Only the portfolio baseline is shown; this is not an individualized probability."
	case PaymentRiskHistoryTierExperimental:
		return "This score is experimental because the member has fewer than twelve mature periods."
	default:
		return ""
	}
}
