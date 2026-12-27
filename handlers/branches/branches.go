package branches

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/familymw"
	"app/models"
)

type BranchForm struct {
	Name string  `json:"name"`
	Code *string `json:"code"`
}

func (f *BranchForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Code, rule.Max(32)),
	)
}

type SyncMembersForm struct {
	MemberUserIDs  []int64 `json:"member_user_ids"`
	OfficerUserIDs []int64 `json:"officer_user_ids"`
	MakePrimary    *bool   `json:"make_primary"`
}

func (f *SyncMembersForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MemberUserIDs, rule.Max(500)),
		rule.Field(&f.OfficerUserIDs, rule.Max(500)),
	)
}

type branchItem struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Slug           string  `json:"slug"`
	Code           *string `json:"code"`
	IsHeadOffice   bool    `json:"is_head_office"`
	ArchivedAt     *string `json:"archived_at"`
	MembersCount   int     `json:"members_count"`
	MemberUserIDs  []int64 `json:"member_user_ids"`
	OfficerUserIDs []int64 `json:"officer_user_ids"`
}

type memberItem struct {
	MembershipID      int64   `json:"membership_id"`
	UserID            int64   `json:"user_id"`
	Name              string  `json:"name"`
	Email             string  `json:"email"`
	PrimaryBranchID   *int64  `json:"primary_branch_id"`
	PrimaryBranchName *string `json:"primary_branch_name"`
}

// Index lists organization branches and member assignments.
func Index(r *web.Request) *web.Response {
	user, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}
	_ = user

	branches, err := model.Query[models.FamilyBranch]().
		WhereEq("family_id", family.ID).
		OrderByDesc("is_head_office").
		OrderByRaw("CASE WHEN archived_at IS NULL THEN 0 ELSE 1 END").
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	memberByID := make(map[int64]models.FamilyMembership, len(memberships))
	primaryCounts := make(map[int64]int, len(branches))
	for _, m := range memberships {
		memberByID[m.ID] = m
		if m.PrimaryBranchID != nil {
			primaryCounts[*m.PrimaryBranchID]++
		}
	}

	branchByID := make(map[int64]models.FamilyBranch, len(branches))
	for _, b := range branches {
		branchByID[b.ID] = b
	}

	links, err := model.Query[models.BranchMembership]().
		WhereEq("family_id", family.ID).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	memberUIDs := make(map[int64][]int64, len(branches))
	officerUIDs := make(map[int64][]int64, len(branches))
	for _, link := range links {
		m, ok := memberByID[link.FamilyMembershipID]
		if !ok {
			continue
		}
		memberUIDs[link.BranchID] = append(memberUIDs[link.BranchID], m.UserID)
		if link.IsBranchOfficer {
			officerUIDs[link.BranchID] = append(officerUIDs[link.BranchID], m.UserID)
		}
	}

	branchItems := make([]branchItem, 0, len(branches))
	for _, b := range branches {
		var archivedAt *string
		if b.ArchivedAt != nil {
			s := b.ArchivedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
			archivedAt = &s
		}
		mIDs := memberUIDs[b.ID]
		if mIDs == nil {
			mIDs = []int64{}
		}
		oIDs := officerUIDs[b.ID]
		if oIDs == nil {
			oIDs = []int64{}
		}
		branchItems = append(branchItems, branchItem{
			ID:             b.ID,
			Name:           b.Name,
			Slug:           b.Slug,
			Code:           b.Code,
			IsHeadOffice:   b.IsHeadOffice,
			ArchivedAt:     archivedAt,
			MembersCount:   primaryCounts[b.ID],
			MemberUserIDs:  mIDs,
			OfficerUserIDs: oIDs,
		})
	}

	slices.SortFunc(memberships, func(a, b models.FamilyMembership) int {
		an := ""
		bn := ""
		if a.User != nil {
			an = strings.ToLower(a.User.Name)
		}
		if b.User != nil {
			bn = strings.ToLower(b.User.Name)
		}
		return strings.Compare(an, bn)
	})

	memberItems := make([]memberItem, 0, len(memberships))
	for _, m := range memberships {
		email := ""
		if m.User != nil {
			email = m.User.Email
		}
		var primaryName *string
		if m.PrimaryBranchID != nil {
			if b, ok := branchByID[*m.PrimaryBranchID]; ok {
				n := b.Name
				primaryName = &n
			}
		}
		memberItems = append(memberItems, memberItem{
			MembershipID:      m.ID,
			UserID:            m.UserID,
			Name:              m.DisplayName(),
			Email:             email,
			PrimaryBranchID:   m.PrimaryBranchID,
			PrimaryBranchName: primaryName,
		})
	}

	return inertia.Render("Branches/Index", inertia.Props{
		"branches_enabled": family.BranchesEnabled,
		"branches_list":    branchItems,
		"members":          memberItems,
	})
}

