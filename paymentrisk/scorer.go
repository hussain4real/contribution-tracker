package paymentrisk

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"app/enums"
)

type ScoreResult struct {
	LinearScore  float64
	Probability  float64
	AdvisoryBand enums.PaymentRiskAdvisoryBand
	Factors      []string
	TopFeatures  []string
}

type LogisticPaymentRiskScorer struct{}

func NewLogisticPaymentRiskScorer() *LogisticPaymentRiskScorer {
	return &LogisticPaymentRiskScorer{}
}

func (LogisticPaymentRiskScorer) Score(artifact map[string]any, features map[string]float64) (ScoreResult, error) {
	if len(features) != len(FeatureNames) {
		return ScoreResult{}, errors.New("The payment-risk feature snapshot is incompatible.")
	}
	for _, name := range FeatureNames {
		if _, ok := features[name]; !ok {
			return ScoreResult{}, errors.New("The payment-risk feature snapshot is incompatible.")
		}
	}

	means, err := VectorAt(artifact, "preprocessing.mean", true)
	if err != nil {
		return ScoreResult{}, err
	}
	scales, err := VectorAt(artifact, "preprocessing.scale", false)
	if err != nil {
		return ScoreResult{}, err
	}
	coefficients, err := VectorAt(artifact, "model.coefficients", true)
	if err != nil {
		return ScoreResult{}, err
	}
	intercept, err := NumberAt(artifact, "model.intercept")
	if err != nil {
		return ScoreResult{}, err
	}
	threshold, err := NumberAt(artifact, "decision.threshold")
	if err != nil {
		return ScoreResult{}, err
	}
	explanations, ok := getPath(artifact, "explanation.factors").([]any)
	if !ok {
		return ScoreResult{}, errors.New("The payment-risk explanation schema is missing.")
	}

	type contribution struct {
		index        int
		feature      string
		magnitude    float64
		contribution float64
		label        string
	}

	logit := intercept
	contribs := make([]contribution, 0, len(FeatureNames))

	for i, name := range FeatureNames {
		val := features[name]
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return ScoreResult{}, fmt.Errorf("The payment-risk feature [%s] is not finite.", name)
		}
		standardized := (val - means[i]) / scales[i]
		c := coefficients[i] * standardized
		logit += c

		label, err := StringAt(artifact, fmt.Sprintf("explanation.factors.%d.label", i))
		if err != nil || strings.TrimSpace(label) == "" {
			_ = explanations
			return ScoreResult{}, errors.New("The payment-risk explanation label is invalid.")
		}

		contribs = append(contribs, contribution{
			index:        i,
			feature:      name,
			magnitude:    math.Abs(c),
			contribution: c,
			label:        strings.TrimSpace(label),
		})
	}

	probability := sigmoid(logit)
	band := enums.PaymentRiskAdvisoryBandRoutineReview
	if probability >= threshold {
		band = enums.PaymentRiskAdvisoryBandPriorityReview
	}

	sort.Slice(contribs, func(i, j int) bool {
		if contribs[i].magnitude != contribs[j].magnitude {
			return contribs[i].magnitude > contribs[j].magnitude
		}
		return contribs[i].index < contribs[j].index
	})

	limit := min(3, len(contribs))
	factors := make([]string, limit)
	topFeatures := make([]string, limit)
	for i := 0; i < limit; i++ {
		direction := "higher"
		if contribs[i].contribution < 0 {
			direction = "lower"
		}
		factors[i] = fmt.Sprintf("%s was associated with a %s advisory score.", contribs[i].label, direction)
		topFeatures[i] = contribs[i].feature
	}

	return ScoreResult{
		LinearScore:  logit,
		Probability:  probability,
		AdvisoryBand: band,
		Factors:      factors,
		TopFeatures:  topFeatures,
	}, nil
}

func sigmoid(value float64) float64 {
	if value >= 0 {
		return 1 / (1 + math.Exp(-value))
	}
	e := math.Exp(value)
	return e / (1 + e)
}
