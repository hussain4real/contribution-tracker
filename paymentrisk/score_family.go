package paymentrisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

type ScoreCounts struct {
	Created     int
	Existing    int
	Unavailable int
	Pooled      int
	Scored      int
}

type ScoreFamilyPaymentRisk struct {
	models         *PaymentRiskModelRepository
	featureBuilder *HistoricalPaymentRiskFeatureBuilder
	scorer         *LogisticPaymentRiskScorer
}

func NewScoreFamilyPaymentRisk(
	modelsRepo *PaymentRiskModelRepository,
	featureBuilder *HistoricalPaymentRiskFeatureBuilder,
	scorer *LogisticPaymentRiskScorer,
) *ScoreFamilyPaymentRisk {
	if modelsRepo == nil {
		modelsRepo = NewPaymentRiskModelRepository(nil)
	}
	if featureBuilder == nil {
		featureBuilder = NewHistoricalPaymentRiskFeatureBuilder()
	}
	if scorer == nil {
		scorer = NewLogisticPaymentRiskScorer()
	}
	return &ScoreFamilyPaymentRisk{
		models:         modelsRepo,
		featureBuilder: featureBuilder,
		scorer:         scorer,
	}
}

func (s *ScoreFamilyPaymentRisk) Handle(ctx context.Context, family *models.Family, year, month int) (ScoreCounts, error) {
	loaded, err := s.models.Active(ctx)
	if err != nil {
		return ScoreCounts{}, err
	}

	targets, err := model.Query[models.Contribution]().
		WhereEq("family_id", family.ID).
		WhereEq("year", year).
		WhereEq("month", month).
		WhereNotNull("due_date").
		WhereNotNull("created_at").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return ScoreCounts{}, err
	}

	snapshots, err := s.featureBuilder.BuildForFamily(ctx, family, targets)
	if err != nil {
		return ScoreCounts{}, err
	}

	counts := ScoreCounts{}
	prevalence, _ := NumberAt(loaded.Artifact, "training.overdue_prevalence")

	existingIdentities := make(map[string]struct{})
	if len(targets) > 0 {
		ids := make([]any, 0, len(targets))
		for _, t := range targets {
			ids = append(ids, t.ID)
		}
		existing, err := model.Query[models.PaymentRiskPrediction]().
			WhereEq("payment_risk_model_version_id", loaded.Model.ID).
			WhereIn("contribution_id", ids).
			Get(ctx)
		if err != nil {
			return ScoreCounts{}, err
		}
		for _, pred := range existing {
			key := fmt.Sprintf("%d|%s", pred.ContributionID, pred.CutoffAt.UTC().Format("2006-01-02 15:04:05"))
			existingIdentities[key] = struct{}{}
		}
	}

	now := date.Now(ctx).UTC()
	var rows []db.Values

	for _, target := range targets {
		snap := snapshots[target.ID]
		cutoff := snap.CutoffAt.UTC().Truncate(time.Second)
		identity := fmt.Sprintf("%d|%s", target.ID, cutoff.Format("2006-01-02 15:04:05"))
		if _, exists := existingIdentities[identity]; exists {
			counts.Existing++
			continue
		}

		historyTier := enums.PaymentRiskHistoryTierForHistoryCount(snap.HistoryPeriods)
		var (
			probability any
			band        any
			factors     []string
		)

		switch {
		case !snap.TimingEligible:
			historyTier = enums.PaymentRiskHistoryTierUnavailable
			factors = []string{"The contribution was generated fewer than seven days before its due date."}
			counts.Unavailable++
		case historyTier == enums.PaymentRiskHistoryTierUnavailable:
			factors = []string{"Fewer than three mature periods were recorded before the scoring cutoff."}
			counts.Unavailable++
		case historyTier == enums.PaymentRiskHistoryTierPooled:
			b := enums.PaymentRiskAdvisoryBandRoutineReview
			if prevalence >= loaded.Model.Threshold {
				b = enums.PaymentRiskAdvisoryBandPriorityReview
			}
			band = string(b)
			factors = []string{"The training-set prevalence was used because only three to five mature periods were available."}
			counts.Pooled++
		default:
			scored, err := s.scorer.Score(loaded.Artifact, snap.Features)
			if err != nil {
				return ScoreCounts{}, err
			}
			probability = scored.Probability
			band = string(scored.AdvisoryBand)
			factors = scored.Factors
			counts.Scored++
		}

		featureBytes, err := json.Marshal(snap.Features)
		if err != nil {
			return ScoreCounts{}, err
		}
		sum := sha256.Sum256(featureBytes)
		factorsBytes, err := json.Marshal(factors)
		if err != nil {
			return ScoreCounts{}, err
		}

		rows = append(rows, db.Values{
			"family_id":                     family.ID,
			"family_membership_id":          snap.MembershipID,
			"contribution_id":               target.ID,
			"payment_risk_model_version_id": loaded.Model.ID,
			"cutoff_at":                     cutoff,
			"probability":                   probability,
			"advisory_band":                 band,
			"history_tier":                  string(historyTier),
			"history_periods":               snap.HistoryPeriods,
			"feature_snapshot_hash":         hex.EncodeToString(sum[:]),
			"factors":                       string(factorsBytes),
			"generated_at":                  now,
			"created_at":                    now,
			"updated_at":                    now,
		})
	}

	if len(rows) > 0 {
		var inserted int64
		err := db.Transaction(ctx, func(ctx context.Context) error {
			n, err := db.Table("payment_risk_predictions").InsertOrIgnore(ctx, rows...)
			if err != nil {
				return err
			}
			inserted = n
			return nil
		})
		if err != nil {
			return ScoreCounts{}, err
		}
		counts.Created = int(inserted)
		counts.Existing += len(rows) - counts.Created
	}

	return counts, nil
}
