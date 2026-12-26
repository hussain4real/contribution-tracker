package enums

type PaymentProofStatus string

const (
	PaymentProofStatusPending  PaymentProofStatus = "pending"
	PaymentProofStatusApproved PaymentProofStatus = "approved"
	PaymentProofStatusRejected PaymentProofStatus = "rejected"
)

func AllPaymentProofStatuses() []PaymentProofStatus {
	return []PaymentProofStatus{
		PaymentProofStatusPending,
		PaymentProofStatusApproved,
		PaymentProofStatusRejected,
	}
}

func (s PaymentProofStatus) Valid() bool {
	switch s {
	case PaymentProofStatusPending, PaymentProofStatusApproved, PaymentProofStatusRejected:
		return true
	default:
		return false
	}
}

func (s PaymentProofStatus) String() string {
	return string(s)
}

func (s PaymentProofStatus) Label() string {
	switch s {
	case PaymentProofStatusPending:
		return "Pending Review"
	case PaymentProofStatusApproved:
		return "Approved"
	case PaymentProofStatusRejected:
		return "Rejected"
	default:
		return string(s)
	}
}
