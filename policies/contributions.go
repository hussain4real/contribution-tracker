package policies

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// ContributionPolicy mirrors App\Policies\ContributionPolicy.
func ViewAnyContribution() auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return nil }
}

func ViewContribution(c *models.Contribution) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if c.FamilyID == nil {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, *c.FamilyID)
		if err != nil {
			return err
		}
		if m == nil {
			return auth.Allow(false)
		}
		if membershipHasPermission(m, enums.FamilyPermissionMembersView) {
			return nil
		}
		return auth.Allow(user.ID == c.UserID)
	}
}

func CreateContribution() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok {
			return auth.Allow(user.Role == enums.RoleAdmin)
		}
		m, err := membershipForFamily(ctx, user, fid)
		return allowOrErr(m != nil && m.Role == enums.RoleAdmin, err)
	}
}

func UpdateContribution(c *models.Contribution) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if c.FamilyID == nil {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, *c.FamilyID)
		return allowOrErr(m != nil && m.Role == enums.RoleAdmin, err)
	}
}

func DeleteContribution(c *models.Contribution) auth.Ability[models.User] {
	return UpdateContribution(c)
}

func RestoreContribution(_ *models.Contribution) auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return auth.Allow(false) }
}

func ForceDeleteContribution(_ *models.Contribution) auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return auth.Allow(false) }
}

func ViewMemberContributionDetails() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := hasActiveFamilyPermission(ctx, user, enums.FamilyPermissionMembersView)
		return allowOrErr(ok, err)
	}
}

func ViewFamilyAggregate() auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return nil }
}

// PaymentPolicy mirrors App\Policies\PaymentPolicy.
func ViewAnyPayment() auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return nil }
}

func ViewPayment(p *models.Payment) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		c := p.Contribution
		if c == nil {
			loaded, err := model.Query[models.Contribution]().WhereEq("id", p.ContributionID).First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				return auth.Allow(false)
			}
			if err != nil {
				return err
			}
			c = &loaded
		}
		if c.FamilyID == nil {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, *c.FamilyID)
		if err != nil {
			return err
		}
		if m == nil {
			return auth.Allow(false)
		}
		if membershipHasPermission(m, enums.FamilyPermissionMembersView) {
			return nil
		}
		return auth.Allow(user.ID == c.UserID)
	}
}

func CreatePayment() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok1, err := hasActiveFamilyPermission(ctx, user, enums.FamilyPermissionPaymentsRecord)
		if err != nil {
			return err
		}
		if ok1 {
			return nil
		}
		ok2, err := hasActiveFamilyPermission(ctx, user, enums.FamilyPermissionExpensesRecord)
		return allowOrErr(ok2, err)
	}
}

func UpdatePayment(_ *models.Payment) auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return auth.Allow(false) }
}

func DeletePayment(_ *models.Payment) auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error { return auth.Allow(false) }
}

// PaymentBatchPolicy mirrors App\Policies\PaymentBatchPolicy.
func ViewPaymentBatch(batch *models.PaymentBatch) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != batch.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, batch.FamilyID)
		if err != nil {
			return err
		}
		if m == nil {
			return auth.Allow(false)
		}
		if membershipHasPermission(m, enums.FamilyPermissionReportsView) {
			return nil
		}
		if batch.Membership != nil && batch.Membership.UserID == user.ID {
			return nil
		}
		if batch.FamilyMembershipID != nil && *batch.FamilyMembershipID == m.ID {
			return nil
		}
		exists, err := db.Table("campaign_payment_allocations").
			Join("campaign_obligations", "campaign_obligations.id", "=", "campaign_payment_allocations.campaign_obligation_id").
			Join("household_memberships", "household_memberships.household_id", "=", "campaign_obligations.household_id").
			WhereEq("campaign_payment_allocations.payment_batch_id", batch.ID).
			WhereEq("household_memberships.family_membership_id", m.ID).
			Exists(ctx)
		return allowOrErr(exists, err)
	}
}

func ReversePaymentBatch(batch *models.PaymentBatch) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != batch.FamilyID {
			return auth.Allow(false)
		}
		allowed, err := hasFamilyPermission(ctx, user, batch.FamilyID, enums.FamilyPermissionPaymentsReverse)
		return allowOrErr(allowed, err)
	}
}

// PaymentProofPolicy mirrors App\Policies\PaymentProofPolicy.
func ViewAnyPaymentProof() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		f, err := activeFamily(ctx, user)
		if err != nil || f == nil {
			return allowOrErr(false, err)
		}
		ok, err := belongsToFamily(ctx, user, f.ID)
		return allowOrErr(ok, err)
	}
}

func ViewPaymentProof(proof *models.PaymentProof) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != proof.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, proof.FamilyID)
		if err != nil || m == nil {
			return allowOrErr(false, err)
		}
		canRecord := membershipHasPermission(m, enums.FamilyPermissionPaymentsRecord) ||
			membershipHasPermission(m, enums.FamilyPermissionExpensesRecord)
		return auth.Allow(canRecord || proof.SubmittedBy == user.ID)
	}
}

func CreatePaymentProof() auth.Ability[models.User] {
	return ViewAnyPaymentProof()
}

func ReviewPaymentProof(proof *models.PaymentProof) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != proof.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, proof.FamilyID)
		return allowOrErr(m != nil && m.Role.CanRecordPayments(), err)
	}
}

// PaymentDisputePolicy mirrors App\Policies\PaymentDisputePolicy.
func ViewAnyPaymentDispute() auth.Ability[models.User] {
	return ViewAnyPaymentProof()
}

func ViewPaymentDispute(dispute *models.PaymentDispute) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != dispute.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, dispute.FamilyID)
		if err != nil || m == nil {
			return allowOrErr(false, err)
		}
		canRecord := membershipHasPermission(m, enums.FamilyPermissionPaymentsRecord) ||
			membershipHasPermission(m, enums.FamilyPermissionExpensesRecord)
		return auth.Allow(canRecord || dispute.OpenedBy == user.ID)
	}
}

func CreatePaymentDispute() auth.Ability[models.User] {
	return ViewAnyPaymentDispute()
}

func ReplyPaymentDispute(dispute *models.PaymentDispute) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if dispute.Status.IsClosed() {
			return auth.Allow(false)
		}
		return ViewPaymentDispute(dispute)(ctx, user)
	}
}

func ResolvePaymentDispute(dispute *models.PaymentDispute) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != dispute.FamilyID || dispute.Status.IsClosed() {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, dispute.FamilyID)
		return allowOrErr(m != nil && m.Role.CanRecordPayments(), err)
	}
}
