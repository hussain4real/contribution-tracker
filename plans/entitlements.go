package plans

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// TrialWindow holds the start and end timestamps of a new family trial.
type TrialWindow struct {
	TrialStartedAt time.Time
	TrialEndsAt    time.Time
}

// TrialInfo describes a family's trial state for display and entitlement resolution.
type TrialInfo struct {
	Active       bool   `json:"active"`
	EndsAt       string `json:"ends_at"`
	FallbackPlan string `json:"fallback_plan"`
}

// Entitlements is the resolved plan entitlement snapshot for a family.
// Configured distinguishes "no plan or trial resolved" from "a plan resolved with an explicit feature list"
// so non-strict middleware can preserve legacy pass-through while strict routes fail closed.
type Entitlements struct {
	Plan          *models.PlatformPlan `json:"plan"`
	Features      []string             `json:"features"`
	MaxMembers    *int64               `json:"max_members"`
	Inactive      bool                 `json:"inactive"`
	Configured    bool                 `json:"configured"`
	EffectiveSlug *string              `json:"effective_slug"`
	Trial         *TrialInfo           `json:"trial"`
}

// NewTrial returns a 6-month (no-overflow) UTC trial window starting at date.Now(ctx).
func NewTrial(ctx context.Context) TrialWindow {
	return NewTrialAt(date.Now(ctx).UTC())
}

// NewTrialAt returns a 6-month (no-overflow) UTC trial window starting at started.
func NewTrialAt(started time.Time) TrialWindow {
	s := started.UTC()
	return TrialWindow{
		TrialStartedAt: s,
		TrialEndsAt:    addMonthsNoOverflow(s, 6),
	}
}

