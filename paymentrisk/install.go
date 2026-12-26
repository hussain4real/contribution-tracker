package paymentrisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/models"
)

var checksumLinePattern = regexp.MustCompile(`^([0-9a-f]{64})  model\.json$`)

type InstallPaymentRiskModel struct {
	validator *ArtifactValidator
}

func NewInstallPaymentRiskModel(validator *ArtifactValidator) *InstallPaymentRiskModel {
	if validator == nil {
		validator = NewArtifactValidator()
	}
	return &InstallPaymentRiskModel{validator: validator}
}

func (i *InstallPaymentRiskModel) Handle(ctx context.Context, artifactPath string, activate bool) (models.PaymentRiskModelVersion, error) {
	resolved, err := filepath.EvalSymlinks(artifactPath)
	if err != nil {
		return models.PaymentRiskModelVersion{}, errors.New("The payment-risk artifact does not exist or is not readable.")
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return models.PaymentRiskModelVersion{}, errors.New("The payment-risk artifact does not exist or is not readable.")
	}
	raw, err := os.ReadFile(resolved)
	if err != nil || len(raw) == 0 {
		return models.PaymentRiskModelVersion{}, errors.New("The payment-risk artifact could not be read.")
	}

	now := date.Now(ctx).UTC()
	artifact, err := i.validator.ValidateJSON(raw, now)
	if err != nil {
		return models.PaymentRiskModelVersion{}, err
	}
	version, err := StringAt(artifact, "model_version")
	if err != nil {
		return models.PaymentRiskModelVersion{}, err
	}
	checksum, err := verifyManifestChecksum(resolved, raw)
	if err != nil {
		return models.PaymentRiskModelVersion{}, err
	}

	diskName := strings.TrimSpace(os.Getenv("PAYMENT_RISK_ARTIFACT_DISK"))
	if diskName == "" {
		diskName = "local"
	}
	if diskName == "public" {
		return models.PaymentRiskModelVersion{}, errors.New("Payment-risk artifacts must use a private filesystem disk.")
	}
	dir := strings.Trim(strings.TrimSpace(os.Getenv("PAYMENT_RISK_ARTIFACT_DIRECTORY")), "/")
	if dir == "" {
		dir = "payment-risk/models"
	}

	existing, err := model.Query[models.PaymentRiskModelVersion]().WhereEq("version", version).First(ctx)
	hasExisting := err == nil
	if hasExisting && !strings.EqualFold(existing.ArtifactSHA256, checksum) {
		return models.PaymentRiskModelVersion{}, errors.New("The model version is already installed with a different checksum.")
	}

	storedPath := fmt.Sprintf("%s/%s/%s.json", dir, version, checksum)
	if hasExisting {
		storedPath = existing.ArtifactPath
	}

	if err := storage.Use(diskName).Put(ctx, storedPath, raw); err != nil {
		return models.PaymentRiskModelVersion{}, errors.New("The payment-risk artifact could not be copied to private storage.")
	}

	activationEligible := i.validator.IsActivationEligible(artifact)
	startStr, _ := StringAt(artifact, "training.window.start")
	endStr, _ := StringAt(artifact, "training.window.end")
	trainedAtStr, _ := StringAt(artifact, "generated_at")
	startDate, _ := date.Parse(startStr)
	endDate, _ := date.Parse(endStr)
	trainedAt, _ := parseDateTime(trainedAtStr, "generated_at")
	threshold, _ := NumberAt(artifact, "decision.threshold")
	schemaVersion, _ := StringAt(artifact, "artifact_schema_version")
	dq, _ := ObjectAt(artifact, "data_quality")
	eval, _ := ObjectAt(artifact, "evaluation")
	prevalence, _ := NumberAt(artifact, "training.overdue_prevalence")
	datasetSummary := cloneMap(dq)
	datasetSummary["training_overdue_prevalence"] = prevalence

	var installed models.PaymentRiskModelVersion
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if locked, err := model.Query[models.PaymentRiskModelVersion]().WhereEq("version", version).First(ctx); err == nil {
			if !strings.EqualFold(locked.ArtifactSHA256, checksum) {
				return errors.New("The model version is already installed with a different checksum.")
			}
			installed = locked
			return nil
		}

		installed = models.PaymentRiskModelVersion{
			Version:             version,
			SchemaVersion:       schemaVersion,
			ArtifactDisk:        diskName,
			ArtifactPath:        storedPath,
			ArtifactSHA256:      checksum,
			FeatureSchema:       db.JSON[[]string]{V: append([]string(nil), FeatureNames...)},
			Threshold:           threshold,
			TrainingWindowStart: startDate,
			TrainingWindowEnd:   endDate,
			DatasetSummary:      db.JSON[map[string]any]{V: datasetSummary},
			Metrics:             db.JSON[map[string]any]{V: eval},
			ActivationEligible:  activationEligible,
			IsActive:            false,
			TrainedAt:           trainedAt,
		}
		return model.Create(ctx, &installed)
	})
	if err != nil {
		return models.PaymentRiskModelVersion{}, err
	}

	if !activate {
		return installed, nil
	}

	return i.activate(ctx, installed, now)
}

