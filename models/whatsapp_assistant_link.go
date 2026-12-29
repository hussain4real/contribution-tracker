package models

import (
	"time"

	"go.laravel.com/model"
)

type WhatsAppAssistantLink struct {
	model.Model

	ID                   int64      `json:"id" db:"id"`
	UserID               int64      `json:"user_id" db:"user_id"`
	FamilyID             int64      `json:"family_id" db:"family_id"`
	Phone                string     `json:"-" db:"phone"`
	VerifiedAt           time.Time  `json:"-" db:"verified_at"`
	CodeHash             *string    `json:"-" db:"code_hash"`
	Attempts             int        `json:"-" db:"attempts"`
	LinkedAt             *time.Time `json:"linked_at" db:"linked_at"`
	ExpiresAt            *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	PendingTransaction   *string    `json:"-" db:"pending_transaction"`
	TransactionExpiresAt *time.Time `json:"-" db:"transaction_expires_at"`
	CreatedAt            time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at" db:"updated_at"`
}

func (WhatsAppAssistantLink) TableName() string {
	return "whatsapp_assistant_links"
}
