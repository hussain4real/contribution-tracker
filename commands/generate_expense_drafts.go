package commands

import (
	"context"
	"flag"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/expenses"
	"app/models"
)

type GenerateExpenseDrafts struct {
	familyID int64
	dateStr  string
}

func (*GenerateExpenseDrafts) Name() string { return "expenses:generate-drafts" }
func (*GenerateExpenseDrafts) Description() string {
	return "Generate due monthly expense request drafts"
}

func (cmd *GenerateExpenseDrafts) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&cmd.familyID, "family", 0, "Limit generation to one family")
	flags.StringVar(&cmd.dateStr, "date", "", "Process due dates through this UTC calendar date (YYYY-MM-DD)")
}

func (cmd *GenerateExpenseDrafts) Run(ctx context.Context, c *console.Console) error {
	targetDateStr := cmd.dateStr
	if targetDateStr == "" {
		targetDateStr = date.Now(ctx).UTC().Format("2006-01-02")
	}
	targetDate, err := date.Parse(targetDateStr)
	if err != nil {
		c.Error("Use a valid family ID and a date in YYYY-MM-DD format.")
		return console.Exit(2)
	}
	if cmd.familyID < 0 {
		c.Error("Use a valid family ID and a date in YYYY-MM-DD format.")
		return console.Exit(2)
	}

	q := model.Query[models.ExpenseTemplate]().
		WhereNotNull("next_run_on").
		Where("next_run_on", "<=", targetDateStr).
		OrderBy("id")
	if cmd.familyID > 0 {
		q = q.WhereEq("family_id", cmd.familyID)
	}
	templates, err := q.Get(ctx)
	if err != nil {
		return err
	}

	targetTime := time.Date(targetDate.Year, targetDate.Month, targetDate.Day, 0, 0, 0, 0, time.UTC)
	generated := 0
	for _, tpl := range templates {
		if tpl.NextRunOn == nil || tpl.NextRunOn.After(targetDate) {
			continue
		}
		created, err := expenses.GenerateRecurringDraft(ctx, &tpl, targetTime)
		if err != nil {
			return err
		}
		if created {
			generated++
		}
	}
	c.Infof("Generated %d expense request draft(s).", generated)
	return nil
}
