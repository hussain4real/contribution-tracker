package roles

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
	"app/finance"
	"app/models"
)

var (
	errRoleNotFound          = errors.New("role not found")
	errMembershipNotFound    = errors.New("membership not found")
	errOwnerCreatorProtected = errors.New("family owner cannot be demoted")
	errLastOwnerProtected    = errors.New("last active owner cannot be demoted")
)

type RoleForm struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	AllBranches bool     `json:"all_branches"`
}

func (f *RoleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Permissions, rule.Max(100)),
	)
}

type AssignMemberForm struct {
	FamilyRoleID int64 `json:"family_role_id"`
}

func (f *AssignMemberForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FamilyRoleID, rule.Required, rule.Min(1)),
	)
}

type roleItem struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Slug         string   `json:"slug"`
	IsSystem     bool     `json:"is_system"`
	SystemKey    *string  `json:"system_key"`
	AllBranches  *bool    `json:"all_branches"`
	Permissions  []string `json:"permissions"`
	MembersCount int      `json:"members_count"`
}

type permissionOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type permissionGroup struct {
	Group       string             `json:"group"`
	Permissions []permissionOption `json:"permissions"`
}

type memberItem struct {
	MembershipID int64  `json:"membership_id"`
	UserID       int64  `json:"user_id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	FamilyRoleID *int64 `json:"family_role_id"`
	RoleName     string `json:"role_name"`
}

// Index lists built-in and custom roles, permission groups, and family members.
func Index(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	builtIn, err := finance.EnsureBuiltInRoles(r, family)
	if err != nil {
		return web.Fail(err)
	}
	if err := migrateLegacyRoles(r, family, builtIn); err != nil {
		return web.Fail(err)
	}

	roles, err := model.Query[models.FamilyRole]().
		WhereEq("family_id", family.ID).
		OrderByDesc("is_system").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		With("user").
		With("family_role").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	counts := make(map[int64]int, len(roles))
	for _, m := range memberships {
		if m.FamilyRoleID != nil {
			counts[*m.FamilyRoleID]++
		}
	}

	roleItems := make([]roleItem, 0, len(roles))
	for _, role := range roles {
		perms := role.Permissions.V
		if perms == nil {
			perms = []string{}
		}
		roleItems = append(roleItems, roleItem{
			ID:           role.ID,
			Name:         role.Name,
			Slug:         role.Slug,
			IsSystem:     role.IsSystem,
			SystemKey:    role.SystemKey,
			AllBranches:  role.AllBranches,
			Permissions:  perms,
			MembersCount: counts[role.ID],
		})
	}

	groupMap := make(map[string][]permissionOption)
	var groupOrder []string
	for _, p := range enums.AllFamilyPermissions() {
		g := p.Group()
		if _, exists := groupMap[g]; !exists {
			groupOrder = append(groupOrder, g)
		}
		groupMap[g] = append(groupMap[g], permissionOption{
			Value: string(p),
			Label: p.Label(),
		})
	}
	groups := make([]permissionGroup, 0, len(groupOrder))
	for _, g := range groupOrder {
		groups = append(groups, permissionGroup{
			Group:       g,
			Permissions: groupMap[g],
		})
	}

	slices.SortFunc(memberships, func(a, b models.FamilyMembership) int {
		an, bn := "", ""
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
		roleName := m.Role.Label()
		if m.FamilyRole != nil {
			roleName = m.FamilyRole.Name
		}
		memberItems = append(memberItems, memberItem{
			MembershipID: m.ID,
			UserID:       m.UserID,
			Name:         m.DisplayName(),
			Email:        email,
			FamilyRoleID: m.FamilyRoleID,
			RoleName:     roleName,
		})
	}

	return inertia.Render("Roles/Index", inertia.Props{
		"roles":             roleItems,
		"permission_groups": groups,
		"members":           memberItems,
	})
}

// Store creates a custom family role.
func Store(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	form, err := r.Validate[RoleForm]()
	if err != nil {
		return web.Fail(err)
	}

	name := strings.TrimSpace(form.Name)
	slug := slugify(name)
	if slug == "" {
		return web.Invalid("name", "Role name must contain letters or numbers.")
	}

	perms, err := sanitizePermissions(form.Permissions)
	if err != nil {
		return web.Invalid("permissions", err.Error())
	}

	exists, err := model.Query[models.FamilyRole]().
		WhereEq("family_id", family.ID).
		WhereRaw("LOWER(slug) = ?", slug).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A role with this name already exists.")
	}

	allBranches := form.AllBranches
	role := models.FamilyRole{
		FamilyID:    family.ID,
		Name:        name,
		Slug:        slug,
		IsSystem:    false,
		AllBranches: &allBranches,
		Permissions: db.JSON[[]string]{V: perms},
	}
	if err := model.Create(r, &role); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Custom role %s created.", role.Name))
}

// Update modifies a custom family role.
func Update(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	role, err := model.FromRoute[models.FamilyRole](r, "family_role")
	if err != nil {
		return web.Fail(err)
	}
	if role.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}
	if role.IsSystem {
		return web.Invalid("name", "Built-in roles cannot be modified.")
	}

	form, err := r.Validate[RoleForm]()
	if err != nil {
		return web.Fail(err)
	}

	name := strings.TrimSpace(form.Name)
	slug := slugify(name)
	if slug == "" {
		return web.Invalid("name", "Role name must contain letters or numbers.")
	}

	perms, err := sanitizePermissions(form.Permissions)
	if err != nil {
		return web.Invalid("permissions", err.Error())
	}

	exists, err := model.Query[models.FamilyRole]().
		WhereEq("family_id", family.ID).
		WhereRaw("LOWER(slug) = ?", slug).
		Where("id", "!=", role.ID).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A role with this name already exists.")
	}

	allBranches := form.AllBranches
	if err := model.Update(r, &role, db.Values{
		"name":         name,
		"slug":         slug,
		"all_branches": allBranches,
		"permissions":  db.JSON[[]string]{V: perms},
		"updated_at":   date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Custom role %s updated.", name))
}

// Destroy deletes an unassigned custom role.
func Destroy(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	role, err := model.FromRoute[models.FamilyRole](r, "family_role")
	if err != nil {
		return web.Fail(err)
	}
	if role.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}
	if role.IsSystem {
		return web.Invalid("role", "Built-in roles cannot be deleted.")
	}

	inUse, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("family_role_id", role.ID).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if inUse {
		return web.Invalid("role", "Reassign members before deleting this custom role.")
	}

	name := role.Name
	if err := model.Delete(r, &role); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Custom role %s deleted.", name))
}

// AssignMember assigns a family role to an active membership.
func AssignMember(r *web.Request) *web.Response {
	_, family, resp := authorizeManage(r)
	if resp != nil {
		return resp
	}

	membership, err := model.FromRoute[models.FamilyMembership](r, "membership")
	if err != nil {
		return web.Fail(err)
	}
	if membership.FamilyID != family.ID {
		return web.Abort(http.StatusNotFound)
	}
	_ = model.Load(r, &membership, "user")

	form, err := r.Validate[AssignMemberForm]()
	if err != nil {
		return web.Fail(err)
	}

	var assignedRoleName string
	err = db.Transaction(r, func(ctx context.Context) error {
		lockedFamily, err := model.Query[models.Family]().
			WhereEq("id", family.ID).
			LockForUpdate().
			First(ctx)
		if err != nil {
			return err
		}

		builtIn, err := finance.EnsureBuiltInRoles(ctx, &lockedFamily)
		if err != nil {
			return err
		}
		if err := migrateLegacyRoles(ctx, &lockedFamily, builtIn); err != nil {
			return err
		}

		lockedMembership, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereEq("id", membership.ID).
			LockForUpdate().
			First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return errMembershipNotFound
		}
		if err != nil {
			return err
		}

		role, err := model.Query[models.FamilyRole]().
			WhereEq("family_id", family.ID).
			WhereEq("id", form.FamilyRoleID).
			First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return errRoleNotFound
		}
		if err != nil {
			return err
		}

		ownerRole := builtIn[models.FamilyRoleSystemOwner]
		if ownerRole != nil && role.ID != ownerRole.ID {
			if lockedFamily.CreatedBy != nil && *lockedFamily.CreatedBy == lockedMembership.UserID {
				return errOwnerCreatorProtected
			}
			if lockedMembership.FamilyRoleID != nil && *lockedMembership.FamilyRoleID == ownerRole.ID {
				otherOwnerExists, err := model.Query[models.FamilyMembership]().
					WhereEq("family_id", family.ID).
					WhereNull("archived_at").
					Where("id", "!=", lockedMembership.ID).
					WhereEq("family_role_id", ownerRole.ID).
					Exists(ctx)
				if err != nil {
					return err
				}
				if !otherOwnerExists {
					return errLastOwnerProtected
				}
			}
		}

		legacyRole := legacyRoleFor(role)
		if err := model.Update(ctx, &lockedMembership, db.Values{
			"family_role_id": role.ID,
			"role":           legacyRole,
			"updated_at":     date.Now(ctx),
		}); err != nil {
			return err
		}

		memberUser, err := model.Query[models.User]().WhereEq("id", lockedMembership.UserID).First(ctx)
		if err == nil {
			if curFamID, ok := memberUser.CurrentFamilyIDOrDefault(); ok && curFamID == family.ID {
				if err := model.Update(ctx, &memberUser, db.Values{
					"role":       legacyRole,
					"updated_at": date.Now(ctx),
				}); err != nil {
					return err
				}
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		assignedRoleName = role.Name
		return nil
	})
	if errors.Is(err, errMembershipNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, errRoleNotFound) {
		return web.Invalid("family_role_id", "The selected role does not belong to this family.")
	}
	if errors.Is(err, errOwnerCreatorProtected) {
		return web.Invalid("family_role_id", "The family owner cannot be removed from the Owner role.")
	}
	if errors.Is(err, errLastOwnerProtected) {
		return web.Invalid("family_role_id", "At least one active member must retain the Owner role.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Assigned %s to %s.", assignedRoleName, membership.DisplayName()))
}

func migrateLegacyRoles(ctx context.Context, family *models.Family, builtIn map[string]*models.FamilyRole) error {
	unassigned, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("family_role_id").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	for _, m := range unassigned {
		var key string
		switch m.Role {
		case enums.RoleAdmin:
			if family.CreatedBy != nil && *family.CreatedBy == m.UserID {
				key = models.FamilyRoleSystemOwner
			} else {
				key = models.FamilyRoleSystemAdmin
			}
		case enums.RoleFinancialSecretary:
			key = models.FamilyRoleSystemFinancialSecretary
		default:
			key = models.FamilyRoleSystemMember
		}
		target := builtIn[key]
		if target == nil {
			continue
		}
		if err := model.Update(ctx, &m, db.Values{
			"family_role_id": target.ID,
			"updated_at":     now,
		}); err != nil {
			return err
		}
	}

	if ownerRole := builtIn[models.FamilyRoleSystemOwner]; ownerRole != nil {
		hasOwner, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			WhereEq("family_role_id", ownerRole.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !hasOwner {
			fallbackAdmin, err := model.Query[models.FamilyMembership]().
				WhereEq("family_id", family.ID).
				WhereNull("archived_at").
				WhereEq("role", enums.RoleAdmin).
				OrderBy("id").
				First(ctx)
			if err == nil {
				if err := model.Update(ctx, &fallbackAdmin, db.Values{
					"family_role_id": ownerRole.ID,
					"updated_at":     now,
				}); err != nil {
					return err
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
	}
	return nil
}

func legacyRoleFor(role models.FamilyRole) enums.Role {
	if role.SystemKey != nil {
		switch *role.SystemKey {
		case models.FamilyRoleSystemOwner, models.FamilyRoleSystemAdmin:
			return enums.RoleAdmin
		case models.FamilyRoleSystemFinancialSecretary:
			return enums.RoleFinancialSecretary
		case models.FamilyRoleSystemMember:
			return enums.RoleMember
		}
	}
	if role.HasPermission(enums.FamilyPermissionRolesManage) ||
		role.HasPermission(enums.FamilyPermissionBranchesManage) ||
		role.HasPermission(enums.FamilyPermissionMembersManage) {
		return enums.RoleAdmin
	}
	if role.HasPermission(enums.FamilyPermissionPaymentsRecord) || role.HasPermission(enums.FamilyPermissionReportsView) {
		return enums.RoleFinancialSecretary
	}
	return enums.RoleMember
}

func sanitizePermissions(raw []string) ([]string, error) {
	valid := make(map[string]struct{})
	for _, p := range enums.AllFamilyPermissionValues() {
		valid[p] = struct{}{}
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		p := strings.TrimSpace(item)
		if _, ok := valid[p]; !ok {
			return nil, fmt.Errorf("invalid permission: %s", p)
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out, nil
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
		allowed = m.FamilyRole.HasPermission(enums.FamilyPermissionRolesManage)
	} else {
		allowed = m.Role == enums.RoleAdmin
	}
	if !allowed {
		return nil, nil, web.Abort(http.StatusForbidden)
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

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	return strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-"), "-")
}
