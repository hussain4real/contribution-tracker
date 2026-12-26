package enums

type PaymentStatus string

const (
	PaymentStatusPaid    PaymentStatus = "paid"
	PaymentStatusPartial PaymentStatus = "partial"
	PaymentStatusUnpaid  PaymentStatus = "unpaid"
	PaymentStatusOverdue PaymentStatus = "overdue"
)

func AllPaymentStatuses() []PaymentStatus {
	return []PaymentStatus{
		PaymentStatusPaid,
		PaymentStatusPartial,
		PaymentStatusUnpaid,
		PaymentStatusOverdue,
	}
}

func (s PaymentStatus) Valid() bool {
	switch s {
	case PaymentStatusPaid, PaymentStatusPartial, PaymentStatusUnpaid, PaymentStatusOverdue:
		return true
	default:
		return false
	}
}

func (s PaymentStatus) String() string {
	return string(s)
}

func (s PaymentStatus) Label() string {
	switch s {
	case PaymentStatusPaid:
		return "Paid"
	case PaymentStatusPartial:
		return "Partial"
	case PaymentStatusUnpaid:
		return "Unpaid"
	case PaymentStatusOverdue:
		return "Overdue"
	default:
		return string(s)
	}
}

func (s PaymentStatus) Color() string {
	switch s {
	case PaymentStatusPaid:
		return "green"
	case PaymentStatusPartial:
		return "yellow"
	case PaymentStatusUnpaid:
		return "gray"
	case PaymentStatusOverdue:
		return "red"
	default:
		return "gray"
	}
}

func (s PaymentStatus) BadgeClasses() string {
	switch s {
	case PaymentStatusPaid:
		return "bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200"
	case PaymentStatusPartial:
		return "bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200"
	case PaymentStatusUnpaid:
		return "bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-200"
	case PaymentStatusOverdue:
		return "bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200"
	default:
		return "bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-200"
	}
}

func (s PaymentStatus) IsComplete() bool {
	return s == PaymentStatusPaid
}

func (s PaymentStatus) RequiresAttention() bool {
	return s == PaymentStatusOverdue || s == PaymentStatusPartial
}
