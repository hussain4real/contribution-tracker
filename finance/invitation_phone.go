package finance

import (
	"strings"

	"github.com/nyaruka/phonenumbers"

	"app/models"
)

// A family's currency is a hint for local contacts, even when the inviter lives abroad.
var invitationRegions = map[string]string{
	"NGN": "NG", "₦": "NG", "GBP": "GB", "QAR": "QA", "GHS": "GH", "KES": "KE", "ZAR": "ZA",
	"CAD": "CA", "USD": "US", "AED": "AE", "SAR": "SA", "INR": "IN", "AUD": "AU", "UGX": "UG",
}

func InvitationCountry(family *models.Family, user *models.User) string {
	if family != nil {
		if country := invitationRegions[strings.ToUpper(strings.TrimSpace(family.Currency))]; country != "" {
			return country
		}
	}
	if user != nil && user.HasVerifiedWhatsApp() {
		return phoneCountry(*user.WhatsappPhone)
	}
	return ""
}

func phoneCountry(phone string) string {
	n, err := phonenumbers.Parse("+"+strings.TrimPrefix(phone, "+"), "ZZ")
	if err != nil || !phonenumbers.IsValidNumber(n) {
		return ""
	}
	return phonenumbers.GetRegionCodeForNumber(n)
}

// LocalInvitationPhone is only for invitation input. Always review the resolved destination.
func LocalInvitationPhone(raw, country string) string {
	number := phoneSeparators.ReplaceAllString(strings.TrimSpace(raw), "")
	if strings.HasPrefix(number, "+") || strings.HasPrefix(number, "00") {
		return InvitationPhone(number)
	}
	if country == "" || len(number) < 5 || len(number) > 15 || strings.Trim(number, "0123456789") != "" {
		return ""
	}
	n, err := phonenumbers.Parse(number, country)
	if err != nil || !phonenumbers.IsValidNumberForRegion(n, country) {
		return ""
	}
	return InvitationPhone(phonenumbers.Format(n, phonenumbers.E164))
}

// A WhatsApp contact card may pair a national phone number with an international WhatsApp ID.
func SharedInvitationPhone(phone, id, country string) string {
	if id == "" {
		return LocalInvitationPhone(phone, country)
	}
	target := InvitationPhone("+" + id)
	if target == "" || target != "+"+id {
		return ""
	}
	if phone != "" && phoneSeparators.ReplaceAllString(phone, "") != id && LocalInvitationPhone(phone, phoneCountry(target)) != target {
		return ""
	}
	return target
}
