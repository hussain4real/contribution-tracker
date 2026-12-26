package commands

import (
	"context"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/enums"
	"app/jobs"
	"app/models"
)

type DispatchScheduledReports struct{}

func (*DispatchScheduledReports) Name() string { return "reports:dispatch-scheduled" }
func (*DispatchScheduledReports) Description() string {
	return "Dispatch each due report schedule once for its reporting period"
}

func (*DispatchScheduledReports) Run(ctx context.Context, c *console.Console) error {
	now := date.Now(ctx).UTC()
	schedules, err := model.Query[models.ReportSchedule]().
		WhereEq("is_active", true).
		Where("next_run_at", "<=", now).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}

	dispatched := 0
	for _, s := range schedules {
		loc, err := time.LoadLocation(s.Timezone)
		if err != nil {
			loc = time.UTC
		}
		runAt := s.NextRunAt.In(loc)
		periodEnd := time.Date(runAt.Year(), runAt.Month(), runAt.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -1)
		periodStart := periodEnd
		switch s.Frequency {
		case enums.ReportScheduleFrequencyWeekly:
			periodStart = periodEnd.AddDate(0, 0, -6)
		case enums.ReportScheduleFrequencyMonthly:
			periodStart = time.Date(periodEnd.Year(), periodEnd.Month(), 1, 0, 0, 0, 0, loc)
		}

		if _, err := queue.Dispatch(ctx, jobs.GenerateScheduledReport{
			ScheduleID:  s.ID,
			PeriodStart: periodStart.Format("2006-01-02"),
			PeriodEnd:   periodEnd.Format("2006-01-02"),
		}); err != nil {
			return err
		}
		dispatched++
	}
	c.Infof("Dispatched %d scheduled report job(s).", dispatched)
	return nil
}
