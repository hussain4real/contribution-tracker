package paymentrisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/models"
)

type LoadedModel struct {
	Model    models.PaymentRiskModelVersion
	Artifact map[string]any
}

type PaymentRiskModelRepository struct {
	validator *ArtifactValidator
}

func NewPaymentRiskModelRepository(validator *ArtifactValidator) *PaymentRiskModelRepository {
	if validator == nil {
		validator = NewArtifactValidator()
	}
	return &PaymentRiskModelRepository{validator: validator}
}

func (r *PaymentRiskModelRepository) Active(ctx context.Context) (LoadedModel, error) {
	rows, err := model.Query[models.PaymentRiskModelVersion]().
		WhereEq("is_active", true).
		OrderByDesc("activated_at").
		Limit(2).
		Get(ctx)
	if err != nil {
		return LoadedModel{}, err
	}
	if len(rows) == 0 {
		return LoadedModel{}, errors.New("No active payment-risk model is installed.")
	}
	if len(rows) != 1 {
		return LoadedModel{}, errors.New("Multiple active payment-risk models were found; scoring is disabled until the ambiguity is resolved.")
	}

	m := rows[0]
	if !m.ActivationEligible {
		return LoadedModel{}, errors.New("The active payment-risk model is not activation-eligible.")
	}

	disk := storage.Use(m.ArtifactDisk)
	exists, err := disk.Exists(ctx, m.ArtifactPath)
	if err != nil || !exists {
		return LoadedModel{}, errors.New("The active payment-risk artifact is missing.")
	}

	raw, err := disk.Get(ctx, m.ArtifactPath)
	if err != nil {
		return LoadedModel{}, errors.New("The active payment-risk artifact is missing.")
	}
	sum := sha256.Sum256(raw)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), m.ArtifactSHA256) {
		return LoadedModel{}, errors.New("The active payment-risk artifact checksum is invalid.")
	}

	now := date.Now(ctx).UTC()
	artifact, err := r.validator.ValidateJSON(raw, now)
	if err != nil {
		return LoadedModel{}, errors.New("The active payment-risk artifact is corrupt or incompatible.")
	}

	artifactThreshold, err1 := NumberAt(artifact, "decision.threshold")
	artifactStart, err2 := StringAt(artifact, "training.window.start")
	artifactEnd, err3 := StringAt(artifact, "training.window.end")
	artifactTrainedAtStr, err4 := StringAt(artifact, "generated_at")
	artifactTrainedAt, err5 := parseDateTime(artifactTrainedAtStr, "generated_at")
	dq, err6 := ObjectAt(artifact, "data_quality")
	prevalence, err7 := NumberAt(artifact, "training.overdue_prevalence")
	eval, err8 := ObjectAt(artifact, "evaluation")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil || err7 != nil || err8 != nil {
		return LoadedModel{}, errors.New("The active payment-risk artifact does not match its installed metadata.")
	}

	artifactDatasetSummary := cloneMap(dq)
	artifactDatasetSummary["training_overdue_prevalence"] = prevalence

	if getPath(artifact, "model_version") != m.Version ||
		getPath(artifact, "artifact_schema_version") != m.SchemaVersion ||
		!matchesFeatureSchema(getPath(artifact, "training.feature_names"), m.FeatureSchema.V) ||
		math.Abs(artifactThreshold-m.Threshold) > 1e-12 ||
		artifactStart != m.TrainingWindowStart.String() ||
		artifactEnd != m.TrainingWindowEnd.String() ||
		artifactTrainedAt.Unix() != m.TrainedAt.Unix() ||
		!reflect.DeepEqual(normalizeMetadata(artifactDatasetSummary), normalizeMetadata(m.DatasetSummary.V)) ||
		!reflect.DeepEqual(normalizeMetadata(eval), normalizeMetadata(m.Metrics.V)) ||
		!r.validator.IsActivationEligible(artifact) {
		return LoadedModel{}, errors.New("The active payment-risk artifact does not match its installed metadata.")
	}

	maxAgeDays := maxModelAgeDaysFromEnv()
	endTime := time.Date(m.TrainingWindowEnd.Year, m.TrainingWindowEnd.Month, m.TrainingWindowEnd.Day, 23, 59, 59, 0, time.UTC)
	if endTime.Before(now.AddDate(0, 0, -maxAgeDays)) {
		return LoadedModel{}, errors.New("The active payment-risk model is stale and must be retrained.")
	}

	return LoadedModel{Model: m, Artifact: artifact}, nil
}

func maxModelAgeDaysFromEnv() int {
	raw := strings.TrimSpace(os.Getenv("PAYMENT_RISK_MAX_MODEL_AGE_DAYS"))
	if raw == "" {
		return DefaultMaxModelAgeDays
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return DefaultMaxModelAgeDays
	}
	return v
}

func matchesFeatureSchema(raw any, expected []string) bool {
	list, ok := raw.([]any)
	if !ok || len(list) != len(expected) {
		return false
	}
	for i, item := range list {
		s, ok := item.(string)
		if !ok || s != expected[i] {
			return false
		}
	}
	return true
}

func cloneMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func normalizeMetadata(value any) any {
	switch v := value.(type) {
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = normalizeMetadata(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = normalizeMetadata(item)
		}
		return out
	default:
		if n, err := toFloat64(v); err == nil {
			return n
		}
		return v
	}
}
