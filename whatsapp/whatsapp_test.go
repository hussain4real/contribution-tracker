package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "wa_app_secret"
	payload := []byte(`{"object":"whatsapp_business_account","entry":[]}`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	header := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !VerifyWebhookSignature(payload, header, secret) {
		t.Fatal("expected valid X-Hub-Signature-256")
	}
	if VerifyWebhookSignature(payload, "sha256=deadbeef", secret) {
		t.Fatal("expected invalid signature to fail")
	}
	if VerifyWebhookSignature(payload, header, "") {
		t.Fatal("expected empty secret to fail")
	}
}

func TestNormalisePhone(t *testing.T) {
	if got := NormalisePhone("+974 (55) 123-4567"); got != "974551234567" {
		t.Fatalf("got %q, want %q", got, "974551234567")
	}
}

func TestMessageValidateAndPayload(t *testing.T) {
	txt := NewTextMessage("Hello")
	if err := txt.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p := txt.ToPayload("2348012345678")
	if p["type"] != "text" || p["to"] != "2348012345678" {
		t.Fatalf("unexpected text payload: %+v", p)
	}

	tpl := NewTemplateMessage("payment_receipt", "en", "Alice", "101")
	if err := tpl.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tp := tpl.ToPayload("2348012345678")
	if tp["type"] != "template" {
		t.Fatalf("unexpected template payload: %+v", tp)
	}

	if err := (Message{Kind: "text"}).Validate(); err == nil {
		t.Fatal("expected empty text body to fail validation")
	}
}
