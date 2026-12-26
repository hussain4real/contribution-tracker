package enums

type DisputeStatus string

const (
	DisputeStatusOpen      DisputeStatus = "open"
	DisputeStatusResponded DisputeStatus = "responded"
	DisputeStatusResolved  DisputeStatus = "resolved"
	DisputeStatusRejected  DisputeStatus = "rejected"
)

func AllDisputeStatuses() []DisputeStatus {
	return []DisputeStatus{
		DisputeStatusOpen,
		DisputeStatusResponded,
		DisputeStatusResolved,
		DisputeStatusRejected,
	}
}

func (s DisputeStatus) Valid() bool {
	switch s {
	case DisputeStatusOpen, DisputeStatusResponded, DisputeStatusResolved, DisputeStatusRejected:
		return true
	default:
		return false
	}
}

func (s DisputeStatus) String() string {
	return string(s)
}

func (s DisputeStatus) Label() string {
	switch s {
	case DisputeStatusOpen:
		return "Open"
	case DisputeStatusResponded:
		return "Responded"
	case DisputeStatusResolved:
		return "Resolved"
	case DisputeStatusRejected:
		return "Rejected"
	default:
		return string(s)
	}
}

func (s DisputeStatus) IsClosed() bool {
	return s == DisputeStatusResolved || s == DisputeStatusRejected
}
