package enums

type PaymentMethod string

const (
	PaymentMethodCash         PaymentMethod = "cash"
	PaymentMethodBankTransfer PaymentMethod = "bank_transfer"
	PaymentMethodPaystack     PaymentMethod = "paystack"
	PaymentMethodOther        PaymentMethod = "other"
)

func AllPaymentMethods() []PaymentMethod {
	return []PaymentMethod{
		PaymentMethodCash,
		PaymentMethodBankTransfer,
		PaymentMethodPaystack,
		PaymentMethodOther,
	}
}

func (m PaymentMethod) Valid() bool {
	switch m {
	case PaymentMethodCash, PaymentMethodBankTransfer, PaymentMethodPaystack, PaymentMethodOther:
		return true
	default:
		return false
	}
}

func (m PaymentMethod) String() string {
	return string(m)
}

func (m PaymentMethod) Label() string {
	switch m {
	case PaymentMethodCash:
		return "Cash"
	case PaymentMethodBankTransfer:
		return "Bank Transfer"
	case PaymentMethodPaystack:
		return "Paystack"
	case PaymentMethodOther:
		return "Other"
	default:
		return string(m)
	}
}
