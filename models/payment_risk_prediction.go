package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
)

var (
	ErrPaymentRiskPredictionImmutable   = errors.New("payment-risk predictions are immutable")
	ErrPaymentRiskPredictionUndeletable = errors.New("payment-risk predictions cannot be deleted")
)

type PaymentRiskPrediction struct {
	model.Model

	ID                        int64                          `json:"id" db:"id"`
	FamilyID                  int64                          `json:"family_id" db:"family_id"`
	FamilyMembershipID        int64                          `json:"family_membership_id" db:"family_membership_id"`
	ContributionID            int64                          `json:"contribution_id" db:"contribution_id"`
	PaymentRiskModelVersionID int64                          `json:"payment_risk_model_version_id" db:"payment_risk_model_version_id"`
	CutoffAt                  time.Time                      `json:"cutoff_at" db:"cutoff_at"`
	Probability               *float64                       `json:"probability" db:"probability"`
	AdvisoryBand              *enums.PaymentRiskAdvisoryBand `json:"advisory_band" db:"advisory_band"`
	HistoryTier               enums.PaymentRiskHistoryTier   `json:"history_tier" db:"history_tier"`
	HistoryPeriods            int                            `json:"history_periods" db:"history_periods"`
	FeatureSnapshotHash       string                         `json:"feature_snapshot_hash" db:"feature_snapshot_hash"`
	Factors                   db.JSON[[]string]              `json:"factors" db:"factors"`
	GeneratedAt               time.Time                      `json:"generated_at" db:"generated_at"`
	CreatedAt                 time.Time                      `json:"created_at" db:"created_at"`
	UpdatedAt                 time.Time                      `json:"updated_at" db:"updated_at"`

	ModelVersion *PaymentRiskModelVersion `json:"model_version,omitzero" model:"belongs_to,foreign_key=payment_risk_model_version_id"`
}

func (p *PaymentRiskPrediction) Updating(context.Context, db.Values) error {
	return ErrPaymentRiskPredictionImmutable
}

func (p *PaymentRiskPrediction) Deleting(context.Context) error {
	return ErrPaymentRiskPredictionUndeletable
}
