package models

import (
	"context"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/feature"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/enums"
)

type User struct {
	model.Model

	ID                         int64                 `json:"id" db:"id"`
	Name                       string                `json:"name" db:"name"`
	Email                      string                `json:"email" db:"email"`
	WhatsappPhone              *string               `json:"whatsapp_phone" db:"whatsapp_phone"`
	WhatsappVerifiedAt         *time.Time            `json:"whatsapp_verified_at" db:"whatsapp_verified_at"`
	EmailVerifiedAt            *time.Time            `json:"email_verified_at" db:"email_verified_at"`
	Password                   string                `json:"-" db:"password"`
	MustChangePasswordAt       *time.Time            `json:"must_change_password_at" db:"must_change_password_at"`
	TwoFactorSecret            *string               `json:"-" db:"two_factor_secret"`
	TwoFactorRecoveryCodes     *string               `json:"-" db:"two_factor_recovery_codes"`
	TwoFactorConfirmedAt       *time.Time            `json:"two_factor_confirmed_at" db:"two_factor_confirmed_at"`
	Role                       enums.Role            `json:"role" db:"role,default"`
	IsSuperAdmin               bool                  `json:"is_super_admin" db:"is_super_admin,default"`
	Category                   *enums.MemberCategory `json:"category" db:"category"`
	RememberToken              *string               `json:"-" db:"remember_token"`
	ArchivedAt                 *time.Time            `json:"archived_at" db:"archived_at"`
	PaystackCustomerCode       *string               `json:"paystack_customer_code" db:"paystack_customer_code"`
	LastSeenChangelogReleaseID *int64                `json:"last_seen_changelog_release_id" db:"last_seen_changelog_release_id"`
	FamilyID                   *int64                `json:"family_id" db:"family_id"`
	CurrentFamilyID            *int64                `json:"current_family_id" db:"current_family_id"`
	FamilyCategoryID           *int64                `json:"family_category_id" db:"family_category_id"`
	CreatedAt                  time.Time             `json:"created_at" db:"created_at"`
	UpdatedAt                  time.Time             `json:"updated_at" db:"updated_at"`

	Family            *Family            `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	CurrentFamily     *Family            `json:"current_family,omitzero" model:"belongs_to,foreign_key=current_family_id"`
	FamilyCategory    *FamilyCategory    `json:"family_category,omitzero" model:"belongs_to,foreign_key=family_category_id"`
	FamilyMemberships []FamilyMembership `json:"family_memberships,omitzero" model:"has_many,foreign_key=user_id"`
	Contributions     []Contribution     `json:"contributions,omitzero" model:"has_many,foreign_key=user_id"`
	RecordedPayments  []Payment          `json:"recorded_payments,omitzero" model:"has_many,foreign_key=recorded_by"`
	Passkeys          []Passkey          `json:"passkeys,omitzero" model:"has_many,foreign_key=user_id"`
}

func (User) TableName() string {
	return "users"
}

var (
	_ auth.Authenticatable = User{}
	_ auth.MustVerifyEmail = User{}
	_ feature.Scope        = User{}
	_ mail.Recipient       = User{}
)

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u User) HasVerifiedEmail() bool {
	return u.EmailVerifiedAt != nil
}

func (u User) EmailForVerification() string {
	return u.Email
}

func (u User) FeatureScope() string {
	return feature.KeyOf("User", u.ID)
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

type enrichedUserKey struct{}

// WithEnrichedUser stores a copy of user in ctx so CurrentUser preserves
// middleware-loaded relations without replacing the underlying auth guard.
func WithEnrichedUser(ctx context.Context, user *User) context.Context {
	if user == nil {
		return ctx
	}
	copied := *user
	return context.WithValue(ctx, enrichedUserKey{}, &copied)
}

func CurrentUser(ctx context.Context) *User {
	u := auth.User[User](ctx)
	if u == nil {
		return nil
	}
	if enriched, ok := ctx.Value(enrichedUserKey{}).(*User); ok && enriched != nil && enriched.ID == u.ID {
		copied := *enriched
		return &copied
	}
	return u
}

func (u User) IsArchived() bool {
	return u.ArchivedAt != nil
}

func (u User) MustChangePassword() bool {
	return u.MustChangePasswordAt != nil
}

func (u User) IsSuperAdminUser() bool {
	return u.IsSuperAdmin
}

func (u User) HasVerifiedWhatsApp() bool {
	return u.WhatsappPhone != nil && *u.WhatsappPhone != "" && u.WhatsappVerifiedAt != nil
}

func (u User) RouteNotificationForWhatsApp() *string {
	if !u.HasVerifiedWhatsApp() {
		return nil
	}

	return u.WhatsappPhone
}

func (u User) CanAccessPlatformPanel() bool {
	return u.IsSuperAdminUser()
}

func (u User) CurrentFamilyIDOrDefault() (int64, bool) {
	if u.CurrentFamilyID != nil {
		return *u.CurrentFamilyID, true
	}
	if u.FamilyID != nil {
		return *u.FamilyID, true
	}

	return 0, false
}

func (u *User) CurrentFamilyMembership() *FamilyMembership {
	familyID, ok := u.CurrentFamilyIDOrDefault()
	if !ok {
		return nil
	}

	return u.MembershipForFamilyID(familyID)
}

func (u *User) MembershipForFamilyID(familyID int64) *FamilyMembership {
	if !u.RelationLoaded("family_memberships") {
		return nil
	}

	for i := range u.FamilyMemberships {
		m := &u.FamilyMemberships[i]
		if m.FamilyID == familyID && !m.IsArchived() {
			return m
		}
	}

	return nil
}

func (u *User) ActiveRole() enums.Role {
	if m := u.CurrentFamilyMembership(); m != nil {
		return m.Role
	}

	return u.Role
}

func (u *User) IsAdmin() bool {
	return u.ActiveRole() == enums.RoleAdmin
}

func (u *User) IsFinancialSecretary() bool {
	return u.ActiveRole() == enums.RoleFinancialSecretary
}

func (u *User) IsMember() bool {
	return u.ActiveRole() == enums.RoleMember
}

func (u *User) HasFamilyPermission(permission enums.FamilyPermission, family *Family) bool {
	if family == nil {
		family = u.CurrentFamily
	}
	if family == nil {
		family = u.Family
	}
	if family == nil {
		return roleHasDefaultPermission(u.Role, permission)
	}

	membership := u.MembershipForFamilyID(family.ID)
	if membership == nil {
		return false
	}

	if membership.FamilyRole != nil {
		return membership.FamilyRole.HasPermission(permission)
	}

	return roleHasDefaultPermission(membership.Role, permission)
}

func (u *User) CanRecordPayments() bool {
	return u.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, nil) ||
		u.HasFamilyPermission(enums.FamilyPermissionExpensesRecord, nil)
}

func (u *User) CanManageMembers() bool {
	return u.HasFamilyPermission(enums.FamilyPermissionMembersManage, nil)
}

func (u *User) CanAddMembers() bool {
	return u.HasFamilyPermission(enums.FamilyPermissionMembersManage, nil) ||
		u.HasFamilyPermission(enums.FamilyPermissionPaymentsRecord, nil)
}

func (u *User) CanManageRoles() bool {
	return u.HasFamilyPermission(enums.FamilyPermissionRolesManage, nil)
}

func (u *User) CanViewAllMembers() bool {
	return u.HasFamilyPermission(enums.FamilyPermissionMembersView, nil)
}

// AccessibleBranchIDs returns nil when unrestricted across all family branches,
// or a sorted, deduplicated slice of authorized branch IDs.
func (u *User) AccessibleBranchIDs(family *Family) []int64 {
	if family == nil || !family.BranchesEnabled {
		return nil
	}

	membership := u.MembershipForFamilyID(family.ID)
	if membership == nil {
		return []int64{}
	}

	if membership.FamilyRole != nil {
		if membership.FamilyRole.AllowsAllBranches() {
			return nil
		}
	} else if membership.Role == enums.RoleAdmin {
		return nil
	}

	ids := make([]int64, 0, len(membership.BranchMemberships)+1)
	for _, bm := range membership.BranchMemberships {
		ids = append(ids, bm.BranchID)
	}
	if membership.PrimaryBranchID != nil {
		ids = append(ids, *membership.PrimaryBranchID)
	}

	slices.Sort(ids)
	return slices.Compact(ids)
}

func (u *User) MonthlyAmount() *int64 {
	if m := u.CurrentFamilyMembership(); m != nil {
		return m.MonthlyAmount()
	}
	if u.FamilyCategory != nil {
		return &u.FamilyCategory.MonthlyAmount
	}
	if u.Category != nil {
		amount := int64(u.Category.MonthlyAmount())
		return &amount
	}

	return nil
}

func ActiveUsers(q *model.Builder[User]) *model.Builder[User] {
	return q.WhereNull("archived_at")
}

func ArchivedUsers(q *model.Builder[User]) *model.Builder[User] {
	return q.WhereNotNull("archived_at")
}

func MemberUsers(q *model.Builder[User]) *model.Builder[User] {
	return q.WhereEq("role", enums.RoleMember)
}

func PayingUsers(q *model.Builder[User]) *model.Builder[User] {
	return q.WhereRaw("(category IS NOT NULL OR family_category_id IS NOT NULL)")
}

func FinancialSecretaryUsers(q *model.Builder[User]) *model.Builder[User] {
	return q.WhereEq("role", enums.RoleFinancialSecretary)
}

func UsersWithCategory(category enums.MemberCategory) func(*model.Builder[User]) *model.Builder[User] {
	return func(q *model.Builder[User]) *model.Builder[User] {
		return q.WhereEq("category", category)
	}
}

func roleHasDefaultPermission(role enums.Role, permission enums.FamilyPermission) bool {
	switch role {
	case enums.RoleAdmin:
		return true
	case enums.RoleFinancialSecretary:
		switch permission {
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
