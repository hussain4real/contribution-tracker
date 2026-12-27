package features

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/feature"

	"app/models"
)

const globalScopeKey = ""

// AiAssistant enables the AI-powered assistant for family insights and chat.
var AiAssistant = feature.Define("ai-assistant", func(ctx context.Context, _ *models.User) (bool, error) {
	return isGloballyActiveByName(ctx, "ai-assistant")
}).ForGuests()

// PaystackAutopay enables Growth-plan members to opt into scheduled Paystack recurring charges.
var PaystackAutopay = feature.Define("paystack-autopay", func(ctx context.Context, _ *models.User) (bool, error) {
	return isGloballyActiveByName(ctx, "paystack-autopay")
}).ForGuests()

// PredictiveAnalytics enables officer-only advisory payment-risk insights when a validated model is active.
var PredictiveAnalytics = feature.Define("predictive-analytics", func(ctx context.Context, _ *models.User) (bool, error) {
	return isGloballyActiveByName(ctx, "predictive-analytics")
}).ForGuests()

var All = []feature.Definition{
	AiAssistant,
	PaystackAutopay,
	PredictiveAnalytics,
}

type Info struct {
	Key         string
	Name        string
	Description string
	Flag        *feature.Flag[*models.User, bool]
}

type FlagSummary struct {
	Key               string `json:"key"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	GlobalActive      bool   `json:"global_active"`
	ActiveOverrides   int    `json:"active_overrides"`
	InactiveOverrides int    `json:"inactive_overrides"`
	TotalOverrides    int    `json:"total_overrides"`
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

// IsActiveForUser reports whether flag is active for user (falling back to global default / guest scope for nil user).
func IsActiveForUser(ctx context.Context, user *models.User, flag *feature.Flag[*models.User, bool]) (bool, error) {
	return feature.For(user).Active(ctx, flag)
}

// IsGloballyActive reports the global default stored value for flag (scope = "").
func IsGloballyActive(ctx context.Context, flag *feature.Flag[*models.User, bool]) (bool, error) {
	return isGloballyActiveByName(ctx, flag.Name())
}

// ActivateForEveryone sets the global default (scope = "") to true and updates every already-stored scope.
func ActivateForEveryone(ctx context.Context, flag *feature.Flag[*models.User, bool]) error {
	if err := setGlobalDefault(ctx, flag.Name(), true); err != nil {
		return err
	}
	return feature.ForEveryone().Activate(ctx, flag)
}

// DeactivateForEveryone sets the global default (scope = "") to false and updates every already-stored scope.
func DeactivateForEveryone(ctx context.Context, flag *feature.Flag[*models.User, bool]) error {
	if err := setGlobalDefault(ctx, flag.Name(), false); err != nil {
		return err
	}
	return feature.ForEveryone().Deactivate(ctx, flag)
}

// ActivateForUser activates flag for a specific user override.
func ActivateForUser(ctx context.Context, user *models.User, flag *feature.Flag[*models.User, bool]) error {
	return feature.For(user).Activate(ctx, flag)
}

// DeactivateForUser deactivates flag for a specific user override.
func DeactivateForUser(ctx context.Context, user *models.User, flag *feature.Flag[*models.User, bool]) error {
	return feature.For(user).Deactivate(ctx, flag)
}

// Summary returns the global state and per-user override counts for flag.
func Summary(ctx context.Context, flag *feature.Flag[*models.User, bool]) (FlagSummary, error) {
	globalActive, err := IsGloballyActive(ctx, flag)
	if err != nil {
		return FlagSummary{}, err
	}

	type row struct {
		Scope string `db:"scope"`
		Value string `db:"value"`
	}
	rows, err := featureQuery(ctx).
		Select("scope", "value").
		WhereEq("name", flag.Name()).
		Where("scope", "!=", globalScopeKey).
		Where("scope", "!=", "__laravel_null").
		Where("scope", "!=", "__laravel_global").
		Get[row](ctx)
	if err != nil {
		return FlagSummary{}, err
	}

	summary := FlagSummary{
		Key:          flag.Name(),
		Name:         flag.Name(),
		GlobalActive: globalActive,
	}
	for _, info := range Registry {
		if info.Flag == flag || info.Key == flag.Name() {
			summary.Name = info.Name
			summary.Description = info.Description
			break
		}
	}

	for _, r := range rows {
		summary.TotalOverrides++
		if isStoredBoolActive(r.Value) {
			summary.ActiveOverrides++
		} else {
			summary.InactiveOverrides++
		}
	}

	return summary, nil
}

func isGloballyActiveByName(ctx context.Context, name string) (bool, error) {
	raw, err := featureQuery(ctx).
		WhereEq("name", name).
		WhereEq("scope", globalScopeKey).
		Value[string](ctx, "value")
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isStoredBoolActive(raw), nil
}

func setGlobalDefault(ctx context.Context, name string, active bool) error {
	raw := "false"
	if active {
		raw = "true"
	}
	now := date.Now(ctx)
	_, err := featureQuery(ctx).Upsert(
		ctx,
		[]db.Values{{
			"name":       name,
			"scope":      globalScopeKey,
			"value":      raw,
			"created_at": now,
			"updated_at": now,
		}},
		[]string{"name", "scope"},
		[]string{"value", "updated_at"},
	)
	return err
}

func featureQuery(ctx context.Context) *db.Query {
	cfg := config.From(ctx)
	table := cfg.Features.Table
	if table == "" {
		table = "features"
	}
	if cfg.Features.Connection != "" {
		ctx = db.Connection(ctx, cfg.Features.Connection)
	}
	return db.Table(table).On(db.From(ctx))
}

func isStoredBoolActive(raw string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	return trimmed != "" && trimmed != "false" && trimmed != "0" && trimmed != "null"
}
