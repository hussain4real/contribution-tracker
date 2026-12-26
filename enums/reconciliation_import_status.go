package enums

type ReconciliationImportStatus string

const (
	ReconciliationImportStatusPreviewed ReconciliationImportStatus = "previewed"
	ReconciliationImportStatusImported  ReconciliationImportStatus = "imported"
	ReconciliationImportStatusFailed    ReconciliationImportStatus = "failed"
)

func AllReconciliationImportStatuses() []ReconciliationImportStatus {
	return []ReconciliationImportStatus{
		ReconciliationImportStatusPreviewed,
		ReconciliationImportStatusImported,
		ReconciliationImportStatusFailed,
	}
}

func (s ReconciliationImportStatus) Valid() bool {
	switch s {
	case ReconciliationImportStatusPreviewed, ReconciliationImportStatusImported, ReconciliationImportStatusFailed:
		return true
	default:
		return false
	}
}

func (s ReconciliationImportStatus) String() string {
	return string(s)
}

func (s ReconciliationImportStatus) Label() string {
	switch s {
	case ReconciliationImportStatusPreviewed:
		return "Previewed"
	case ReconciliationImportStatusImported:
		return "Imported"
	case ReconciliationImportStatusFailed:
		return "Failed"
	default:
		return string(s)
	}
}
