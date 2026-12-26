package expenses

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/audit"
	"app/models"
)

// NextRecurringDate returns the next scheduled run date on or after today for a day-of-month template.
func NextRecurringDate(day int, today time.Time) date.Date {
	todayDate := date.Date{Year: today.Year(), Month: today.Month(), Day: today.Day()}
	candidate := dateInMonth(day, today.Year(), today.Month())
	if candidate.Before(todayDate) {
		nextMonth := time.Date(today.Year(), today.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		return dateInMonth(day, nextMonth.Year(), nextMonth.Month())
	}
	return candidate
}

// GenerateRecurringDraft creates a draft ExpenseRequest if template is due on or before today and advances next_run_on.
func GenerateRecurringDraft(ctx context.Context, tmpl *models.ExpenseTemplate, today time.Time) (bool, error) {
	todayStr := date.Date{Year: today.Year(), Month: today.Month(), Day: today.Day()}.String()
	var created bool

	err := db.Transaction(ctx, func(ctx context.Context) error {
		family, err := model.Query[models.Family]().WhereEq("id", tmpl.FamilyID).LockForUpdate().First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if family.IsArchived() || family.IsSuspended() {
			return nil
		}
		ok, err := SupportsApprovals(ctx, &family)
		if err != nil || !ok {
			return err
		}

		locked, err := model.Query[models.ExpenseTemplate]().
			WhereEq("family_id", family.ID).
			WhereEq("id", tmpl.ID).
			LockForUpdate().
			First(ctx)
		if errors.Is(err, sql.ErrNoRows) || locked.NextRunOn == nil {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.NextRunOn.String() > todayStr {
			return nil
		}

		sched := *locked.NextRunOn
		schedTime := sched.In(time.UTC)
		templateMonth := date.Date{Year: schedTime.Year(), Month: schedTime.Month(), Day: 1}

		exists, err := model.Query[models.ExpenseRequest]().
			WhereEq("family_id", family.ID).
			WhereEq("expense_template_id", locked.ID).
			WhereEq("template_month", templateMonth.String()).
			Exists(ctx)
		if err != nil {
			return err
		}

		if !exists {
			draft := models.ExpenseRequest{
				FamilyID:          family.ID,
				ExpenseCategoryID: locked.ExpenseCategoryID,
				ExpenseTemplateID: &locked.ID,
				TemplateMonth:     &templateMonth,
				Description:       locked.Description,
				Amount:            locked.Amount,
				SpentAt:           sched,
				Status:            "draft",
				RequiredApprovals: 0,
				IdempotencyKey:    uuid.New(),
			}
			if err := model.Create(ctx, &draft); err != nil {
				return err
			}
			fid := family.ID
			if _, err := audit.Record(ctx, audit.Entry{
				FamilyID:      &fid,
				Action:        "expense_request.drafted",
				AuditableType: "expense_request",
				AuditableID:   draft.ID,
			}); err != nil {
				return err
			}
			created = true
		}

		nextMonth := time.Date(schedTime.Year(), schedTime.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		nextRun := dateInMonth(locked.DayOfMonth, nextMonth.Year(), nextMonth.Month())
		return model.Update(ctx, &locked, db.Values{
			"next_run_on": nextRun,
			"updated_at":  date.Now(ctx).UTC(),
		})
	})

	return created, err
}

func dateInMonth(day, year int, month time.Month) date.Date {
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	if day < 1 {
		day = 1
	}
	return date.Date{Year: year, Month: month, Day: day}
}
