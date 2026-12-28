package models

import (
	"time"

	"go.laravel.com/model"
)

type PaymentDisputeMessage struct {
	model.Model

	ID               int64     `json:"id" db:"id"`
	PaymentDisputeID int64     `json:"payment_dispute_id" db:"payment_dispute_id"`
	FamilyID         int64     `json:"family_id" db:"family_id"`
	AuthorID         int64     `json:"author_id" db:"author_id"`
	Body             string    `json:"body" db:"body"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`

	Dispute *PaymentDispute `json:"dispute,omitzero" model:"belongs_to,foreign_key=payment_dispute_id"`
	Family  *Family         `json:"family,omitzero" model:"belongs_to,foreign_key=family_id"`
	Author  *User           `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

func (PaymentDisputeMessage) TableName() string {
	return "payment_dispute_messages"
}
