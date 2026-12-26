package models

import (
	"time"

	"go.laravel.com/model"

	"app/enums"
)

const PaymentDisputeMorphType = "payment_dispute"

type PaymentDispute struct {
	model.Model

	ID                 int64               `json:"id" db:"id"`
	FamilyID           int64               `json:"family_id" db:"family_id"`
	FamilyMembershipID int64               `json:"family_membership_id" db:"family_membership_id"`
	OpenedBy           int64               `json:"opened_by" db:"opened_by"`
	DisputableType     string              `json:"disputable_type" db:"disputable_type"`
	DisputableID       int64               `json:"disputable_id" db:"disputable_id"`
	Subject            string              `json:"subject" db:"subject"`
	Description        string              `json:"description" db:"description"`
	Status             enums.DisputeStatus `json:"status" db:"status,default"`
	ResolutionNote     *string             `json:"resolution_note" db:"resolution_note"`
	ResolvedBy         *int64              `json:"resolved_by" db:"resolved_by"`
	ResolvedAt         *time.Time          `json:"resolved_at" db:"resolved_at"`
	CreatedAt          time.Time           `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at" db:"updated_at"`

	Family     *Family                 `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Membership *FamilyMembership       `json:"membership,omitzero" model:"belongs_to,foreign_key=family_membership_id"`
	Opener     *User                   `json:"opener,omitzero" model:"belongs_to,foreign_key=opened_by"`
	Resolver   *User                   `json:"resolver,omitzero" model:"belongs_to,foreign_key=resolved_by"`
	Messages   []PaymentDisputeMessage `json:"messages,omitzero" model:"has_many,foreign_key=payment_dispute_id"`
}

func (PaymentDispute) TableName() string {
	return "payment_disputes"
}

func (PaymentDispute) MorphName() string {
	return PaymentDisputeMorphType
}

func (d PaymentDispute) IsClosed() bool {
	return d.Status.IsClosed()
}
