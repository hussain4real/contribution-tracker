package paystack

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"app/enums"
	"app/models"
)

func TestFeeCalculatorKoboMath(t *testing.T) {
	calc := NewFeeCalculator(DefaultFeeConfig())

	if est := calc.EstimateForContributionAmount(0); est.GrossAmountKobo != 0 || est.EstimatedFeeKobo != 0 || est.SettledAmountKobo != 0 {
		t.Fatalf("expected zero estimate for 0 amount, got %+v", est)
	}

	// Below fixed-fee waiver threshold (250,000 kobo = 2,500 NGN): 1.5% only.
	if fee := calc.FeeForGrossAmountKobo(100_000); fee != 1_500 {
		t.Fatalf("expected 1500 kobo fee for 100000 kobo, got %d", fee)
	}

	// At waiver threshold: 1.5% + 10,000 kobo fixed.
	if fee := calc.FeeForGrossAmountKobo(250_000); fee != 3_750+10_000 {
		t.Fatalf("expected 13750 kobo fee for 250000 kobo, got %d", fee)
	}

	// Above cap: capped at 200,000 kobo.
	if fee := calc.FeeForGrossAmountKobo(20_000_000); fee != 200_000 {
		t.Fatalf("expected capped 200000 kobo fee, got %d", fee)
	}

	// Gross-up guarantees settled >= contribution amount and gross-1 < contribution amount.
	for _, amount := range []int64{100, 1000, 2500, 5000, 20000, 150000} {
		est := calc.EstimateForContributionAmount(amount)
		target := amount * 100
		if est.SettledAmountKobo < target {
			t.Fatalf("amount %d: settled %d < target %d", amount, est.SettledAmountKobo, target)
		}
		prevNet := (est.GrossAmountKobo - 1) - calc.FeeForGrossAmountKobo(est.GrossAmountKobo-1)
		if prevNet >= target {
			t.Fatalf("amount %d: gross %d is not minimal (prevNet %d >= target %d)", amount, est.GrossAmountKobo, prevNet, target)
		}
	}
}

func TestAutopayChargeCalculator(t *testing.T) {
	calc := NewAutopayChargeCalculator()
	fixed := int64(3000)

	cases := []struct {
		name        string
		policy      enums.AutopayAmountPolicy
		fixed       *int64
		max         int64
		monthly     int64
		outstanding int64
		want        int64
	}{
		{"monthly_due_capped", enums.AutopayAmountPolicyMonthlyDue, nil, 4000, 5000, 10000, 4000},
		{"monthly_due_uncapped", enums.AutopayAmountPolicyMonthlyDue, nil, 10000, 5000, 10000, 5000},
		{"fixed_amount_normal", enums.AutopayAmountPolicyFixedAmount, &fixed, 10000, 5000, 10000, 3000},
		{"fixed_amount_zero_outstanding", enums.AutopayAmountPolicyFixedAmount, &fixed, 10000, 5000, 0, 0},
		{"outstanding_capped", enums.AutopayAmountPolicyOutstandingUpToMax, nil, 8000, 5000, 12000, 8000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mandate := models.AutopayMandate{
				AmountPolicy:    tc.policy,
				FixedAmount:     tc.fixed,
				MaxChargeAmount: tc.max,
			}
			if got := calc.ComputeAmount(mandate, tc.monthly, tc.outstanding); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}

	// Charge day 31 in January clamps to Feb 28 in non-leap year 2026.
	next := calc.NextMonthlyAttemptAt(31, time.Date(2026, time.January, 15, 10, 0, 0, 0, time.UTC))
	want := time.Date(2026, time.February, 28, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("got %s, want %s", next, want)
	}
}

func TestWebhookSignatureVerification(t *testing.T) {
	payload := []byte(`{"event":"charge.success","data":{"reference":"ref_123"}}`)
	signingSecret := "whsec_test_only"
	now := time.Unix(1_700_000_000, 0)
	ts := fmt.Sprintf("%d", now.Unix()-10)
	tmac := hmac.New(sha512.New, []byte(signingSecret))
	tmac.Write([]byte(ts + "."))
	tmac.Write(payload)
	v1Header := fmt.Sprintf("t=%s,v1=whk_test:%s", ts, hex.EncodeToString(tmac.Sum(nil)))

	versionedClient := NewClient(Config{WebhookSigningSecret: signingSecret})
	if !versionedClient.VerifyWebhookSignature(payload, v1Header, now) {
		t.Fatal("expected valid timestamped signature within window")
	}
	if versionedClient.VerifyWebhookSignature(payload, v1Header, now.Add(10*time.Minute)) {
		t.Fatal("expected expired timestamped signature to fail")
	}
	if versionedClient.VerifyWebhookSignature([]byte("different body"), v1Header, now) ||
		versionedClient.VerifyWebhookSignature(payload, v1Header, now.Add(-10*time.Minute)) ||
		NewClient(Config{}).VerifyWebhookSignature(payload, v1Header, now) {
		t.Fatal("expected mismatched body, future timestamp and unconfigured signing secret to be rejected")
	}
}

func TestRestrictedKeyIsTheOnlyAPICredential(t *testing.T) {
	for _, key := range []string{"", "pk_test_old", "sk_test_old", "whsec_test_only"} {
		if NewClient(Config{RestrictedKey: key}).IsConfigured() {
			t.Fatal("unexpected API credential type")
		}
	}
	t.Setenv("PAYSTACK_RESTRICTED_KEY", "rk_test_only")
	if !NewClient().IsConfigured() {
		t.Fatal("restricted key should enable API calls without a public key")
	}
}