func addMonthsNoOverflow(t time.Time, months int) time.Time {
	year, month, day := t.Date()
	totalMonths := int(month) - 1 + months
	targetYear := year + totalMonths/12
	targetMonthIdx := totalMonths % 12
	if targetMonthIdx < 0 {
		targetMonthIdx += 12
		targetYear--
	}
	targetMonth := time.Month(targetMonthIdx + 1)

	// Last day of targetMonth: day 0 of the following month.
	lastDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}

	return time.Date(targetYear, targetMonth, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// ForFamily resolves the effective entitlements for the given family.
func ForFamily(ctx context.Context, family *models.Family) (Entitlements, error) {
	if family == nil {
		return Entitlements{Features: []string{}}, nil
	}

	override, err := loadPlan(ctx, family.PlatformPlanOverride, family.PlatformPlanOverrideID)
	if err != nil {
		return Entitlements{}, err
	}
	if override != nil {
		slug := override.Slug
		return Entitlements{
			Plan:          override,
			Features:      planFeatures(override),
			MaxMembers:    override.MaxMembers,
			Inactive:      false,
			Configured:    true,
			EffectiveSlug: &slug,
			Trial:         nil,
		}, nil
	}

	plan, err := resolveBasePlan(ctx, family)
	if err != nil {
		return Entitlements{}, err
	}

	now := date.Now(ctx).UTC()
	trial := buildTrialInfo(family, plan, now)
	inactive := plan != nil && plan.IsPaid() && (family.SubscriptionStatus == "cancelled" || family.SubscriptionStatus == "past_due")

	var features []string
	var limit *int64
	var effectiveSlug *string
	if plan != nil {
		features = planFeatures(plan)
		limit = plan.MaxMembers
		s := plan.Slug
		effectiveSlug = &s
	} else {
		features = []string{}
	}

	if trial != nil && (inactive || (plan != nil && plan.IsPaid() && !family.HasActiveSubscription())) {
		freePlan, err := findActivePlanBySlug(ctx, Free)
		if err != nil {
			return Entitlements{}, err
		}
		plan = freePlan
		if freePlan != nil {
			features = planFeatures(freePlan)
			limit = freePlan.MaxMembers
		} else {
			features = FreeFeatures()
			lim := FreeMemberLimit
			limit = &lim
		}
		s := Free
		effectiveSlug = &s
		inactive = false
	}

	if trial != nil && trial.Active {
		trialPlan, err := findPlanBySlug(ctx, Family)
		if err != nil {
			return Entitlements{}, err
		}
		trialFeatures := FamilyFeatures()
		trialLimit := FamilyMemberLimit
		var trialLimitPtr *int64 = &trialLimit
		if trialPlan != nil {
			if trialPlan.Features != nil && trialPlan.Features.V != nil {
				trialFeatures = trialPlan.Features.V
			}
			trialLimitPtr = trialPlan.MaxMembers
		}

		features = uniqueStrings(append(slices.Clone(features), trialFeatures...))
		if trialLimitPtr == nil || (plan != nil && limit == nil) {
			limit = nil
		} else {
			var current int64
			if limit != nil {
				current = *limit
			}
			if *trialLimitPtr > current {
				current = *trialLimitPtr
			}
			limit = &current
		}

		if effectiveSlug == nil || *effectiveSlug == Free {
			s := Family
			effectiveSlug = &s
		}
	} else if trial != nil && plan == nil {
		features = FreeFeatures()
		lim := FreeMemberLimit
		limit = &lim
		s := Free
		effectiveSlug = &s
	}

	return Entitlements{
		Plan:          plan,
		Features:      features,
		MaxMembers:    limit,
		Inactive:      inactive,
		Configured:    plan != nil || trial != nil,
		EffectiveSlug: effectiveSlug,
		Trial:         trial,
	}, nil
}

// Allows checks whether the family is entitled to the given feature.
// Preserves legacy pass-through when no plan or trial is configured.
func Allows(ctx context.Context, family *models.Family, feature string) (bool, error) {
	ent, err := ForFamily(ctx, family)
	if err != nil {
		return false, err
	}

	return AllowsFrom(ent, feature), nil
}

// AllowsFrom evaluates feature access from an already-resolved Entitlements snapshot.
func AllowsFrom(ent Entitlements, feature string) bool {
	if !ent.Configured {
		return true
	}
	return !ent.Inactive && slices.Contains(ent.Features, feature)
}

// AllowsStrict evaluates feature access in fail-closed mode: if no plan or trial resolved, returns false.
func AllowsStrict(ent Entitlements, feature string) bool {
	if !ent.Configured || ent.Inactive {
		return false
	}
	return slices.Contains(ent.Features, feature)
}

// MonthlyAILimit returns the family's monthly AI request quota, or nil when unlimited/unconfigured.
func MonthlyAILimit(ctx context.Context, family *models.Family) (*int, error) {
	ent, err := ForFamily(ctx, family)
	if err != nil {
		return nil, err
	}
	if !ent.Configured || ent.Inactive || ent.EffectiveSlug == nil {
		return nil, nil
	}
	return MonthlyAIRequestLimit(*ent.EffectiveSlug), nil
}

// MonthlyWhatsAppLimit returns the family's monthly WhatsApp message quota, or nil when unlimited/unconfigured.
func MonthlyWhatsAppLimit(ctx context.Context, family *models.Family) (*int, error) {
	ent, err := ForFamily(ctx, family)
	if err != nil {
		return nil, err
	}
	if !ent.Configured || ent.Inactive || ent.EffectiveSlug == nil {
		return nil, nil
	}
	return MonthlyWhatsAppMessageLimit(*ent.EffectiveSlug), nil
}

// MonthlyAIUsage excludes tool operations and local speech rendering.
func MonthlyAIUsage(ctx context.Context, familyID int64) (int, error) {
	now := date.Now(ctx).UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
	return db.Table("ai_usage_events").
		WhereEq("family_id", familyID).
		Where("kind", "!=", "tool").
		Where("kind", "!=", "speech").
		WhereEq("failed", false).
		Where("occurred_at", ">=", monthStart).
		Count(ctx)
}

// AIQuotaError returns a user-facing error message if the family has exhausted its monthly AI quota.
func AIQuotaError(ctx context.Context, family *models.Family) (*string, error) {
	limit, err := MonthlyAILimit(ctx, family)
	if err != nil || limit == nil {
		return nil, err
	}

	used, err := MonthlyAIUsage(ctx, family.ID)
	if err != nil {
		return nil, err
	}

	if used >= *limit {
		msg := fmt.Sprintf("Your plan's monthly AI limit (%d requests) has been reached. Upgrade your plan or wait until next month.", *limit)
		return &msg, nil
	}
	return nil, nil
}

// WhatsAppQuotaError returns a user-facing error message if the family has exhausted its monthly WhatsApp quota.
func WhatsAppQuotaError(ctx context.Context, family *models.Family) (*string, error) {
	limit, err := MonthlyWhatsAppLimit(ctx, family)
	if err != nil || limit == nil {
		return nil, err
	}

	used, err := WhatsAppMessagesThisMonth(ctx, family.ID)
	if err != nil {
		return nil, err
	}
	if used >= *limit {
		msg := fmt.Sprintf("Your plan's monthly WhatsApp limit (%d messages) has been reached. Upgrade your plan or wait until next month.", *limit)
		return &msg, nil
	}
	return nil, nil
}

func WhatsAppMessagesThisMonth(ctx context.Context, familyID int64) (int, error) {
	now := date.Now(ctx).UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return db.Table("whatsapp_messages").
		WhereEq("family_id", familyID).
		WhereEq("direction", "outbound").
		WhereIn("status", []string{"sent", "delivered", "read", "played"}).
		Where("created_at", ">=", monthStart).
		Count(ctx)
}

// WhatsAppCapacity includes pending sends so concurrent approvals cannot reserve the same allowance.
func WhatsAppCapacity(ctx context.Context, family *models.Family, additional int) (bool, error) {
	limit, err := MonthlyWhatsAppLimit(ctx, family)
	if err != nil || limit == nil {
		return err == nil, err
	}
	used, err := WhatsAppMessagesThisMonth(ctx, family.ID)
	if err != nil {
		return false, err
	}
	reminders, err := db.Table("contribution_reminder_deliveries").WhereEq("channel", "whatsapp").WhereEq("status", "queued").
		WhereRaw("contribution_id IN (SELECT id FROM contributions WHERE family_id = ?)", family.ID).Count(ctx)
	if err != nil {
		return false, err
	}
	now := date.Now(ctx).UTC()
	invitations, err := db.Table("family_invitations").WhereEq("family_id", family.ID).WhereEq("delivery_method", "whatsapp").
		WhereIn("delivery_status", []string{"queued", "sending"}).WhereNull("accepted_at").WhereGt("expires_at", now).
		WhereGt("created_at", now.Add(-models.InvitationQueueLifetime)).Count(ctx)
	return used+reminders+invitations+additional <= *limit, err
}

// MemberLimitError returns a user-facing error message if the family cannot add another active member.
func MemberLimitError(ctx context.Context, family *models.Family) (*string, error) {
	ent, err := ForFamily(ctx, family)
	if err != nil || ent.MaxMembers == nil {
		return nil, err
	}

	activeCount, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereNull("archived_at").
		Count(ctx)
	if err != nil {
		return nil, err
	}

	if int64(activeCount) >= *ent.MaxMembers {
		msg := fmt.Sprintf("Your plan allows up to %d members. Please upgrade to add more.", *ent.MaxMembers)
		return &msg, nil
	}
	return nil, nil
}

func resolveBasePlan(ctx context.Context, family *models.Family) (*models.PlatformPlan, error) {
	plan, err := loadPlan(ctx, family.PlatformPlan, family.PlatformPlanID)
	if err != nil {
		return nil, err
	}
	if plan != nil {
		return plan, nil
	}
	return findActivePlanBySlug(ctx, Free)
}

func loadPlan(ctx context.Context, preloaded *models.PlatformPlan, id *int64) (*models.PlatformPlan, error) {
	if preloaded != nil {
		return preloaded, nil
	}
	if id == nil {
		return nil, nil
	}
	p, err := model.Query[models.PlatformPlan]().WhereEq("id", *id).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func findActivePlanBySlug(ctx context.Context, slug string) (*models.PlatformPlan, error) {
	p, err := model.Query[models.PlatformPlan]().
		WhereEq("slug", slug).
		WhereEq("is_active", true).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func findPlanBySlug(ctx context.Context, slug string) (*models.PlatformPlan, error) {
	p, err := model.Query[models.PlatformPlan]().
		WhereEq("slug", slug).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func buildTrialInfo(family *models.Family, basePlan *models.PlatformPlan, now time.Time) *TrialInfo {
	if family.TrialStartedAt == nil || family.TrialEndsAt == nil {
		return nil
	}

	active := !now.Before(*family.TrialStartedAt) && now.Before(*family.TrialEndsAt)
	fallback := "Free"
	if basePlan != nil && (basePlan.IsFree() || family.HasActiveSubscription()) {
		fallback = basePlan.Name
	}

	return &TrialInfo{
		Active:       active,
		EndsAt:       family.TrialEndsAt.UTC().Format(time.RFC3339),
		FallbackPlan: fallback,
	}
}

func planFeatures(plan *models.PlatformPlan) []string {
	if plan == nil || plan.Features == nil || plan.Features.V == nil {
		return []string{}
	}
	return slices.Clone(plan.Features.V)
}

func uniqueStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}
