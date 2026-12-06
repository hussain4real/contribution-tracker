<?php

declare(strict_types=1);

use App\Filament\Resources\Families\FamilyResource;
use App\Filament\Resources\Families\Pages\ListFamilies;
use App\Filament\Resources\Families\Pages\ViewFamily;
use App\Models\AuditEvent;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\Payment;
use App\Models\PaystackTransaction;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Services\ExpenseGovernance;
use App\Services\FamilyEntitlements;
use App\Support\PlatformFamilySummary;
use App\Support\PlatformPlanCatalog;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\Http;
use Inertia\Testing\AssertableInertia as Assert;
use Livewire\Livewire;

describe('Platform Families', function () {
    it('allows super admin to view the Filament families list', function () {
        $family = Family::factory()->create();
        $superAdmin = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin)
            ->get(FamilyResource::getUrl())
            ->assertOk()
            ->assertSee('Families');
    });

    it('denies non-super-admin access to families list', function () {
        $family = Family::factory()->create();
        $admin = User::factory()->admin()->create(['family_id' => $family->id]);

        $this->actingAs($admin)
            ->get(FamilyResource::getUrl())
            ->assertForbidden();
    });

    it('renders families with owner and member count in the table', function () {
        $family = Family::factory()->create();
        $owner = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);
        $family->update(['created_by' => $owner->id]);

        User::factory()->member()->count(2)->create(['family_id' => $family->id]);

        $this->actingAs($owner);

        $component = Livewire::test(ListFamilies::class);

        $component->assertOk();
        $component->assertCanSeeTableRecords([$family]);
        $component->assertSee($family->name);
        $component->assertSee($owner->name);
        $component->assertSee('3');
    });

    it('allows super admin to view family detail', function () {
        $family = Family::factory()->create();
        $superAdmin = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin)
            ->get(FamilyResource::getUrl('view', ['record' => $family]))
            ->assertOk()
            ->assertSee($family->name)
            ->assertSee($family->currency)
            ->assertSee('Financial summary');
    });

    it('denies non-super-admin access to family detail', function () {
        $family = Family::factory()->create();
        $admin = User::factory()->admin()->create(['family_id' => $family->id]);

        $this->actingAs($admin)
            ->get(FamilyResource::getUrl('view', ['record' => $family]))
            ->assertForbidden();
    });

    it('grants an unpaid family premium access and records the platform admin who assigned it', function () {
        $this->seed(PlatformPlanSeeder::class);
        Http::fake();

        $free = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Free)->firstOrFail();
        $organization = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Organization)->firstOrFail();
        $family = Family::factory()->create([
            'platform_plan_id' => $free->id,
            'trial_started_at' => now()->subMonths(7),
            'trial_ends_at' => now()->subMonth(),
        ]);
        $superAdmin = User::factory()->admin()->superAdmin()->create();
        $familyAdmin = User::factory()->admin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin);
        Livewire::test(ViewFamily::class, ['record' => $family->slug])
            ->callAction('changePlan', ['plan' => (string) $organization->id])
            ->assertHasNoActionErrors()
            ->assertNotified('Family plan updated.')
            ->assertSee($organization->name)
            ->callAction('changePlan', ['plan' => $organization->id])
            ->assertHasNoActionErrors();

        $family->refresh();
        expect($family->platform_plan_override_id)->toBe($organization->id)
            ->and($family->platform_plan_id)->toBe($free->id)
            ->and($family->subscription_status)->toBe('free')
            ->and($family->current_period_end)->toBeNull()
            ->and($family->paystack_customer_code)->toBeNull()
            ->and($family->paystack_subscription_code)->toBeNull()
            ->and(app(FamilyEntitlements::class)->forFamily($family)['max_members'])->toBe($organization->max_members)
            ->and(app(ExpenseGovernance::class)->supportsApprovals($family))->toBeTrue()
            ->and(PaystackTransaction::query()->where('family_id', $family->id)->exists())->toBeFalse();

        $audit = AuditEvent::query()->where('action', 'family.plan_override_changed')->sole();
        expect($audit->actor_id)->toBe($superAdmin->id)
            ->and($audit->family_id)->toBe($family->id)
            ->and($audit->before)->toBe(['platform_plan_override_id' => null])
            ->and($audit->after)->toBe(['platform_plan_override_id' => $organization->id]);

        $this->actingAs($familyAdmin)
            ->get(route('subscription.index', ['current_family' => $family->slug]))
            ->assertSuccessful()
            ->assertInertia(fn (Assert $page) => $page
                ->where('admin_assigned_plan', true)
                ->where('current_plan.name', $organization->name)
                ->where('can_cancel_subscription', false)
                ->where('trial', null));

        $this->get(route('reports.index', ['current_family' => $family->slug]))->assertSuccessful();
        $this->postJson(route('subscription.subscribe', ['current_family' => $family->slug]), ['plan_id' => $organization->id])
            ->assertUnprocessable()
            ->assertJsonPath('message', 'Contact the platform team to change your assigned plan.');
        Http::assertNothingSent();
    });

    it('can update or remove an assigned plan independently of existing billing and trial dates', function () {
        $this->seed(PlatformPlanSeeder::class);
        Http::fake();

        $billedPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Organization)->firstOrFail();
        $growth = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->firstOrFail();
        $free = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Free)->firstOrFail();
        $family = Family::factory()->create([
            'platform_plan_id' => $billedPlan->id,
            'subscription_status' => 'active',
            'paystack_subscription_code' => 'SUB_existing',
            'paystack_subscription_email_token' => 'existing-token',
            'current_period_end' => now()->addWeek(),
            ...FamilyEntitlements::newTrial(),
        ]);
        $superAdmin = User::factory()->admin()->superAdmin()->create();
        $familyAdmin = User::factory()->admin()->create(['family_id' => $family->id]);
        $billing = $family->only(['platform_plan_id', 'subscription_status', 'paystack_subscription_code',
            'paystack_subscription_email_token', 'current_period_end', 'trial_started_at', 'trial_ends_at']);

        $this->actingAs($superAdmin);
        $page = Livewire::test(ViewFamily::class, ['record' => $family->slug])
            ->callAction('changePlan', ['plan' => $free->id])
            ->assertHasNoActionErrors();

        expect(app(ExpenseGovernance::class)->supportsApprovals($family->refresh()))->toBeFalse()
            ->and(app(FamilyEntitlements::class)->allows($family, PlatformPlanCatalog::AiAssistant))->toBeFalse();

        $page->callAction('changePlan', ['plan' => $growth->id])->assertHasNoActionErrors();
        expect($family->refresh()->platform_plan_override_id)->toBe($growth->id)
            ->and(app(FamilyEntitlements::class)->allows($family, PlatformPlanCatalog::AiAssistant))->toBeTrue();

        $this->actingAs($familyAdmin)->get(route('subscription.index', ['current_family' => $family->slug]))
            ->assertInertia(fn (Assert $page) => $page
                ->where('current_plan.name', $growth->name)
                ->where('billed_plan_name', $billedPlan->name)
                ->where('can_cancel_subscription', true)
                ->where('subscription_status', 'active'));

        $this->actingAs($superAdmin);
        $page->callAction('changePlan', ['plan' => 'subscription'])->assertHasNoActionErrors();

        $family->refresh();
        expect($family->platform_plan_override_id)->toBeNull()
            ->and($family->only(array_keys($billing)))->toEqual($billing)
            ->and(app(FamilyEntitlements::class)->forFamily($family)['trial']['active'] ?? null)->toBeTrue()
            ->and(app(ExpenseGovernance::class)->supportsApprovals($family))->toBeTrue();
        Http::assertNothingSent();
    });

    it('rejects inactive and missing plans and blocks a direct action call by a family admin', function () {
        $this->seed(PlatformPlanSeeder::class);
        $plan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->firstOrFail();
        $plan->update(['is_active' => false]);
        $family = Family::factory()->create();
        $superAdmin = User::factory()->admin()->superAdmin()->create();
        $familyAdmin = User::factory()->admin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin);
        Livewire::test(ViewFamily::class, ['record' => $family->slug])
            ->callAction('changePlan', ['plan' => $plan->id])
            ->assertHasActionErrors(['plan' => 'in']);

        Livewire::test(ViewFamily::class, ['record' => $family->slug])
            ->callAction('changePlan', ['plan' => PHP_INT_MAX])
            ->assertHasActionErrors(['plan' => 'in']);

        $activePlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Organization)->firstOrFail();
        $page = Livewire::test(ViewFamily::class, ['record' => $family->slug])
            ->mountAction('changePlan')
            ->setActionData(['plan' => $activePlan->id]);

        $this->actingAs($familyAdmin);
        $page->call('callMountedAction');

        expect($family->refresh()->platform_plan_override_id)->toBeNull()
            ->and(AuditEvent::query()->where('action', 'family.plan_override_changed')->exists())->toBeFalse();
    });

    it('returns financial summary for a family', function () {
        $family = Family::factory()->create();
        $superAdmin = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);
        $member = User::factory()->member()->employed()->create(['family_id' => $family->id]);

        $contribution = Contribution::factory()
            ->forUser($member)
            ->currentMonth()
            ->employed()
            ->create();

        Payment::factory()
            ->forContribution($contribution)
            ->recordedBy($superAdmin)
            ->create(['amount' => 2000]);

        expect(PlatformFamilySummary::for($family))->toMatchArray([
            'total_contributions' => 1,
            'total_collected' => 2000,
            'total_expected' => 4000,
            'collection_rate' => 50.0,
            'active_members' => 2,
            'archived_members' => 0,
        ]);
    });

    it('summarizes active and archived members', function () {
        $family = Family::factory()->create();
        User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);
        User::factory()->member()->create(['family_id' => $family->id]);
        User::factory()->member()->create([
            'family_id' => $family->id,
            'archived_at' => now(),
        ]);

        expect(PlatformFamilySummary::for($family))->toMatchArray([
            'active_members' => 2,
            'archived_members' => 1,
        ]);
    });

    it('suspends and unsuspends a family from the view page action', function () {
        $family = Family::factory()->create(['name' => 'Test Family']);
        $superAdmin = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin);

        Livewire::test(ViewFamily::class, ['record' => $family->getRouteKey()])
            ->callAction('suspend')
            ->assertNotified('Family "Test Family" has been suspended.');

        expect($family->refresh()->isSuspended())->toBeTrue();

        Livewire::test(ViewFamily::class, ['record' => $family->getRouteKey()])
            ->callAction('unsuspend')
            ->assertNotified('Family "Test Family" has been unsuspended.');

        expect($family->refresh()->isSuspended())->toBeFalse();
    });

    it('places and releases a legal hold on an archived family', function () {
        $family = Family::factory()->archived()->create(['name' => 'Retained Family']);
        $superAdmin = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin);

        Livewire::test(ViewFamily::class, ['record' => $family->getRouteKey()])
            ->callAction('placeLegalHold', ['reason' => 'Regulatory preservation request.'])
            ->assertNotified('Legal hold placed on "Retained Family".');

        expect($family->refresh()->isOnLegalHold())->toBeTrue()
            ->and($family->legal_hold_by)->toBe($superAdmin->id)
            ->and($family->legal_hold_reason)->toBe('Regulatory preservation request.');

        Livewire::test(ViewFamily::class, ['record' => $family->getRouteKey()])
            ->callAction('releaseLegalHold')
            ->assertNotified('Legal hold released from "Retained Family".');

        expect($family->refresh()->isOnLegalHold())->toBeFalse()
            ->and($family->legal_hold_by)->toBeNull()
            ->and($family->legal_hold_reason)->toBeNull();
    });

    it('shows suspended families in the table', function () {
        $family = Family::factory()->suspended()->create();
        $superAdmin = User::factory()->admin()->superAdmin()->create(['family_id' => $family->id]);

        $this->actingAs($superAdmin);

        Livewire::test(ListFamilies::class)
            ->filterTable('suspended', true)
            ->assertCanSeeTableRecords([$family]);
    });
});
