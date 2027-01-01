package agents

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/date"
)

type WhatsAppAnswer struct {
	Text        string
	Spoken      string // Only approved plain text, never the transcript or the formatted message.
	FollowUp    string
	MemberID    int64
	Receipts    []int64
	Obligations []int64
	Attempts    []int64
}

var textOnlyChat = regexp.MustCompile(`(?i)\b(?:confirm(?:ation)?|approve|reject|unlink|otp|code|tx|sc|https?|www|(?:bank|card|account) (?:details|number))\b`)

// Only a validated chat answer can supply prose. Recheck after removing emphasis
// so formatting cannot hide a restricted word, link or claim of a completed action.
func (q WhatsAppQuestion) spokenChat() string {
	// The installed voice uses English phonemes. Don't silently drop words in other scripts.
	if strings.ContainsAny(q.Reply, "~`[]{}<>/\\@#|") || strings.ContainsFunc(q.Reply, func(r rune) bool {
		return unsafeChatRune(r) || (unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r))
	}) {
		return ""
	}
	plain := strings.Map(func(r rune) rune {
		switch r {
		case '*', '_', '“', '”', '"':
			return -1
		case '’', '‘':
			return '\''
		case '—', '–':
			return ','
		case '…':
			return '.'
		case '•':
			return ' '
		}
		if unicode.In(r, unicode.Cf, unicode.Variation_Selector) {
			return -1
		}
		if unicode.IsSymbol(r) {
			return ' '
		}
		return r
	}, q.Reply)
	var lines []string
	for line := range strings.SplitSeq(plain, "\n") {
		line = strings.TrimLeft(strings.Join(strings.Fields(line), " "), "- ")
		if !strings.ContainsFunc(line, unicode.IsLetter) {
			continue
		}
		if last, _ := utf8.DecodeLastRuneInString(line); !strings.ContainsRune(".!?", last) {
			line = strings.TrimRight(line, ",:;") + "."
		}
		lines = append(lines, line)
	}
	q.Reply = strings.Join(lines, " ")
	if q.conversation().Intent != "chat" || textOnlyChat.MatchString(q.Reply) {
		return ""
	}
	return spokenExcerpt(q.Reply)
}

// Stay within the offline renderer's phoneme and time budgets without
// cutting an instruction in half. The complete answer is already in chat.
func spokenExcerpt(text string) string {
	end, sentences := 0, 0
	for i, r := range text {
		if !strings.ContainsRune(".!?", r) || i+1 < len(text) && text[i+1] != ' ' {
			continue
		}
		if utf8.RuneCountInString(text[:i+1]) > 140 || len(strings.Fields(text[:i+1])) > 25 {
			break
		}
		end = i + 1
		sentences++
		if sentences == 3 {
			break
		}
	}
	if end == 0 {
		return "I've put the full answer in our chat so you can read it at your own pace."
	}
	return text[:end]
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

func spokenDate(d date.Date) string {
	suffix := "th"
	switch d.Day {
	case 1, 21, 31:
		suffix = "st"
	case 2, 22:
		suffix = "nd"
	case 3, 23:
		suffix = "rd"
	}
	return fmt.Sprintf("%s %d%s, %d", d.Month, d.Day, suffix, d.Year)
}

func contributionSpeech(q WhatsAppQuestion, currency string, paid, outstanding int64, unpaid int) string {
	period := strings.Replace(q.period(), " in ", " for ", 1)
	if outstanding == 0 {
		return "You're all caught up" + period + "."
	}
	amount := spokenAmount(outstanding, currency)
	if amount == "" {
		return ""
	}
	s := "You've got " + amount + " left to pay" + period + "."
	if paid > 0 {
		s = "You've paid " + spokenAmount(paid, currency) + " so far. That leaves " + amount + period + "."
	}
	if q.Intent == "dues" && unpaid > 1 {
		s += fmt.Sprintf(" That's across %d months.", unpaid)
	}
	return s
}
