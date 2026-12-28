package paymentrisk

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	SchemaVersion           = "payment-risk-logistic-v1"
	FeatureContractVersion  = "payment-risk-features-v1"
	ActivationPolicyVersion = "payment-risk-activation-v1"
	SplitPolicy             = "chronological_complete_period_60_20_20"
	RandomSeed              = 41729
	MinimumValidationRecall = 0.70
	SelectionObjective      = "max_overdue_f1_subject_to_recall_at_least_0_70_tie_precision"

	DefaultMaxArtifactBytes     = 2 * 1024 * 1024
	DefaultMinimumValidRows     = 500
	DefaultMinimumMemberHistory = 50
	DefaultMinimumPeriods       = 12
	DefaultMinimumClassCount    = 100
	DefaultMinimumDaysBeforeDue = 7
	DefaultMaxModelAgeDays      = 365
)

var FeatureNames = []string{
	"expected_amount_minor",
	"days_until_due",
	"calendar_month",
	"calendar_quarter",
	"previous_mature_period_count",
	"prior_3_on_time_rate",
	"prior_6_on_time_rate",
	"prior_lifetime_on_time_rate",
	"prior_partial_payment_rate",
	"mean_recorded_settlement_delay_days",
	"median_recorded_settlement_delay_days",
	"prior_outstanding_count",
	"prior_outstanding_amount_minor",
	"overdue_streak",
}

var topLevelKeys = []string{
	"artifact_schema_version",
	"model_version",
	"generated_at",
	"training",
	"data_quality",
	"preprocessing",
	"model",
	"decision",
	"evaluation",
	"explanation",
}

var activationChecks = []string{
	"consented_anonymized_provenance",
	"data_quality_gate_passed",
	"validation_recall_at_least_0_70",
	"held_out_f1_beats_both_baselines",
	"held_out_balanced_accuracy_above_0_5",
	"held_out_brier_beats_training_prevalence",
}

