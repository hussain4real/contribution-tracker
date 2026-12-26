package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audit"
	"app/enums"
	"app/familymw"
	"app/finance"
	"app/models"
	"app/plans"
)

type IndexQuery struct {
	BranchID *int64 `json:"branch_id"`
}

type StoreMemberInput struct {
	Name                 string  `json:"name"`
	Email                string  `json:"email" transform:"lowercase"`
	Password             string  `json:"password"`
	PasswordConfirmation string  `json:"password_confirmation"`
	FamilyCategoryID     *int64  `json:"family_category_id"`
	Category             *string `json:"category"`
	Role                 string  `json:"role"`
	BranchID             *int64  `json:"branch_id"`
}

func (f *StoreMemberInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), rule.Confirmed),
		rule.Field(&f.Role, rule.Required, rule.In(
			string(enums.RoleAdmin),
			string(enums.RoleFinancialSecretary),
			string(enums.RoleMember),
		)),
	)
}

type UpdateMemberInput struct {
	DisplayName          *string `json:"display_name"`
	Name                 *string `json:"name"`
	FamilyCategoryID     *int64  `json:"family_category_id"`
	Category             *string `json:"category"`
	Role                 string  `json:"role"`
	EffectiveImmediately bool    `json:"effective_immediately"`
}

func (f *UpdateMemberInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Role, rule.Required, rule.In(
			string(enums.RoleAdmin),
			string(enums.RoleFinancialSecretary),
			string(enums.RoleMember),
		)),
	)
}

