package enums

type FamilyPermission string

const (
	FamilyPermissionMembersView          FamilyPermission = "members.view"
	FamilyPermissionMembersManage        FamilyPermission = "members.manage"
	FamilyPermissionPaymentsRecord       FamilyPermission = "payments.record"
	FamilyPermissionPaymentsReverse      FamilyPermission = "payments.reverse"
	FamilyPermissionExpensesRecord       FamilyPermission = "expenses.record"
	FamilyPermissionExpensesApprove      FamilyPermission = "expenses.approve"
	FamilyPermissionReportsView          FamilyPermission = "reports.view"
	FamilyPermissionReportsCrossBranch   FamilyPermission = "reports.cross_branch"
	FamilyPermissionExportsDownload      FamilyPermission = "exports.download"
	FamilyPermissionReconciliationManage FamilyPermission = "reconciliation.manage"
	FamilyPermissionCampaignsManage      FamilyPermission = "campaigns.manage"
	FamilyPermissionSchedulesManage      FamilyPermission = "schedules.manage"
	FamilyPermissionAuditsView           FamilyPermission = "audits.view"
	FamilyPermissionBranchesManage       FamilyPermission = "branches.manage"
	FamilyPermissionRolesManage          FamilyPermission = "roles.manage"
)

func AllFamilyPermissions() []FamilyPermission {
	return []FamilyPermission{
		FamilyPermissionMembersView,
		FamilyPermissionMembersManage,
		FamilyPermissionPaymentsRecord,
		FamilyPermissionPaymentsReverse,
		FamilyPermissionExpensesRecord,
		FamilyPermissionExpensesApprove,
		FamilyPermissionReportsView,
		FamilyPermissionReportsCrossBranch,
		FamilyPermissionExportsDownload,
		FamilyPermissionReconciliationManage,
		FamilyPermissionCampaignsManage,
		FamilyPermissionSchedulesManage,
		FamilyPermissionAuditsView,
		FamilyPermissionBranchesManage,
		FamilyPermissionRolesManage,
	}
}

func AllFamilyPermissionValues() []string {
	permissions := AllFamilyPermissions()
	values := make([]string, len(permissions))
	for i, p := range permissions {
		values[i] = string(p)
	}
	return values
}

func (p FamilyPermission) Valid() bool {
	switch p {
	case FamilyPermissionMembersView,
		FamilyPermissionMembersManage,
		FamilyPermissionPaymentsRecord,
		FamilyPermissionPaymentsReverse,
		FamilyPermissionExpensesRecord,
		FamilyPermissionExpensesApprove,
		FamilyPermissionReportsView,
		FamilyPermissionReportsCrossBranch,
		FamilyPermissionExportsDownload,
		FamilyPermissionReconciliationManage,
		FamilyPermissionCampaignsManage,
		FamilyPermissionSchedulesManage,
		FamilyPermissionAuditsView,
		FamilyPermissionBranchesManage,
		FamilyPermissionRolesManage:
		return true
	default:
		return false
	}
}

func (p FamilyPermission) String() string {
	return string(p)
}

func (p FamilyPermission) Label() string {
	switch p {
	case FamilyPermissionMembersView:
		return "View all members"
	case FamilyPermissionMembersManage:
		return "Manage & archive members"
	case FamilyPermissionPaymentsRecord:
		return "Record manual payments & adjustments"
	case FamilyPermissionPaymentsReverse:
		return "Reverse posted entries"
	case FamilyPermissionExpensesRecord:
		return "Record expenses & submit requests"
	case FamilyPermissionExpensesApprove:
		return "Approve expense requests"
	case FamilyPermissionReportsView:
		return "View financial reports"
	case FamilyPermissionReportsCrossBranch:
		return "View cross-branch reports"
	case FamilyPermissionExportsDownload:
		return "Download CSV/PDF exports"
	case FamilyPermissionReconciliationManage:
		return "Manage bank reconciliation"
	case FamilyPermissionCampaignsManage:
		return "Manage campaigns & obligations"
	case FamilyPermissionSchedulesManage:
		return "Manage report & expense schedules"
	case FamilyPermissionAuditsView:
		return "View family activity & audit log"
	case FamilyPermissionBranchesManage:
		return "Manage organization branches"
	case FamilyPermissionRolesManage:
		return "Manage custom roles & permissions"
	default:
		return string(p)
	}
}

func (p FamilyPermission) Group() string {
	switch p {
	case FamilyPermissionMembersView, FamilyPermissionMembersManage:
		return "Members"
	case FamilyPermissionPaymentsRecord, FamilyPermissionPaymentsReverse, FamilyPermissionExpensesRecord, FamilyPermissionExpensesApprove:
		return "Transactions"
	case FamilyPermissionReportsView, FamilyPermissionReportsCrossBranch, FamilyPermissionExportsDownload, FamilyPermissionSchedulesManage:
		return "Reporting & Exports"
	case FamilyPermissionReconciliationManage, FamilyPermissionCampaignsManage, FamilyPermissionAuditsView:
		return "Operations"
	case FamilyPermissionBranchesManage, FamilyPermissionRolesManage:
		return "Organization Administration"
	default:
		return ""
	}
}

func (p FamilyPermission) IsOwnershipCore() bool {
	return p == FamilyPermissionBranchesManage || p == FamilyPermissionRolesManage || p == FamilyPermissionMembersManage
}
