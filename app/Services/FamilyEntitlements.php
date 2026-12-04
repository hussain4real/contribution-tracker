<?php

declare(strict_types=1);

namespace App\Services;

use App\Models\Family;
use App\Models\PlatformPlan;
use App\Support\PlatformPlanCatalog;
use Illuminate\Support\Carbon;

class FamilyEntitlements
{
    /** @return array{trial_started_at: Carbon, trial_ends_at: Carbon} */
    public static function newTrial(): array
    {
        $started = now('UTC');

        return ['trial_started_at' => $started, 'trial_ends_at' => $started->copy()->addMonthsNoOverflow(6)];
    }

    private function basePlan(Family $family): ?PlatformPlan
    {
        return $family->platformPlan ?? PlatformPlan::query()
            ->where('slug', PlatformPlanCatalog::Free)->where('is_active', true)->first();
    }

    /** @return array{active: bool, ends_at: string, fallback_plan: string}|null */
    private function trial(Family $family, ?PlatformPlan $basePlan): ?array
    {
        if ($family->trial_started_at === null || $family->trial_ends_at === null) {
            return null;
        }

        return [
            'active' => $family->trial_started_at->lte(now()) && now()->lt($family->trial_ends_at),
            'ends_at' => $family->trial_ends_at->toIso8601String(),
            'fallback_plan' => $basePlan !== null && ($basePlan->isFree() || $family->hasActiveSubscription()) ? $basePlan->name : 'Free',
        ];
    }

    /** @return array{plan: PlatformPlan|null, features: list<string>, max_members: int|null, inactive: bool, configured: bool, trial: array{active: bool, ends_at: string, fallback_plan: string}|null} */
    public function forFamily(Family $family): array
    {
        $override = $family->platformPlanOverride;
        if ($override !== null) {
            return [
                'plan' => $override,
                'features' => $override->features ?? [],
                'max_members' => $override->max_members,
                'inactive' => false,
                'configured' => true,
                'trial' => null,
            ];
        }

        $plan = $this->basePlan($family);
        $trial = $this->trial($family, $plan);
        $inactive = $plan?->isPaid() && in_array($family->subscription_status, ['cancelled', 'past_due'], true);
        $features = $plan->features ?? [];
        $limit = $plan?->max_members;

        if ($trial !== null && ($inactive || ($plan?->isPaid() && ! $family->hasActiveSubscription()))) {
            $plan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Free)->where('is_active', true)->first();
            $features = $plan->features ?? PlatformPlanCatalog::FreeFeatures;
            $limit = $plan === null ? PlatformPlanCatalog::FreeMemberLimit : $plan->max_members;
            $inactive = false;
        }

        if ($trial['active'] ?? false) {
            $growth = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->first();
            $features = array_values(array_unique([...$features, ...($growth->features ?? PlatformPlanCatalog::GrowthFeatures)]));
            $growthLimit = $growth === null ? PlatformPlanCatalog::GrowthMemberLimit : $growth->max_members;
            $limit = $growthLimit === null || ($plan !== null && $limit === null)
                ? null
                : max($limit ?? 0, $growthLimit);
        } elseif ($trial !== null && $plan === null) {
            $features = PlatformPlanCatalog::FreeFeatures;
            $limit = PlatformPlanCatalog::FreeMemberLimit;
        }

        return [
            'plan' => $plan,
            'features' => $features,
            'max_members' => $limit,
            'inactive' => $inactive,
            'configured' => $plan !== null || $trial !== null,
            'trial' => $trial,
        ];
    }

    public function allows(Family $family, string $feature): bool
    {
        $entitlements = $this->forFamily($family);

        return ! $entitlements['configured']
            || (! $entitlements['inactive'] && in_array($feature, $entitlements['features'], true));
    }

    public function memberLimitError(Family $family): ?string
    {
        $limit = $this->forFamily($family)['max_members'];

        return $limit !== null && $family->memberships()->active()->count() >= $limit
            ? "Your plan allows up to {$limit} members. Please upgrade to add more."
            : null;
    }
}
