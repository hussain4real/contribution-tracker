package enums

type TransactionType string

const (
	TransactionTypeContribution TransactionType = "contribution"
	TransactionTypeCampaign     TransactionType = "campaign"
	TransactionTypeAutopay      TransactionType = "autopay"
	TransactionTypeSubscription TransactionType = "subscription"
	TransactionTypeOneTime      TransactionType = "one_time"
	TransactionTypeRefund       TransactionType = "refund"
)

func AllTransactionTypes() []TransactionType {
	return []TransactionType{
		TransactionTypeContribution,
		TransactionTypeCampaign,
		TransactionTypeAutopay,
		TransactionTypeSubscription,
		TransactionTypeOneTime,
		TransactionTypeRefund,
	}
}

func (t TransactionType) Valid() bool {
	switch t {
	case TransactionTypeContribution,
		TransactionTypeCampaign,
		TransactionTypeAutopay,
		TransactionTypeSubscription,
		TransactionTypeOneTime,
		TransactionTypeRefund:
		return true
	default:
		return false
	}
}

func (t TransactionType) String() string {
	return string(t)
}

func (t TransactionType) Label() string {
	switch t {
	case TransactionTypeContribution:
		return "Contribution"
	case TransactionTypeCampaign:
		return "Campaign"
	case TransactionTypeAutopay:
		return "Autopay"
	case TransactionTypeSubscription:
		return "Subscription"
	case TransactionTypeOneTime:
		return "One Time"
	case TransactionTypeRefund:
		return "Refund"
	default:
		return string(t)
	}
}
