package models

import (
	"fmt"
	"regexp"
	"time"

	"go.laravel.com/model"
)

var providerErrorCodePattern = regexp.MustCompile(`^[0-9]{1,12}$`)

type ContributionReminderDelivery struct {
	model.Model

	ID                int64      `json:"id" db:"id"`
	ContributionID    int64      `json:"contribution_id" db:"contribution_id"`
	ReminderType      string     `json:"reminder_type" db:"reminder_type"`
	Channel           string     `json:"channel" db:"channel"`
	Status            string     `json:"status" db:"status"`
	ProviderMessageID *string    `json:"provider_message_id" db:"provider_message_id"`
	AttemptedAt       *time.Time `json:"attempted_at" db:"attempted_at"`
	AcceptedAt        *time.Time `json:"accepted_at" db:"accepted_at"`
	FailedAt          *time.Time `json:"failed_at" db:"failed_at"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`

	Contribution *Contribution `json:"contribution,omitzero" model:"belongs_to,foreign_key=contribution_id"`
}

func (ContributionReminderDelivery) TableName() string {
	return "contribution_reminder_deliveries"
}

func (d ContributionReminderDelivery) DisplayStatus(providerStatus string) string {
	return deliveryDisplayStatus(d.Channel, d.Status, providerStatus)
}

func (d ContributionReminderDelivery) FailureReason(providerStatus, errorCode string) string {
	return deliveryFailureReason(d.DisplayStatus(providerStatus), errorCode)
}

func deliveryDisplayStatus(channel, status, providerStatus string) string {
	if channel == "whatsapp" {
		switch providerStatus {
		case "delivered", "read":
			return "delivered"
		case "failed":
			return "failed"
		}
	}
	if status == "failed" {
		return "unconfirmed"
	}

	return status
}

func deliveryFailureReason(displayStatus, errorCode string) string {
	if displayStatus == "unconfirmed" {
		return "The delivery attempt did not complete. Check the recipient details and provider before retrying."
	}
	if displayStatus != "failed" {
		return ""
	}
	if providerErrorCodePattern.MatchString(errorCode) {
		return fmt.Sprintf("WhatsApp reported delivery error %s.", errorCode)
	}

	return "WhatsApp reported that delivery failed."
}
