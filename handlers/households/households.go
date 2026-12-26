package households

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/familymw"
	"app/models"
	"app/policies"
)

type HouseholdForm struct {
	Name                     string `json:"name"`
	PrimaryPayerMembershipID *int64 `json:"primary_payer_membership_id"`
}

func (f *HouseholdForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
	)
}

type SyncMembersForm struct {
	MembershipIDs []int64 `json:"membership_ids"`
}

func (f *SyncMembersForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MembershipIDs, rule.Max(200)),
	)
}

type householdMemberItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type householdItem struct {
	ID                       int64                 `json:"id"`
	Name                     string                `json:"name"`
	PrimaryPayerMembershipID *int64                `json:"primary_payer_membership_id"`
	PrimaryPayerName         *string               `json:"primary_payer_name"`
	Members                  []householdMemberItem `json:"members"`
}

type membershipOption struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	HouseholdID   *int64  `json:"household_id"`
	HouseholdName *string `json:"household_name"`
}

// Index lists active households and assignable memberships for the family.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewAnyHousehold()); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	households, err := model.Query[models.Household]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	links, err := model.Query[models.HouseholdMembership]().
		WhereEq("family_id", family.ID).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	memberByID := make(map[int64]models.FamilyMembership, len(memberships))
	for _, m := range memberships {
		memberByID[m.ID] = m
	}

	householdByID := make(map[int64]models.Household, len(households))
	for _, h := range households {
		householdByID[h.ID] = h
	}

	membersByHousehold := make(map[int64][]householdMemberItem, len(households))
	householdByMember := make(map[int64]int64, len(links))
	for _, link := range links {
		householdByMember[link.FamilyMembershipID] = link.HouseholdID
		if m, ok := memberByID[link.FamilyMembershipID]; ok {
			membersByHousehold[link.HouseholdID] = append(membersByHousehold[link.HouseholdID], householdMemberItem{
				ID:   m.ID,
				Name: m.DisplayName(),
			})
		}
	}

	items := make([]householdItem, 0, len(households))
	for _, h := range households {
		var primaryName *string
		if h.PrimaryPayerMembershipID != nil {
			if m, ok := memberByID[*h.PrimaryPayerMembershipID]; ok {
				n := m.DisplayName()
				primaryName = &n
			}
		}
		hMembers := membersByHousehold[h.ID]
		if hMembers == nil {
			hMembers = []householdMemberItem{}
		}
		items = append(items, householdItem{
			ID:                       h.ID,
			Name:                     h.Name,
			PrimaryPayerMembershipID: h.PrimaryPayerMembershipID,
			PrimaryPayerName:         primaryName,
			Members:                  hMembers,
		})
	}

	options := make([]membershipOption, 0, len(memberships))
	for _, m := range memberships {
		var hid *int64
		var hname *string
		if id, ok := householdByMember[m.ID]; ok {
			hidCopy := id
			hid = &hidCopy
			if h, ok := householdByID[id]; ok {
				n := h.Name
				hname = &n
			}
		}
		options = append(options, membershipOption{
			ID:            m.ID,
			Name:          m.DisplayName(),
			HouseholdID:   hid,
			HouseholdName: hname,
		})
	}

	return inertia.Render("Households/Index", inertia.Props{
		"households":  items,
		"memberships": options,
		"can_manage":  can(r, user, policies.CreateHousehold()),
	})
}

// Store creates a new household in the active family.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.CreateHousehold()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[HouseholdForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}
	name := strings.TrimSpace(form.Name)

	var fieldErrField, fieldErrMsg string
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}

		exists, err := model.Query[models.Household]().
			WhereEq("family_id", family.ID).
			WhereEq("name", name).
			Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			fieldErrField, fieldErrMsg = "name", "A household with this name already exists."
			return errValidation
		}

		if form.PrimaryPayerMembershipID != nil {
			if msg, err := validateMembershipAvailable(ctx, family.ID, *form.PrimaryPayerMembershipID, nil); err != nil {
				return err
			} else if msg != "" {
				fieldErrField, fieldErrMsg = "primary_payer_membership_id", msg
				return errValidation
			}
		}

		uid := user.ID
		h := models.Household{
			FamilyID:                 family.ID,
			Name:                     name,
			PrimaryPayerMembershipID: form.PrimaryPayerMembershipID,
			CreatedBy:                &uid,
		}
		if err := model.Create(ctx, &h); err != nil {
			return err
		}

		if form.PrimaryPayerMembershipID != nil {
			link := models.HouseholdMembership{
				FamilyID:           family.ID,
				HouseholdID:        h.ID,
				FamilyMembershipID: *form.PrimaryPayerMembershipID,
			}
			if err := model.Create(ctx, &link); err != nil {
				return err
			}
		}

		fid := family.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "household.created",
			AuditableType: "household",
			AuditableID:   h.ID,
			After: map[string]any{
				"name":                        h.Name,
				"primary_payer_membership_id": form.PrimaryPayerMembershipID,
			},
		})
		return err
	})
	if errors.Is(err, errValidation) {
		return web.Invalid(fieldErrField, fieldErrMsg)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Household created.")
}

