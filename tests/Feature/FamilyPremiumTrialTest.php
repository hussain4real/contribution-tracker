<?php

declare(strict_types=1);

use App\Features\AiAssistant;
use App\Models\Family;
use App\Models\FamilyInvitation;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Services\FamilyEntitlements;
use App\Support\PlatformPlanCatalog;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Carbon;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Pennant\Feature;

it('starts a six calendar month Growth trial at registration and applies paid overlap until expiry', function () {
    $this->withoutVite();
    $this->seed(PlatformPlanSeeder::class);
    $this->travelTo(Carbon::parse('2026-08-31 12:00:00', 'UTC'));

    $this->post(route('register.store'), [
        'family_name' => 'Trial family',
        'name' => 'Trial owner',
        'email' => 'trial-owner@example.test',
        'password' => 'password',
        'password_confirmation' => 'password',
    ])->assertRedirect()->assertSessionHasNoErrors();

    $family = Family::sole();
    expect($family->trial_started_at?->toIso8601String())->toBe('2026-08-31T12:00:00+00:00')
        ->and($family->trial_ends_at?->toIso8601String())->toBe('2027-02-28T12:00:00+00:00')
        ->and($family->paystack_customer_code)->toBeNull();

    $admin = $family->owner()->sole();
    $admin->markEmailAsVerified();
    $this->actingAs($admin);
    Feature::for($admin)->activate(AiAssistant::class);
    $family->update([
        'platform_plan_id' => PlatformPlan::whereSlug(PlatformPlanCatalog::Family)->sole()->id,
        'subscription_status' => 'active',
    ]);

    $this->get(route('ai.index', ['current_family' => $family->slug]))->assertOk()
        ->assertInertia(fn (Assert $page) => $page->where('subscription.max_members', 75)
            ->where('subscription.trial.active', true)->where('subscription.trial.fallback_plan', 'Family'));

    $this->travelTo($family->trial_ends_at);
    $this->get(route('ai.index', ['current_family' => $family->slug]))->assertRedirect(route('subscription.index'));
    $this->get(route('subscription.index'))->assertOk()->assertInertia(fn (Assert $page) => $page
        ->where('trial.active', false)->where('subscription.max_members', 25));
});

it('keeps existing members and enforces the Free limit when a pending invitation is redeemed after trial expiry', function () {
    $this->seed(PlatformPlanSeeder::class);
    $family = Family::factory()->create(FamilyEntitlements::newTrial());
    $owner = User::factory()->admin()->create(['family_id' => $family->id]);
    User::factory()->member()->count(5)->create(['family_id' => $family->id]);
    $invitee = User::factory()->create();
    $invitation = FamilyInvitation::factory()->create([
        'family_id' => $family->id,
        'email' => $invitee->email,
        'invited_by' => $owner->id,
        'expires_at' => $family->trial_ends_at?->copy()->addDay(),
    ]);

    $this->travelTo($family->trial_ends_at);
    $this->actingAs($invitee)->get(route('invitations.accept', $invitation->token))
        ->assertRedirect(route('home'))
        ->assertSessionHas('error', 'Your plan allows up to 5 members. Please upgrade to add more.');

    expect($family->memberships()->active()->count())->toBe(6)
        ->and($invitation->refresh()->accepted_at)->toBeNull();
});
