package finance

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// ErrBranchForbidden is returned when a user attempts to access or write to an unauthorized branch.
var ErrBranchForbidden = errors.New("you do not have permission to access this branch")

// ResolveReadBranchIDs resolves the allowed branch ID slice for read queries (nil means unrestricted).
func ResolveReadBranchIDs(ctx context.Context, user *models.User, family *models.Family, requestedBranchID *int64, forCrossBranchReport bool) ([]int64, error) {
	if family == nil || !family.BranchesEnabled {
		return nil, nil
	}

	if requestedBranchID != nil {
		exists, err := model.Query[models.FamilyBranch]().
			WhereEq("family_id", family.ID).
			WhereEq("id", *requestedBranchID).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, errors.New("the selected branch does not belong to this family")
		}
	}

	m, err := activeMembership(ctx, user, family.ID)
	if err != nil {
		return nil, err
	}
	if forCrossBranchReport && membershipHasPerm(m, enums.FamilyPermissionReportsCrossBranch) {
		if requestedBranchID != nil {
			return []int64{*requestedBranchID}, nil
		}
		return nil, nil
	}

	allowed := accessibleBranchIDsFromMembership(family, m)
	if allowed == nil {
		if requestedBranchID != nil {
			return []int64{*requestedBranchID}, nil
		}
		return nil, nil
	}

	if requestedBranchID != nil {
		if !slices.Contains(allowed, *requestedBranchID) {
			return nil, ErrBranchForbidden
		}
		return []int64{*requestedBranchID}, nil
	}
	return allowed, nil
}

// EnsureBranchAccessible verifies the actor may access a record belonging to branchID.
func EnsureBranchAccessible(ctx context.Context, user *models.User, family *models.Family, branchID *int64, forCrossBranchReport bool) error {
	if family == nil || !family.BranchesEnabled {
		return nil
	}
	m, err := activeMembership(ctx, user, family.ID)
	if err != nil {
		return err
	}
	if forCrossBranchReport && membershipHasPerm(m, enums.FamilyPermissionReportsCrossBranch) {
		return nil
	}
	allowed := accessibleBranchIDsFromMembership(family, m)
	if allowed == nil {
		return nil
	}
	if branchID == nil || !slices.Contains(allowed, *branchID) {
		return ErrBranchForbidden
	}
	return nil
}

// ResolveWriteBranchID selects the branch ID to stamp onto a newly created financial record.
func ResolveWriteBranchID(ctx context.Context, user *models.User, family *models.Family, requestedBranchID *int64, subjectMembership *models.FamilyMembership) (*int64, error) {
	if family == nil || !family.BranchesEnabled {
		return nil, nil
	}

	if requestedBranchID != nil {
		branch, err := model.Query[models.FamilyBranch]().
			WhereEq("family_id", family.ID).
			WhereNull("archived_at").
			WhereEq("id", *requestedBranchID).
			First(ctx)
		if err != nil {
			return nil, errors.New("the selected branch is invalid or archived")
		}
		if err := EnsureBranchAccessible(ctx, user, family, &branch.ID, false); err != nil {
			return nil, err
		}
		return &branch.ID, nil
	}

	if subjectMembership != nil && subjectMembership.PrimaryBranchID != nil {
		if err := EnsureBranchAccessible(ctx, user, family, subjectMembership.PrimaryBranchID, false); err != nil {
			return nil, err
		}
		id := *subjectMembership.PrimaryBranchID
		return &id, nil
	}

	m, err := activeMembership(ctx, user, family.ID)
	if err != nil {
		return nil, err
	}
	allowed := accessibleBranchIDsFromMembership(family, m)
	if allowed != nil {
		if len(allowed) == 0 {
			return nil, errors.New("you are not assigned to any branch")
		}
		if m != nil && m.PrimaryBranchID != nil && slices.Contains(allowed, *m.PrimaryBranchID) {
			id := *m.PrimaryBranchID
			return &id, nil
		}
		id := allowed[0]
		return &id, nil
	}

	if m != nil && m.PrimaryBranchID != nil {
		id := *m.PrimaryBranchID
		return &id, nil
	}

	head, err := model.Query[models.FamilyBranch]().
		WhereEq("family_id", family.ID).
		OrderByDesc("is_head_office").
		OrderBy("id").
		First(ctx)
	if err != nil {
		return nil, nil
	}
	return &head.ID, nil
}

// AuthorizedBranches lists active branches visible to user in family.
func AuthorizedBranches(ctx context.Context, user *models.User, family *models.Family, forCrossBranchReport bool) ([]models.FamilyBranch, error) {
	if family == nil || !family.BranchesEnabled {
		return nil, nil
	}

	q := model.Query[models.FamilyBranch]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		OrderByDesc("is_head_office").
		OrderBy("name")

	m, err := activeMembership(ctx, user, family.ID)
	if err != nil {
		return nil, err
	}
	if !(forCrossBranchReport && membershipHasPerm(m, enums.FamilyPermissionReportsCrossBranch)) {
		allowed := accessibleBranchIDsFromMembership(family, m)
		if allowed != nil {
			if len(allowed) == 0 {
				return []models.FamilyBranch{}, nil
			}
			q = q.WhereIn("id", allowed)
		}
	}
	return q.Get(ctx)
}

func accessibleBranchIDsFromMembership(family *models.Family, m *models.FamilyMembership) []int64 {
	if family == nil || !family.BranchesEnabled {
		return nil
	}
	if m == nil {
		return []int64{}
	}
	if m.FamilyRole != nil {
		if m.FamilyRole.AllowsAllBranches() {
			return nil
		}
	} else if m.Role == enums.RoleAdmin {
		return nil
	}

	ids := make([]int64, 0, len(m.BranchMemberships)+1)
	for _, bm := range m.BranchMemberships {
		ids = append(ids, bm.BranchID)
	}
	if m.PrimaryBranchID != nil {
		ids = append(ids, *m.PrimaryBranchID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func membershipHasPerm(m *models.FamilyMembership, perm enums.FamilyPermission) bool {
	if m == nil {
		return false
	}
	if m.FamilyRole != nil {
		return m.FamilyRole.HasPermission(perm)
	}
	if m.Role == enums.RoleAdmin {
		return true
	}
	if m.Role == enums.RoleFinancialSecretary {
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
		}
	}
	return false
}
