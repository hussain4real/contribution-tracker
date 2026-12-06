<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Actions\Campaigns\WaiveCampaignObligation;
use App\Enums\CampaignAssignmentScope;
use App\Models\Campaign;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\HouseholdMembership;
use App\Models\User;
use App\Services\CampaignPaymentAllocationService;
use App\Services\CampaignReportService;
use Illuminate\Foundation\Testing\LazilyRefreshDatabase;
use Tests\TestCase;

uses(TestCase::class, LazilyRefreshDatabase::class);

it('computes campaign progress, waivers, overdue, velocity, and household progress without double-counting', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $m1 = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'H1 Member 1']);
    $m2 = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'H1 Member 2']);
    $m3 = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'H2 Member 1']);

    $fm1 = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $m1->id)->firstOrFail();
    $fm2 = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $m2->id)->firstOrFail();
    $fm3 = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $m3->id)->firstOrFail();

    $h1 = Household::factory()->create(['family_id' => $family->id, 'name' => 'Alpha House', 'primary_payer_membership_id' => $fm1->id]);
    $h2 = Household::factory()->create(['family_id' => $family->id, 'name' => 'Beta House', 'primary_payer_membership_id' => $fm3->id]);

    HouseholdMembership::query()->create(['family_id' => $family->id, 'household_id' => $h1->id, 'family_membership_id' => $fm1->id]);
    HouseholdMembership::query()->create(['family_id' => $family->id, 'household_id' => $h1->id, 'family_membership_id' => $fm2->id]);
    HouseholdMembership::query()->create(['family_id' => $family->id, 'household_id' => $h2->id, 'family_membership_id' => $fm3->id]);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'amount_per_obligation' => 10000,
        'target_amount' => 20000,
        'starts_on' => now()->subDays(10)->toDateString(),
        'due_date' => now()->subDays(2)->toDateString(),
        'assignment_scope' => CampaignAssignmentScope::Households,
    ]);

    app(ActivateCampaign::class)->handle($campaign, $admin);
    $campaign->forceFill(['activated_at' => now()->subDays(9)])->save();

    $h1Obligation = $campaign->obligations()->where('household_id', $h1->id)->firstOrFail();
    $h2Obligation = $campaign->obligations()->where('household_id', $h2->id)->firstOrFail();

    app(CampaignPaymentAllocationService::class)->record(
        obligation: $h1Obligation,
        amount: 7000,
        paidAt: now()->subDays(3)->toDateString(),
        recordedBy: $admin,
    );
    app(WaiveCampaignObligation::class)->handle($h1Obligation, $admin, 3000, 'Senior exemption');

    $summary = app(CampaignReportService::class)->summary($campaign->refresh());

    expect($summary['progress'])->toMatchArray([
        'expected' => 20000,
        'waived' => 3000,
        'net_expected' => 17000,
        'collected' => 7000,
        'outstanding' => 10000,
        'obligation_count' => 2,
        'settled_count' => 1,
    ])
        ->and($summary['overdue_obligations'])->toHaveCount(1)
        ->and($summary['overdue_obligations'][0]['id'])->toBe($h2Obligation->id)
        ->and($summary['household_progress'])->toHaveCount(2)
        ->and($summary['collection_velocity']['total_collected'])->toBe(7000)
        ->and($summary['collection_velocity']['timeline'])->toHaveCount(1);
});