// Enable turns on multi-branch mode and creates/assigns Head Office.
func Enable(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	headOffice, err := enableFamilyBranches(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Multi-branch mode enabled. %s is now Head Office.", headOffice.Name))
}

// Store creates a new branch (auto-enabling multi-branch mode if needed).
func Store(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[BranchForm]()
	if err != nil {
		return web.Fail(err)
	}

	if !family.BranchesEnabled {
		if _, err := enableFamilyBranches(r, family); err != nil {
			return web.Fail(err)
		}
		family.BranchesEnabled = true
	}

	name := strings.TrimSpace(form.Name)
	code := normalizeCode(form.Code)

	exists, err := model.Query[models.FamilyBranch]().
		WhereEq("family_id", family.ID).
		WhereEq("name", name).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A branch with this name already exists.")
	}

	baseSlug := slugify(name)
	if baseSlug == "" {
		return web.Invalid("name", "Branch name must contain letters or numbers.")
	}

	slug := baseSlug
	for suffix := 2; ; suffix++ {
		taken, err := model.Query[models.FamilyBranch]().
			WhereEq("family_id", family.ID).
			WhereEq("slug", slug).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !taken {
			break
		}
		slug = fmt.Sprintf("%s-%d", baseSlug, suffix)
	}

	branch := models.FamilyBranch{
		FamilyID:     family.ID,
		Name:         name,
		Slug:         slug,
		Code:         code,
		IsHeadOffice: false,
	}
	if err := model.Create(r, &branch); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Branch %s created.", name))
}

