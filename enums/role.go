package enums

type Role string

const (
	RoleAdmin              Role = "admin"
	RoleFinancialSecretary Role = "financial_secretary"
	RoleMember             Role = "member"
)

func AllRoles() []Role {
	return []Role{
		RoleAdmin,
		RoleFinancialSecretary,
		RoleMember,
	}
}

func (r Role) Valid() bool {
	switch r {
	case RoleAdmin, RoleFinancialSecretary, RoleMember:
		return true
	default:
		return false
	}
}

func (r Role) String() string {
	return string(r)
}

func (r Role) Label() string {
	switch r {
	case RoleAdmin:
		return "Admin"
	case RoleFinancialSecretary:
		return "Financial Secretary"
	case RoleMember:
		return "Member"
	default:
		return string(r)
	}
}

func (r Role) CanRecordPayments() bool {
	return r != RoleMember
}

func (r Role) CanManageMembers() bool {
	return r == RoleAdmin
}

func (r Role) CanAddMembers() bool {
	return r != RoleMember
}

func (r Role) CanManageRoles() bool {
	return r == RoleAdmin
}

func (r Role) CanViewAllMembers() bool {
	return r != RoleMember
}

func (r Role) CanGenerateReports() bool {
	return r != RoleMember
}
