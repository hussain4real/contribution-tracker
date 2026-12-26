package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/paymentrisk"
)

type GenerateMonthlyContributions struct {
	month    int
	year     int
	familyID int64
}

func (*GenerateMonthlyContributions) Name() string { return "contributions:generate" }
func (*GenerateMonthlyContributions) Description() string {
	return "Generate monthly contribution records for all active family members"
}

func (cmd *GenerateMonthlyContributions) Flags(flags *flag.FlagSet) {
	flags.IntVar(&cmd.month, "month", 0, "Month (1-12)")
	flags.IntVar(&cmd.year, "year", 0, "Year")
	flags.Int64Var(&cmd.familyID, "family", 0, "Specific family ID")
}

func (cmd *GenerateMonthlyContributions) Run(ctx context.Context, c *console.Console) error {
	now := date.Now(ctx).UTC()
	year := cmd.year
	if year == 0 {
		year = now.Year()
	}
	month := cmd.month
	if month == 0 {
		month = int(now.Month())
	}
	if month < 1 || month > 12 {
		c.Error("The --month option must be an integer between 1 and 12.")
		return console.Exit(1)
	}

	periodDate := models.ContributionDueDateForMonth(year, month, 1)
	c.Infof("Generating contributions for %s...", periodDate.Format("January 2006"))

	q := model.Query[models.Family]().WhereNull("archived_at").OrderBy("id")
	if cmd.familyID > 0 {
		q = q.WhereEq("id", cmd.familyID)
	}
	families, err := q.Get(ctx)
	if err != nil {
		return err
	}

	scorer := paymentrisk.NewScoreFamilyPaymentRisk(nil, nil, nil)
	totalCreated := 0
	totalSkipped := 0

	for _, family := range families {
		var defaultBranchID *int64
		if family.BranchesEnabled {
			if br, err := model.Query[models.FamilyBranch]().
				WhereEq("family_id", family.ID).
				OrderByDesc("is_head_office").
				OrderBy("id").
				First(ctx); err == nil {
				id := br.ID
				defaultBranchID = &id
			}
		}

		memberships, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			With("family_category", "user").
			Get(ctx)
		if err != nil {
			return err
		}

		for _, m := range memberships {
			if m.User == nil {
				totalSkipped++
				continue
			}
			amountPtr := m.MonthlyAmount()
			if amountPtr == nil || *amountPtr < 1 {
				totalSkipped++
				continue
			}
			dueDay := int(family.DueDay)
			if dueDay < 1 {
				dueDay = models.ContributionDueDay
			}
			dueDate := models.ContributionDueDateForMonth(year, month, dueDay)
			var branchID *int64
			if family.BranchesEnabled {
				branchID = m.PrimaryBranchID
				if branchID == nil {
					branchID = defaultBranchID
				}
			}

			famID := family.ID
			attrs := db.Values{
				"expected_amount": *amountPtr,
				"due_date":        dueDate.String(),
			}
			if branchID != nil {
				attrs["branch_id"] = *branchID
			}
			if m.FamilyCategoryID != nil {
				attrs["family_category_id"] = *m.FamilyCategoryID
			}
			if lbl := m.CategoryLabel(); lbl != nil {
				attrs["category_name"] = *lbl
			}
			if m.FamilyCategory != nil {
				attrs["category_slug"] = m.FamilyCategory.Slug
				attrs["category_amount"] = m.FamilyCategory.MonthlyAmount
			} else if m.Category != nil {
				attrs["category_slug"] = string(*m.Category)
				attrs["category_amount"] = *amountPtr
			}

			_, created, err := model.FirstOrCreate[models.Contribution](ctx, db.Values{
				"family_id": famID,
				"user_id":   m.User.ID,
				"year":      year,
				"month":     month,
			}, attrs)
			if err != nil {
				return err
			}
			if created {
				totalCreated++
			} else {
				totalSkipped++
			}
		}

		// Advisory payment-risk scoring only; never blocks contribution generation.
		if res, err := scorer.Handle(ctx, &family, year, month); err != nil {
			c.Warnf("Payment-risk scoring skipped for %s: %v", family.Name, err)
		} else {
			c.Linef("Stored %d advisory payment-risk predictions for %s.", res.Created, family.Name)
		}
	}

	c.Infof("Created %d contributions, skipped %d (already exist).", totalCreated, totalSkipped)
	return nil
}
