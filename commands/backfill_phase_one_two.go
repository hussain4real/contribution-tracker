package commands

import (
	"context"
	"flag"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

type BackfillPhaseOneTwo struct {
	chunk int
}

func (*BackfillPhaseOneTwo) Name() string { return "app:backfill-phase-one-two" }
func (*BackfillPhaseOneTwo) Description() string {
	return "Backfill canonical memberships, category snapshots, and immutable payment receipts"
}

func (cmd *BackfillPhaseOneTwo) Flags(flags *flag.FlagSet) {
	flags.IntVar(&cmd.chunk, "chunk", 200, "Records processed per chunk")
}

func (cmd *BackfillPhaseOneTwo) Run(ctx context.Context, c *console.Console) error {
	if cmd.chunk < 1 {
		cmd.chunk = 200
	}
	memUpdated, err := backfillMemberships(ctx)
	if err != nil {
		return err
	}
	contribUpdated, err := backfillContributions(ctx)
	if err != nil {
		return err
	}
	payUpdated, err := backfillPayments(ctx)
	if err != nil {
		return err
	}
	c.Infof("Backfill complete: %d memberships, %d contributions, %d receipts.", memUpdated, contribUpdated, payUpdated)
	return nil
}

func backfillMemberships(ctx context.Context) (int, error) {
	memberships, err := model.Query[models.FamilyMembership]().With("user", "family_category").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, m := range memberships {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			updates := db.Values{}
			if m.DisplayNameValue == nil && m.User != nil {
				updates["display_name"] = m.User.Name
			}
			if m.ArchivedAt == nil && m.User != nil && m.User.ArchivedAt != nil && m.User.FamilyID != nil && *m.User.FamilyID == m.FamilyID {
				updates["archived_at"] = *m.User.ArchivedAt
				updates["archive_reason"] = "Migrated from the legacy account archive state."
				_, _ = db.Table("users").WhereEq("id", m.User.ID).Update(ctx, db.Values{"archived_at": nil})
			}

			category := m.FamilyCategory
			if category == nil && m.Category != nil {
				if cat, err := model.Query[models.FamilyCategory]().
					WhereEq("family_id", m.FamilyID).
					WhereEq("slug", string(*m.Category)).
					First(ctx); err == nil {
					category = &cat
					updates["family_category_id"] = cat.ID
					updates["category"] = nil
				}
			}

			if len(updates) > 0 {
				updates["updated_at"] = date.Now(ctx).UTC()
				if _, err := db.Table("family_members").WhereEq("id", m.ID).Update(ctx, updates); err != nil {
					return err
				}
				updated++
			}

			if category != nil {
				exists, _ := model.Query[models.FamilyMembershipCategoryAssignment]().
					WhereEq("family_membership_id", m.ID).
					Exists(ctx)
				if !exists {
					created := m.CreatedAt
					if created.IsZero() {
						created = date.Now(ctx).UTC()
					}
					eff := date.Date{Year: created.Year(), Month: created.Month(), Day: 1}
					assignment := models.FamilyMembershipCategoryAssignment{
						FamilyMembershipID: m.ID,
						FamilyCategoryID:   category.ID,
						CategoryName:       category.Name,
						CategorySlug:       category.Slug,
						MonthlyAmount:      category.MonthlyAmount,
						EffectiveFrom:      eff,
					}
					_ = model.Create(ctx, &assignment)
				}
			}
			return nil
		})
		if err != nil {
			return updated, err
		}
	}
	return updated, nil
}

func backfillContributions(ctx context.Context) (int, error) {
	rows, err := model.Query[models.Contribution]().WhereNull("category_name").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, contrib := range rows {
		if contrib.FamilyID == nil {
			continue
		}
		m, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", *contrib.FamilyID).
			WhereEq("user_id", contrib.UserID).
			First(ctx)
		if err != nil {
			continue
		}
		var name, slug string
		var catID *int64
		amount := contrib.ExpectedAmount
		if m.FamilyCategoryID != nil {
			if cat, err := model.Find[models.FamilyCategory](ctx, *m.FamilyCategoryID); err == nil {
				id := cat.ID
				catID = &id
				name = cat.Name
				slug = cat.Slug
				amount = cat.MonthlyAmount
			}
		} else if m.Category != nil {
			name = m.Category.Label()
			slug = string(*m.Category)
		}
		if name == "" {
			continue
		}
		updates := db.Values{
			"category_name":   name,
			"category_slug":   slug,
			"category_amount": amount,
			"updated_at":      date.Now(ctx).UTC(),
		}
		if catID != nil {
			updates["family_category_id"] = *catID
		}
		if _, err := db.Table("contributions").WhereEq("id", contrib.ID).Update(ctx, updates); err == nil {
			updated++
		}
	}
	return updated, nil
}

func backfillPayments(ctx context.Context) (int, error) {
	payments, err := model.Query[models.Payment]().WhereNull("payment_batch_id").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, p := range payments {
		c, err := model.Find[models.Contribution](ctx, p.ContributionID)
		if err != nil || c.FamilyID == nil {
			continue
		}
		u, err := model.Find[models.User](ctx, c.UserID)
		if err != nil {
			continue
		}
		m, _ := model.Query[models.FamilyMembership]().
			WhereEq("family_id", *c.FamilyID).
			WhereEq("user_id", c.UserID).
			First(ctx)
		var memID *int64
		if m.ID != 0 {
			id := m.ID
			memID = &id
		}
		maxNum, _ := db.Table("payment_batches").WhereEq("family_id", *c.FamilyID).Max[int64](ctx, "receipt_number")
		receiptNum := maxNum + 1
		batch := models.PaymentBatch{
			FamilyID:           *c.FamilyID,
			FamilyMembershipID: memID,
			MemberName:         u.Name,
			TotalAmount:        p.Amount,
			PaidAt:             p.PaidAt,
			Method:             enums.PaymentMethodCash,
			Source:             enums.PaymentSourceManual,
			RecordedBy:         p.RecordedBy,
			Notes:              p.Notes,
			ReceiptNumber:      receiptNum,
			IdempotencyKey:     fmt.Sprintf("backfill-payment:%d", p.ID),
		}
		if err := model.Create(ctx, &batch); err != nil {
			continue
		}
		if _, err := db.Table("payments").WhereEq("id", p.ID).Update(ctx, db.Values{
			"payment_batch_id": batch.ID,
			"updated_at":       date.Now(ctx).UTC(),
		}); err == nil {
			updated++
		}
	}
	return updated, nil
}