// Update updates a branch name and optional code.
func Update(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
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

	form, err := r.Validate[BranchForm]()
	if err != nil {
		return web.Fail(err)
	}

	name := strings.TrimSpace(form.Name)
	code := normalizeCode(form.Code)

	exists, err := model.Query[models.FamilyBranch]().
		WhereEq("family_id", family.ID).
		WhereEq("name", name).
		Where("id", "!=", branch.ID).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A branch with this name already exists.")
	}

	if err := model.Update(r, &branch, db.Values{
		"name":       name,
		"code":       code,
		"updated_at": date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Branch %s updated.", name))
}

// Archive archives a non-head-office branch.
func Archive(r *web.Request) *web.Response {
	user, family, resp := authorizeManage(r)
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
	if branch.IsHeadOffice {
		return web.Invalid("branch", "The Head Office branch cannot be archived.")
	}
	if branch.IsArchived() {
		return web.Back().With("success", fmt.Sprintf("Branch %s is already archived.", branch.Name))
	}

	now := date.Now(r)
	uid := user.ID
	if err := model.Update(r, &branch, db.Values{
		"archived_at": now,
		"archived_by": uid,
		"updated_at":  now,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Branch %s archived.", branch.Name))
}

// SyncMembers assigns members and branch officers to an active branch.
func SyncMembers(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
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

	form, err := r.Validate[SyncMembersForm]()
	if err != nil {
		return web.Fail(err)
	}

	makePrimary := true
	if form.MakePrimary != nil {
		makePrimary = *form.MakePrimary
	}

	if err := assignBranchMembers(r, &branch, uniquePositiveIDs(form.MemberUserIDs), uniquePositiveIDs(form.OfficerUserIDs), makePrimary); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Members updated for %s.", branch.Name))
}

func enableFamilyBranches(ctx context.Context, family *models.Family) (models.FamilyBranch, error) {
	var headOffice models.FamilyBranch
	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}

		existing, err := model.Query[models.FamilyBranch]().
			WhereEq("family_id", locked.ID).
			WhereEq("is_head_office", true).
			First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			code := "HQ"
			existing = models.FamilyBranch{
				FamilyID:     locked.ID,
				Name:         "Head Office",
				Slug:         "head-office",
				Code:         &code,
				IsHeadOffice: true,
			}
			if err := model.Create(ctx, &existing); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		now := date.Now(ctx)
		if !locked.BranchesEnabled {
			if err := model.Update(ctx, &locked, db.Values{
				"branches_enabled": true,
				"updated_at":       now,
			}); err != nil {
				return err
			}
		}

		if _, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", locked.ID).
			WhereNull("primary_branch_id").
			Update(ctx, db.Values{
				"primary_branch_id": existing.ID,
				"updated_at":        now,
			}); err != nil {
			return err
		}

		memberships, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", locked.ID).
			WhereNull("archived_at").
			Get(ctx)
		if err != nil {
			return err
		}
		for _, m := range memberships {
			exists, err := model.Query[models.BranchMembership]().
				WhereEq("branch_id", existing.ID).
				WhereEq("family_membership_id", m.ID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !exists {
				bm := models.BranchMembership{
					FamilyID:           locked.ID,
					BranchID:           existing.ID,
					FamilyMembershipID: m.ID,
					IsBranchOfficer:    m.Role == enums.RoleAdmin || m.Role == enums.RoleFinancialSecretary,
				}
				if err := model.Create(ctx, &bm); err != nil {
					return err
				}
			}
		}

		branchTables := []string{
			"contributions",
			"payment_batches",
			"expenses",
			"fund_adjustments",
			"campaigns",
			"reconciliation_periods",
			"report_schedules",
			"report_artifacts",
		}
		for _, table := range branchTables {
			if _, err := db.Table(table).
				WhereEq("family_id", locked.ID).
				WhereNull("branch_id").
				Update(ctx, db.Values{"branch_id": existing.ID}); err != nil {
				return err
			}
		}
		if _, err := db.Table("report_deliveries").
			WhereNull("branch_id").
			WhereRaw("report_schedule_id IN (SELECT id FROM report_schedules WHERE family_id = ?)", locked.ID).
			Update(ctx, db.Values{"branch_id": existing.ID}); err != nil {
			return err
		}

		headOffice = existing
		return nil
	})
	return headOffice, err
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
				Get(ctx)
			if err != nil {
				return err
			}
			for _, m := range memberships {
				membershipsByUID[m.UserID] = m
				targetMembershipIDs = append(targetMembershipIDs, m.ID)
			}
		}

		delQ := model.Query[models.BranchMembership]().WhereEq("branch_id", branch.ID)
		if len(targetMembershipIDs) > 0 {
			delQ = delQ.WhereNotIn("family_membership_id", targetMembershipIDs)
		}
		if _, err := delQ.Delete(ctx); err != nil {
			return err
		}

		now := date.Now(ctx)
		for uid, m := range membershipsByUID {
			_, isOfficer := officerSet[uid]
			existing, err := model.Query[models.BranchMembership]().
				WhereEq("branch_id", branch.ID).
				WhereEq("family_membership_id", m.ID).
				First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				bm := models.BranchMembership{
					FamilyID:           branch.FamilyID,
					BranchID:           branch.ID,
					FamilyMembershipID: m.ID,
					IsBranchOfficer:    isOfficer,
				}
				if err := model.Create(ctx, &bm); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else if existing.IsBranchOfficer != isOfficer {
				if err := model.Update(ctx, &existing, db.Values{
					"is_branch_officer": isOfficer,
					"updated_at":        now,
				}); err != nil {
					return err
				}
			}

			if makePrimary && (m.PrimaryBranchID == nil || *m.PrimaryBranchID != branch.ID) {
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

func authorizeManage(r *web.Request) (*models.User, *models.Family, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	family := currentFamily(r, user)
	if family == nil {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	if !user.HasFamilyPermission(enums.FamilyPermissionBranchesManage, family) {
		m, err := model.Query[models.FamilyMembership]().
			WhereEq("user_id", user.ID).
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			With("family_role").
			First(r)
		if err != nil {
			return nil, nil, web.Abort(http.StatusForbidden)
		}
		allowed := false
		if m.FamilyRole != nil {
			allowed = m.FamilyRole.HasPermission(enums.FamilyPermissionBranchesManage)
		} else {
			allowed = m.Role == enums.RoleAdmin
		}
		if !allowed {
			return nil, nil, web.Abort(http.StatusForbidden)
		}
	}
	return user, family, nil
}

func currentFamily(r *web.Request, _ *models.User) *models.Family {
	family, err := familymw.RequireFamily(r)
	if err != nil {
		return nil
	}
	return family
}

func normalizeCode(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.ToUpper(strings.TrimSpace(*raw))
	if trimmed == "" {
		return nil
	}
	return &trimmed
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

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	return strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-"), "-")
}
