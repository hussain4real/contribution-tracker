package paymentrisk

import (
	"context"
	"log/slog"
	"time"

	"app/models"
)

const UnavailableMessage = "The payment-risk model could not be verified safely."

type ReadinessState struct {
	Status     string `json:"status"`
	Message    string `json:"message"`
	CanRefresh bool   `json:"can_refresh"`
}

type ReadinessModelSummary struct {
	Version        string  `json:"version"`
	TrainedAt      string  `json:"trained_at"`
	TrainingWindow string  `json:"training_window"`
	Prevalence     float64 `json:"prevalence"`
	Threshold      float64 `json:"threshold"`
}

type ReadinessReport struct {
	Readiness      ReadinessState         `json:"readiness"`
	Model          *ReadinessModelSummary `json:"model"`
	ModelVersionID *int64                 `json:"model_version_id"`
}

type PaymentRiskReadinessService struct {
	models *PaymentRiskModelRepository
}

func NewPaymentRiskReadinessService(models *PaymentRiskModelRepository) *PaymentRiskReadinessService {
	if models == nil {
		models = NewPaymentRiskModelRepository(nil)
	}
	return &PaymentRiskReadinessService{models: models}
}

func (s *PaymentRiskReadinessService) Inspect(ctx context.Context) ReadinessReport {
	loaded, err := s.models.Active(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Payment-risk readiness check unavailable", "error", err)
		return ReadinessReport{
			Readiness: ReadinessState{
				Status:     "unavailable",
				Message:    UnavailableMessage,
				CanRefresh: false,
			},
		}
	}

	prevalence, _ := NumberAt(loaded.Artifact, "training.overdue_prevalence")
	startTime := loaded.Model.TrainingWindowStart.In(time.UTC)
	endTime := loaded.Model.TrainingWindowEnd.In(time.UTC)
	id := loaded.Model.ID

	return ReadinessReport{
		Readiness: ReadinessState{
			Status:     "ready",
			Message:    "The active advisory model passed its data, integrity, freshness, and held-out activation gates.",
			CanRefresh: true,
		},
		Model: &ReadinessModelSummary{
			Version:        loaded.Model.Version,
			TrainedAt:      loaded.Model.TrainedAt.Format("2006-01-02"),
			TrainingWindow: startTime.Format("Jan 2006") + " – " + endTime.Format("Jan 2006"),
			Prevalence:     prevalence,
			Threshold:      loaded.Model.Threshold,
		},
		ModelVersionID: &id,
	}
}

var _ models.PaymentRiskModelVersion
