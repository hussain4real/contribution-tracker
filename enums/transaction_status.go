package enums

type TransactionStatus string

const (
	TransactionStatusInitiated TransactionStatus = "initiated"
	TransactionStatusVerified  TransactionStatus = "verified"
	TransactionStatusAllocated TransactionStatus = "allocated"
	TransactionStatusReversed  TransactionStatus = "reversed"
	TransactionStatusPending   TransactionStatus = "pending"
	TransactionStatusSuccess   TransactionStatus = "success"
	TransactionStatusFailed    TransactionStatus = "failed"
	TransactionStatusAbandoned TransactionStatus = "abandoned"
)

func AllTransactionStatuses() []TransactionStatus {
	return []TransactionStatus{
		TransactionStatusInitiated,
		TransactionStatusVerified,
		TransactionStatusAllocated,
		TransactionStatusReversed,
		TransactionStatusPending,
		TransactionStatusSuccess,
		TransactionStatusFailed,
		TransactionStatusAbandoned,
	}
}

func (s TransactionStatus) Valid() bool {
	switch s {
	case TransactionStatusInitiated,
		TransactionStatusVerified,
		TransactionStatusAllocated,
		TransactionStatusReversed,
		TransactionStatusPending,
		TransactionStatusSuccess,
		TransactionStatusFailed,
		TransactionStatusAbandoned:
		return true
	default:
		return false
	}
}

func (s TransactionStatus) String() string {
	return string(s)
}

func (s TransactionStatus) Label() string {
	switch s {
	case TransactionStatusInitiated:
		return "Initiated"
	case TransactionStatusVerified:
		return "Verified"
	case TransactionStatusAllocated:
		return "Allocated"
	case TransactionStatusReversed:
		return "Reversed"
	case TransactionStatusPending:
		return "Pending"
	case TransactionStatusSuccess:
		return "Successful"
	case TransactionStatusFailed:
		return "Failed"
	case TransactionStatusAbandoned:
		return "Abandoned"
	default:
		return string(s)
	}
}
