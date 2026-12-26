package policies

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

func activeFamilyID(user *models.User) (int64, bool) {
	if user == nil {
		return 0, false
	}
	return user.CurrentFamilyIDOrDefault()
}

func activeFamily(ctx context.Context, user *models.User) (*models.Family, error) {
	if user == nil {
		return nil, nil
	}
	if user.CurrentFamily != nil {
		return user.CurrentFamily, nil
	}
	if user.Family != nil {
		return user.Family, nil
	}
	fid, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil, nil
	}
	f, err := model.Query[models.Family]().WhereEq("id", fid).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func membershipForFamily(ctx context.Context, user *models.User, familyID int64) (*models.FamilyMembership, error) {
	if user == nil {
		return nil, nil
	}
	if user.RelationLoaded("family_memberships") {
		m := user.MembershipForFamilyID(familyID)
		if m == nil {
			return nil, nil
		}
		if m.FamilyRoleID != nil && m.FamilyRole == nil {
			role, err := model.Query[models.FamilyRole]().WhereEq("id", *m.FamilyRoleID).First(ctx)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				m.FamilyRole = &role
			}
		}
		return m, nil
	}

	m, err := model.Query[models.FamilyMembership]().
		WhereEq("user_id", user.ID).
		WhereEq("family_id", familyID).
		WhereNull("archived_at").
		With("family_role").
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func roleHasDefaultPermission(role enums.Role, perm enums.FamilyPermission) bool {
	switch role {
	case enums.RoleAdmin:
		return true
	case enums.RoleFinancialSecretary:
		switch perm {
		case enums.FamilyPermissionMembersView,
			enums.FamilyPermissionPaymentsRecord,
			enums.FamilyPermissionExpensesRecord,
			enums.FamilyPermissionExpensesApprove,
			enums.FamilyPermissionReportsView,
			enums.FamilyPermissionExportsDownload,
			enums.FamilyPermissionReconciliationManage,
			enums.FamilyPermissionCampaignsManage,
			enums.FamilyPermissionSchedulesManage,
			enums.FamilyPermissionAuditsView:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func membershipHasPermission(m *models.FamilyMembership, perm enums.FamilyPermission) bool {
	if m == nil {
		return false
	}
	if m.FamilyRole != nil {
		return m.FamilyRole.HasPermission(perm)
	}
	return roleHasDefaultPermission(m.Role, perm)
}

func hasFamilyPermission(ctx context.Context, user *models.User, familyID int64, perm enums.FamilyPermission) (bool, error) {
	m, err := membershipForFamily(ctx, user, familyID)
	if err != nil || m == nil {
		return false, err
	}
	return membershipHasPermission(m, perm), nil
}

func hasActiveFamilyPermission(ctx context.Context, user *models.User, perm enums.FamilyPermission) (bool, error) {
	fid, ok := activeFamilyID(user)
	if !ok {
		return roleHasDefaultPermission(user.Role, perm), nil
	}
	return hasFamilyPermission(ctx, user, fid, perm)
}

func belongsToFamily(ctx context.Context, user *models.User, familyID int64) (bool, error) {
	m, err := membershipForFamily(ctx, user, familyID)
	return m != nil, err
}

func canViewTransactions(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	if user == nil || family == nil {
		return false, nil
	}
	m, err := membershipForFamily(ctx, user, family.ID)
	if err != nil {
		return false, err
	}
	if m != nil && m.Role.CanViewAllMembers() {
		return true, nil
	}
	return family.MemberFinancialVisibility == "transactions", nil
}

func allowOrErr(allowed bool, err error) error {
	if err != nil {
		return err
	}
	return auth.Allow(allowed)
}

// CanGenerateReports mirrors the `generate-reports` Gate from AppServiceProvider.
func CanGenerateReports(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	if user == nil {
		return false, nil
	}
	if family != nil {
		return hasFamilyPermission(ctx, user, family.ID, enums.FamilyPermissionReportsView)
	}
	return hasActiveFamilyPermission(ctx, user, enums.FamilyPermissionReportsView)
}

// CanReconcileFamilyFunds mirrors the `reconcile-family-funds` Gate.
func CanReconcileFamilyFunds(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	if user == nil {
		return false, nil
	}
	if family != nil {
		return hasFamilyPermission(ctx, user, family.ID, enums.FamilyPermissionReconciliationManage)
	}
	return hasActiveFamilyPermission(ctx, user, enums.FamilyPermissionReconciliationManage)
}

// CanReopenReconciliation mirrors the `reopen-reconciliation` Gate.
func CanReopenReconciliation(ctx context.Context, user *models.User, family *models.Family) (bool, error) {
	if user == nil {
		return false, nil
	}
	var m *models.FamilyMembership
	var err error
	if family != nil {
		m, err = membershipForFamily(ctx, user, family.ID)
	} else if fid, ok := activeFamilyID(user); ok {
		m, err = membershipForFamily(ctx, user, fid)
	} else {
		return roleHasDefaultPermission(user.Role, enums.FamilyPermissionReconciliationManage) &&
			roleHasDefaultPermission(user.Role, enums.FamilyPermissionRolesManage), nil
	}
	if err != nil || m == nil {
		return false, err
	}
	return membershipHasPermission(m, enums.FamilyPermissionReconciliationManage) &&
		membershipHasPermission(m, enums.FamilyPermissionRolesManage), nil
}
