package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Passkey struct {
	model.Model

	ID           int64                   `json:"id" db:"id"`
	UserID       int64                   `json:"user_id" db:"user_id"`
	Name         string                  `json:"name" db:"name"`
	CredentialID string                  `json:"credential_id" db:"credential_id"`
	Credential   db.JSON[map[string]any] `json:"credential" db:"credential"`
	LastUsedAt   *time.Time              `json:"last_used_at" db:"last_used_at"`
	CreatedAt    time.Time               `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at" db:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to,foreign_key=user_id"`
}

func (Passkey) TableName() string {
	return "passkeys"
}
