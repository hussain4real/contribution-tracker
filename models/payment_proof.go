package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
)

const PaymentProofMorphType = "payment_proof"

type PaymentProof struct {
	model.Model

	ID                   int64                    `json:"id" db:"id"`
	FamilyID             int64                    `json:"family_id" db:"family_id"`
	FamilyMembershipID   int64                    `json:"family_membership_id" db:"family_membership_id"`
	SubmittedBy          int64                    `json:"submitted_by" db:"submitted_by"`
	TargetType           string                   `json:"target_type" db:"target_type,default"`
	CampaignObligationID *int64                   `json:"campaign_obligation_id" db:"campaign_obligation_id"`
	Amount               int64                    `json:"amount" db:"amount"`
	PaidAt               date.Date                `json:"paid_at" db:"paid_at"`
	Method               enums.PaymentMethod      `json:"method" db:"method"`
	Reference            *string                  `json:"reference" db:"reference"`
	Notes                *string                  `json:"notes" db:"notes"`
	Disk                 string                   `json:"disk" db:"disk,default"`
	Path                 string                   `json:"path" db:"path"`
	Filename             string                   `json:"filename" db:"filename"`
	MimeType             string                   `json:"mime_type" db:"mime_type"`
	Size                 int64                    `json:"size" db:"size"`
	SHA256               string                   `json:"sha256" db:"sha256"`
	IdempotencyKey       string                   `json:"idempotency_key" db:"idempotency_key"`
	Ready                bool                     `json:"ready" db:"ready,default"`
	Status               enums.PaymentProofStatus `json:"status" db:"status,default"`
	ReviewedBy           *int64                   `json:"reviewed_by" db:"reviewed_by"`
	ReviewedAt           *time.Time               `json:"reviewed_at" db:"reviewed_at"`
	RejectionReason      *string                  `json:"rejection_reason" db:"rejection_reason"`
	PaymentBatchID       *int64                   `json:"payment_batch_id" db:"payment_batch_id"`
	CreatedAt            time.Time                `json:"created_at" db:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at" db:"updated_at"`

	Family             *Family             `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Membership         *FamilyMembership   `json:"membership,omitzero" model:"belongs_to,foreign_key=family_membership_id"`
	Submitter          *User               `json:"submitter,omitzero" model:"belongs_to,foreign_key=submitted_by"`
	Reviewer           *User               `json:"reviewer,omitzero" model:"belongs_to,foreign_key=reviewed_by"`
	PaymentBatch       *PaymentBatch       `json:"payment_batch,omitzero" model:"belongs_to,foreign_key=payment_batch_id"`
	CampaignObligation *CampaignObligation `json:"campaign_obligation,omitzero" model:"belongs_to,foreign_key=campaign_obligation_id"`
}

func (PaymentProof) TableName() string {
	return "payment_proofs"
}

func (PaymentProof) MorphName() string {
	return PaymentProofMorphType
}
