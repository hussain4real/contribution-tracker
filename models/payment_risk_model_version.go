package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

var (
	ErrPaymentRiskModelVersionImmutable   = errors.New("installed payment-risk model metadata is immutable")
	ErrPaymentRiskModelVersionUndeletable = errors.New("installed payment-risk model versions cannot be deleted")
)

type PaymentRiskModelVersion struct {
	model.Model

	ID                  int64                   `json:"id" db:"id"`
	Version             string                  `json:"version" db:"version"`
	SchemaVersion       string                  `json:"schema_version" db:"schema_version"`
	ArtifactDisk        string                  `json:"artifact_disk" db:"artifact_disk,default"`
	ArtifactPath        string                  `json:"artifact_path" db:"artifact_path"`
	ArtifactSHA256      string                  `json:"artifact_sha256" db:"artifact_sha256"`
	FeatureSchema       db.JSON[[]string]       `json:"feature_schema" db:"feature_schema"`
	Threshold           float64                 `json:"threshold" db:"threshold"`
	TrainingWindowStart date.Date               `json:"training_window_start" db:"training_window_start"`
	TrainingWindowEnd   date.Date               `json:"training_window_end" db:"training_window_end"`
	DatasetSummary      db.JSON[map[string]any] `json:"dataset_summary" db:"dataset_summary"`
	Metrics             db.JSON[map[string]any] `json:"metrics" db:"metrics"`
	ActivationEligible  bool                    `json:"activation_eligible" db:"activation_eligible,default"`
	IsActive            bool                    `json:"is_active" db:"is_active,default"`
	TrainedAt           time.Time               `json:"trained_at" db:"trained_at"`
	ActivatedAt         *time.Time              `json:"activated_at" db:"activated_at"`
	DeactivatedAt       *time.Time              `json:"deactivated_at" db:"deactivated_at"`
	CreatedAt           time.Time               `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time               `json:"updated_at" db:"updated_at"`

	Predictions []PaymentRiskPrediction `json:"predictions,omitzero" model:"has_many"`
}

func (v *PaymentRiskModelVersion) Updating(_ context.Context, values db.Values) error {
	if !onlyAllowedColumns(values, "is_active", "activated_at", "deactivated_at", "updated_at") {
		return ErrPaymentRiskModelVersionImmutable
	}
	return nil
}

func (v *PaymentRiskModelVersion) Deleting(context.Context) error {
	return ErrPaymentRiskModelVersionUndeletable
}
