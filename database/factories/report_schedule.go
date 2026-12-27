package factories

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/enums"
	"app/models"
)

var ReportSchedule = factory.New(func(fake *factory.Faker) models.ReportSchedule {
	now := fake.Now()

	return models.ReportSchedule{
		Name:       fake.Words(3),
		ReportType: enums.ReportTypeContributionRegister,
		Format:     enums.ReportFormatPdf,
		Filters: db.NewJSON(map[string]any{
			"date_from": date.Of(date.FirstOfMonth(now)).String(),
			"date_to":   date.Of(date.LastOfMonth(now)).String(),
		}),
		Channels:   db.NewJSON([]string{"email"}),
		Recipients: db.NewJSON([]string{fake.Email()}),
		Frequency:  enums.ReportScheduleFrequencyMonthly,
		Timezone:   "Asia/Qatar",
		NextRunAt:  now.Add(time.Hour),
		IsActive:   true,
	}
})
