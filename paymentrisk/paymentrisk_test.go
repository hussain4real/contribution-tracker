package paymentrisk

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestGoldenScoringFixtureParity(t *testing.T) {
	fixturePath := filepath.Join("..", "ml", "payment-risk", "tests", "fixtures", "golden-scoring.json")
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read golden fixture: %v", err)
	}

	var fixture struct {
		Artifact          map[string]any     `json:"artifact"`
		FeatureVector     map[string]float64 `json:"feature_vector"`
		AbsoluteTolerance float64            `json:"absolute_tolerance"`
		Expected          struct {
			LinearScore       float64  `json:"linear_score"`
			Probability       float64  `json:"probability"`
			AdvisoryBand      string   `json:"advisory_band"`
			TopFactorFeatures []string `json:"top_factor_features"`
		} `json:"expected"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal golden fixture: %v", err)
	}

	artifactJSON, err := json.Marshal(fixture.Artifact)
	if err != nil {
		t.Fatal(err)
	}

	validator := NewArtifactValidator()
	validated, err := validator.ValidateJSON(artifactJSON, time.Date(2026, 8, 11, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ValidateJSON failed on golden fixture: %v", err)
	}

	// Synthetic fixtures MUST remain activation-ineligible.
	if validator.IsActivationEligible(validated) {
		t.Fatal("synthetic artifact must never be activation-eligible")
	}

	scorer := NewLogisticPaymentRiskScorer()
	res, err := scorer.Score(validated, fixture.FeatureVector)
	if err != nil {
		t.Fatalf("Score failed: %v", err)
	}

	tol := fixture.AbsoluteTolerance
	if math.Abs(res.LinearScore-fixture.Expected.LinearScore) > tol {
		t.Fatalf("linear_score got %.16f, want %.16f", res.LinearScore, fixture.Expected.LinearScore)
	}
	if math.Abs(res.Probability-fixture.Expected.Probability) > tol {
		t.Fatalf("probability got %.16f, want %.16f", res.Probability, fixture.Expected.Probability)
	}
	if string(res.AdvisoryBand) != fixture.Expected.AdvisoryBand {
		t.Fatalf("advisory_band got %q, want %q", res.AdvisoryBand, fixture.Expected.AdvisoryBand)
	}
	if !reflect.DeepEqual(res.TopFeatures, fixture.Expected.TopFactorFeatures) {
		t.Fatalf("top_factor_features got %v, want %v", res.TopFeatures, fixture.Expected.TopFactorFeatures)
	}
}

func TestValidatorRejectsTamperedArtifact(t *testing.T) {
	validator := NewArtifactValidator()
	if _, err := validator.ValidateJSON([]byte(`{}`), time.Now().UTC()); err == nil {
		t.Fatal("expected empty object to be rejected")
	}
	if _, err := validator.ValidateJSON([]byte(``), time.Now().UTC()); err == nil {
		t.Fatal("expected empty payload to be rejected")
	}
}

func TestScorerRejectsIncompatibleFeatures(t *testing.T) {
	scorer := NewLogisticPaymentRiskScorer()
	if _, err := scorer.Score(map[string]any{}, map[string]float64{"only_one": 1}); err == nil {
		t.Fatal("expected incompatible feature vector error")
	}
}
