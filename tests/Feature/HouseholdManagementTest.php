<?php

declare(strict_types=1);

use App\Models\AuditEvent;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\HouseholdMembership;
use App\Models\User;
use Inertia\Testing\AssertableInertia as Assert;

it('allows admins to create households, assign primary payers, sync members, and archive', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $memberOne = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Musa']);
    $memberTwo = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Zainab']);

    $fmOne = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $memberOne->id)->firstOrFail();
    $fmTwo = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $memberTwo->id)->firstOrFail();

    $this->actingAs($admin)
        ->post(route('households.store', ['current_family' => $family->slug]), [
            'name' => 'Bello Household',
            'primary_payer_membership_id' => $fmOne->id,
        ])
        ->assertRedirect();

    $household = Household::query()->where('family_id', $family->id)->firstOrFail();
    expect($household->primary_payer_membership_id)->toBe($fmOne->id)
        ->and(HouseholdMembership::query()->where('household_id', $household->id)->count())->toBe(1);

    $this->put(route('households.members.sync', ['current_family' => $family->slug, 'household' => $household->id]), [
        'membership_ids' => [$fmOne->id, $fmTwo->id],
    ])->assertRedirect();

    expect(HouseholdMembership::query()->where('household_id', $household->id)->count())->toBe(2);

    // Prevent assigning an already-grouped member into a second household
    $this->post(route('households.store', ['current_family' => $family->slug]), [
        'name' => 'Duplicate Household',
        'primary_payer_membership_id' => $fmTwo->id,
    ])->assertSessionHasErrors('primary_payer_membership_id');

    $this->actingAs($admin)
        ->get(route('households.index', ['current_family' => $family->slug]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Households/Index')
            ->has('households', 1)
            ->where('households.0.name', 'Bello Household')
            ->has('households.0.members', 2)
        );

    $this->post(route('households.archive', ['current_family' => $family->slug, 'household' => $household->id]))
        ->assertRedirect();

    expect($household->refresh()->archived_at)->not->toBeNull()
        ->and(HouseholdMembership::query()->where('household_id', $household->id)->count())->toBe(0)
        ->and(AuditEvent::query()->where('action', 'household.archived')->exists())->toBeTrue();
});

it('prevents ordinary members from mutating households and enforces cross-family isolation', function () {
    $familyA = Family::factory()->create();
    $familyB = Family::factory()->create();
    $memberA = User::factory()->member()->create(['family_id' => $familyA->id]);
    $adminB = User::factory()->admin()->create(['family_id' => $familyB->id]);
    $householdA = Household::factory()->create(['family_id' => $familyA->id]);

    $this->actingAs($memberA)
        ->post(route('households.store', ['current_family' => $familyA->slug]), ['name' => 'Unauthorized'])
        ->assertForbidden();

    $this->actingAs($adminB)
        ->put(route('households.update', ['current_family' => $familyB->slug, 'household' => $householdA->id]), [
            'name' => 'Cross Tenant Edit',
        ])
        ->assertForbidden();
});
