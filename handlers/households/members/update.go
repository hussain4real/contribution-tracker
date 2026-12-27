package members

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/familymw"
	"app/handlers/households"
	"app/models"
	"app/policies"
)

type UpdateInput struct {
	MembershipIDs []int64 `json:"membership_ids"`
}

func (f *UpdateInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MembershipIDs, rule.Max(200)),
	)
}

func Update(r *web.Request) *web.Response {
	h, err := model.FromRoute[models.Household](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateHousehold(&h)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdateInput]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family, err := familymw.RequireFamily(r)
	if err != nil || user == nil || family.ID != h.FamilyID {
		return web.Abort(http.StatusForbidden)
	}

	memberIDs := uniquePositiveIDs(form.MembershipIDs)
	errUnavailable := errors.New("invalid household membership")
	var fieldErrMsg string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Household]().WhereEq("id", h.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		allowID := locked.ID
		for _, mid := range memberIDs {
			if msg, err := households.ValidateMembershipAvailable(ctx, family.ID, mid, &allowID); err != nil {
				return err
			} else if msg != "" {
				fieldErrMsg = msg
				return errUnavailable
			}
		}

		delQ := model.Query[models.HouseholdMembership]().WhereEq("household_id", locked.ID)
		if len(memberIDs) > 0 {
			delQ = delQ.WhereNotIn("family_membership_id", memberIDs)
		}
		if _, err := delQ.Delete(ctx); err != nil {
			return err
		}

		for _, mid := range memberIDs {
			exists, err := model.Query[models.HouseholdMembership]().
				WhereEq("family_id", family.ID).
				WhereEq("family_membership_id", mid).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !exists {
				link := models.HouseholdMembership{
					FamilyID:           family.ID,
					HouseholdID:        locked.ID,
					FamilyMembershipID: mid,
				}
				if err := model.Create(ctx, &link); err != nil {
					return err
				}
			}
		}

		if locked.PrimaryPayerMembershipID != nil && !slices.Contains(memberIDs, *locked.PrimaryPayerMembershipID) {
			if err := model.Update(ctx, &locked, db.Values{
				"primary_payer_membership_id": nil,
				"updated_at":                  date.Now(ctx),
			}); err != nil {
				return err
			}
		}

		fid := family.ID
		uid := user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "household.members_synced",
			AuditableType: "household",
			AuditableID:   locked.ID,
			After:         map[string]any{"membership_ids": memberIDs},
		})
		return err
	})
	if errors.Is(err, errUnavailable) {
		return web.Invalid("membership_ids", fieldErrMsg)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Household members updated.")
}

func uniquePositiveIDs(raw []int64) []int64 {
	seen := make(map[int64]struct{}, len(raw))
	out := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
