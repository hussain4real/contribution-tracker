package models

import (
	"time"
	"uuid"

	"go.laravel.com/model"
)

type Notification struct {
	model.Model

	ID             uuid.UUID  `json:"id" db:"id"`
	Type           string     `json:"type" db:"type"`
	NotifiableType string     `json:"notifiable_type" db:"notifiable_type"`
	NotifiableID   int64      `json:"notifiable_id" db:"notifiable_id"`
	Data           string     `json:"data" db:"data"`
	ReadAt         *time.Time `json:"read_at" db:"read_at"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at"`
}

func (Notification) TableName() string {
	return "notifications"
}

func (n Notification) IsRead() bool {
	return n.ReadAt != nil
}

func (n Notification) IsUnread() bool {
	return n.ReadAt == nil
}
