package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"

	"app/enums"
	"app/mails"
	"app/models"
	"app/reports"
	"app/services"
	"app/whatsapp"
)

// BuildReportData optionally populates report data for scheduled report artifacts.
var BuildReportData func(ctx context.Context, family *models.Family, reportType enums.ReportType, filters map[string]any) (reports.ReportData, error)

type GenerateScheduledReport struct {
	ScheduleID  int64
	PeriodStart string
	PeriodEnd   string
}

func (j GenerateScheduledReport) JobOptions() queue.Options {
	return queue.Options{
		Tries:     3,
		Backoff:   []time.Duration{60 * time.Second, 300 * time.Second, 900 * time.Second},
		UniqueFor: time.Hour,
	}
}

func (j GenerateScheduledReport) UniqueID() string {
	return fmt.Sprintf("%d:%s:%s", j.ScheduleID, j.PeriodStart, j.PeriodEnd)
}

func (j GenerateScheduledReport) Handle(ctx context.Context) error {
	schedule, err := model.Find[models.ReportSchedule](ctx, j.ScheduleID)
	if err != nil || !schedule.IsActive {
		return nil
	}

	family, err := model.Find[models.Family](ctx, schedule.FamilyID)
	if err != nil || family.IsArchived() {
		return nil
	}

	filters := make(map[string]any, len(schedule.Filters.V)+3)
	for k, v := range schedule.Filters.V {
		filters[k] = v
	}
	filters["date_from"] = j.PeriodStart
	filters["date_to"] = j.PeriodEnd
	if schedule.BranchID != nil {
		if _, exists := filters["branch_id"]; !exists {
			filters["branch_id"] = *schedule.BranchID
		}
	}

	expected := expectedReportDeliveries(schedule.Channels.V, schedule.Recipients.V)
	existing, _ := model.Query[models.ReportDelivery]().
		WhereEq("report_schedule_id", schedule.ID).
		WhereEq("period_start", j.PeriodStart).
		WhereEq("period_end", j.PeriodEnd).
		Get(ctx)

	allSent := len(expected) > 0 && len(existing) == len(expected)
	if allSent {
		for _, d := range existing {
			if d.Status != enums.ReportDeliveryStatusSent {
				allSent = false
				break
			}
		}
	}
	if allSent {
		return nil
	}

	var requester *models.User
	if schedule.CreatedBy != nil {
		if u, err := model.Find[models.User](ctx, *schedule.CreatedBy); err == nil {
			requester = &u
		}
	}

	var artifact models.ReportArtifact
	foundArtifact := false
	for _, d := range existing {
		if d.ReportArtifactID != nil {
			if a, err := model.Find[models.ReportArtifact](ctx, *d.ReportArtifactID); err == nil {
				artifact = a
				foundArtifact = true
				break
			}
		}
	}
	if !foundArtifact {
		var reportData reports.ReportData
		if BuildReportData != nil {
			reportData, err = BuildReportData(ctx, &family, schedule.ReportType, filters)
			if err != nil {
				return err
			}
		} else {
			reportData = reports.ReportData{
				Title:   schedule.ReportType.Label(),
				Filters: filters,
			}
		}
		artifact, err = reports.NewReportArtifactService().Generate(ctx, &family, schedule.ReportType, schedule.Format, filters, reportData, requester)
		if err != nil {
			return err
		}
	}

	wa := services.From(ctx).WhatsApp
	if wa == nil {
		wa = whatsapp.NewClient()
	}
	for _, pair := range expected {
		delivery, err := findOrCreateReportDelivery(ctx, &schedule, &artifact, j.PeriodStart, j.PeriodEnd, pair[0], pair[1])
		if err != nil {
			return err
		}
		if delivery.Status == enums.ReportDeliveryStatusSent {
			continue
		}
		if err := deliverScheduledReport(ctx, &family, &delivery, &artifact, pair[0], pair[1], wa); err != nil {
			slog.WarnContext(ctx, "Scheduled report delivery failed",
				"schedule_id", schedule.ID,
				"delivery_id", delivery.ID,
				"channel", pair[0],
				"recipient", pair[1],
				"error", err,
			)
		}
	}

	loc, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := date.Now(ctx).UTC()
	nextRun := schedule.Frequency.NextRun(schedule.NextRunAt.In(loc)).UTC()
	_, err = db.Table("report_schedules").WhereEq("id", schedule.ID).Update(ctx, db.Values{
		"last_run_at": now,
		"next_run_at": nextRun,
		"updated_at":  now,
	})
	return err
}

