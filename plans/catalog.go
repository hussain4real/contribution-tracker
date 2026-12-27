package plans

import (
	"slices"

	"app/models"
)

const (
	Free         = "free"
	Family       = "family"
	Growth       = "growth"
	Organization = "organization"

	BasicContributions = "basic_contributions"
	ManualPayments     = "manual_payments"
	OnlinePayments     = "online_payments"
	EmailReminders     = "email_reminders"
	WebPushReminders   = "web_push_reminders"
	Reports            = "reports"
	Exports            = "exports"
	Reconciliation     = "reconciliation"
	Campaigns          = "campaigns"
	PaymentProofs      = "payment_proofs"
	Disputes           = "disputes"
	Autopay            = "autopay"
	ExpenseApprovals   = "expense_approvals"
	AiAssistant        = "ai_assistant"
	WhatsappReminders  = "whatsapp_reminders"
	WhatsappMessaging  = "whatsapp_messaging"
	PrioritySupport    = "priority_support"
	Branches           = "branches"
	CustomRoles        = "custom_roles"

	FreeMemberLimit         int64 = 5
	FamilyMemberLimit       int64 = 25
	GrowthMemberLimit       int64 = 75
	OrganizationMemberLimit int64 = 250
)

var freeFeatures = []string{
	BasicContributions,
	ManualPayments,
}

var allPaidFeatures = []string{
	BasicContributions,
	ManualPayments,
	OnlinePayments,
	EmailReminders,
	WebPushReminders,
	WhatsappReminders,
	WhatsappMessaging,
	Reports,
	Exports,
	Reconciliation,
	Campaigns,
	PaymentProofs,
	Disputes,
	Autopay,
	ExpenseApprovals,
	AiAssistant,
	PrioritySupport,
	Branches,
	CustomRoles,
}

// FreeFeatures returns a copy of the feature slugs included in the free plan.
func FreeFeatures() []string {
	return slices.Clone(freeFeatures)
}

// AllPaidFeatures returns a copy of all feature slugs included in paid plans.
func AllPaidFeatures() []string {
	return slices.Clone(allPaidFeatures)
}

// FamilyFeatures returns a copy of the feature slugs included in the family plan.
func FamilyFeatures() []string {
	return slices.Clone(allPaidFeatures)
}

// GrowthFeatures returns a copy of the feature slugs included in the growth plan.
func GrowthFeatures() []string {
	return slices.Clone(allPaidFeatures)
}

// FeatureLabels returns human-readable labels for all plan feature keys.
func FeatureLabels() map[string]string {
	return map[string]string{
		BasicContributions: "Monthly Contributions",
		ManualPayments:     "Manual Payment Recording",
		OnlinePayments:     "Online Payments",
		EmailReminders:     "Email Reminders",
		WebPushReminders:   "Browser Push Reminders",
		Reports:            "Financial Reports",
		Exports:            "CSV Exports",
		Reconciliation:     "Bank Reconciliation",
		Campaigns:          "Campaigns & Special Contributions",
		PaymentProofs:      "Payment Proofs",
		Disputes:           "Member Disputes",
		Autopay:            "Scheduled Autopay",
		ExpenseApprovals:   "Expense Approvals & Templates",
		AiAssistant:        "AI Agent & Report Summaries",
		WhatsappReminders:  "WhatsApp Reminders",
		WhatsappMessaging:  "WhatsApp Inbox & Replies",
		PrioritySupport:    "Priority Support",
		Branches:           "Branches & Multi-Site Scoping",
		CustomRoles:        "Custom Roles & Permissions",
	}
}

// MonthlyAIRequestLimit returns the monthly AI request quota for a plan slug, or nil if unlimited/unknown.
func MonthlyAIRequestLimit(slug string) *int {
	var v int
	switch slug {
	case Free:
		v = 0
	case Family:
		v = 100
	case Growth:
		v = 300
	case Organization:
		v = 1000
	default:
		return nil
	}
	return &v
}

