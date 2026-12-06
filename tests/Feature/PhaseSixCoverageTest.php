<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Actions\Campaigns\CancelCampaign;
use App\Actions\Campaigns\CloseCampaign;
use App\Actions\Campaigns\UpdateActiveCampaignSchedule;
use App\Actions\Campaigns\WaiveCampaignObligation;
use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use App\Enums\PaymentSource;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\CampaignPaymentAllocation;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\HouseholdMembership;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Services\CampaignPaymentAllocationService;
use App\Services\CampaignReportService;
use App\Services\FamilyRoleService;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\Mail;
use Illuminate\Validation\ValidationException;
use Inertia\Testing\AssertableInertia as Assert;

describe('Phase 6 coverage', function () {
    beforeEach(function () {
        $this->seed(PlatformPlanSeeder::class);
        Mail::fake();

        $orgPlan = PlatformPlan::query()->where('slug', 'organization')->firstOrFail();
        $this->family = Family::factory()->create([
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
        ]);
        $this->admin = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->member = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);
        $this->secondMember = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);
    });

    it('covers campaign HTTP endpoints, updates, closures, selected members, branch checks, and model relations', function () {
        $branch = FamilyBranch::factory()->create(['family_id' => $this->family->id, 'is_head_office' => true]);
        $otherBranch = FamilyBranch::factory()->create(['family_id' => $this->family->id, 'name' => 'East Branch']);
        $this->family->forceFill(['branches_enabled' => true])->save();

        $roles = app(FamilyRoleService::class)->ensureBuiltInRoles($this->family);
        $adminMembership = $this->admin->membershipForFamily($this->family);
        assert($adminMembership instanceof FamilyMembership);
        $adminMembership->forceFill([
            'family_role_id' => $roles['owner']->id,
            'primary_branch_id' => $branch->id,
        ])->save();

        $memberMembership = $this->member->membershipForFamily($this->family);
        $secondMembership = $this->secondMember->membershipForFamily($this->family);
        assert($memberMembership instanceof FamilyMembership && $secondMembership instanceof FamilyMembership);
        $memberMembership->forceFill(['primary_branch_id' => $branch->id])->save();
        $secondMembership->forceFill(['primary_branch_id' => $otherBranch->id])->save();

        // Create via POST, replay idempotently, and view index & show as admin and member
        $idempotencyKey = 'camp-cov-key-1';
        $payload = [
            'name' => 'Building Fund',
            'description' => 'Phase 6 coverage drive',
            'schedule_type' => CampaignScheduleType::OneTime->value,
            'target_amount' => 10000,
            'amount_per_obligation' => 5000,
            'starts_on' => now()->addWeek()->toDateString(),
            'due_date' => now()->addWeeks(2)->toDateString(),
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers->value,
            'membership_ids' => [$memberMembership->id],
            'idempotency_key' => $idempotencyKey,
        ];

        $this->actingAs($this->admin)
            ->post(route('campaigns.store', ['current_family' => $this->family->slug]), $payload)
            ->assertRedirect();

        // Replay exact idempotency key to cover existing campaign branch in store()
        $this->post(route('campaigns.store', ['current_family' => $this->family->slug]), $payload)
            ->assertRedirect();

        $campaign = Campaign::query()->where('family_id', $this->family->id)->firstOrFail();

        $this->get(route('campaigns.index', ['current_family' => $this->family->slug]))
            ->assertOk()
            ->assertInertia(fn (Assert $page) => $page->component('Campaigns/Index')->has('campaigns', 1));

        // Update draft/active schedule via PUT (covers UpdateCampaignRequest, CampaignController::update, UpdateActiveCampaignSchedule OneTime branch)
        $this->post(route('campaigns.activate', ['current_family' => $this->family->slug, 'campaign' => $campaign->id]))
            ->assertRedirect();

        $this->put(route('campaigns.update', ['current_family' => $this->family->slug, 'campaign' => $campaign->id]), [
            'name' => 'Updated Building Fund',
            'description' => 'Adjusted due date',
            'target_amount' => 12000,
            'amount_per_obligation' => 6000,
            'due_date' => now()->addMonths(2)->toDateString(),
        ])->assertRedirect();

        expect($campaign->refresh()->name)->toBe('Updated Building Fund');

        // Member show view with household obligation filtering and waived obligation status
        $secondMembership->forceFill(['primary_branch_id' => $branch->id])->save();
        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Cov Household',
            'primary_payer_membership_id' => $secondMembership->id,
            'created_by' => $this->admin->id,
        ]);
        HouseholdMembership::query()->create([
            'family_id' => $this->family->id,
            'household_id' => $household->id,
            'family_membership_id' => $secondMembership->id,
        ]);

        $hhCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'branch_id' => $branch->id,
            'created_by' => $this->admin->id,
            'schedule_type' => CampaignScheduleType::OneTime,
            'amount_per_obligation' => 3000,
            'starts_on' => now()->addWeek()->toDateString(),
            'due_date' => now()->addWeeks(2)->toDateString(),
            'assignment_scope' => CampaignAssignmentScope::Households,
        ]);
        app(ActivateCampaign::class)->handle($hhCampaign, $this->admin);
        $hhObligation = $hhCampaign->obligations()->firstOrFail();
        $waiver = app(WaiveCampaignObligation::class)->handle($hhObligation, $this->admin, 3000, 'Full waiver');

        $this->actingAs($this->secondMember)
            ->get(route('campaigns.show', ['current_family' => $this->family->slug, 'campaign' => $hhCampaign->id]))
            ->assertOk()
            ->assertInertia(fn (Assert $page) => $page->where('obligations.0.status', 'waived'));

        // Member view of branch-scoped campaign triggers branch check
        $this->actingAs($this->admin)
            ->get(route('campaigns.show', ['current_family' => $this->family->slug, 'campaign' => $campaign->id]))
            ->assertOk();

        // Cover household reporting completion_rate when expected == waived (100.0 branch)
        $report = app(CampaignReportService::class)->summary($hhCampaign);
        expect($report['household_progress'][0]['completion_rate'])->toBe(100.0);

        // Close active campaign via HTTP
        $this->post(route('campaigns.close', ['current_family' => $this->family->slug, 'campaign' => $campaign->id]))
            ->assertRedirect();

        expect($campaign->refresh()->status)->toBe(CampaignStatus::Closed)
            ->and(CampaignStatus::Closed->label())->toBe('Closed');

        // Model relationship getters for 100% model coverage
        expect($campaign->family->is($this->family))->toBeTrue()
            ->and($campaign->branch?->is($branch))->toBeTrue()
            ->and($campaign->creator?->is($this->admin))->toBeTrue()
            ->and($hhObligation->family->is($this->family))->toBeTrue()
            ->and($waiver->family->is($this->family))->toBeTrue()
            ->and($waiver->obligation->is($hhObligation))->toBeTrue()
            ->and($waiver->waiverActor?->is($this->admin))->toBeTrue()
            ->and($household->family->is($this->family))->toBeTrue()
            ->and($household->creator?->is($this->admin))->toBeTrue()
            ->and($household->obligations()->count())->toBe(1)
            ->and($household->isArchived())->toBeFalse()
            ->and($household->memberships()->firstOrFail()->family->is($this->family))->toBeTrue();
    });

    it('covers campaign action validation guards, allocation edge cases, and household guards', function () {
        $activator = app(ActivateCampaign::class);
        $canceller = app(CancelCampaign::class);
        $closer = app(CloseCampaign::class);
        $updater = app(UpdateActiveCampaignSchedule::class);
        $waiverAction = app(WaiveCampaignObligation::class);
        $allocator = app(CampaignPaymentAllocationService::class);

        $closed = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'status' => CampaignStatus::Closed,
            'assignment_scope' => CampaignAssignmentScope::AllMembers,
        ]);

        expect(fn () => $activator->handle($closed, $this->admin))->toThrow(ValidationException::class)
            ->and(fn () => $updater->handle($closed, $this->admin, [
                'name' => 'Nope',
                'amount_per_obligation' => 1000,
                'due_date' => now()->addMonth()->toDateString(),
            ]))->toThrow(ValidationException::class)
            ->and(fn () => $canceller->handle($closed, $this->admin, '   '))->toThrow(ValidationException::class)
            ->and(fn () => $canceller->handle($closed, $this->admin, 'Cannot cancel closed'))->toThrow(ValidationException::class)
            ->and(fn () => $closer->handle($closed, $this->admin))->toThrow(ValidationException::class);

        // Idempotent re-cancel of an already cancelled campaign
        $draft = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'status' => CampaignStatus::Cancelled,
        ]);
        expect($canceller->handle($draft, $this->admin, 'Already cancelled')->status)->toBe(CampaignStatus::Cancelled);

        // Active campaign + obligation guards
        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Payer Fallback House',
            'primary_payer_membership_id' => null,
            'created_by' => $this->admin->id,
        ]);
        $memberMembership = $this->member->membershipForFamily($this->family);
        assert($memberMembership instanceof FamilyMembership);
        HouseholdMembership::query()->create([
            'family_id' => $this->family->id,
            'household_id' => $household->id,
            'family_membership_id' => $memberMembership->id,
        ]);

        $catCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2500,
            'assignment_scope' => CampaignAssignmentScope::Households,
        ]);
        $obligation = new CampaignObligation;
        $obligation->forceFill([
            'family_id' => $this->family->id,
            'campaign_id' => $catCampaign->id,
            'household_id' => $household->id,
            'subject_type' => 'household',
            'subject_name' => $household->name,
            'installment_number' => 1,
            'expected_amount' => 2500,
            'due_date' => now()->addWeek()->toDateString(),
            'materialization_key' => 'household:'.$household->id.':1',
        ]);
        $obligation->save();

        // Waiver validation branches when campaign is draft, reason empty, amount < 1, amount > remaining
        expect(fn () => $waiverAction->handle($obligation, $this->admin, 500, '  '))->toThrow(ValidationException::class)
            ->and(fn () => $waiverAction->handle($obligation, $this->admin, 0, 'Zero'))->toThrow(ValidationException::class)
            ->and(fn () => $waiverAction->handle($obligation, $this->admin, 500, 'Not active'))->toThrow(ValidationException::class)
            ->and(fn () => $allocator->record(obligation: $obligation, amount: 0, paidAt: now(), recordedBy: $this->admin))->toThrow(ValidationException::class)
            ->and(fn () => $allocator->record(obligation: $obligation, amount: 500, paidAt: now(), recordedBy: $this->admin))->toThrow(ValidationException::class);

        $catCampaign->forceFill(['status' => CampaignStatus::Active])->save();

        expect(fn () => $waiverAction->handle($obligation, $this->admin, 99999, 'Too large'))->toThrow(ValidationException::class)
            ->and(fn () => $allocator->record(obligation: $obligation, amount: 99999, paidAt: now(), recordedBy: $this->admin))->toThrow(ValidationException::class);

        // Exercise resolvePayerMembership explicit payingMembership and household fallback branches + CampaignPaymentAllocation model relations
        $batchExplicit = $allocator->record(
            obligation: $obligation,
            amount: 500,
            paidAt: now()->toDateString(),
            recordedBy: $this->admin,
            source: PaymentSource::Manual,
            payingMembership: $memberMembership,
        );
        $batchFallback = $allocator->record(
            obligation: $obligation,
            amount: 500,
            paidAt: now()->toDateString(),
            recordedBy: $this->admin,
            source: PaymentSource::Manual,
        );
        $allocation = $batchFallback->campaignAllocations()->firstOrFail();

        expect($batchExplicit->receipt_number)->toBeGreaterThanOrEqual(1)
            ->and($allocation->family->is($this->family))->toBeTrue()
            ->and($allocation->recorder?->is($this->admin))->toBeTrue();

        // Category assignment empty-ids branch when no category matches
        $emptyCatCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'assignment_scope' => CampaignAssignmentScope::SelectedCategories,
            'assignment_config' => ['category_ids' => [999999]],
        ]);
        expect(fn () => $activator->handle($emptyCatCampaign, $this->admin))->toThrow(ValidationException::class);
        $cat = FamilyCategory::factory()->create(['family_id' => $this->family->id, 'slug' => 'cov-cat']);
        $memberMembership->forceFill(['family_category_id' => $cat->id])->save();
        $emptyCatCampaign->forceFill(['assignment_config' => ['category_ids' => [$cat->id]]])->save();
        expect($activator->handle($emptyCatCampaign, $this->admin)->status)->toBe(CampaignStatus::Active);

        // HouseholdController validation & view policy coverage
        $outsider = User::factory()->admin()->create();
        $this->actingAs($this->admin)
            ->get(route('households.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        expect($this->admin->can('view', $household))->toBeTrue()
            ->and($outsider->can('view', $household))->toBeFalse();

        // Duplicate name on store, duplicate name on update, foreign member validation, primary payer cleared when removed via syncMembers
        $secondHouse = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Second House',
            'created_by' => $this->admin->id,
        ]);

        $this->actingAs($this->admin)
            ->post(route('households.store', ['current_family' => $this->family->slug]), [
                'name' => 'Second House',
                'primary_payer_membership_id' => null,
            ])->assertSessionHasErrors('name');

        $outsiderFamily = $outsider->currentFamily;
        assert($outsiderFamily instanceof Family);
        $outsiderMembership = $outsider->membershipForFamily($outsiderFamily);
        $this->put(route('households.update', ['current_family' => $this->family->slug, 'household' => $household->id]), [
            'name' => 'Second House',
            'primary_payer_membership_id' => null,
        ])->assertSessionHasErrors('name');

        $this->put(route('households.update', ['current_family' => $this->family->slug, 'household' => $secondHouse->id]), [
            'name' => 'Second House Renamed',
            'primary_payer_membership_id' => $outsiderMembership?->id,
        ])->assertSessionHasErrors('primary_payer_membership_id');

        $secondMembership = $this->secondMember->membershipForFamily($this->family);
        assert($secondMembership instanceof FamilyMembership);
        $this->put(route('households.update', ['current_family' => $this->family->slug, 'household' => $secondHouse->id]), [
            'name' => 'Second House Renamed',
            'primary_payer_membership_id' => $secondMembership->id,
        ])->assertRedirect();

        $this->put(route('households.members.sync', ['current_family' => $this->family->slug, 'household' => $secondHouse->id]), [
            'membership_ids' => [],
        ])->assertRedirect();

        expect($secondHouse->refresh()->primary_payer_membership_id)->toBeNull();
    });

    it('covers campaign intList null guard, obligation household link, whatsapp receipt, and null payer resolution', function () {
        $this->actingAs($this->admin)
            ->post(route('campaigns.store', ['current_family' => $this->family->slug]), [
                'name' => 'Empty Selected Scope Draft',
                'schedule_type' => CampaignScheduleType::OneTime->value,
                'amount_per_obligation' => 1000,
                'starts_on' => now()->toDateString(),
                'due_date' => now()->addDays(15)->toDateString(),
                'assignment_scope' => CampaignAssignmentScope::SelectedMembers->value,
                'membership_ids' => null,
            ])->assertRedirect();

        $draft = Campaign::query()->where('name', 'Empty Selected Scope Draft')->firstOrFail();
        expect($draft->assignment_config)->toBeNull();

        $campaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'name' => 'Active Remaining Coverage Campaign',
            'status' => CampaignStatus::Active,
            'schedule_type' => CampaignScheduleType::OneTime,
            'amount_per_obligation' => 2500,
            'assignment_scope' => CampaignAssignmentScope::Households,
        ]);

        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'WhatsApp Coverage House',
            'created_by' => $this->admin->id,
        ]);

        $this->member->forceFill([
            'whatsapp_phone' => '+2348012345678',
            'whatsapp_verified_at' => now(),
        ])->save();

        $memberMembership = $this->member->membershipForFamily($this->family);
        assert($memberMembership instanceof FamilyMembership);

        $memberObligation = new CampaignObligation;
        $memberObligation->forceFill([
            'family_id' => $this->family->id,
            'campaign_id' => $campaign->id,
            'family_membership_id' => $memberMembership->id,
            'household_id' => $household->id,
            'subject_type' => 'household',
            'subject_name' => $this->member->name,
            'installment_number' => 1,
            'expected_amount' => 2500,
            'due_date' => now()->addDays(20)->toDateString(),
            'materialization_key' => 'member-wa-key',
        ]);
        $memberObligation->save();

        expect($memberObligation->household?->is($household))->toBeTrue();

        $service = app(CampaignPaymentAllocationService::class);
        $waBatch = $service->record(
            obligation: $memberObligation,
            amount: 500,
            paidAt: now()->toDateString(),
            recordedBy: $this->admin,
        );
        expect($waBatch->receiptDeliveries()->where('channel', 'whatsapp')->value('status'))->toBe('queued');

        $orphanObligation = new CampaignObligation;
        $orphanObligation->forceFill([
            'family_id' => $this->family->id,
            'campaign_id' => $campaign->id,
            'family_membership_id' => null,
            'household_id' => null,
            'subject_type' => 'member',
            'subject_name' => 'Unlinked Subject',
            'installment_number' => 1,
            'expected_amount' => 2500,
            'due_date' => now()->addDays(20)->toDateString(),
            'materialization_key' => 'orphan-key',
        ]);
        $orphanObligation->save();

        $orphanBatch = $service->record(
            obligation: $orphanObligation,
            amount: 1000,
            paidAt: now()->toDateString(),
            recordedBy: $this->admin,
        );
        expect($orphanBatch->family_membership_id)->toBeNull();
    });
});
