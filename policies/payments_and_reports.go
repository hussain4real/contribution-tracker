package policies

import (
	"context"
	"strconv"

	"go.laravel.com/auth"

	"app/enums"
	"app/models"
)

// AutopayMandatePolicy mirrors App\Policies\AutopayMandatePolicy.
func ViewAnyAutopayMandate() auth.Ability[models.User] {
	return ViewAnyHousehold()
}

func ManageAutopayMandate(mandate *models.AutopayMandate) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != mandate.FamilyID || mandate.UserID != user.ID {
			return auth.Allow(false)
		}
		inFamily, err := belongsToFamily(ctx, user, mandate.FamilyID)
		return allowOrErr(inFamily, err)
	}
}

// PaystackAuthorizationPolicy mirrors App\Policies\PaystackAuthorizationPolicy.
func DeletePaystackAuthorization(a *models.PaystackAuthorization) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != a.FamilyID || a.UserID != user.ID {
			return auth.Allow(false)
		}
		inFamily, err := belongsToFamily(ctx, user, a.FamilyID)
		return allowOrErr(inFamily, err)
	}
}

// ReportArtifactPolicy mirrors App\Policies\ReportArtifactPolicy.
func ViewReportArtifact(artifact *models.ReportArtifact) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != artifact.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, artifact.FamilyID)
		if err != nil || m == nil {
			return allowOrErr(false, err)
		}
		if membershipHasPermission(m, enums.FamilyPermissionReportsView) {
			return nil
		}
		if artifact.Type != enums.ReportTypeMemberStatement && artifact.Type != enums.ReportTypeReceipt {
			return auth.Allow(false)
		}
		if artifact.Filters.V == nil {
			return auth.Allow(false)
		}
		memberID, ok := numericFilterID(artifact.Filters.V["member_id"])
		return auth.Allow(ok && memberID == user.ID)
	}
}

// ReportSchedulePolicy mirrors App\Policies\ReportSchedulePolicy.
func ViewAnyReportSchedule() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok {
			return auth.Allow(user.Role.CanGenerateReports())
		}
		m, err := membershipForFamily(ctx, user, fid)
		return allowOrErr(m != nil && m.Role.CanGenerateReports(), err)
	}
}

func CreateReportSchedule() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok {
			return auth.Allow(user.Role.CanGenerateReports())
		}
		m, err := membershipForFamily(ctx, user, fid)
		return allowOrErr(m != nil && membershipHasPermission(m, enums.FamilyPermissionSchedulesManage), err)
	}
}

func DeleteReportSchedule(schedule *models.ReportSchedule) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		fid, ok := activeFamilyID(user)
		if !ok || fid != schedule.FamilyID {
			return auth.Allow(false)
		}
		m, err := membershipForFamily(ctx, user, schedule.FamilyID)
		return allowOrErr(m != nil && membershipHasPermission(m, enums.FamilyPermissionSchedulesManage), err)
	}
}

func numericFilterID(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), n == float64(int64(n))
	case string:
		id, err := strconv.ParseInt(n, 10, 64)
		return id, err == nil
	default:
		return 0, false
	}
}
