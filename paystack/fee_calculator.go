package paystack

import (
	"os"
	"strconv"
	"strings"
)

const (
	DefaultFeePolicy               = "payer_pays"
	DefaultLocalFeeBasisPoints     = 150
	DefaultLocalFeeFixedKobo       = 10_000
	DefaultLocalFeeWaiverThreshold = 250_000
	DefaultLocalFeeCapKobo         = 200_000
)

type FeeConfig struct {
	Policy              string `json:"policy"`
	BasisPoints         int64  `json:"basis_points"`
	FixedKobo           int64  `json:"fixed_kobo"`
	WaiverThresholdKobo int64  `json:"waiver_threshold_kobo"`
	CapKobo             int64  `json:"cap_kobo"`
}

type FeeEstimate struct {
	ContributionAmountKobo int64  `json:"contribution_amount_kobo"`
	GrossAmountKobo        int64  `json:"gross_amount_kobo"`
	EstimatedFeeKobo       int64  `json:"estimated_fee_kobo"`
	SettledAmountKobo      int64  `json:"settled_amount_kobo"`
	FeePolicy              string `json:"fee_policy"`
}

func DefaultFeeConfig() FeeConfig {
	return FeeConfig{
		Policy:              DefaultFeePolicy,
		BasisPoints:         DefaultLocalFeeBasisPoints,
		FixedKobo:           DefaultLocalFeeFixedKobo,
		WaiverThresholdKobo: DefaultLocalFeeWaiverThreshold,
		CapKobo:             DefaultLocalFeeCapKobo,
	}
}

func FeeConfigFromEnv() FeeConfig {
	policy := strings.TrimSpace(os.Getenv("PAYSTACK_FEE_POLICY"))
	if policy == "" {
		policy = DefaultFeePolicy
	}

	return FeeConfig{
		Policy:              policy,
		BasisPoints:         envNonNegativeInt64("PAYSTACK_LOCAL_FEE_BASIS_POINTS", DefaultLocalFeeBasisPoints),
		FixedKobo:           envNonNegativeInt64("PAYSTACK_LOCAL_FEE_FIXED_KOBO", DefaultLocalFeeFixedKobo),
		WaiverThresholdKobo: envNonNegativeInt64("PAYSTACK_LOCAL_FEE_FIXED_WAIVER_THRESHOLD_KOBO", DefaultLocalFeeWaiverThreshold),
		CapKobo:             envNonNegativeInt64("PAYSTACK_LOCAL_FEE_CAP_KOBO", DefaultLocalFeeCapKobo),
	}
}

type FeeCalculator struct {
	cfg FeeConfig
}

func NewFeeCalculator(cfg ...FeeConfig) *FeeCalculator {
	c := FeeConfigFromEnv()
	if len(cfg) > 0 {
		c = cfg[0]
		if c.Policy == "" {
			c.Policy = DefaultFeePolicy
		}
		if c.BasisPoints < 0 {
			c.BasisPoints = 0
		}
		if c.FixedKobo < 0 {
			c.FixedKobo = 0
		}
		if c.WaiverThresholdKobo < 0 {
			c.WaiverThresholdKobo = 0
		}
		if c.CapKobo < 0 {
			c.CapKobo = 0
		}
	}

	return &FeeCalculator{cfg: c}
}

func (c *FeeCalculator) EstimateForContributionAmount(amount int64) FeeEstimate {
	targetAmountKobo := max(int64(0), amount*100)
	if targetAmountKobo == 0 {
		return FeeEstimate{
			ContributionAmountKobo: 0,
			GrossAmountKobo:        0,
			EstimatedFeeKobo:       0,
			SettledAmountKobo:      0,
			FeePolicy:              c.FeePolicy(),
		}
	}

	grossAmountKobo := c.grossAmountForSettlement(targetAmountKobo)
	estimatedFeeKobo := c.FeeForGrossAmountKobo(grossAmountKobo)

	return FeeEstimate{
		ContributionAmountKobo: targetAmountKobo,
		GrossAmountKobo:        grossAmountKobo,
		EstimatedFeeKobo:       estimatedFeeKobo,
		SettledAmountKobo:      grossAmountKobo - estimatedFeeKobo,
		FeePolicy:              c.FeePolicy(),
	}
}

func (c *FeeCalculator) FeeForGrossAmountKobo(grossAmountKobo int64) int64 {
	grossAmountKobo = max(int64(0), grossAmountKobo)
	if grossAmountKobo == 0 {
		return 0
	}

	percentageFeeKobo := ceilDiv(grossAmountKobo*c.cfg.BasisPoints, 10_000)
	fixedFeeKobo := int64(0)
	if grossAmountKobo >= c.cfg.WaiverThresholdKobo {
		fixedFeeKobo = c.cfg.FixedKobo
	}

	return min(percentageFeeKobo+fixedFeeKobo, c.cfg.CapKobo)
}

func (c *FeeCalculator) PublicConfig() FeeConfig {
	return c.cfg
}

func (c *FeeCalculator) FeePolicy() string {
	if c.cfg.Policy == "" {
		return DefaultFeePolicy
	}

	return c.cfg.Policy
}

func (c *FeeCalculator) grossAmountForSettlement(targetAmountKobo int64) int64 {
	low := targetAmountKobo
	high := targetAmountKobo + max(c.FeeForGrossAmountKobo(targetAmountKobo), c.cfg.FixedKobo, c.cfg.CapKobo)

	for low < high {
		mid := (low + high) / 2
		if mid-c.FeeForGrossAmountKobo(mid) >= targetAmountKobo {
			high = mid
		} else {
			low = mid + 1
		}
	}

	return low
}

func ceilDiv(numerator, denominator int64) int64 {
	return (numerator + denominator - 1) / denominator
}

func envNonNegativeInt64(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}

	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}

	return max(int64(0), v)
}
