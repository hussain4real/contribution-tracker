package models

import (
	"time"

	"go.laravel.com/model"

	"app/enums"
)

const InvitationQueueLifetime = 15 * time.Minute

type FamilyInvitation struct {
	model.Model

	ID               int64                          `json:"id" db:"id"`
	FamilyID         int64                          `json:"family_id" db:"family_id"`
	Email            *string                        `json:"email" db:"email"`
	DeliveryStatus   *string                        `json:"delivery_status" db:"delivery_status"`
	DeliveryMethod   enums.InvitationDeliveryMethod `json:"delivery_method" db:"delivery_method,default"`
	WhatsappPhone    *string                        `json:"whatsapp_phone" db:"whatsapp_phone"`
	Role             enums.Role                     `json:"role" db:"role,default"`
	FamilyCategoryID *int64                         `json:"family_category_id" db:"family_category_id"`
	Token            string                         `json:"-" db:"token"`
	InvitedBy        *int64                         `json:"invited_by" db:"invited_by"`
	AcceptedAt       *time.Time                     `json:"accepted_at" db:"accepted_at"`
	ExpiresAt        time.Time                      `json:"expires_at" db:"expires_at"`
	CreatedAt        time.Time                      `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time                      `json:"updated_at" db:"updated_at"`

	Family         *Family         `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Inviter        *User           `json:"inviter,omitzero" model:"belongs_to,foreign_key=invited_by"`
	FamilyCategory *FamilyCategory `json:"family_category,omitzero" model:"belongs_to,foreign_key=family_category_id"`
}

func (m *FamilyMembership) CanInvite(role enums.Role) bool {
	if m == nil || m.IsArchived() || !role.Valid() {
		return false
	}
	can := func(permission enums.FamilyPermission) bool {
		if m.FamilyRoleID != nil {
			return m.FamilyRole != nil && m.FamilyRole.FamilyID == m.FamilyID && m.FamilyRole.HasPermission(permission)
		}
		return roleHasDefaultPermission(m.Role, permission)
	}
	return (can(enums.FamilyPermissionMembersManage) || can(enums.FamilyPermissionPaymentsRecord)) &&
		(role == enums.RoleMember || can(enums.FamilyPermissionRolesManage))
}

func (FamilyInvitation) TableName() string {
	return "family_invitations"
}

func (i FamilyInvitation) IsAccepted() bool {
	return i.AcceptedAt != nil
}

func (i FamilyInvitation) IsExpired(now time.Time) bool {
	return !i.IsAccepted() && !i.ExpiresAt.After(now)
}

func (i FamilyInvitation) IsPending(now time.Time) bool {
	return !i.IsAccepted() && i.ExpiresAt.After(now)
}

func (i FamilyInvitation) Contact() string {
	if i.DeliveryMethod == enums.InvitationDeliveryMethodWhatsApp {
		if i.WhatsappPhone != nil {
			return *i.WhatsappPhone
		}
		return ""
	}
	if i.Email != nil {
		return *i.Email
	}

	return ""
}

func PendingInvitations(now time.Time) func(*model.Builder[FamilyInvitation]) *model.Builder[FamilyInvitation] {
	return func(q *model.Builder[FamilyInvitation]) *model.Builder[FamilyInvitation] {
		return q.WhereNull("accepted_at").WhereGt("expires_at", now)
	}
}

func ExpiredInvitations(now time.Time) func(*model.Builder[FamilyInvitation]) *model.Builder[FamilyInvitation] {
	return func(q *model.Builder[FamilyInvitation]) *model.Builder[FamilyInvitation] {
		return q.WhereNull("accepted_at").WhereLe("expires_at", now)
	}
}
