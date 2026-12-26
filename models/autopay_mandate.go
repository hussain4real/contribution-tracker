package models

import (
	"time"

	"go.laravel.com/model"

	"app/enums"
)

const AutopayMandateMorphType = "autopay_mandate"

type AutopayMandate struct {
	model.Model

	ID                      int64                     `json:"id" db:"id"`
	FamilyID                int64                     `json:"family_id" db:"family_id"`
	FamilyMembershipID      int64                     `json:"family_membership_id" db:"family_membership_id"`
	UserID                  int64                     `json:"user_id" db:"user_id"`
	PaystackAuthorizationID int64                     `json:"paystack_authorization_id" db:"paystack_authorization_id"`
	Status                  enums.AutopayStatus       `json:"status" db:"status,default"`
	AmountPolicy            enums.AutopayAmountPolicy `json:"amount_policy" db:"amount_policy,default"`
	FixedAmount             *int64                    `json:"fixed_amount" db:"fixed_amount"`
	MaxChargeAmount         int64                     `json:"max_charge_amount" db:"max_charge_amount"`
	ChargeDayOfMonth        int                       `json:"charge_day_of_month" db:"charge_day_of_month,default"`
	NextAttemptAt           *time.Time                `json:"next_attempt_at" db:"next_attempt_at"`
	ConsecutiveFailures     int                       `json:"consecutive_failures" db:"consecutive_failures,default"`
	ConsentVersion          string                    `json:"consent_version" db:"consent_version,default"`
	ConsentedAt             time.Time                 `json:"consented_at" db:"consented_at"`
	ConsentIP               *string                   `json:"consent_ip" db:"consent_ip"`
	ConsentUserAgent        *string                   `json:"consent_user_agent" db:"consent_user_agent"`
	PausedAt                *time.Time                `json:"paused_at" db:"paused_at"`
	CancelledAt             *time.Time                `json:"cancelled_at" db:"cancelled_at"`
	CreatedAt               time.Time                 `json:"created_at" db:"created_at"`
	UpdatedAt               time.Time                 `json:"updated_at" db:"updated_at"`

	Authorization *PaystackAuthorization `json:"authorization,omitzero" model:"belongs_to,foreign_key=paystack_authorization_id"`
	ConsentEvents []AutopayConsentEvent  `json:"consent_events,omitzero" model:"has_many"`
	Attempts      []AutopayAttempt       `json:"attempts,omitzero" model:"has_many"`
}
