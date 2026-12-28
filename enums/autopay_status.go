package enums

type AutopayStatus string

const (
	AutopayStatusActive    AutopayStatus = "active"
	AutopayStatusPaused    AutopayStatus = "paused"
	AutopayStatusCancelled AutopayStatus = "cancelled"
)

func AllAutopayStatuses() []AutopayStatus {
	return []AutopayStatus{
		AutopayStatusActive,
		AutopayStatusPaused,
		AutopayStatusCancelled,
	}
}

func (s AutopayStatus) Valid() bool {
	switch s {
	case AutopayStatusActive, AutopayStatusPaused, AutopayStatusCancelled:
		return true
	default:
		return false
	}
}

func (s AutopayStatus) String() string {
	return string(s)
}

func (s AutopayStatus) Label() string {
	switch s {
	case AutopayStatusActive:
		return "Active"
	case AutopayStatusPaused:
		return "Paused"
	case AutopayStatusCancelled:
		return "Cancelled"
	default:
		return string(s)
	}
}