// MonthlyWhatsAppMessageLimit returns the monthly WhatsApp message quota for a plan slug, or nil if unlimited/unknown.
func MonthlyWhatsAppMessageLimit(slug string) *int {
	var v int
	switch slug {
	case Free:
		v = 0
	case Family:
		v = 100
	case Growth:
		v = 300
	case Organization:
		v = 1000
	default:
		return nil
	}
	return &v
}

// SubscriptionCardMeta holds presentation metadata for a platform plan card.
type SubscriptionCardMeta struct {
	Audience      string `json:"audience"`
	Summary       string `json:"summary"`
	IsRecommended bool   `json:"is_recommended"`
}

// SubscriptionCardMetadata returns card metadata indexed by plan slug.
func SubscriptionCardMetadata() map[string]SubscriptionCardMeta {
	return map[string]SubscriptionCardMeta{
		Free: {
			Audience:      "Small groups testing a shared ledger",
			Summary:       "Track obligations, categories, manual payments, and member balances for up to 5 members.",
			IsRecommended: false,
		},
		Family: {
			Audience:      "Active family funds (free for 6 months for every new family)",
			Summary:       "Includes every feature for up to 25 members, plus 100 AI requests and 100 WhatsApp messages per month.",
			IsRecommended: true,
		},
		Growth: {
			Audience:      "Extended families and growing groups",
			Summary:       "Includes every feature for up to 75 members, plus 300 AI requests and 300 WhatsApp messages per month.",
			IsRecommended: false,
		},
		Organization: {
			Audience:      "Associations, NGOs, churches, and alumni groups",
			Summary:       "Includes every feature for up to 250 members, plus 1,000 AI requests and 1,000 WhatsApp messages per month.",
			IsRecommended: false,
		},
	}
}

// SubscriptionCardData is the serialized view model for a plan option.
type SubscriptionCardData struct {
	ID                      int64    `json:"id"`
	Name                    string   `json:"name"`
	Slug                    string   `json:"slug"`
	Price                   int64    `json:"price"`
	FormattedPrice          string   `json:"formatted_price"`
	MaxMembers              *int64   `json:"max_members"`
	MonthlyAIRequests       *int     `json:"monthly_ai_requests"`
	MonthlyWhatsAppMessages *int     `json:"monthly_whatsapp_messages"`
	Features                []string `json:"features"`
	IsCurrent               bool     `json:"is_current"`
	Audience                string   `json:"audience"`
	Summary                 string   `json:"summary"`
	IsRecommended           bool     `json:"is_recommended"`
}

// SubscriptionCard builds the subscription card payload for a platform plan.
func SubscriptionCard(plan models.PlatformPlan, currentPlan *models.PlatformPlan) SubscriptionCardData {
	meta, ok := SubscriptionCardMetadata()[plan.Slug]
	if !ok {
		meta = SubscriptionCardMeta{
			Audience:      "FamilyFunds workspace",
			Summary:       "A custom package configured by the platform team.",
			IsRecommended: false,
		}
	}

	features := []string{}
	if plan.Features != nil && plan.Features.V != nil {
		features = slices.Clone(plan.Features.V)
	}

	isCurrent := currentPlan != nil && currentPlan.ID == plan.ID

	return SubscriptionCardData{
		ID:                      plan.ID,
		Name:                    plan.Name,
		Slug:                    plan.Slug,
		Price:                   plan.Price,
		FormattedPrice:          plan.FormattedPrice(),
		MaxMembers:              plan.MaxMembers,
		MonthlyAIRequests:       MonthlyAIRequestLimit(plan.Slug),
		MonthlyWhatsAppMessages: MonthlyWhatsAppMessageLimit(plan.Slug),
		Features:                features,
		IsCurrent:               isCurrent,
		Audience:                meta.Audience,
		Summary:                 meta.Summary,
		IsRecommended:           meta.IsRecommended,
	}
}
