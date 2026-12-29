package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type WhatsAppDirection string

const (
	WhatsAppPrivate                             = "private"
	WhatsAppDirectionInbound  WhatsAppDirection = "inbound"
	WhatsAppDirectionOutbound WhatsAppDirection = "outbound"
)

type WhatsAppMessage struct {
	model.Model

	ID           int64                    `json:"id" db:"id"`
	WAMessageID  *string                  `json:"wa_message_id" db:"wa_message_id"`
	Direction    WhatsAppDirection        `json:"direction" db:"direction"`
	From         *string                  `json:"from" db:"from"`
	To           *string                  `json:"to" db:"to"`
	Type         string                   `json:"type" db:"type,default"`
	Body         *string                  `json:"body" db:"body"`
	TemplateName *string                  `json:"template_name" db:"template_name"`
	Payload      *db.JSON[map[string]any] `json:"payload" db:"payload"`
	PendingReply *string                  `json:"-" db:"pending_assistant_reply"`
	Status       string                   `json:"status" db:"status,default"`
	ErrorCode    *string                  `json:"error_code" db:"error_code"`
	ErrorMessage *string                  `json:"error_message" db:"error_message"`
	FamilyID     *int64                   `json:"family_id" db:"family_id"`
	UserID       *int64                   `json:"user_id" db:"user_id"`
	WATimestamp  *time.Time               `json:"wa_timestamp" db:"wa_timestamp"`
	ReadAt       *time.Time               `json:"read_at" db:"read_at"`
	CreatedAt    time.Time                `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time                `json:"updated_at" db:"updated_at"`
}

func (WhatsAppMessage) TableName() string {
	return "whatsapp_messages"
}

func (m *WhatsAppMessage) IsInbound() bool {
	return m.Direction == WhatsAppDirectionInbound
}