type DestroyMemberInput struct {
	Reason *string `json:"reason"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	q, _ := r.Query[IndexQuery]()
	branchIDs, err := finance.ResolveReadBranchIDs(r, user, family, q.BranchID, false)
	if err != nil {
		return web.Fail(err)
	}

	active, err := loadMemberships(r, family, false, branchIDs)
	if err != nil {
		return web.Fail(err)
	}
	archived, err := loadMemberships(r, family, true, branchIDs)
	if err != nil {
		return web.Fail(err)
	}

	membersList := make([]map[string]any, 0, len(active))
	for _, m := range active {
		membersList = append(membersList, memberIndexPayload(m, false))
	}
	archivedList := make([]map[string]any, 0, len(archived))
	for _, m := range archived {
		archivedList = append(archivedList, memberIndexPayload(m, true))
	}

	return inertia.Render("Members/Index", inertia.Props{
		"members":          membersList,
		"archivedMembers":  archivedList,
		"canAddMembers":    canAddMembers(user, family),
		"canManageMembers": canManageMembers(user, family),
	})
}

func Create(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil || !canAddMembers(user, family) {
		return web.Abort(http.StatusForbidden)
	}

	categories, err := categoryOptions(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Members/Create", inertia.Props{
		"categories": categories,
		"roles":      roleOptions(user, family),
	})
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil || !canAddMembers(user, family) {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[StoreMemberInput]()
	if err != nil {
		return web.Fail(err)
	}

	role := enums.Role(form.Role)
	if !user.HasFamilyPermission(enums.FamilyPermissionRolesManage, family) && role != enums.RoleMember {
		return web.Invalid("role", "Only family admins can assign admin or financial secretary roles.")
	}

	category, err := resolveFamilyCategory(r, family, form.FamilyCategoryID, form.Category)
	if err != nil {
		return web.Invalid("family_category_id", "Please select a valid member category.")
	}

	branchID, err := finance.ResolveWriteBranchID(r, user, family, form.BranchID, nil)
	if err != nil {
		return web.Fail(err)
	}

	pwHash, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	var limitErr *string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if msg, err := plans.MemberLimitError(ctx, &locked); err != nil {
			return err
		} else if msg != nil {
			limitErr = msg
			return errors.New(*msg)
		}

		now := date.Now(ctx).UTC()
		catID := category.ID
		famID := family.ID
		var legacyCat *enums.MemberCategory
		if enums.MemberCategory(category.Slug).Valid() {
			c := enums.MemberCategory(category.Slug)
			legacyCat = &c
		}
		member := models.User{
			Name:                 form.Name,
			Email:                form.Email,
			Password:             pwHash,
			MustChangePasswordAt: &now,
			Category:             legacyCat,
			Role:                 role,
			FamilyID:             &famID,
			CurrentFamilyID:      &famID,
			FamilyCategoryID:     &catID,
		}
		if err := model.Create(ctx, &member); err != nil {
			return err
		}

		displayName := form.Name
		membership := models.FamilyMembership{
			FamilyID:         famID,
			UserID:           member.ID,
			DisplayNameValue: &displayName,
			Role:             role,
			Category:         legacyCat,
			FamilyCategoryID: &catID,
			PrimaryBranchID:  branchID,
		}
		if err := model.Create(ctx, &membership); err != nil {
			return err
		}
		if _, err := audit.RecordMembershipCreated(ctx, &membership); err != nil {
			return err
		}

		if branchID != nil {
			_, _, err := model.FirstOrCreate[models.BranchMembership](ctx,
				db.Values{
					"branch_id":            *branchID,
					"family_membership_id": membership.ID,
				},
				db.Values{
					"family_id":         famID,
					"is_primary":        true,
					"is_branch_officer": role.CanRecordPayments(),
				},
			)
			if err != nil {
				return err
			}
		}

		_, err = finance.AssignFamilyCategory(ctx, &membership, &category, user, true)
		return err
	})
	if limitErr != nil {
		return web.Invalid("member", *limitErr)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/f/%s/members", family.Slug)).With("success", "Member created successfully.")
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil {
		return web.Abort(http.StatusForbidden)
	}

	member, err := model.FromRoute[models.User](r, "member")
	if err != nil {
		return web.Fail(err)
	}

	membership, err := membershipForMember(r, family.ID, member.ID, true)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	if user.ID != member.ID {
		if err := finance.EnsureBranchAccessible(r, user, family, membership.PrimaryBranchID, false); err != nil {
			return web.Abort(http.StatusForbidden)
		}
	}

	canViewContributions := canViewAllMembers(user, family) || user.ID == member.ID
	contributions := []map[string]any{}
	var totalExpected, totalPaid int64

	if canViewContributions {
		rows, err := model.Query[models.Contribution]().
			WhereEq("user_id", member.ID).
			WhereEq("family_id", family.ID).
			With("payments.recorder").
			OrderByDesc("year").
			OrderByDesc("month").
			Limit(12).
			Get(r)
		if err != nil {
			return web.Fail(err)
		}

		now := date.Now(r).UTC()
		for _, c := range rows {
			paid := c.TotalPaid()
			totalExpected += c.ExpectedAmount
			totalPaid += paid
			status := c.Status(now)

			paymentsPayload := make([]map[string]any, 0, len(c.Payments))
			for _, p := range c.Payments {
				var recName *string
				if p.Recorder != nil {
					n := p.Recorder.Name
					recName = &n
				}
				paymentsPayload = append(paymentsPayload, map[string]any{
					"id":       p.ID,
					"amount":   p.Amount,
					"paid_at":  p.PaidAt.String(),
					"notes":    p.Notes,
					"recorder": map[string]any{"name": recName},
				})
			}

			contributions = append(contributions, map[string]any{
				"id":              c.ID,
				"year":            c.Year,
				"month":           c.Month,
				"period_label":    c.PeriodLabel(),
				"expected_amount": c.ExpectedAmount,
				"total_paid":      paid,
				"balance":         c.ExpectedAmount - paid,
				"status":          string(status),
				"status_label":    status.Label(),
				"due_date":        c.EffectiveDueDate().String(),
				"payments":        paymentsPayload,
			})
		}
	}

	webPushSubscribed, _ := model.Query[models.PushSubscription]().
		WhereEq("subscribable_type", model.MorphName[models.User]()).
		WhereEq("subscribable_id", member.ID).
		Exists(r)

	canRec := canRecordPayments(user, family)
	ent, _ := plans.ForFamily(r, family)

	var archivedAt *string
	if membership.ArchivedAt != nil {
		s := membership.ArchivedAt.UTC().Format("2006-01-02")
		archivedAt = &s
	}

	return inertia.Render("Members/Show", inertia.Props{
		"member": map[string]any{
			"id":                  member.ID,
			"name":                membership.DisplayName(),
			"email":               member.Email,
			"role":                string(membership.Role),
			"role_label":          membership.Role.Label(),
			"category":            membership.FamilyCategoryID,
			"category_label":      membership.CategoryLabel(),
			"monthly_amount":      membership.MonthlyAmount(),
			"is_archived":         membership.IsArchived(),
			"archived_at":         archivedAt,
			"archive_reason":      membership.ArchiveReason,
			"created_at":          member.CreatedAt.UTC().Format("2006-01-02"),
			"whatsapp_verified":   member.WhatsappVerifiedAt != nil,
			"web_push_subscribed": webPushSubscribed,
		},
		"contributions": contributions,
		"summary": map[string]any{
			"total_expected":     totalExpected,
			"total_paid":         totalPaid,
			"total_outstanding":  totalExpected - totalPaid,
			"contribution_count": len(contributions),
		},
		"canManageMembers":        canManageMembers(user, family),
		"canViewContributions":    canViewContributions,
		"canSendEmailReminder":    canRec && plans.AllowsFrom(ent, plans.EmailReminders),
		"canSendWhatsAppReminder": canRec && plans.AllowsFrom(ent, plans.WhatsappReminders),
		"canSendWebPushReminder":  canRec && plans.AllowsFrom(ent, plans.WebPushReminders),
	})
}

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil || !canManageMembers(user, family) {
		return web.Abort(http.StatusForbidden)
	}

	member, err := model.FromRoute[models.User](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	membership, err := membershipForMember(r, family.ID, member.ID, false)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if user.ID != member.ID {
		if err := finance.EnsureBranchAccessible(r, user, family, membership.PrimaryBranchID, false); err != nil {
			return web.Abort(http.StatusForbidden)
		}
	}

	categories, err := categoryOptions(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Members/Edit", inertia.Props{
		"member": map[string]any{
			"id":                 member.ID,
			"name":               membership.DisplayName(),
			"email":              member.Email,
			"role":               string(membership.Role),
			"category":           categorySlug(membership),
			"family_category_id": membership.FamilyCategoryID,
		},
		"categories": categories,
		"roles":      allRoleOptions(),
	})
}

func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil || !canManageMembers(user, family) {
		return web.Abort(http.StatusForbidden)
	}

	member, err := model.FromRoute[models.User](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	membership, err := membershipForMember(r, family.ID, member.ID, false)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateMemberInput]()
	if err != nil {
		return web.Fail(err)
	}

	displayName := ""
	if form.DisplayName != nil && strings.TrimSpace(*form.DisplayName) != "" {
		displayName = strings.TrimSpace(*form.DisplayName)
	} else if form.Name != nil && strings.TrimSpace(*form.Name) != "" {
		displayName = strings.TrimSpace(*form.Name)
	}
	if displayName == "" {
		return web.Invalid("display_name", "The member display name is required.")
	}

	newCategory, err := resolveFamilyCategory(r, family, form.FamilyCategoryID, form.Category)
	if err != nil {
		return web.Invalid("family_category_id", "Please select a member category.")
	}

	newRole := enums.Role(form.Role)
	oldRole := membership.Role
	roleChanged := oldRole != newRole

	if member.ID == user.ID && oldRole == enums.RoleAdmin && newRole != enums.RoleAdmin {
		newRole = oldRole
		roleChanged = false
	}

	var warning string
	if roleChanged && oldRole == enums.RoleFinancialSecretary {
		otherSecCount, err := model.Query[models.FamilyMembership]().
			WhereEq("family_id", family.ID).
			WhereEq("role", enums.RoleFinancialSecretary).
			WhereNe("user_id", member.ID).
			WhereNull("archived_at").
			Count(r)
		if err != nil {
			return web.Fail(err)
		}
		if otherSecCount == 0 {
			warning = "This was the last Financial Secretary. Only Admins can now record payments."
		}
	}

	before := *membership
	if err := model.Update(r, membership, db.Values{
		"display_name": displayName,
		"role":         newRole,
		"updated_at":   date.Now(r).UTC(),
	}); err != nil {
		return web.Fail(err)
	}
	_, _ = audit.RecordMembershipUpdated(r, &before, membership)

	if membership.FamilyCategoryID == nil || *membership.FamilyCategoryID != newCategory.ID {
		membership, err = finance.AssignFamilyCategory(r, membership, &newCategory, user, form.EffectiveImmediately)
		if err != nil {
			return web.Fail(err)
		}
	}

	if (member.CurrentFamilyID != nil && *member.CurrentFamilyID == family.ID) ||
		(member.FamilyID != nil && *member.FamilyID == family.ID) {
		var legacyCat *enums.MemberCategory
		if enums.MemberCategory(newCategory.Slug).Valid() {
			c := enums.MemberCategory(newCategory.Slug)
			legacyCat = &c
		}
		if err := model.Update(r, &member, db.Values{
			"role":               membership.Role,
			"category":           legacyCat,
			"family_category_id": newCategory.ID,
			"updated_at":         date.Now(r).UTC(),
		}); err != nil {
			return web.Fail(err)
		}
	}

	res := web.Redirect(fmt.Sprintf("/f/%s/members/%d", family.Slug, member.ID)).
		With("success", "Member updated successfully.")
	if warning != "" {
		res = res.With("warning", warning)
	}
	return res
}

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil || !canManageMembers(user, family) {
		return web.Abort(http.StatusForbidden)
	}

	member, err := model.FromRoute[models.User](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	membership, err := membershipForMember(r, family.ID, member.ID, false)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	if member.ID == user.ID {
		return web.Abort(http.StatusForbidden)
	}
	if membership.Role == enums.RoleAdmin {
		return web.Abort(http.StatusForbidden)
	}

	body, _ := r.Bind[DestroyMemberInput]()
	reason := "Archived by family administrator."
	if body.Reason != nil && strings.TrimSpace(*body.Reason) != "" {
		reason = strings.TrimSpace(*body.Reason)
	}

	before := *membership
	now := date.Now(r).UTC()
	if err := model.Update(r, membership, db.Values{
		"archived_at":    now,
		"archived_by":    user.ID,
		"archive_reason": reason,
		"updated_at":     now,
	}); err != nil {
		return web.Fail(err)
	}
	_, _ = audit.RecordMembershipUpdated(r, &before, membership)

	return web.Redirect(fmt.Sprintf("/f/%s/members", family.Slug)).
		With("success", "Member archived successfully.")
}

func Restore(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family := familymw.CurrentFamily(r)
	if user == nil || family == nil || !canManageMembers(user, family) {
		return web.Abort(http.StatusForbidden)
	}

	member, err := model.FromRoute[models.User](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	membership, err := membershipForMember(r, family.ID, member.ID, true)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	var limitErr *string
	err = db.Transaction(r, func(ctx context.Context) error {
		locked, err := model.Query[models.Family]().WhereEq("id", family.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		fresh, err := model.Query[models.FamilyMembership]().WhereEq("id", membership.ID).First(ctx)
		if err != nil {
			return err
		}
		if !fresh.IsArchived() {
			return nil
		}
		if msg, err := plans.MemberLimitError(ctx, &locked); err != nil {
			return err
		} else if msg != nil {
			limitErr = msg
			return errors.New(*msg)
		}
		before := fresh
		if err := model.Update(ctx, &fresh, db.Values{
			"archived_at":    nil,
			"archived_by":    nil,
			"archive_reason": nil,
			"updated_at":     date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}
		_, _ = audit.RecordMembershipUpdated(ctx, &before, &fresh)
		return nil
	})
	if limitErr != nil {
		return web.Invalid("member", *limitErr)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/f/%s/members/%d", family.Slug, member.ID)).
		With("success", "Member restored successfully.")
}

func loadMemberships(ctx context.Context, family *models.Family, archived bool, branchIDs []int64) ([]models.FamilyMembership, error) {
	if branchIDs != nil && len(branchIDs) == 0 {
		return []models.FamilyMembership{}, nil
	}
	q := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		With("user", "family_category")
	if archived {
		q = q.WhereNotNull("archived_at")
	} else {
		q = q.WhereNull("archived_at")
	}
	if branchIDs != nil {
		q = q.WhereIn("primary_branch_id", branchIDs)
	}
	items, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		return strings.ToLower(items[i].DisplayName()) < strings.ToLower(items[j].DisplayName())
	})
	return items, nil
}

func memberIndexPayload(m models.FamilyMembership, archived bool) map[string]any {
	var email string
	var userID int64
	if m.User != nil {
		email = m.User.Email
		userID = m.User.ID
	} else {
		userID = m.UserID
	}
	payload := map[string]any{
		"id":                 userID,
		"name":               m.DisplayName(),
		"email":              email,
		"role":               string(m.Role),
		"role_label":         m.Role.Label(),
		"category":           categorySlug(&m),
		"family_category_id": m.FamilyCategoryID,
		"category_label":     m.CategoryLabel(),
		"monthly_amount":     m.MonthlyAmount(),
		"is_archived":        m.IsArchived(),
	}
	if archived {
		var archivedAt *string
		if m.ArchivedAt != nil {
			s := m.ArchivedAt.UTC().Format("2006-01-02")
			archivedAt = &s
		}
		payload["archived_at"] = archivedAt
		payload["archive_reason"] = m.ArchiveReason
		payload["is_archived"] = true
	}
	return payload
}

func membershipForMember(ctx context.Context, familyID, userID int64, includeArchived bool) (*models.FamilyMembership, error) {
	q := model.Query[models.FamilyMembership]().
		WhereEq("family_id", familyID).
		WhereEq("user_id", userID).
		With("family_category", "family_role")
	if !includeArchived {
		q = q.WhereNull("archived_at")
	}
	m, err := q.First(ctx)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func resolveFamilyCategory(ctx context.Context, family *models.Family, id *int64, slug *string) (models.FamilyCategory, error) {
	if id != nil && *id > 0 {
		return model.Query[models.FamilyCategory]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *id).
			First(ctx)
	}
	if slug != nil && strings.TrimSpace(*slug) != "" {
		return model.Query[models.FamilyCategory]().
			WhereEq("family_id", family.ID).
			WhereEq("slug", strings.TrimSpace(*slug)).
			First(ctx)
	}
	return models.FamilyCategory{}, sql.ErrNoRows
}

func categoryOptions(ctx context.Context, family *models.Family) ([]map[string]any, error) {
	cats, err := model.Query[models.FamilyCategory]().
		WhereEq("family_id", family.ID).
		OrderBy("sort_order").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		out = append(out, map[string]any{
			"value":  c.ID,
			"label":  c.Name,
			"amount": c.MonthlyAmount,
		})
	}
	return out, nil
}

func categorySlug(m *models.FamilyMembership) *string {
	if m.FamilyCategory != nil {
		s := m.FamilyCategory.Slug
		return &s
	}
	if m.Category != nil {
		s := string(*m.Category)
		return &s
	}
	return nil
}

func roleOptions(user *models.User, family *models.Family) []map[string]string {
	if !user.HasFamilyPermission(enums.FamilyPermissionRolesManage, family) {
		return []map[string]string{
			{"value": string(enums.RoleMember), "label": enums.RoleMember.Label()},
		}
	}
	return allRoleOptions()
}

func allRoleOptions() []map[string]string {
	return []map[string]string{
		{"value": string(enums.RoleAdmin), "label": enums.RoleAdmin.Label()},
		{"value": string(enums.RoleFinancialSecretary), "label": enums.RoleFinancialSecretary.Label()},
		{"value": string(enums.RoleMember), "label": enums.RoleMember.Label()},
	}
}

func canAddMembers(user *models.User, family *models.Family) bool {
	return user.HasFamilyPermission(enums.FamilyPermissionMembersManage, family) ||
		user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family)
}

func canManageMembers(user *models.User, family *models.Family) bool {
	return user.HasFamilyPermission(enums.FamilyPermissionMembersManage, family)
}

func canViewAllMembers(user *models.User, family *models.Family) bool {
	return user.HasFamilyPermission(enums.FamilyPermissionMembersView, family)
}

func canRecordPayments(user *models.User, family *models.Family) bool {
	return user.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, family) ||
		user.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, family)
}
