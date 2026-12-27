package enums

type PaymentSource string

const (
	PaymentSourceManual     PaymentSource = "manual"
	PaymentSourcePaystack   PaymentSource = "paystack"
	PaymentSourceBackfill   PaymentSource = "backfill"
	PaymentSourceCorrection PaymentSource = "correction"
)

func AllPaymentSources() []PaymentSource {
	return []PaymentSource{
		PaymentSourceManual,
		PaymentSourcePaystack,
		PaymentSourceBackfill,
		PaymentSourceCorrection,
	}
}

func (s PaymentSource) Valid() bool {
	switch s {
	case PaymentSourceManual, PaymentSourcePaystack, PaymentSourceBackfill, PaymentSourceCorrection:
		return true
	default:
		return false
	}
}

func (s PaymentSource) String() string {
	return string(s)
}

func (s PaymentSource) Label() string {
	switch s {
	case PaymentSourceManual:
		return "Manual"
	case PaymentSourcePaystack:
		return "Paystack"
	case PaymentSourceBackfill:
		return "Historical Backfill"
	case PaymentSourceCorrection:
		return "Correction"
	default:
		return string(s)
	}
}