func expectedReportDeliveries(channels, recipients []string) [][2]string {
	var out [][2]string
	for _, ch := range channels {
		for _, rec := range recipients {
			if (ch == "email") == strings.Contains(rec, "@") {
				out = append(out, [2]string{ch, rec})
			}
		}
	}
	return out
}

func findOrCreateReportDelivery(ctx context.Context, schedule *models.ReportSchedule, artifact *models.ReportArtifact, periodStart, periodEnd, channel, recipient string) (models.ReportDelivery, error) {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s|%s|%s", schedule.ID, periodStart, periodEnd, channel, recipient)))
	key := hex.EncodeToString(sum[:])

	var existing models.ReportDelivery
	if ex, err := model.Query[models.ReportDelivery]().WhereEq("idempotency_key", key).First(ctx); err == nil {
		return ex, nil
	}
	_ = existing

	id := uuid.NewV7()
	ps, _ := date.Parse(periodStart)
	pe, _ := date.Parse(periodEnd)
	branchID := schedule.BranchID
	if branchID == nil {
		branchID = artifact.BranchID
	}
	artID := artifact.ID
	delivery := models.ReportDelivery{
		UUID:             id,
		ReportScheduleID: schedule.ID,
		ReportArtifactID: &artID,
		BranchID:         branchID,
		PeriodStart:      ps,
		PeriodEnd:        pe,
		Channel:          channel,
		Recipient:        recipient,
		Status:           enums.ReportDeliveryStatusPending,
		IdempotencyKey:   key,
	}
	if err := model.Create(ctx, &delivery); err != nil {
		return models.ReportDelivery{}, err
	}
	return delivery, nil
}

func deliverScheduledReport(ctx context.Context, family *models.Family, delivery *models.ReportDelivery, artifact *models.ReportArtifact, channel, recipient string, wa *whatsapp.Client) error {
	now := date.Now(ctx).UTC()
	_, _ = db.Table("report_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
		"status":       enums.ReportDeliveryStatusProcessing,
		"attempted_at": now,
		"error":        nil,
		"updated_at":   now,
	})

	downloadURL, signErr := urls.TemporarySignedRoute(ctx, "reports.deliveries.download", 7*24*time.Hour, "reportDelivery", delivery.UUID.String())

	var sendErr error
	if signErr != nil || downloadURL == "" {
		sendErr = fmt.Errorf("sign scheduled report delivery url: %w", signErr)
	} else if channel == "email" {
		sendErr = mail.To(mail.Addr(recipient)).Send(ctx, mails.ScheduledReportMail{
			Artifact:    *artifact,
			ReportLabel: artifact.Type.Label(),
			FamilyName:  family.Name,
			DownloadURL: downloadURL,
		})
	} else {
		body := fmt.Sprintf("Your %s for %s is ready: %s", artifact.Type.Label(), family.Name, downloadURL)
		res := wa.SendText(ctx, whatsapp.NormalisePhone(recipient), body)
		if !res.Success {
			sendErr = fmt.Errorf("whatsapp report delivery failed: %s", res.Error)
		}
	}

	if sendErr != nil {
		errMsg := sendErr.Error()
		if len(errMsg) > 500 {
			errMsg = errMsg[:500]
		}
		_, _ = db.Table("report_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
			"status":     enums.ReportDeliveryStatusFailed,
			"failed_at":  now,
			"error":      errMsg,
			"updated_at": now,
		})
		return sendErr
	}

	_, err := db.Table("report_deliveries").WhereEq("id", delivery.ID).Update(ctx, db.Values{
		"status":     enums.ReportDeliveryStatusSent,
		"sent_at":    now,
		"failed_at":  nil,
		"error":      nil,
		"updated_at": now,
	})
	return err
}
