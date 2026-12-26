package features

import (
	"context"

	"go.laravel.com/feature"
)

// AiAssistant enables the AI-powered assistant for family insights and chat.
var AiAssistant = feature.Define("ai-assistant", func(context.Context, feature.Global) (bool, error) {
	return false, nil
})

// PaystackAutopay enables Growth-plan members to opt into scheduled Paystack recurring charges.
var PaystackAutopay = feature.Define("paystack-autopay", func(context.Context, feature.Global) (bool, error) {
	return false, nil
})

// PredictiveAnalytics enables officer-only advisory payment-risk insights when a validated model is active.
var PredictiveAnalytics = feature.Define("predictive-analytics", func(context.Context, feature.Global) (bool, error) {
	return false, nil
})

var All = []feature.Definition{
	AiAssistant,
	PaystackAutopay,
	PredictiveAnalytics,
}

type Info struct {
	Key         string
	Name        string
	Description string
	Flag        feature.Definition
}

var Registry = []Info{
	{
		Key:         "ai-assistant",
		Name:        "AI Assistant",
		Description: "Enables the AI-powered assistant for family insights and chat.",
		Flag:        AiAssistant,
	},
	{
		Key:         "predictive-analytics",
		Name:        "Predictive Analytics",
		Description: "Enables officer-only advisory payment-risk insights when a validated model is active.",
		Flag:        PredictiveAnalytics,
	},
	{
		Key:         "paystack-autopay",
		Name:        "Paystack Autopay",
		Description: "Enables Growth-plan members to opt into scheduled Paystack recurring charges.",
		Flag:        PaystackAutopay,
	},
}
