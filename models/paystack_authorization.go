package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

type PaystackAuthorization struct {
	model.Model

	ID                         int64                   `json:"id" db:"id"`
	FamilyID                   int64                   `json:"family_id" db:"family_id"`
	FamilyMembershipID         int64                   `json:"family_membership_id" db:"family_membership_id"`
	UserID                     int64                   `json:"user_id" db:"user_id"`
	AuthorizationCodeEncrypted crypt.Encrypted[string] `json:"-" db:"authorization_code_encrypted"`
	AuthorizationEmail         string                  `json:"authorization_email" db:"authorization_email"`
	Signature                  *string                 `json:"signature" db:"signature"`
	CardType                   *string                 `json:"card_type" db:"card_type"`
	Last4                      *string                 `json:"last4" db:"last4"`
	ExpMonth                   *string                 `json:"exp_month" db:"exp_month"`
	ExpYear                    *string                 `json:"exp_year" db:"exp_year"`
	Bank                       *string                 `json:"bank" db:"bank"`
	Channel                    string                  `json:"channel" db:"channel,default"`
	Reusable                   bool                    `json:"reusable" db:"reusable,default"`
	RevokedAt                  *time.Time              `json:"revoked_at" db:"revoked_at"`
	LastUsedAt                 *time.Time              `json:"last_used_at" db:"last_used_at"`
	CreatedAt                  time.Time               `json:"created_at" db:"created_at"`
	UpdatedAt                  time.Time               `json:"updated_at" db:"updated_at"`

	Mandates []AutopayMandate `json:"mandates,omitzero" model:"has_many"`
}
