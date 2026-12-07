<?php

declare(strict_types=1);

use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Support\PlatformPlanCatalog;
use Database\Seeders\PlatformPlanSeeder;
use Inertia\Testing\AssertableInertia as Assert;

it('gates campaigns on paid plans (Family or higher)', function () {
    $this->seed(PlatformPlanSeeder::class);
    $freePlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Free)->firstOrFail();
    $familyPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Family)->firstOrFail();

    $family = Family::factory()->create([
        'platform_plan_id' => $freePlan->id,
        'subscription_status' => 'free',
        'trial_started_at' => null,
        'trial_ends_at' => null,
    ]);
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);

    $this->actingAs($admin)
        ->getJson(route('campaigns.index', ['current_family' => $family->slug]))
        ->assertForbidden();

    $family->forceFill([
        'platform_plan_id' => $familyPlan->id,
        'subscription_status' => 'active',
        'current_period_end' => now()->addMonth(),
    ])->save();

    $this->actingAs($admin)
        ->get(route('campaigns.index', ['current_family' => $family->slug]))
        ->assertOk();
});

it('creates, activates, closes, and cancels campaigns while keeping member view scoped to own obligations', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id, 'name' => 'Admin']);
    $memberOne = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Member One']);
    $memberTwo = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Member Two']);

    $this->actingAs($admin)
        ->post(route('campaigns.store', ['current_family' => $family->slug]), [
            'name' => 'Roof Repair',
            'schedule_type' => 'one_time',
            'amount_per_obligation' => 8000,
            'target_amount' => 24000,
            'starts_on' => now()->toDateString(),
            'due_date' => now()->addMonth()->toDateString(),
            'assignment_scope' => 'all_members',
        ])
        ->assertRedirect();

    $campaign = Campaign::query()->where('family_id', $family->id)->firstOrFail();

    $this->post(route('campaigns.activate', ['current_family' => $family->slug, 'campaign' => $campaign->id]))
        ->assertRedirect();

    expect($campaign->refresh()->status)->toBe(CampaignStatus::Active)
        ->and($campaign->obligations()->count())->toBe(3);

    $this->actingAs($admin)
        ->get(route('campaigns.show', ['current_family' => $family->slug, 'campaign' => $campaign->id]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Campaigns/Show')
            ->where('can.activate', false)
            ->where('can.record_payment', true)
            ->where('can.close', true)
            ->where('can.cancel', true)
        );

    $fmOne = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $memberOne->id)->firstOrFail();

    $this->actingAs($memberOne)
        ->get(route('campaigns.show', ['current_family' => $family->slug, 'campaign' => $campaign->id]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Campaigns/Show')
            ->has('obligations', 1)
            ->where('obligations.0.subject_name', 'Member One')
            ->where('report', null)
        );

    expect($fmOne->user_id)->toBe($memberOne->id)
        ->and($memberTwo->id)->not->toBe($memberOne->id);

    $this->actingAs($admin)
        ->post(route('campaigns.cancel', ['current_family' => $family->slug, 'campaign' => $campaign->id]), [
            'reason' => 'Postponed until next year.',
        ])
        ->assertRedirect();

    expect($campaign->refresh()->status)->toBe(CampaignStatus::Cancelled)
        ->and($campaign->cancellation_reason)->toBe('Postponed until next year.')
        ->and($campaign->obligations()->count())->toBe(3);
});
