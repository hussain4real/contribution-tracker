package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/branches"
	"app/models"
)

type UpdateInput struct {
	MemberUserIDs  []int64 `json:"member_user_ids"`
	OfficerUserIDs []int64 `json:"officer_user_ids"`
	MakePrimary    *bool   `json:"make_primary"`
}

func (f *UpdateInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MemberUserIDs, rule.Present, rule.Max(500), rule.Each(rule.Required, rule.Min(1))),
		rule.Field(&f.OfficerUserIDs, rule.Max(500), rule.Each(rule.Required, rule.Min(1))),
	)
}

func Update(r *web.Request) *web.Response {
	_, family, resp := branches.AuthorizeManage(r)
	if resp != nil {
		return resp
	}

	branch, err := model.FromRoute[models.FamilyBranch](r, "branch")
	if err != nil {
		return web.Fail(err)
	}
	if branch.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}
	if branch.IsArchived() {
		return web.Invalid("branch", "Archived branches cannot receive member assignments.")
	}

	form, err := r.Validate[UpdateInput]()
	if err != nil {
		return web.Fail(err)
	}
	if form.MemberUserIDs == nil {
		return web.Invalid("member_user_ids", "Provide a list of branch members.")
	}

	makePrimary := true
	if form.MakePrimary != nil {
		makePrimary = *form.MakePrimary
	}

	if err := assignBranchMembers(r, &branch, form.MemberUserIDs, form.OfficerUserIDs, makePrimary); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Members updated for %s.", branch.Name))
}

func assignBranchMembers(ctx context.Context, branch *models.FamilyBranch, memberUserIDs, officerUserIDs []int64, makePrimary bool) error {
	allUIDs := uniquePositiveIDs(append(slices.Clone(memberUserIDs), officerUserIDs...))
	officerSet := make(map[int64]struct{}, len(officerUserIDs))
	for _, uid := range officerUserIDs {
		officerSet[uid] = struct{}{}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		var targetMembershipIDs []int64
		membershipsByUID := make(map[int64]models.FamilyMembership, len(allUIDs))
		if len(allUIDs) > 0 {
			memberships, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", branch.FamilyID).
				WhereNull("archived_at").
				WhereIn("user_id", allUIDs).
				OrderBy("id").
				LockForUpdate().
				Get(ctx)
			if err != nil {
				return err
			}
			for _, m := range memberships {
				membershipsByUID[m.UserID] = m
				targetMembershipIDs = append(targetMembershipIDs, m.ID)
			}
		}
		for _, uid := range allUIDs {
			if _, ok := membershipsByUID[uid]; ok {
				continue
			}
			field := "member_user_ids"
			if _, officer := officerSet[uid]; officer {
				field = "officer_user_ids"
			}
			var invalid validation.Errors
			invalid.Add(field, "Select an active member of this family.")
			return &web.InputError{Fields: invalid}
		}

		now := date.Now(ctx)
		clearPrimary := model.Query[models.FamilyMembership]().
			WhereEq("family_id", branch.FamilyID).
			WhereEq("primary_branch_id", branch.ID)
		delQ := model.Query[models.BranchMembership]().WhereEq("branch_id", branch.ID)
		if len(targetMembershipIDs) > 0 {
			clearPrimary = clearPrimary.WhereNotIn("id", targetMembershipIDs)
			delQ = delQ.WhereNotIn("family_membership_id", targetMembershipIDs)
		}
		if _, err := clearPrimary.Update(ctx, db.Values{"primary_branch_id": nil, "updated_at": now}); err != nil {
			return err
		}
		if _, err := delQ.Delete(ctx); err != nil {
			return err
		}
		if makePrimary && len(targetMembershipIDs) > 0 {
			if _, err := model.Query[models.BranchMembership]().
				WhereEq("family_id", branch.FamilyID).
				Where("branch_id", "!=", branch.ID).
				WhereEq("is_primary", true).
				WhereIn("family_membership_id", targetMembershipIDs).
				Update(ctx, db.Values{"is_primary": false, "updated_at": now}); err != nil {
				return err
			}
		}

		for uid, m := range membershipsByUID {
			_, isOfficer := officerSet[uid]
			isPrimary := makePrimary || m.PrimaryBranchID == nil || *m.PrimaryBranchID == branch.ID
			existing, err := model.Query[models.BranchMembership]().
				WhereEq("branch_id", branch.ID).
				WhereEq("family_membership_id", m.ID).
				First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				bm := models.BranchMembership{
					FamilyID:           branch.FamilyID,
					BranchID:           branch.ID,
					FamilyMembershipID: m.ID,
					IsPrimary:          isPrimary,
					IsBranchOfficer:    isOfficer,
				}
				if err := model.Create(ctx, &bm); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else if existing.IsBranchOfficer != isOfficer || existing.IsPrimary != isPrimary {
				if err := model.Update(ctx, &existing, db.Values{
					"is_branch_officer": isOfficer,
					"is_primary":        isPrimary,
					"updated_at":        now,
				}); err != nil {
					return err
				}
			}

			if m.PrimaryBranchID == nil || (makePrimary && *m.PrimaryBranchID != branch.ID) {
				if err := model.Update(ctx, &m, db.Values{
					"primary_branch_id": branch.ID,
					"updated_at":        now,
				}); err != nil {
					return err
				}
			}
		}

		return nil
	})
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
