package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/enums"
	"app/models"
)

// ExpensePolicy mirrors App\Policies\ExpensePolicy.
func ViewAnyExpense() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		f, err := activeFamily(ctx, user)
		if err != nil || f == nil {
			return allowOrErr(false, err)
		}
		ok, err := canViewTransactions(ctx, user, f)
		return allowOrErr(ok, err)
	}
}

func ViewExpense(expense *models.Expense) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || expense.FamilyID == nil || fid != *expense.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, *expense.FamilyID)
		if err != nil || m == nil {
			return allowOrErr(false, err)
		}
		return ViewAnyExpense()(ctx, user)
	}
}

func CreateExpense() auth.Ability[models.User] {
	return CreatePayment()
}

func UpdateExpense(_ *models.Expense) auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return auth.Allow(false) }
}

func DeleteExpense(expense *models.Expense) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || expense.FamilyID == nil || fid != *expense.FamilyID {
			return auth.Allow(false)
		}
		allowed, err := hasFamilyPermission(ctx, user, *expense.FamilyID, enums.FamilyPermissionPaymentsReverse)
		return allowOrErr(allowed, err)
	}
}

// FundAdjustmentPolicy mirrors App\Policies\FundAdjustmentPolicy.
func ViewAnyFundAdjustment() auth.Ability[models.User] {
	return ViewAnyExpense()
}

func ViewFundAdjustment(adj *models.FundAdjustment) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || adj.FamilyID == nil || fid != *adj.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, *adj.FamilyID)
		if err != nil || m == nil {
			return allowOrErr(false, err)
		}
		return ViewAnyFundAdjustment()(ctx, user)
	}
}

func CreateFundAdjustment() auth.Ability[models.User] {
	return CreatePayment()
}

func UpdateFundAdjustment(_ *models.FundAdjustment) auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return auth.Allow(false) }
}

func DeleteFundAdjustment(adj *models.FundAdjustment) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || adj.FamilyID == nil || fid != *adj.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, *adj.FamilyID)
		return allowOrErr(m != nil && m.Role.CanRecordPayments(), err)
	}
}

// HouseholdPolicy mirrors App\Policies\HouseholdPolicy.
func ViewAnyHousehold() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		f, err := activeFamily(ctx, user)
		if err != nil || f == nil {
			return allowOrErr(false, err)
		}
		ok, err := belongsToFamily(ctx, user, f.ID)
		return allowOrErr(ok, err)
	}
}

func ViewHousehold(h *models.Household) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != h.FamilyID {
			return auth.Allow(false)
		}
		inFamily, err := belongsToFamily(ctx, user, h.FamilyID)
		return allowOrErr(inFamily, err)
	}
}

func CreateHousehold() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := hasActiveFamilyPermission(ctx, user, enums.FamilyPermissionMembersManage)
		return allowOrErr(ok, err)
	}
}

func UpdateHousehold(h *models.Household) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != h.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, h.FamilyID)
		return allowOrErr(m != nil && m.Role == enums.RoleAdmin, err)
	}
}

func ArchiveHousehold(h *models.Household) auth.Ability[models.User] {
	return UpdateHousehold(h)
}
