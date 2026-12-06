<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Actions\Campaigns\UpdateActiveCampaignSchedule;
use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\HouseholdMembership;
use App\Models\User;
use App\Services\CampaignPaymentAllocationService;
use Illuminate\Foundation\Testing\LazilyRefreshDatabase;
use Illuminate\Validation\ValidationException;
use Tests\TestCase;

uses(TestCase::class, LazilyRefreshDatabase::class);

it('materializes installment obligations idempotently and bills households once', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $memberA = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Amina']);
    $memberB = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Bala']);

    $membershipA = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $memberA->id)->firstOrFail();
    $membershipB = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $memberB->id)->firstOrFail();

    $household = Household::factory()->create([
        'family_id' => $family->id,
        'name' => 'Amina Household',
        'primary_payer_membership_id' => $membershipA->id,
    ]);
    HouseholdMembership::query()->create(['family_id' => $family->id, 'household_id' => $household->id, 'family_membership_id' => $membershipA->id]);
    HouseholdMembership::query()->create(['family_id' => $family->id, 'household_id' => $household->id, 'family_membership_id' => $membershipB->id]);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'schedule_type' => CampaignScheduleType::Installment,
        'amount_per_obligation' => 10000,
        'installment_count' => 3,
        'installment_interval' => 'monthly',
        'starts_on' => '2026-01-15',
        'due_date' => '2026-03-15',
        'assignment_scope' => CampaignAssignmentScope::Households,
    ]);

    $activator = app(ActivateCampaign::class);
    $activated = $activator->handle($campaign, $admin);
    $replayed = $activator->handle($campaign->refresh(), $admin);

    expect($activated->status)->toBe(CampaignStatus::Active)
        ->and($replayed->obligations()->count())->toBe(3)
        ->and(CampaignObligation::query()->where('campaign_id', $campaign->id)->pluck('due_date')->map->toDateString()->all())
        ->toBe(['2026-01-15', '2026-02-15', '2026-03-15'])
        ->and(CampaignObligation::query()->where('campaign_id', $campaign->id)->pluck('household_id')->unique()->all())
        ->toBe([$household->id]);
});

it('scopes activation to selected categories and keeps past or paid obligations immutable when editing schedule', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $catA = FamilyCategory::factory()->create(['family_id' => $family->id, 'name' => 'Patrons', 'slug' => 'patrons']);
    $catB = FamilyCategory::factory()->create(['family_id' => $family->id, 'name' => 'Students', 'slug' => 'students']);

    $patron = User::factory()->member()->create(['family_id' => $family->id, 'family_category_id' => $catA->id]);
    User::factory()->member()->create(['family_id' => $family->id, 'family_category_id' => $catB->id]);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'schedule_type' => CampaignScheduleType::Installment,
        'amount_per_obligation' => 4000,
        'installment_count' => 2,
        'installment_interval' => 'monthly',
        'starts_on' => now()->subMonth()->toDateString(),
        'due_date' => now()->addMonths(2)->toDateString(),
        'assignment_scope' => CampaignAssignmentScope::SelectedCategories,
        'assignment_config' => ['category_ids' => [$catA->id]],
    ]);

    app(ActivateCampaign::class)->handle($campaign, $admin);

    $obligations = $campaign->obligations()->orderBy('installment_number')->get();
    expect($obligations)->toHaveCount(2)
        ->and($obligations->first()?->membership?->user_id)->toBe($patron->id);

    $futureObligation = $obligations->last();
    $pastObligation = $obligations->first();
    expect($pastObligation)->not->toBeNull()
        ->and($futureObligation)->not->toBeNull();

    if ($futureObligation === null || $pastObligation === null) {
        return;
    }

    // Pay installment 1 before editing schedule
    $batch = app(CampaignPaymentAllocationService::class)->record(
        obligation: $pastObligation,
        amount: 2000,
        paidAt: now()->toDateString(),
        recordedBy: $admin,
    );
    expect($batch->total_amount)->toBe(2000);

    // Move installment 2 due_date into the future so it is eligible for schedule updates
    $futureObligation->forceFill(['due_date' => now()->addDays(20)->toDateString()])->save();

    app(UpdateActiveCampaignSchedule::class)->handle($campaign, $admin, [
        'name' => 'Updated Building Levy',
        'amount_per_obligation' => 6000,
        'due_date' => now()->addMonths(2)->toDateString(),
    ]);

    expect($pastObligation->refresh()->expected_amount)->toBe(4000)
        ->and($futureObligation->refresh()->expected_amount)->toBe(6000);
});

it('rejects activating a campaign when no matching targets exist', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'assignment_scope' => CampaignAssignmentScope::Households,
    ]);

    expect(fn () => app(ActivateCampaign::class)->handle($campaign, $admin))
        ->toThrow(ValidationException::class);
});
