package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/enums"
	"app/jobs"
	"app/models"
	"app/plans"
)

type DispatchAutopayCharges struct{}

func (*DispatchAutopayCharges) Name() string { return "autopay:dispatch-charges" }
func (*DispatchAutopayCharges) Description() string {
	return "Dispatch due Paystack autopay charge jobs for active mandates"
}

func (*DispatchAutopayCharges) Run(ctx context.Context, c *console.Console) error {
	now := date.Now(ctx).UTC()
	mandates, err := model.Query[models.AutopayMandate]().
		WhereEq("status", enums.AutopayStatusActive).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}

	eligibleByFamily := map[int64]bool{}
	dispatched := 0
	for _, m := range mandates {
		if m.NextAttemptAt != nil && m.NextAttemptAt.After(now) {
			continue
		}
		eligible, ok := eligibleByFamily[m.FamilyID]
		if !ok {
			family, err := model.Find[models.Family](ctx, m.FamilyID)
			if err == nil && !family.IsArchived() && !family.IsSuspended() && family.HasBankDetails() {
				ent, entErr := plans.ForFamily(ctx, &family)
				eligible = entErr == nil && plans.AllowsFrom(ent, plans.Autopay)
			}
			eligibleByFamily[m.FamilyID] = eligible
		}
		if !eligible {
			continue
		}
		if _, err := queue.Dispatch(ctx, jobs.ProcessAutopayCharge{
			FamilyID:         m.FamilyID,
			AutopayMandateID: m.ID,
		}); err != nil {
			return err
		}
		dispatched++
	}
	c.Infof("Dispatched %d autopay charge job(s).", dispatched)
	return nil
}
