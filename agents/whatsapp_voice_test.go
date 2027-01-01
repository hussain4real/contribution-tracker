package agents

import (
	"testing"
	"time"

	"go.laravel.com/date"
)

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