// Update updates a household's name and primary payer.
func Update(r *web.Request) *web.Response {
	h, err := model.FromRoute[models.Household](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateHousehold(&h)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[HouseholdForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}
	name := strings.TrimSpace(form.Name)

	var fieldErrField, fieldErrMsg string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Household]().WhereEq("id", h.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		exists, err := model.Query[models.Household]().
			WhereEq("family_id", family.ID).
			WhereEq("name", name).
			Where("id", "!=", locked.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			fieldErrField, fieldErrMsg = "name", "A household with this name already exists."
			return errValidation
		}

		if form.PrimaryPayerMembershipID != nil {
			allowID := locked.ID
			if msg, err := validateMembershipAvailable(ctx, family.ID, *form.PrimaryPayerMembershipID, &allowID); err != nil {
				return err
			} else if msg != "" {
				fieldErrField, fieldErrMsg = "primary_payer_membership_id", msg
				return errValidation
			}

			existing, err := model.Query[models.HouseholdMembership]().
				WhereEq("family_id", family.ID).
				WhereEq("family_membership_id", *form.PrimaryPayerMembershipID).
				First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				link := models.HouseholdMembership{
					FamilyID:           family.ID,
					HouseholdID:        locked.ID,
					FamilyMembershipID: *form.PrimaryPayerMembershipID,
				}
				if err := model.Create(ctx, &link); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else {
				_ = existing
			}
		}

		before := map[string]any{
			"name":                        locked.Name,
			"primary_payer_membership_id": locked.PrimaryPayerMembershipID,
		}
		if err := model.Update(ctx, &locked, db.Values{
			"name":                        name,
			"primary_payer_membership_id": form.PrimaryPayerMembershipID,
			"updated_at":                  date.Now(ctx),
		}); err != nil {
			return err
		}

		fid := family.ID
		uid := user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "household.updated",
			AuditableType: "household",
			AuditableID:   locked.ID,
			Before:        before,
			After: map[string]any{
				"name":                        name,
				"primary_payer_membership_id": form.PrimaryPayerMembershipID,
			},
		})
		return err
	})
	if errors.Is(err, errValidation) {
		return web.Invalid(fieldErrField, fieldErrMsg)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Household updated.")
}

// SyncMembers replaces the member links for a household.
func SyncMembers(r *web.Request) *web.Response {
	h, err := model.FromRoute[models.Household](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateHousehold(&h)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[SyncMembersForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	memberIDs := uniquePositiveIDs(form.MembershipIDs)
	var fieldErrMsg string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Household]().WhereEq("id", h.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		allowID := locked.ID
		for _, mid := range memberIDs {
			if msg, err := validateMembershipAvailable(ctx, family.ID, mid, &allowID); err != nil {
				return err
			} else if msg != "" {
				fieldErrMsg = msg
				return errValidation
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
	if errors.Is(err, errValidation) {
		return web.Invalid("membership_ids", fieldErrMsg)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Household members updated.")
}

// Archive soft-archives a household and detaches all its members.
func Archive(r *web.Request) *web.Response {
	h, err := model.FromRoute[models.Household](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ArchiveHousehold(&h)); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	family := currentFamily(r, user)
	if family == nil {
		return web.Abort(http.StatusForbidden)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Household]().WhereEq("id", h.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if _, err := model.Query[models.HouseholdMembership]().WhereEq("household_id", locked.ID).Delete(ctx); err != nil {
			return err
		}
		now := date.Now(ctx)
		if err := model.Update(ctx, &locked, db.Values{
			"archived_at":                 now,
			"primary_payer_membership_id": nil,
			"updated_at":                  now,
		}); err != nil {
			return err
		}
		fid := family.ID
		uid := user.ID
		_, err = audit.Record(ctx, audit.Entry{
			FamilyID:      &fid,
			ActorID:       &uid,
			Action:        "household.archived",
			AuditableType: "household",
			AuditableID:   locked.ID,
		})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", "Household archived.")
}

var errValidation = errors.New("validation failed")

func validateMembershipAvailable(ctx context.Context, familyID, membershipID int64, allowHouseholdID *int64) (string, error) {
	m, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", familyID).
		WhereNull("archived_at").
		WhereEq("id", membershipID).
		With("user").
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "The selected member does not belong to this family.", nil
	}
	if err != nil {
		return "", err
	}

	existing, err := model.Query[models.HouseholdMembership]().
		WhereEq("family_id", familyID).
		WhereEq("family_membership_id", membershipID).
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if allowHouseholdID == nil || existing.HouseholdID != *allowHouseholdID {
		return m.DisplayName() + " already belongs to another household.", nil
	}
	return "", nil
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

func currentFamily(r *web.Request, user *models.User) *models.Family {
	if f := familymw.CurrentFamily(r); f != nil {
		return f
	}
	if user == nil {
		return nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily
	}
	return user.Family
}

func can(r *web.Request, user *models.User, ability auth.Ability[models.User]) bool {
	ok, err := auth.Allows(r, user, ability)
	return err == nil && ok
}
