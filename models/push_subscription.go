package models

import (
	"time"

	"go.laravel.com/model"
)

type PushSubscription struct {
	model.Model

	ID               int64     `json:"id" db:"id"`
	SubscribableType string    `json:"subscribable_type" db:"subscribable_type"`
	SubscribableID   int64     `json:"subscribable_id" db:"subscribable_id"`
	Endpoint         string    `json:"endpoint" db:"endpoint"`
	PublicKey        *string   `json:"public_key" db:"public_key"`
	AuthToken        *string   `json:"-" db:"auth_token"`
	ContentEncoding  *string   `json:"content_encoding" db:"content_encoding"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
}

func (PushSubscription) TableName() string {
	return "push_subscriptions"
}

func RegisteredPushDevices(userID int64) *model.Builder[PushSubscription] {
	return model.Query[PushSubscription]().
		WhereEq("subscribable_type", model.MorphName[User]()).
		WhereEq("subscribable_id", userID).
		WhereNe("public_key", "").
		WhereNe("auth_token", "")
}
