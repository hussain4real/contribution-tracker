package enums

type BankTransactionDirection string

const (
	BankTransactionDirectionCredit BankTransactionDirection = "credit"
	BankTransactionDirectionDebit  BankTransactionDirection = "debit"
)

func AllBankTransactionDirections() []BankTransactionDirection {
	return []BankTransactionDirection{
		BankTransactionDirectionCredit,
		BankTransactionDirectionDebit,
	}
}

func (d BankTransactionDirection) Valid() bool {
	switch d {
	case BankTransactionDirectionCredit, BankTransactionDirectionDebit:
		return true
	default:
		return false
	}
}

func (d BankTransactionDirection) String() string {
	return string(d)
}

func (d BankTransactionDirection) Label() string {
	switch d {
	case BankTransactionDirectionCredit:
		return "Money in"
	case BankTransactionDirectionDebit:
		return "Money out"
	default:
		return string(d)
	}
}