func (i *InstallPaymentRiskModel) activate(ctx context.Context, m models.PaymentRiskModelVersion, now time.Time) (models.PaymentRiskModelVersion, error) {
	if !m.ActivationEligible {
		return models.PaymentRiskModelVersion{}, errors.New("This payment-risk model did not pass the activation gates. It remains installed but inactive.")
	}
	maxAgeDays := maxModelAgeDaysFromEnv()
	endTime := time.Date(m.TrainingWindowEnd.Year, m.TrainingWindowEnd.Month, m.TrainingWindowEnd.Day, 23, 59, 59, 0, time.UTC)
	if endTime.Before(now.AddDate(0, 0, -maxAgeDays)) {
		return models.PaymentRiskModelVersion{}, errors.New("This payment-risk model is stale and cannot be activated.")
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("payment_risk_model_versions").
			WhereEq("is_active", true).
			WhereNe("id", m.ID).
			Update(ctx, db.Values{
				"is_active":      false,
				"deactivated_at": now,
				"updated_at":     now,
			}); err != nil {
			return err
		}
		_, err := db.Table("payment_risk_model_versions").
			WhereEq("id", m.ID).
			Update(ctx, db.Values{
				"is_active":      true,
				"activated_at":   now,
				"deactivated_at": nil,
				"updated_at":     now,
			})
		return err
	})
	if err != nil {
		return models.PaymentRiskModelVersion{}, err
	}

	return model.Find[models.PaymentRiskModelVersion](ctx, m.ID)
}

func verifyManifestChecksum(resolvedPath string, raw []byte) (string, error) {
	if filepath.Base(resolvedPath) != "model.json" {
		return "", errors.New("The payment-risk artifact must be the model.json file emitted by the training pipeline.")
	}
	manifestPath := filepath.Join(filepath.Dir(resolvedPath), "checksums.sha256")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil || strings.TrimSpace(string(manifestBytes)) == "" {
		return "", errors.New("The payment-risk checksum manifest is missing or unreadable.")
	}

	lines := strings.Split(strings.TrimSpace(string(manifestBytes)), "\n")
	var modelEntries []string
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if strings.HasSuffix(line, "  model.json") {
			modelEntries = append(modelEntries, line)
		}
	}
	if len(modelEntries) != 1 {
		return "", errors.New("The payment-risk model.json checksum does not match checksums.sha256.")
	}
	matches := checksumLinePattern.FindStringSubmatch(modelEntries[0])
	if matches == nil {
		return "", errors.New("The payment-risk model.json checksum does not match checksums.sha256.")
	}

	sum := sha256.Sum256(raw)
	checksum := hex.EncodeToString(sum[:])
	if !strings.EqualFold(matches[1], checksum) {
		return "", errors.New("The payment-risk model.json checksum does not match checksums.sha256.")
	}

	return checksum, nil
}
