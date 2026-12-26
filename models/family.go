package models

import (
	"context"
	"errors"
	"regexp"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/model"
)

var (
	ErrFamilyHasFinancialHistory = errors.New("a family with financial history cannot be deleted")
	ErrInvalidReminderSettings   = errors.New("invalid family contribution reminder settings")

	reminderTimePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

type FamilyReminderSettings struct {
	ReminderDay int      `json:"reminder_day"`
	FollowUpDay int      `json:"follow_up_day"`
	Time        string   `json:"time"`
	Channels    []string `json:"channels"`
}

func DefaultFamilyReminderSettings() FamilyReminderSettings {
	return FamilyReminderSettings{
		ReminderDay: 25,
		FollowUpDay: 28,
		Time:        "08:00",
		Channels:    []string{"mail", "whatsapp", "webpush"},
	}
}

type Family struct {
	model.Model

	ID                             int64                    `json:"id" db:"id"`
	Name                           string                   `json:"name" db:"name"`
	Slug                           string                   `json:"slug" db:"slug"`
	Currency                       string                   `json:"currency" db:"currency,default"`
	DueDay                         int64                    `json:"due_day" db:"due_day,default"`
	BankName                       *string                  `json:"bank_name" db:"bank_name"`
	AccountName                    *string                  `json:"account_name" db:"account_name"`
	AccountNumber                  *string                  `json:"account_number" db:"account_number"`
	BankCode                       *string                  `json:"bank_code" db:"bank_code"`
	PaystackSubaccountCode         *string                  `json:"paystack_subaccount_code" db:"paystack_subaccount_code"`
	PaystackCustomerCode           *string                  `json:"paystack_customer_code" db:"paystack_customer_code"`
	PaystackSubscriptionCode       *string                  `json:"paystack_subscription_code" db:"paystack_subscription_code"`
	PaystackSubscriptionEmailToken *string                  `json:"paystack_subscription_email_token" db:"paystack_subscription_email_token"`
	SubscriptionStatus             string                   `json:"subscription_status" db:"subscription_status,default"`
	CurrentPeriodEnd               *time.Time               `json:"current_period_end" db:"current_period_end"`
	PlatformPlanID                 *int64                   `json:"platform_plan_id" db:"platform_plan_id"`
	PlatformPlanOverrideID         *int64                   `json:"platform_plan_override_id" db:"platform_plan_override_id"`
	TrialStartedAt                 *time.Time               `json:"trial_started_at" db:"trial_started_at"`
	TrialEndsAt                    *time.Time               `json:"trial_ends_at" db:"trial_ends_at"`
	DetailsReviewedAt              *time.Time               `json:"details_reviewed_at" db:"details_reviewed_at"`
	ContributionRulesReviewedAt    *time.Time               `json:"contribution_rules_reviewed_at" db:"contribution_rules_reviewed_at"`
	MaxMembers                     *int64                   `json:"max_members" db:"max_members"`
	SuspendedAt                    *time.Time               `json:"suspended_at" db:"suspended_at"`
	ArchivedAt                     *time.Time               `json:"archived_at" db:"archived_at"`
	ArchivedBy                     *int64                   `json:"archived_by" db:"archived_by"`
	ArchiveReason                  *string                  `json:"archive_reason" db:"archive_reason"`
	PurgeAfter                     *time.Time               `json:"purge_after" db:"purge_after"`
	LegalHoldAt                    *time.Time               `json:"legal_hold_at" db:"legal_hold_at"`
	LegalHoldBy                    *int64                   `json:"legal_hold_by" db:"legal_hold_by"`
	LegalHoldReason                *string                  `json:"legal_hold_reason" db:"legal_hold_reason"`
	ReminderSettings               *db.JSON[map[string]any] `json:"reminder_settings" db:"reminder_settings"`
	MemberFinancialVisibility      string                   `json:"member_financial_visibility" db:"member_financial_visibility,default"`
	BranchesEnabled                bool                     `json:"branches_enabled" db:"branches_enabled,default"`
	ExpenseApprovalSettings        *db.JSON[map[string]any] `json:"expense_approval_settings" db:"expense_approval_settings"`
	CreatedBy                      *int64                   `json:"created_by" db:"created_by"`
	CreatedAt                      time.Time                `json:"created_at" db:"created_at"`
	UpdatedAt                      time.Time                `json:"updated_at" db:"updated_at"`

	Owner                *User              `json:"owner,omitzero" model:"belongs_to,foreign_key=created_by"`
	PlatformPlan         *PlatformPlan      `json:"platform_plan,omitzero" model:"belongs_to,foreign_key=platform_plan_id"`
	PlatformPlanOverride *PlatformPlan      `json:"platform_plan_override,omitzero" model:"belongs_to,foreign_key=platform_plan_override_id"`
	Members              []User             `json:"members,omitzero" model:"belongs_to_many,table=family_members,parent_column=family_id,related_column=user_id"`
	Memberships          []FamilyMembership `json:"memberships,omitzero" model:"has_many,foreign_key=family_id"`
	Categories           []FamilyCategory   `json:"categories,omitzero" model:"has_many,foreign_key=family_id"`
	Goals                []FamilyGoal       `json:"goals,omitzero" model:"has_many,foreign_key=family_id"`
	Branches             []FamilyBranch     `json:"branches,omitzero" model:"has_many,foreign_key=family_id"`
	FamilyRoles          []FamilyRole       `json:"family_roles,omitzero" model:"has_many,foreign_key=family_id"`
	Contributions        []Contribution     `json:"contributions,omitzero" model:"has_many,foreign_key=family_id"`
	PaymentBatches       []PaymentBatch     `json:"payment_batches,omitzero" model:"has_many,foreign_key=family_id"`
	FundAdjustments      []FundAdjustment   `json:"fund_adjustments,omitzero" model:"has_many,foreign_key=family_id"`
	Invitations          []FamilyInvitation `json:"invitations,omitzero" model:"has_many,foreign_key=family_id"`
	Households           []Household        `json:"households,omitzero" model:"has_many,foreign_key=family_id"`
	PaymentProofs        []PaymentProof     `json:"payment_proofs,omitzero" model:"has_many,foreign_key=family_id"`
	PaymentDisputes      []PaymentDispute   `json:"payment_disputes,omitzero" model:"has_many,foreign_key=family_id"`
	MembersCount         *int               `json:"members_count,omitzero" model:"count"`
}

func (Family) TableName() string {
	return "families"
}

func (Family) RouteKeyName() string {
	return "slug"
}

func (f Family) FeatureScope() string {
	return feature.KeyOf("Family", f.ID)
}

func (f Family) IsSuspended() bool {
	return f.SuspendedAt != nil
}

func (f Family) IsArchived() bool {
	return f.ArchivedAt != nil
}

func (f Family) IsOnLegalHold() bool {
	return f.LegalHoldAt != nil
}

func (f Family) HasPaystackSubaccount() bool {
	return f.PaystackSubaccountCode != nil && *f.PaystackSubaccountCode != ""
}

func (f Family) HasActiveSubscription() bool {
	return f.SubscriptionStatus == "active"
}

func (f Family) HasBankDetails() bool {
	return f.BankCode != nil && *f.BankCode != "" &&
		f.AccountNumber != nil && *f.AccountNumber != ""
}

func (f Family) ReminderSettingsForMonth(month string) (FamilyReminderSettings, error) {
	if f.ReminderSettings == nil || f.ReminderSettings.V == nil {
		return DefaultFamilyReminderSettings(), nil
	}

	root := f.ReminderSettings.V
	var revisions []map[string]any
	if rawHistory, ok := root["history"].([]any); ok {
		for _, item := range rawHistory {
			if m, ok := item.(map[string]any); ok {
				revisions = append(revisions, m)
			}
		}
	}
	revisions = append(revisions, root)

	var selected map[string]any
	selectedFrom := ""
	for _, rev := range revisions {
		eff, ok := rev["effective_from"].(string)
		if !ok || eff > month {
			continue
		}
		if selected == nil || eff > selectedFrom {
			selected = rev
			selectedFrom = eff
		}
	}

	if selected == nil {
		return DefaultFamilyReminderSettings(), nil
	}

	reminderDay, ok1 := asInt(selected["reminder_day"])
	followUpDay, ok2 := asInt(selected["follow_up_day"])
	timeStr, ok3 := selected["time"].(string)
	rawChannels, ok4 := selected["channels"].([]any)
	if !ok1 || !ok2 || !ok3 || !ok4 ||
		reminderDay < 1 || reminderDay > 28 ||
		followUpDay <= reminderDay || followUpDay > 28 ||
		!reminderTimePattern.MatchString(timeStr) {
		return FamilyReminderSettings{}, ErrInvalidReminderSettings
	}

	channels := make([]string, 0, len(rawChannels))
	for _, c := range rawChannels {
		ch, ok := c.(string)
		if !ok || (ch != "mail" && ch != "whatsapp" && ch != "webpush") {
			return FamilyReminderSettings{}, ErrInvalidReminderSettings
		}
		channels = append(channels, ch)
	}

	return FamilyReminderSettings{
		ReminderDay: reminderDay,
		FollowUpDay: followUpDay,
		Time:        timeStr,
		Channels:    channels,
	}, nil
}

func (f *Family) Deleting(ctx context.Context) error {
	if has, err := model.Query[Contribution]().WhereEq("family_id", f.ID).Exists(ctx); err != nil {
		return err
	} else if has {
		return ErrFamilyHasFinancialHistory
	}
	if has, err := model.Query[PaymentBatch]().WhereEq("family_id", f.ID).Exists(ctx); err != nil {
		return err
	} else if has {
		return ErrFamilyHasFinancialHistory
	}
	if has, err := model.Query[FundAdjustment]().WhereEq("family_id", f.ID).Exists(ctx); err != nil {
		return err
	} else if has {
		return ErrFamilyHasFinancialHistory
	}

	return nil
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}
