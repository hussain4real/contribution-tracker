package commands

import (
	"context"
	"flag"
	"time"
	"uuid"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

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
		targetDateStr = time.Now().UTC().Format("2006-01-02")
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
		Where("next_run_on", "<=", targetDateStr).
		OrderBy("id")
	if cmd.familyID > 0 {
		q = q.WhereEq("family_id", cmd.familyID)
	}
	templates, err := q.Get(ctx)
	if err != nil {
		return err
	}

	generated := 0
	for _, tpl := range templates {
		if tpl.NextRunOn == nil || tpl.NextRunOn.After(targetDate) {
			continue
		}
		runOn := *tpl.NextRunOn
		err := db.Transaction(ctx, func(ctx context.Context) error {
			templateID := tpl.ID
			monthStart := date.Date{Year: runOn.Year, Month: runOn.Month, Day: 1}
			req := models.ExpenseRequest{
				FamilyID:          tpl.FamilyID,
				ExpenseCategoryID: tpl.ExpenseCategoryID,
				ExpenseTemplateID: &templateID,
				TemplateMonth:     &monthStart,
				Amount:            tpl.Amount,
				Description:       tpl.Description,
				SpentAt:           runOn,
				Status:            "draft",
				IdempotencyKey:    uuid.NewV7(),
			}
			if err := model.Create(ctx, &req); err != nil {
				return err
			}
			nextRun := runOn.AddMonths(1)
			_, err := db.Table("expense_templates").WhereEq("id", tpl.ID).Update(ctx, db.Values{
				"next_run_on": nextRun.String(),
				"updated_at":  time.Now().UTC(),
			})
			return err
		})
		if err == nil {
			generated++
		}
	}
	c.Infof("Generated %d expense request draft(s).", generated)
	return nil
}
