package enums

type AutopayAttemptStatus string

const (
	AutopayAttemptStatusQueued            AutopayAttemptStatus = "queued"
	AutopayAttemptStatusProcessing        AutopayAttemptStatus = "processing"
	AutopayAttemptStatusChallengeRequired AutopayAttemptStatus = "challenge_required"
	AutopayAttemptStatusSucceeded         AutopayAttemptStatus = "succeeded"
	AutopayAttemptStatusFailed            AutopayAttemptStatus = "failed"
)

func AllAutopayAttemptStatuses() []AutopayAttemptStatus {
	return []AutopayAttemptStatus{
		AutopayAttemptStatusQueued,
		AutopayAttemptStatusProcessing,
		AutopayAttemptStatusChallengeRequired,
		AutopayAttemptStatusSucceeded,
		AutopayAttemptStatusFailed,
	}
}

func (s AutopayAttemptStatus) Valid() bool {
	switch s {
	case AutopayAttemptStatusQueued,
		AutopayAttemptStatusProcessing,
		AutopayAttemptStatusChallengeRequired,
		AutopayAttemptStatusSucceeded,
		AutopayAttemptStatusFailed:
		return true
	default:
		return false
	}
}

func (s AutopayAttemptStatus) String() string {
	return string(s)
}

func (s AutopayAttemptStatus) Label() string {
	switch s {
	case AutopayAttemptStatusQueued:
		return "Queued"
	case AutopayAttemptStatusProcessing:
		return "Processing"
	case AutopayAttemptStatusChallengeRequired:
		return "Verification Required"
	case AutopayAttemptStatusSucceeded:
		return "Succeeded"
	case AutopayAttemptStatusFailed:
		return "Failed"
	default:
		return string(s)
	}
}
