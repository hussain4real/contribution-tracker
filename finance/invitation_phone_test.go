package finance_test

import (
	"testing"
	"time"

	"app/finance"
	"app/models"
)

func TestInvitationCountryAndNationalNumbers(t *testing.T) {
	verified := time.Now()
	phone := "+97455551234"
	user := &models.User{WhatsappPhone: &phone, WhatsappVerifiedAt: &verified}
	for _, test := range []struct{ currency, region, raw, want string }{
		{"NGN", "NG", "0803 123 4567", "+2348031234567"},
		{"₦", "NG", "(0803) 123-4567", "+2348031234567"},
		{"ngn", "NG", "2348031234567", "+2348031234567"},
		{"NGN", "NG", "00974 5555-1234", "+97455551234"},
		{"NGN", "NG", "55551234", ""},
		{"NGN", "NG", "08031234567 ext 4", ""},
		{"EUR", "QA", "55551234", "+97455551234"},
		{"GBP", "GB", "020 7946 0958", "+442079460958"},
		{"GBP", "GB", "+2348031234567", "+2348031234567"},
	} {
		country := finance.InvitationCountry(&models.Family{Currency: test.currency}, user)
		if country != test.region {
			t.Errorf("unexpected region %q", country)
		}
		if got := finance.LocalInvitationPhone(test.raw, country); got != test.want {
			t.Errorf("unexpected normalized destination for %s: %q", test.currency, got)
		}
	}
	user.WhatsappVerifiedAt = nil
	if finance.InvitationCountry(&models.Family{Currency: "EUR"}, user) != "" || finance.LocalInvitationPhone("55551234", "") != "" {
		t.Fatal("guessed without a country hint")
	}
	if finance.SharedInvitationPhone("08031234567", "2348031234568", "NG") != "" {
		t.Fatal("accepted conflicting WhatsApp ID")
	}
	if finance.SharedInvitationPhone("08031234567", "2348031234567", "QA") != "+2348031234567" {
		t.Fatal("ignored verified contact card country")
	}
}
