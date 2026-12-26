package enums

type ReportDeliveryStatus string

const (
	ReportDeliveryStatusPending    ReportDeliveryStatus = "pending"
	ReportDeliveryStatusProcessing ReportDeliveryStatus = "processing"
	ReportDeliveryStatusSent       ReportDeliveryStatus = "sent"
	ReportDeliveryStatusFailed     ReportDeliveryStatus = "failed"
)

func AllReportDeliveryStatuses() []ReportDeliveryStatus {
	return []ReportDeliveryStatus{
		ReportDeliveryStatusPending,
		ReportDeliveryStatusProcessing,
		ReportDeliveryStatusSent,
		ReportDeliveryStatusFailed,
	}
}

func (s ReportDeliveryStatus) Valid() bool {
	switch s {
	case ReportDeliveryStatusPending,
		ReportDeliveryStatusProcessing,
		ReportDeliveryStatusSent,
		ReportDeliveryStatusFailed:
		return true
	default:
		return false
	}
}

func (s ReportDeliveryStatus) String() string {
	return string(s)
}

func (s ReportDeliveryStatus) Label() string {
	switch s {
	case ReportDeliveryStatusPending:
		return "Pending"
	case ReportDeliveryStatusProcessing:
		return "Processing"
	case ReportDeliveryStatusSent:
		return "Sent"
	case ReportDeliveryStatusFailed:
		return "Failed"
	default:
		return string(s)
	}
}