var (
	modelVersionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	datasetIDPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,63}$`)
	dateOnlyPattern     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

type ValidatorConfig struct {
	MaxArtifactBytes       int
	MinimumValidRows       int
	MinimumMemberHistories int
	MinimumPeriods         int
	MinimumClassCount      int
}

func DefaultValidatorConfig() ValidatorConfig {
	return ValidatorConfig{
		MaxArtifactBytes:       DefaultMaxArtifactBytes,
		MinimumValidRows:       DefaultMinimumValidRows,
		MinimumMemberHistories: DefaultMinimumMemberHistory,
		MinimumPeriods:         DefaultMinimumPeriods,
		MinimumClassCount:      DefaultMinimumClassCount,
	}
}

type ArtifactValidator struct {
	cfg ValidatorConfig
}

func NewArtifactValidator(cfg ...ValidatorConfig) *ArtifactValidator {
	c := DefaultValidatorConfig()
	if len(cfg) > 0 {
		c = cfg[0]
		if c.MaxArtifactBytes <= 0 {
			c.MaxArtifactBytes = DefaultMaxArtifactBytes
		}
		if c.MinimumValidRows <= 0 {
			c.MinimumValidRows = DefaultMinimumValidRows
		}
		if c.MinimumMemberHistories <= 0 {
			c.MinimumMemberHistories = DefaultMinimumMemberHistory
		}
		if c.MinimumPeriods <= 0 {
			c.MinimumPeriods = DefaultMinimumPeriods
		}
		if c.MinimumClassCount <= 0 {
			c.MinimumClassCount = DefaultMinimumClassCount
		}
	}
	return &ArtifactValidator{cfg: c}
}

func (v *ArtifactValidator) ValidateFile(path string) (map[string]any, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, errors.New("The payment-risk artifact does not exist or is not readable.")
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return nil, errors.New("The payment-risk artifact does not exist or is not readable.")
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return nil, errors.New("The payment-risk artifact could not be read.")
	}
	return v.ValidateJSON(raw, time.Now().UTC())
}

func (v *ArtifactValidator) ValidateJSON(raw []byte, now time.Time) (map[string]any, error) {
	if len(raw) == 0 || len(raw) > v.cfg.MaxArtifactBytes {
		return nil, errors.New("The payment-risk artifact is empty or exceeds the size limit.")
	}

	var decoded any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("The payment-risk artifact is not valid JSON: %w", err)
	}

	artifact, err := asObject(decoded, "root")
	if err != nil {
		return nil, err
	}

	if now.IsZero() {
		now = time.Now().UTC()
	}

	if err := v.validateTopLevel(artifact, now); err != nil {
		return nil, err
	}
	if err := v.validateTraining(artifact, now); err != nil {
		return nil, err
	}
	if err := v.validateModel(artifact); err != nil {
		return nil, err
	}
	if err := v.validateDataQuality(artifact); err != nil {
		return nil, err
	}
	if err := v.validateEvaluation(artifact); err != nil {
		return nil, err
	}
	if err := v.validateExplanations(artifact); err != nil {
		return nil, err
	}

	return artifact, nil
}

func (v *ArtifactValidator) IsActivationEligible(artifact map[string]any) bool {
	if !v.hasActivationSemantics(artifact) {
		return false
	}

	validRows, err1 := IntAt(artifact, "data_quality.valid_row_count")
	members, err2 := IntAt(artifact, "data_quality.distinct_member_count")
	periods, err3 := IntAt(artifact, "data_quality.distinct_period_count")
	onTime, err4 := IntAt(artifact, "data_quality.on_time_count")
	overdue, err5 := IntAt(artifact, "data_quality.overdue_count")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
		return false
	}
	if validRows < v.cfg.MinimumValidRows ||
		members < v.cfg.MinimumMemberHistories ||
		periods < v.cfg.MinimumPeriods ||
		onTime < v.cfg.MinimumClassCount ||
		overdue < v.cfg.MinimumClassCount {
		return false
	}

	validationRecall, err1 := NumberAt(artifact, "evaluation.validation.recall_overdue")
	heldOutF1, err2 := NumberAt(artifact, "evaluation.held_out.overdue_f1")
	balancedAccuracy, err3 := NumberAt(artifact, "evaluation.held_out.balanced_accuracy")
	heldOutBrier, err4 := NumberAt(artifact, "evaluation.held_out.brier_score")
	prevalenceF1, err5 := NumberAt(artifact, "evaluation.baselines.training_prevalence.overdue_f1")
	prevalenceBrier, err6 := NumberAt(artifact, "evaluation.baselines.training_prevalence.brier_score")
	previousPeriodF1, err7 := NumberAt(artifact, "evaluation.baselines.previous_period_late.overdue_f1")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil || err7 != nil {
		return false
	}

	expectedChecks := map[string]bool{
		"consented_anonymized_provenance":          true,
		"data_quality_gate_passed":                 true,
		"validation_recall_at_least_0_70":          validationRecall >= MinimumValidationRecall,
		"held_out_f1_beats_both_baselines":         heldOutF1 > max(prevalenceF1, previousPeriodF1),
		"held_out_balanced_accuracy_above_0_5":     balancedAccuracy > 0.5,
		"held_out_brier_beats_training_prevalence": heldOutBrier < prevalenceBrier,
	}

	eligible, ok := getPath(artifact, "evaluation.activation_eligible").(bool)
	return ok && eligible &&
		matchesBoolMap(getPath(artifact, "evaluation.activation_checks"), expectedChecks) &&
		validationRecall >= MinimumValidationRecall &&
		heldOutF1 > max(prevalenceF1, previousPeriodF1) &&
		balancedAccuracy > 0.5 &&
		heldOutBrier < prevalenceBrier
}

func (v *ArtifactValidator) validateTopLevel(artifact map[string]any, now time.Time) error {
	if !exactKeys(artifact, topLevelKeys) {
		return errors.New("The payment-risk artifact has missing or unsupported top-level fields.")
	}
	if s, _ := artifact["artifact_schema_version"].(string); s != SchemaVersion {
		return errors.New("The payment-risk artifact schema is incompatible.")
	}
	version, err := StringAt(artifact, "model_version")
	if err != nil || !modelVersionPattern.MatchString(version) {
		return errors.New("The payment-risk model version is invalid.")
	}
	generatedAt, err := parseDateTime(artifact["generated_at"], "generated_at")
	if err != nil {
		return err
	}
	if generatedAt.After(now.Add(5 * time.Minute)) {
		return errors.New("The payment-risk artifact generation timestamp is in the future.")
	}
	return nil
}

func (v *ArtifactValidator) validateTraining(artifact map[string]any, now time.Time) error {
	sourceType, err := StringAt(artifact, "training.source_type")
	if err != nil || (sourceType != "consented_anonymized" && sourceType != "synthetic") {
		return errors.New("The payment-risk training source type is invalid.")
	}
	datasetID, err := StringAt(artifact, "training.dataset_id")
	if err != nil || !datasetIDPattern.MatchString(datasetID) {
		return errors.New("The payment-risk training dataset identifier is invalid.")
	}
	if s, _ := getPath(artifact, "training.feature_contract_version").(string); s != FeatureContractVersion {
		return errors.New("The payment-risk feature-contract version is incompatible.")
	}
	if !matchesFeatureNames(getPath(artifact, "training.feature_names")) {
		return errors.New("The payment-risk feature schema is incompatible.")
	}
	windowStart, err := parseDateOnly(getPath(artifact, "training.window.start"), "training.window.start")
	if err != nil {
		return err
	}
	windowEnd, err := parseDateOnly(getPath(artifact, "training.window.end"), "training.window.end")
	if err != nil {
		return err
	}
	if windowEnd.Before(windowStart) {
		return errors.New("The payment-risk training window is invalid.")
	}
	seed, err := IntAt(artifact, "training.seed")
	if err != nil || seed != RandomSeed {
		return errors.New("The payment-risk training seed is invalid.")
	}
	prevalence, err := NumberAt(artifact, "training.overdue_prevalence")
	if err != nil || prevalence < 0 || prevalence > 1 {
		return errors.New("The payment-risk training prevalence is invalid.")
	}
	split, err := ObjectAt(artifact, "training.split")
	if err != nil {
		return err
	}
	splitPolicy, _ := split["policy"].(string)
	if sourceType == "consented_anonymized" && splitPolicy != SplitPolicy {
		return errors.New("The payment-risk chronological split policy is incompatible.")
	}
	if sourceType == "synthetic" && splitPolicy != SplitPolicy && splitPolicy != "golden_fixture" {
		return errors.New("The payment-risk synthetic split policy is invalid.")
	}
	if splitPolicy == SplitPolicy {
		generatedAt, err := parseDateTime(artifact["generated_at"], "generated_at")
		if err != nil {
			return err
		}
		_ = now
		return v.validateChronologicalSplit(artifact, windowStart, windowEnd, generatedAt)
	}
	return nil
}

func (v *ArtifactValidator) validateChronologicalSplit(artifact map[string]any, windowStart, windowEnd, generatedAt time.Time) error {
	for _, partition := range []string{"training", "validation", "held_out"} {
		if _, err := ObjectAt(artifact, "training.split."+partition); err != nil {
			return err
		}
	}
	trainingStart, err := parseDateOnly(getPath(artifact, "training.split.training.start"), "training.split.training.start")
	if err != nil {
		return err
	}
	trainingEnd, err := parseDateOnly(getPath(artifact, "training.split.training.end"), "training.split.training.end")
	if err != nil {
		return err
	}
	validationStart, err := parseDateOnly(getPath(artifact, "training.split.validation.start"), "training.split.validation.start")
	if err != nil {
		return err
	}
	validationEnd, err := parseDateOnly(getPath(artifact, "training.split.validation.end"), "training.split.validation.end")
	if err != nil {
		return err
	}
	heldOutStart, err := parseDateOnly(getPath(artifact, "training.split.held_out.start"), "training.split.held_out.start")
	if err != nil {
		return err
	}
	heldOutEnd, err := parseDateOnly(getPath(artifact, "training.split.held_out.end"), "training.split.held_out.end")
	if err != nil {
		return err
	}
	trainingPeriods, err1 := IntAt(artifact, "training.split.training.period_count")
	validationPeriods, err2 := IntAt(artifact, "training.split.validation.period_count")
	heldOutPeriods, err3 := IntAt(artifact, "training.split.held_out.period_count")
	trainingRows, err4 := IntAt(artifact, "training.split.training.row_count")
	validationRows, err5 := IntAt(artifact, "training.split.validation.row_count")
	heldOutRows, err6 := IntAt(artifact, "training.split.held_out.row_count")
	distinctPeriods, err7 := IntAt(artifact, "data_quality.distinct_period_count")
	validRows, err8 := IntAt(artifact, "data_quality.valid_row_count")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil || err7 != nil || err8 != nil {
		return errors.New("The payment-risk chronological split boundaries are invalid.")
	}

	totalPeriods := trainingPeriods + validationPeriods + heldOutPeriods
	expectedTrainingPeriods := int(math.Floor(float64(totalPeriods) * 0.60))
	expectedValidationPeriods := int(math.Floor(float64(totalPeriods) * 0.20))

	if !trainingStart.Equal(windowStart) ||
		!trainingEnd.Equal(windowEnd) ||
		!trainingEnd.Before(validationStart) ||
		validationStart.After(validationEnd) ||
		!validationEnd.Before(heldOutStart) ||
		heldOutStart.After(heldOutEnd) ||
		heldOutEnd.Format("2006-01") >= generatedAt.Format("2006-01") ||
		min(trainingPeriods, min(validationPeriods, heldOutPeriods)) < 1 ||
		min(trainingRows, min(validationRows, heldOutRows)) < 1 ||
		trainingPeriods != expectedTrainingPeriods ||
		validationPeriods != expectedValidationPeriods ||
		heldOutPeriods != totalPeriods-expectedTrainingPeriods-expectedValidationPeriods ||
		totalPeriods != distinctPeriods ||
		trainingRows+validationRows+heldOutRows != validRows {
		return errors.New("The payment-risk chronological split boundaries are invalid.")
	}
	return nil
}

func (v *ArtifactValidator) validateModel(artifact map[string]any) error {
	if getPath(artifact, "preprocessing.type") != "z_score_standardization" ||
		getPath(artifact, "preprocessing.formula") != "standardized=(value-mean)/scale" {
		return errors.New("The payment-risk preprocessing contract is incompatible.")
	}
	if getPath(artifact, "model.type") != "l2_logistic_regression" {
		return errors.New("Only L2 logistic-regression artifacts are supported.")
	}
	if getPath(artifact, "model.penalty") != "l2" ||
		getPath(artifact, "model.class_weight") != "balanced" ||
		getPath(artifact, "model.solver") != "liblinear" ||
		getPath(artifact, "model.positive_class") != "overdue" {
		return errors.New("The payment-risk logistic-model contract is incompatible.")
	}
	if getPath(artifact, "decision.positive_class") != "overdue" ||
		getPath(artifact, "decision.negative_class") != "on_time" {
		return errors.New("The payment-risk decision classes are incompatible.")
	}
	if _, err := NumberAt(artifact, "model.intercept"); err != nil {
		return err
	}
	threshold, err := NumberAt(artifact, "decision.threshold")
	if err != nil || threshold <= 0 || threshold >= 1 {
		return errors.New("The payment-risk decision threshold must be between zero and one.")
	}

	bands, ok := getPath(artifact, "decision.risk_bands").([]any)
	if !ok || len(bands) != 2 {
		return errors.New("The payment-risk decision bands are invalid.")
	}
	b0Min, err1 := NumberAt(artifact, "decision.risk_bands.0.minimum_inclusive")
	b0Max, err2 := NumberAt(artifact, "decision.risk_bands.0.maximum_exclusive")
	b1Min, err3 := NumberAt(artifact, "decision.risk_bands.1.minimum_inclusive")
	b1Max, err4 := NumberAt(artifact, "decision.risk_bands.1.maximum_inclusive")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil ||
		getPath(artifact, "decision.risk_bands.0.label") != "routine_review" ||
		getPath(artifact, "decision.risk_bands.1.label") != "priority_review" ||
		b0Min != 0.0 ||
		math.Abs(b0Max-threshold) > 1e-12 ||
		math.Abs(b1Min-threshold) > 1e-12 ||
		b1Max != 1.0 {
		return errors.New("The payment-risk decision bands are invalid.")
	}

	if _, err := VectorAt(artifact, "model.coefficients", true); err != nil {
		return err
	}
	if _, err := VectorAt(artifact, "preprocessing.mean", true); err != nil {
		return err
	}
	if _, err := VectorAt(artifact, "preprocessing.scale", false); err != nil {
		return err
	}
	return nil
}

func (v *ArtifactValidator) validateDataQuality(artifact map[string]any) error {
	counts := make(map[string]int, 5)
	for _, field := range []string{"valid_row_count", "distinct_member_count", "distinct_period_count", "on_time_count", "overdue_count"} {
		val, err := IntAt(artifact, "data_quality."+field)
		if err != nil || val < 0 {
			return fmt.Errorf("The payment-risk data-quality field [%s] is invalid.", field)
		}
		counts[field] = val
	}
	if counts["on_time_count"]+counts["overdue_count"] != counts["valid_row_count"] {
		return errors.New("The payment-risk data-quality class counts are inconsistent.")
	}
	if _, ok := getPath(artifact, "data_quality.gate_passed").(bool); !ok {
		return errors.New("The payment-risk data-quality gate is invalid.")
	}

	sourceType, _ := getPath(artifact, "training.source_type").(string)
	if getPath(artifact, "data_quality.gates") != nil || sourceType == "consented_anonymized" {
		gates, err := ObjectAt(artifact, "data_quality.gates")
		if err != nil {
			return errors.New("The payment-risk data-quality gates are incomplete.")
		}
		expectedKeys := []string{
			"minimum_rows",
			"minimum_distinct_members",
			"minimum_complete_periods",
			"minimum_on_time_class",
			"minimum_overdue_class",
		}
		if !exactKeys(gates, expectedKeys) {
			return errors.New("The payment-risk data-quality gates are incomplete.")
		}
		for _, val := range gates {
			if _, ok := val.(bool); !ok {
				return errors.New("The payment-risk data-quality gates must be boolean.")
			}
		}
	}

	if dqSource := getPath(artifact, "data_quality.source_type"); dqSource != nil && dqSource != sourceType {
		return errors.New("The payment-risk data-quality provenance is inconsistent.")
	}
	if dqDataset := getPath(artifact, "data_quality.dataset_id"); dqDataset != nil && dqDataset != getPath(artifact, "training.dataset_id") {
		return errors.New("The payment-risk data-quality dataset is inconsistent.")
	}
	return nil
}

func (v *ArtifactValidator) validateEvaluation(artifact map[string]any) error {
	eligible, ok := getPath(artifact, "evaluation.activation_eligible").(bool)
	if !ok {
		return errors.New("The payment-risk activation decision is invalid.")
	}
	for _, path := range []string{
		"evaluation.held_out.overdue_f1",
		"evaluation.held_out.balanced_accuracy",
		"evaluation.held_out.brier_score",
		"evaluation.baselines.training_prevalence.overdue_f1",
		"evaluation.baselines.training_prevalence.brier_score",
		"evaluation.baselines.previous_period_late.overdue_f1",
		"evaluation.baselines.previous_period_late.brier_score",
	} {
		val, err := NumberAt(artifact, path)
		if err != nil || val < 0 || val > 1 {
			return fmt.Errorf("The payment-risk metric [%s] is outside its valid range.", path)
		}
	}

	if eligible {
		if getPath(artifact, "evaluation.activation_policy_version") != ActivationPolicyVersion {
			return errors.New("The payment-risk activation policy is incompatible.")
		}
		selThreshold, err1 := NumberAt(artifact, "evaluation.selection.validation_threshold")
		minRecall, err2 := NumberAt(artifact, "evaluation.selection.minimum_overdue_recall")
		decThreshold, err3 := NumberAt(artifact, "decision.threshold")
		if err1 != nil || err2 != nil || err3 != nil ||
			getPath(artifact, "evaluation.selection.objective") != SelectionObjective ||
			math.Abs(selThreshold-decThreshold) > 1e-12 ||
			math.Abs(minRecall-MinimumValidationRecall) > 1e-12 {
			return errors.New("The payment-risk validation selection contract is incompatible.")
		}
		valRecall, err := NumberAt(artifact, "evaluation.validation.recall_overdue")
		if err != nil || valRecall < 0 || valRecall > 1 {
			return errors.New("The payment-risk validation recall is outside its valid range.")
		}
		checks, err := ObjectAt(artifact, "evaluation.activation_checks")
		if err != nil || !exactKeys(checks, activationChecks) {
			return errors.New("The payment-risk activation checks are incomplete.")
		}
		for _, val := range checks {
			if _, ok := val.(bool); !ok {
				return errors.New("The payment-risk activation checks must be boolean.")
			}
		}
	}
	return nil
}

func (v *ArtifactValidator) validateExplanations(artifact map[string]any) error {
	factors, ok := getPath(artifact, "explanation.factors").([]any)
	if !ok || len(factors) != len(FeatureNames) {
		return errors.New("The payment-risk explanation schema is invalid.")
	}
	for i, raw := range factors {
		factor, ok := raw.(map[string]any)
		if !ok || factor["feature"] != FeatureNames[i] {
			return errors.New("The payment-risk explanation features are out of order.")
		}
		label, ok := factor["label"].(string)
		if !ok || strings.TrimSpace(label) == "" {
			return errors.New("A payment-risk explanation label is missing.")
		}
		if _, err := toFloat64(factor["coefficient"]); err != nil {
			return errors.New("A payment-risk explanation coefficient is invalid.")
		}
		sign, _ := factor["sign"].(string)
		if sign != "increases_overdue_risk" && sign != "reduces_overdue_risk" && sign != "neutral" {
			return errors.New("A payment-risk explanation sign is invalid.")
		}
	}
	return nil
}

func (v *ArtifactValidator) hasActivationSemantics(artifact map[string]any) bool {
	selThreshold, err1 := NumberAt(artifact, "evaluation.selection.validation_threshold")
	decThreshold, err2 := NumberAt(artifact, "decision.threshold")
	minRecall, err3 := NumberAt(artifact, "evaluation.selection.minimum_overdue_recall")
	seed, err4 := IntAt(artifact, "training.seed")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return false
	}
	if math.Abs(selThreshold-decThreshold) > 1e-12 || math.Abs(minRecall-MinimumValidationRecall) > 1e-12 {
		return false
	}
	gatePassed, _ := getPath(artifact, "data_quality.gate_passed").(bool)
	validRows, _ := IntAt(artifact, "data_quality.valid_row_count")
	members, _ := IntAt(artifact, "data_quality.distinct_member_count")
	periods, _ := IntAt(artifact, "data_quality.distinct_period_count")
	onTime, _ := IntAt(artifact, "data_quality.on_time_count")
	overdue, _ := IntAt(artifact, "data_quality.overdue_count")
	expectedGates := map[string]bool{
		"minimum_rows":             validRows >= v.cfg.MinimumValidRows,
		"minimum_distinct_members": members >= v.cfg.MinimumMemberHistories,
		"minimum_complete_periods": periods >= v.cfg.MinimumPeriods,
		"minimum_on_time_class":    onTime >= v.cfg.MinimumClassCount,
		"minimum_overdue_class":    overdue >= v.cfg.MinimumClassCount,
	}

	return getPath(artifact, "training.source_type") == "consented_anonymized" &&
		getPath(artifact, "data_quality.source_type") == "consented_anonymized" &&
		getPath(artifact, "training.dataset_id") == getPath(artifact, "data_quality.dataset_id") &&
		getPath(artifact, "training.feature_contract_version") == FeatureContractVersion &&
		matchesFeatureNames(getPath(artifact, "training.feature_names")) &&
		seed == RandomSeed &&
		getPath(artifact, "training.split.policy") == SplitPolicy &&
		getPath(artifact, "preprocessing.type") == "z_score_standardization" &&
		getPath(artifact, "preprocessing.formula") == "standardized=(value-mean)/scale" &&
		getPath(artifact, "model.type") == "l2_logistic_regression" &&
		getPath(artifact, "model.penalty") == "l2" &&
		getPath(artifact, "model.class_weight") == "balanced" &&
		getPath(artifact, "model.solver") == "liblinear" &&
		getPath(artifact, "model.positive_class") == "overdue" &&
		getPath(artifact, "decision.positive_class") == "overdue" &&
		getPath(artifact, "decision.negative_class") == "on_time" &&
		getPath(artifact, "evaluation.activation_policy_version") == ActivationPolicyVersion &&
		getPath(artifact, "evaluation.selection.objective") == SelectionObjective &&
		gatePassed &&
		matchesBoolMap(getPath(artifact, "data_quality.gates"), expectedGates)
}

func VectorAt(artifact map[string]any, path string, allowZero bool) ([]float64, error) {
	raw, ok := getPath(artifact, path).([]any)
	if !ok || len(raw) != len(FeatureNames) {
		return nil, fmt.Errorf("The payment-risk vector [%s] has an invalid length.", path)
	}
	out := make([]float64, len(raw))
	for i, item := range raw {
		val, err := toFloat64(item)
		if err != nil || (!allowZero && val <= 0) {
			return nil, fmt.Errorf("The payment-risk vector [%s] contains an invalid value.", path)
		}
		out[i] = val
	}
	return out, nil
}

func NumberAt(artifact map[string]any, path string) (float64, error) {
	val, err := toFloat64(getPath(artifact, path))
	if err != nil {
		return 0, fmt.Errorf("The payment-risk numeric field [%s] is invalid.", path)
	}
	return val, nil
}

func IntAt(artifact map[string]any, path string) (int, error) {
	raw := getPath(artifact, path)
	switch n := raw.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, fmt.Errorf("The payment-risk integer field [%s] is invalid.", path)
		}
		return int(i), nil
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case float64:
		if math.Trunc(n) != n {
			return 0, fmt.Errorf("The payment-risk integer field [%s] is invalid.", path)
		}
		return int(n), nil
	default:
		return 0, fmt.Errorf("The payment-risk integer field [%s] is invalid.", path)
	}
}

func StringAt(artifact map[string]any, path string) (string, error) {
	s, ok := getPath(artifact, path).(string)
	if !ok {
		return "", fmt.Errorf("The payment-risk string field [%s] is invalid.", path)
	}
	return s, nil
}

func ObjectAt(artifact map[string]any, path string) (map[string]any, error) {
	return asObject(getPath(artifact, path), path)
}

func asObject(raw any, field string) (map[string]any, error) {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return nil, fmt.Errorf("The payment-risk artifact [%s] must be a JSON object.", field)
	}
	return m, nil
}

func getPath(m map[string]any, path string) any {
	var cur any = m
	for _, seg := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			var ok bool
			cur, ok = node[seg]
			if !ok {
				return nil
			}
		case []any:
			idx := 0
			for i := 0; i < len(seg); i++ {
				if seg[i] < '0' || seg[i] > '9' {
					return nil
				}
				idx = idx*10 + int(seg[i]-'0')
			}
			if idx < 0 || idx >= len(node) {
				return nil
			}
			cur = node[idx]
		default:
			return nil
		}
	}
	return cur
}

func toFloat64(raw any) (float64, error) {
	var val float64
	var err error
	switch n := raw.(type) {
	case json.Number:
		val, err = n.Float64()
	case float64:
		val = n
	case int:
		val = float64(n)
	case int64:
		val = float64(n)
	default:
		return 0, errors.New("not a number")
	}
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, errors.New("non-finite number")
	}
	return val, nil
}

func exactKeys(m map[string]any, expected []string) bool {
	if len(m) != len(expected) {
		return false
	}
	for _, k := range expected {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

func matchesFeatureNames(raw any) bool {
	list, ok := raw.([]any)
	if !ok || len(list) != len(FeatureNames) {
		return false
	}
	for i, item := range list {
		s, ok := item.(string)
		if !ok || s != FeatureNames[i] {
			return false
		}
	}
	return true
}

func matchesBoolMap(raw any, expected map[string]bool) bool {
	m, ok := raw.(map[string]any)
	if !ok || len(m) != len(expected) {
		return false
	}
	for k, want := range expected {
		got, ok := m[k].(bool)
		if !ok || got != want {
			return false
		}
	}
	return true
}

func parseDateOnly(raw any, field string) (time.Time, error) {
	s, ok := raw.(string)
	if !ok || !dateOnlyPattern.MatchString(s) {
		return time.Time{}, fmt.Errorf("The payment-risk date [%s] is invalid.", field)
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("The payment-risk date [%s] is invalid.", field)
	}
	return t.UTC(), nil
}

func parseDateTime(raw any, field string) (time.Time, error) {
	s, ok := raw.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return time.Time{}, fmt.Errorf("The payment-risk timestamp [%s] is invalid.", field)
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("The payment-risk timestamp [%s] is invalid.", field)
}
