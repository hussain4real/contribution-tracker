package agents

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
)

func TestWhatsAppConversationSpeech(t *testing.T) {
	for _, tc := range []struct{ reply, want string }{
		{"💬 *How are you?*\n\nI’m here to listen. 🤝", "How are you? I'm here to listen."},
		{"👨‍👩‍👧‍👦 _Check in_\n• Ask what works for them\n• Give them time", "Check in. Ask what works for them. Give them time."},
		{"Abeg, when e go convenient for you to chip in this month? 🙏🏾", "Abeg, when e go convenient for you to chip in this month?"},
		{"Try talking privately. " + strings.Repeat("Ask everyone what would make it easier to contribute this month. ", 7), "Try talking privately. Ask everyone what would make it easier to contribute this month."},
		{"Start small. Be kind. Listen. Give everyone time.", "Start small. Be kind. Listen."},
		{strings.Repeat("Let everyone share what they think and ", 7) + "listen.", "I've put the full answer in our chat so you can read it at your own pace."},
		{"🤝", ""},
		{"Use your *pass*word.", ""},
		{"*I’ve* recorded the payment.", ""},
		{"Try this.\nCONFIRM TX-ABCDEF", ""},
		{"See https://example.test", ""},
		{"Send ~money~ a note.", ""},
		{"Your balance is ₦100.", ""},
		{"Ask me for the latest receipt.\nCall +1234567890", ""},
		{"Let's check in.\n" + strings.Repeat("Start small. ", 20) + "Your verification code is secret.", ""},
	} {
		q := WhatsAppQuestion{Intent: "chat", Reply: tc.reply, Topic: "family_meeting"}
		got := q.chatAnswer(true)
		if got.Spoken != tc.want || got.Text != tc.reply || got.FollowUp != "chat:family_meeting" {
			t.Errorf("spoken %q, want %q for %q", got.Spoken, tc.want, tc.reply)
		}
		if q.chatAnswer(false).Spoken != "" {
			t.Error("typed conversation requested speech")
		}
	}
}

func TestWhatsAppVoiceConversationalPromptsAreSelective(t *testing.T) {
	member := &WhatsAppMember{}
	for _, intent := range []string{"welcome", "help", "clarify", "clarify_period", "which_balance"} {
		answer, err := (WhatsAppQuestion{Intent: intent}).Answer(t.Context(), member, true, 0)
		if err != nil || answer.Spoken == "" || strings.ContainsAny(answer.Spoken, "*#\n") {
			t.Errorf("missing plain spoken question for %s: %v", intent, err)
		}
	}
	for _, intent := range []string{"unsafe_chat", "confirmation_help", "privacy", "quota", "unavailable"} {
		answer, err := (WhatsAppQuestion{Intent: intent}).Answer(t.Context(), member, true, 0)
		if err != nil || answer.Spoken != "" {
			t.Errorf("unexpected spoken reply for %s: %v", intent, err)
		}
	}
}

func TestContributionSpeech(t *testing.T) {
	january := WhatsAppQuestion{Intent: "balance", Year: 2027, Month: 1}
	for _, tc := range []struct {
		q          WhatsAppQuestion
		currency   string
		paid, left int64
		months     int
		want       string
	}{
		{january, "NGN", 4000, 2000, 1, "You've paid 4,000 naira so far. That leaves 2,000 naira for January 2027."},
		{january, "NGN", 4000, 0, 0, "You're all caught up for January 2027."},
		{WhatsAppQuestion{Intent: "dues"}, "NGN", 0, 12250, 3, "You've got 12,250 naira left to pay. That's across 3 months."},
		{january, "USD", 0, 1, 1, "You've got 1 US dollar left to pay for January 2027."},
		{january, "invalid private text", 0, 4000, 1, ""},
	} {
		if got := contributionSpeech(tc.q, tc.currency, tc.paid, tc.left, tc.months); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestSpokenReceiptDates(t *testing.T) {
	for day, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 31: "31st"} {
		if got := spokenDate(date.Date{Day: day, Month: time.January, Year: 2027}); got != "January "+want+", 2027" {
			t.Errorf("day %d: %s", day, got)
		}
	}
}
