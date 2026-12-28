package enums

type ReconciliationStatus string

const (
	ReconciliationStatusUnmatched ReconciliationStatus = "unmatched"
	ReconciliationStatusSuggested ReconciliationStatus = "suggested"
	ReconciliationStatusMatched   ReconciliationStatus = "matched"
	ReconciliationStatusIgnored   ReconciliationStatus = "ignored"
	ReconciliationStatusDisputed  ReconciliationStatus = "disputed"
)

func AllReconciliationStatuses() []ReconciliationStatus {
	return []ReconciliationStatus{
		ReconciliationStatusUnmatched,
		ReconciliationStatusSuggested,
		ReconciliationStatusMatched,
		ReconciliationStatusIgnored,
		ReconciliationStatusDisputed,
	}
}

func (s ReconciliationStatus) Valid() bool {
	switch s {
	case ReconciliationStatusUnmatched,
		ReconciliationStatusSuggested,
		ReconciliationStatusMatched,
		ReconciliationStatusIgnored,
		ReconciliationStatusDisputed:
		return true
	default:
		return false
	}
}

func (s ReconciliationStatus) String() string {
	return string(s)
}

func (s ReconciliationStatus) Label() string {
	switch s {
	case ReconciliationStatusUnmatched:
		return "Unmatched"
	case ReconciliationStatusSuggested:
		return "Suggested"
	case ReconciliationStatusMatched:
		return "Matched"
	case ReconciliationStatusIgnored:
		return "Ignored"
	case ReconciliationStatusDisputed:
		return "Disputed"
	default:
		return string(s)
	}
}
