<?php

declare(strict_types=1);

use App\Enums\Role;
use App\Features\AiAssistant;
use App\Http\Middleware\EnsureFamilySubscription;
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

it('starts a six calendar month Family plan trial at registration and applies paid overlap until expiry', function () {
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
        ->assertInertia(fn (Assert $page) => $page->where('subscription.max_members', 25)
            ->where('subscription.trial.active', true)->where('subscription.trial.fallback_plan', 'Family'));

    $this->travelTo($family->trial_ends_at);
    $this->get(route('ai.index', ['current_family' => $family->slug]))->assertOk();
    $this->get(route('subscription.index'))->assertOk()->assertInertia(fn (Assert $page) => $page
        ->where('trial.active', false)->where('subscription.max_members', 25));

    // Without an active paid subscription, expiry falls back to Free (5 members, FreeFeatures).
    $family->update(['platform_plan_id' => null, 'subscription_status' => 'free']);
    $this->get(route('ai.index', ['current_family' => $family->slug]))->assertRedirect(route('subscription.index'));
    $this->get(route('subscription.index'))->assertOk()->assertInertia(fn (Assert $page) => $page
        ->where('trial.active', false)->where('subscription.max_members', 5));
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

it('preserves the Family plan trial when the paid subscription is cancelled', function () {
    $this->seed(PlatformPlanSeeder::class);
    $family = Family::factory()->create([
        ...FamilyEntitlements::newTrial(),
        'platform_plan_id' => PlatformPlan::whereSlug(PlatformPlanCatalog::Family)->sole()->id,
        'subscription_status' => 'cancelled',
    ]);
    $entitlements = app(FamilyEntitlements::class);

    expect($entitlements->allows($family, PlatformPlanCatalog::AiAssistant))->toBeTrue()
        ->and($entitlements->forFamily($family)['trial']['fallback_plan'] ?? null)->toBe('Free');

    $this->travelTo($family->trial_ends_at);
    expect($entitlements->allows($family, PlatformPlanCatalog::AiAssistant))->toBeFalse()
        ->and($entitlements->forFamily($family)['max_members'])->toBe(PlatformPlanCatalog::FreeMemberLimit)
        ->and($entitlements->monthlyAiLimit($family))->toBe(0)
        ->and($entitlements->monthlyWhatsAppLimit($family))->toBe(0);
});

it('uses the standard Family and Free limits without seeded plan records', function () {
    $family = Family::factory()->create(FamilyEntitlements::newTrial());
    $entitlements = app(FamilyEntitlements::class);

    expect($entitlements->forFamily($family)['max_members'])->toBe(PlatformPlanCatalog::FamilyMemberLimit)
        ->and($entitlements->allows($family, PlatformPlanCatalog::AiAssistant))->toBeTrue()
        ->and($entitlements->monthlyAiLimit($family))->toBe(100)
        ->and($entitlements->monthlyWhatsAppLimit($family))->toBe(100);

    $this->travelTo($family->trial_ends_at);
    expect($entitlements->forFamily($family)['max_members'])->toBe(PlatformPlanCatalog::FreeMemberLimit)
        ->and($entitlements->allows($family, PlatformPlanCatalog::AiAssistant))->toBeFalse()
        ->and($entitlements->monthlyAiLimit($family))->toBe(0)
        ->and($entitlements->monthlyWhatsAppLimit($family))->toBe(0);
});

it('retains the unlimited member count of a paid plan during the Family plan trial', function () {
    $this->seed(PlatformPlanSeeder::class);
    $plan = PlatformPlan::whereSlug(PlatformPlanCatalog::Organization)->sole();
    $plan->update(['max_members' => null]);
    $family = Family::factory()->create([
        ...FamilyEntitlements::newTrial(),
        'platform_plan_id' => $plan->id,
        'subscription_status' => 'active',
    ]);

    expect(app(FamilyEntitlements::class)->forFamily($family)['max_members'])->toBeNull()
        ->and(app(FamilyEntitlements::class)->monthlyAiLimit($family))->toBe(1000)
        ->and(app(FamilyEntitlements::class)->monthlyWhatsAppLimit($family))->toBe(1000);

    $unconfigured = Family::factory()->create();
    PlatformPlan::query()->delete();
    expect(app(FamilyEntitlements::class)->monthlyAiLimit($unconfigured))->toBeNull()
        ->and(app(FamilyEntitlements::class)->monthlyWhatsAppLimit($unconfigured))->toBeNull()
        ->and(app(FamilyEntitlements::class)->aiQuotaError($unconfigured))->toBeNull()
        ->and(app(FamilyEntitlements::class)->whatsappQuotaError($unconfigured))->toBeNull();
});

it('enforces member capacity in the writing workflows while preserving an existing membership', function () {
    $this->seed(PlatformPlanSeeder::class);
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $members = User::factory()->member()->count(4)->create(['family_id' => $family->id]);
    $category = $family->categories()->where('slug', 'employed')->sole();
    $limit = 'Your plan allows up to 5 members. Please upgrade to add more.';
    $this->withoutMiddleware(EnsureFamilySubscription::class)->actingAs($admin);

    $this->post(route('family.invitations.store'), [
        'email' => 'pending@example.test',
        'role' => Role::Member->value,
        'family_category_id' => $category->id,
    ])->assertSessionHas('error', $limit);
    $this->post(route('members.store'), [
        'name' => 'Managed member',
        'email' => 'managed@example.test',
        'password' => 'test-password',
        'password_confirmation' => 'test-password',
        'role' => Role::Member->value,
        'family_category_id' => $category->id,
    ])->assertSessionHasErrors(['member' => $limit]);

    $member = $members->firstOrFail();
    $invitation = FamilyInvitation::factory()->create([
        'family_id' => $family->id,
        'email' => $member->email,
        'role' => Role::Admin,
        'invited_by' => $admin->id,
    ]);
    $this->actingAs($member)->get(route('invitations.accept', $invitation->token))
        ->assertRedirect(route('dashboard', ['current_family' => $family->slug]));
    expect($member->membershipForFamily($family)?->role)->toBe(Role::Member)
        ->and($family->memberships()->active()->count())->toBe(5);
});
