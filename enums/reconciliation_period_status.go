package enums

type ReconciliationPeriodStatus string

const (
	ReconciliationPeriodStatusOpen     ReconciliationPeriodStatus = "open"
	ReconciliationPeriodStatusClosed   ReconciliationPeriodStatus = "closed"
	ReconciliationPeriodStatusReopened ReconciliationPeriodStatus = "reopened"
)

func AllReconciliationPeriodStatuses() []ReconciliationPeriodStatus {
	return []ReconciliationPeriodStatus{
		ReconciliationPeriodStatusOpen,
		ReconciliationPeriodStatusClosed,
		ReconciliationPeriodStatusReopened,
	}
}

func (s ReconciliationPeriodStatus) Valid() bool {
	switch s {
	case ReconciliationPeriodStatusOpen, ReconciliationPeriodStatusClosed, ReconciliationPeriodStatusReopened:
		return true
	default:
		return false
	}
}

func (s ReconciliationPeriodStatus) String() string {
	return string(s)
}

func (s ReconciliationPeriodStatus) Label() string {
	switch s {
	case ReconciliationPeriodStatusOpen:
		return "Open"
	case ReconciliationPeriodStatusClosed:
		return "Closed"
	case ReconciliationPeriodStatusReopened:
		return "Reopened"
	default:
		return string(s)
	}
}
