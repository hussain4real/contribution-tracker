package agents

import (
	"fmt"
	"strings"
)

// Build speech from authorized totals, never from a transcript or formatted chat message.
type WhatsAppAnswer struct {
	Text        string
	Spoken      string
	FollowUp    string
	MemberID    int64
	Receipts    []int64
	Obligations []int64
	Attempts    []int64
}

func spokenAmount(amount int64, currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	unit := map[string]string{
		"NGN": "naira", "₦": "naira", "USD": "US dollars", "EUR": "euros", "€": "euros",
		"GBP": "pounds", "£": "pounds", "QAR": "Qatari riyals", "GHS": "Ghana cedis",
		"CAD": "Canadian dollars", "KES": "Kenyan shillings", "ZAR": "rand", "AED": "dirhams",
		"INR": "Indian rupees", "SAR": "Saudi riyals", "AUD": "Australian dollars",
	}[code]
	if unit == "" {
		if !currencyCodePattern.MatchString(code) {
			return ""
		}
		unit = strings.Join(strings.Split(code, ""), " ")
	}
	if amount == 1 || amount == -1 {
		unit = strings.TrimSuffix(unit, "s")
	}
	n := strings.TrimSuffix(formatNumber2dp(amount), ".00")
	return strings.Replace(n, "-", "minus ", 1) + " " + unit
}

func contributionSpeech(q WhatsAppQuestion, currency string, paid, outstanding int64, unpaid int) string {
	if outstanding == 0 {
		return "Your contributions" + q.period() + " are paid in full."
	}
	amount := spokenAmount(outstanding, currency)
	if amount == "" {
		return ""
	}
	s := "You have " + amount + " left to pay for your contributions" + q.period() + "."
	if q.Intent == "dues" && unpaid > 1 {
		s += fmt.Sprintf(" This covers %d unpaid months.", unpaid)
	}
	if paid > 0 {
		s += " You've paid " + spokenAmount(paid, currency) + " so far."
	}
	return s
}
