<?php

declare(strict_types=1);

use App\Actions\Branches\AssignBranchMembers;
use App\Actions\ReversePaymentBatch;
use App\Enums\FamilyPermission;
use App\Enums\PaymentMethod;
use App\Enums\PaymentSource;
use App\Enums\ReportFormat;
use App\Enums\ReportScheduleFrequency;
use App\Enums\ReportType;
use App\Enums\Role;
use App\Enums\TransactionStatus;
use App\Enums\TransactionType;
use App\Http\Controllers\BranchController;
use App\Http\Controllers\FamilyRoleController;
use App\Jobs\GenerateScheduledReport;
use App\Models\BankTransaction;
use App\Models\BranchMembership;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\FamilyRole;
use App\Models\FundAdjustment;
use App\Models\PaymentBatch;
use App\Models\PaystackTransaction;
use App\Models\PlatformPlan;
use App\Models\ProviderSettlementGroup;
use App\Models\ProviderSettlementItem;
use App\Models\ReconciliationImport;
use App\Models\ReconciliationLink;
use App\Models\ReconciliationPeriod;
use App\Models\ReportDelivery;
use App\Models\ReportSchedule;
use App\Models\User;
use App\Services\BranchScope;
use App\Services\FamilyContributionReviewService;
use App\Services\FamilyRoleService;
use App\Services\ReportArtifactService;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\Bus;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Storage;

describe('Phase 9 coverage', function () {
    beforeEach(function () {
        $this->seed(PlatformPlanSeeder::class);
        Mail::fake();
        Storage::fake('local');

        $orgPlan = PlatformPlan::query()->where('slug', 'organization')->firstOrFail();
        $this->family = Family::factory()->create([
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
        ]);
        $this->owner = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->family->forceFill(['created_by' => $this->owner->id])->save();
        $this->category = FamilyCategory::factory()->create([
            'family_id' => $this->family->id,
            'monthly_amount' => 3000,
        ]);
        $this->officer = User::factory()->financialSecretary()->create([
            'family_id' => $this->family->id,
            'family_category_id' => $this->category->id,
        ]);
        $this->member = User::factory()->member()->create([
            'family_id' => $this->family->id,
            'family_category_id' => $this->category->id,
        ]);
    });

    it('covers BranchController, AssignBranchMembers, Requests, BranchScope, User, and GenerateMonthlyContributions', function () {
        $otherFamily = Family::factory()->create();

        // 1. BranchController::store auto-enables branches, handles duplicates, empty slug, and slug suffixing
        $this->actingAs($this->owner)
            ->post(route('branches.store', ['current_family' => $this->family->slug]), [
                'name' => 'North Wing',
                'code' => 'nw',
            ])->assertRedirect();

        expect($this->family->refresh()->branches_enabled)->toBeTrue();
        $headOffice = FamilyBranch::query()->where('family_id', $this->family->id)->where('is_head_office', true)->firstOrFail();
        $north = FamilyBranch::query()->where('family_id', $this->family->id)->where('name', 'North Wing')->firstOrFail();
        expect($north->family->is($this->family))->toBeTrue()
            ->and($north->isArchived())->toBeFalse();

        // Duplicate name
        $this->post(route('branches.store', ['current_family' => $this->family->slug]), [
            'name' => 'North Wing',
        ])->assertSessionHasErrors('name');

        // Empty slug ('---')
        $this->post(route('branches.store', ['current_family' => $this->family->slug]), [
            'name' => '---',
        ])->assertSessionHasErrors('name');

        // Matching baseSlug produces '-2' suffix
        $this->post(route('branches.store', ['current_family' => $this->family->slug]), [
            'name' => 'North-Wing',
        ])->assertRedirect();
        expect(FamilyBranch::query()->where('family_id', $this->family->id)->where('slug', 'north-wing-2')->exists())->toBeTrue();

        // Update branch + duplicate name validation
        $this->put(route('branches.update', ['current_family' => $this->family->slug, 'branch' => $north->id]), [
            'name' => 'North Updated',
            'code' => 'nu',
        ])->assertRedirect();
        expect($north->refresh()->name)->toBe('North Updated');

        $this->put(route('branches.update', ['current_family' => $this->family->slug, 'branch' => $north->id]), [
            'name' => $headOffice->name,
        ])->assertSessionHasErrors('name');

        // Cross-family 404
        $otherBranch = FamilyBranch::query()->create(['family_id' => $otherFamily->id, 'name' => 'External', 'slug' => 'external']);
        $this->put(route('branches.update', ['current_family' => $this->family->slug, 'branch' => $otherBranch->id]), [
            'name' => 'Hacked',
        ])->assertNotFound();

        // Sync members with non-member id (hits AssignBranchMembers continue line 40) + valid ids
        $this->post(route('branches.members.sync', ['current_family' => $this->family->slug, 'branch' => $north->id]), [
            'member_user_ids' => [$this->member->id, 999999],
            'officer_user_ids' => [$this->officer->id],
            'make_primary' => true,
        ])->assertRedirect();

        $bm = BranchMembership::query()->where('branch_id', $north->id)->firstOrFail();
        expect($bm->family->is($this->family))->toBeTrue()
            ->and($bm->branch->is($north))->toBeTrue();

        // Archive head office refused, archive active branch succeeds, idempotent re-archive succeeds, sync into archived refused
        $this->post(route('branches.archive', ['current_family' => $this->family->slug, 'branch' => $headOffice->id]))
            ->assertSessionHasErrors('branch');
        $this->post(route('branches.archive', ['current_family' => $this->family->slug, 'branch' => $north->id]))
            ->assertRedirect();
        $this->post(route('branches.archive', ['current_family' => $this->family->slug, 'branch' => $north->id]))
            ->assertRedirect();
        $this->post(route('branches.members.sync', ['current_family' => $this->family->slug, 'branch' => $north->id]), [
            'member_user_ids' => [],
        ])->assertSessionHasErrors('branch');

        // Direct non-array integerList fallback (BranchController 217)
        $intListRef = new ReflectionMethod(BranchController::class, 'integerList');
        expect($intListRef->invoke(app(BranchController::class), 'not-array'))->toBe([]);

        // 2. BranchScope & User::accessibleBranchIds branches
        $west = FamilyBranch::query()->create(['family_id' => $this->family->id, 'name' => 'West', 'slug' => 'west']);
        $east = FamilyBranch::query()->create(['family_id' => $this->family->id, 'name' => 'East', 'slug' => 'east']);
        $roleService = app(FamilyRoleService::class);
        $branchRole = $roleService->createCustomRole($this->family, 'West Officer', [
            FamilyPermission::PaymentsRecord->value,
            FamilyPermission::MembersManage->value,
            FamilyPermission::ReportsView->value,
        ], allBranches: false);
        $officerMembership = $this->officer->membershipForFamily($this->family);
        assert($officerMembership instanceof FamilyMembership);
        $roleService->assignRole($officerMembership, $branchRole);
        app(AssignBranchMembers::class)->handle($west, [$this->officer->id], [$this->officer->id], true);

        // User::accessibleBranchIds: outsider (428), legacy Admin without custom role (437-438)
        $outsider = User::factory()->member()->create(['family_id' => $otherFamily->id]);
        $legacyAdmin = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $legacyAdmin->membershipForFamily($this->family)?->forceFill(['family_role_id' => null])->save();
        expect($outsider->accessibleBranchIds($this->family))->toBe([])
            ->and($legacyAdmin->fresh()?->accessibleBranchIds($this->family))->toBeNull();

        $scope = app(BranchScope::class);
        $freshOfficer = $this->officer->fresh();
        $freshOwner = $this->owner->fresh();
        $memberMembership = $this->member->membershipForFamily($this->family);
        assert($freshOfficer instanceof User && $freshOwner instanceof User && $memberMembership instanceof FamilyMembership);

        expect($scope->resolveForRequest($freshOfficer, $this->family, $west->id))->toBe([$west->id])
            ->and($scope->resolveForRequest($freshOfficer, $this->family, null))->toBe([$west->id]);
        $scope->ensureBranchAccessible($this->owner, $this->family, $east->id);

        $memberMembership->forceFill(['primary_branch_id' => $west->id])->save();
        $freshMemberMem = $memberMembership->fresh();
        assert($freshMemberMem instanceof FamilyMembership);
        expect($scope->resolveWriteBranchId($this->owner, $this->family, $west->id))->toBe($west->id)
            ->and($scope->resolveWriteBranchId($this->owner, $this->family, null, $freshMemberMem))->toBe($west->id);

        // Restricted actor with no primary_branch_id falls back to $allowed[0] (133)
        $officerMembership->forceFill(['primary_branch_id' => null])->save();
        $freshOfficer2 = $this->officer->fresh();
        assert($freshOfficer2 instanceof User);
        expect($scope->resolveWriteBranchId($freshOfficer2, $this->family))->toBe($west->id);

        // Unrestricted actor without primary_branch_id falls back to head office (136-148)
        $this->owner->membershipForFamily($this->family)?->forceFill(['primary_branch_id' => null])->save();
        $freshOwner2 = $this->owner->fresh();
        assert($freshOwner2 instanceof User);
        expect($scope->resolveWriteBranchId($freshOwner2, $this->family))->toBe($headOffice->id);

        // ContributionController (55) + FamilyContributionReviewService (98) as branch-restricted officer
        Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'branch_id' => $west->id,
            'year' => (int) now()->format('Y'),
            'month' => (int) now()->format('m'),
            'expected_amount' => 3000,
        ]);
        $this->actingAs($freshOfficer2)
            ->get(route('contributions.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        // MemberController::store as branch officer creates member + BranchMembership (91-95, 139-149)
        $this->actingAs($freshOfficer2)
            ->post(route('members.store', ['current_family' => $this->family->slug]), [
                'name' => 'Branch Newcomer',
                'email' => 'branch-newcomer@example.com',
                'password' => 'StrongPass!1234',
                'password_confirmation' => 'StrongPass!1234',
                'family_category_id' => $this->category->id,
                'role' => Role::Member->value,
                'branch_id' => $west->id,
            ])->assertRedirect();

        // GenerateMonthlyContributions command with branches_enabled (54-58)
        $this->artisan('contributions:generate', ['--family' => $this->family->id])->assertSuccessful();

        // BranchScope::authorizedBranches when branches disabled (157)
        $this->family->forceFill(['branches_enabled' => false])->save();
        expect($scope->authorizedBranches($this->owner, $this->family))->toHaveCount(0);
    });

    it('covers FamilyRoleController, FamilyRoleService, Requests, FamilyPermission, and HasFamilies', function () {
        expect(FamilyPermission::BranchesManage->isOwnershipCore())->toBeTrue()
            ->and(FamilyPermission::PaymentsRecord->isOwnershipCore())->toBeFalse();

        // HasFamilies::toUserFamilies without relationLoaded (217-220)
        expect($this->member->fresh()?->toUserFamilies())->not->toBeEmpty();

        $service = app(FamilyRoleService::class);

        // FamilyRoleController::store, slug collision ('-2'), and InvalidArgumentException ('---')
        $this->actingAs($this->owner)
            ->post(route('roles.store', ['current_family' => $this->family->slug]), [
                'name' => 'Coordinator Role',
                'permissions' => [FamilyPermission::MembersView->value],
                'all_branches' => true,
            ])->assertRedirect();

        $this->post(route('roles.store', ['current_family' => $this->family->slug]), [
            'name' => '---',
            'permissions' => [],
            'all_branches' => false,
        ])->assertSessionHasErrors('name');

        $dupSlugRole = $service->createCustomRole($this->family, 'Coordinator-Role', [FamilyPermission::MembersView->value], false);
        expect($dupSlugRole->slug)->toBe('coordinator-role-2')
            ->and($dupSlugRole->family->is($this->family))->toBeTrue();

        // UpdateFamilyRoleRequest + FamilyRoleController::update (valid + empty name/system role catch)
        $this->put(route('roles.update', ['current_family' => $this->family->slug, 'family_role' => $dupSlugRole->id]), [
            'name' => 'Coordinator Updated',
            'permissions' => [FamilyPermission::RolesManage->value],
            'all_branches' => true,
        ])->assertRedirect();
        $freshDupRole = $dupSlugRole->fresh();
        assert($freshDupRole instanceof FamilyRole);
        expect($service->deriveLegacyRole($freshDupRole))->toBe(Role::Admin);

        expect(fn () => $service->updateCustomRole($dupSlugRole, '   ', [], true))
            ->toThrow(InvalidArgumentException::class);

        $systemAdminRole = FamilyRole::query()->where('family_id', $this->family->id)->where('system_key', FamilyRole::SystemAdmin)->firstOrFail();
        expect($service->deriveLegacyRole($systemAdminRole))->toBe(Role::Admin);
        $this->put(route('roles.update', ['current_family' => $this->family->slug, 'family_role' => $systemAdminRole->id]), [
            'name' => 'Cant Rename System',
            'permissions' => [],
            'all_branches' => true,
        ])->assertSessionHasErrors('name');

        // AssignMemberRoleRequest + FamilyRoleController::assignMember (foreign role + valid + wrong membership)
        $memberMembership = $this->member->membershipForFamily($this->family);
        assert($memberMembership instanceof FamilyMembership);
        $otherFamily = Family::factory()->create();
        $otherRole = FamilyRole::query()->create([
            'family_id' => $otherFamily->id,
            'name' => 'Other',
            'slug' => 'other',
            'permissions' => [],
        ]);

        $this->post(route('roles.store', ['current_family' => $this->family->slug]), [
            'name' => 'Temp',
            'permissions' => [],
            'all_branches' => false,
        ]);
        $this->put(route('roles.members.assign', ['current_family' => $this->family->slug, 'membership' => $memberMembership->id]), [
            'family_role_id' => $otherRole->id,
        ])->assertSessionHasErrors('family_role_id');

        $this->put(route('roles.members.assign', ['current_family' => $this->family->slug, 'membership' => $memberMembership->id]), [
            'family_role_id' => $dupSlugRole->id,
        ])->assertRedirect();

        // Assign wrong-family role via service (234), and single non-creator Owner guard (249-256)
        expect(fn () => $service->assignRole($memberMembership, $otherRole))
            ->toThrow(InvalidArgumentException::class);

        $ownerRole = FamilyRole::query()->where('family_id', $this->family->id)->where('system_key', FamilyRole::SystemOwner)->firstOrFail();
        $service->assignRole($memberMembership, $ownerRole);
        // Remove creator ownership & archive creator so $memberMembership is the sole active Owner (non-creator)
        $this->family->forceFill(['created_by' => null])->save();
        $this->owner->membershipForFamily($this->family)?->forceFill(['archived_at' => now()])->save();
        $freshArchivedOwner = $this->owner->fresh();
        $freshMemberMem2 = $memberMembership->fresh();
        assert($freshArchivedOwner instanceof User && $freshMemberMem2 instanceof FamilyMembership);
        $this->actingAs($freshArchivedOwner);
        expect(fn () => $service->assignRole($freshMemberMem2, $systemAdminRole))
            ->toThrow(InvalidArgumentException::class);

        // FamilyRoleController::destroy (custom role succeeds, system role catches InvalidArgumentException) & assignMember InvalidArgumentException catch (166-167)
        $this->family->forceFill(['created_by' => $this->owner->id])->save();
        $this->owner->membershipForFamilyIncludingArchived($this->family)?->forceFill(['archived_at' => null])->save();
        $freshOwnerActive = $this->owner->fresh();
        assert($freshOwnerActive instanceof User);
        $ownerMembership = $freshOwnerActive->membershipForFamily($this->family);
        $this->actingAs($freshOwnerActive)
            ->put(route('roles.members.assign', ['current_family' => $this->family->slug, 'membership' => $ownerMembership?->id]), [
                'family_role_id' => $systemAdminRole->id,
            ])->assertSessionHasErrors('family_role_id');
        $this->delete(route('roles.destroy', ['current_family' => $this->family->slug, 'family_role' => $dupSlugRole->id]))
            ->assertRedirect();
        $this->delete(route('roles.destroy', ['current_family' => $this->family->slug, 'family_role' => $systemAdminRole->id]))
            ->assertSessionHasErrors('role');

        // Direct validatedPermissions non-array fallback (FamilyRoleController 179)
        $valPermRef = new ReflectionMethod(FamilyRoleController::class, 'validatedPermissions');
        expect($valPermRef->invoke(app(FamilyRoleController::class), 'not-array'))->toBe([]);
    });

    it('covers ReversePaymentBatch, Reporting/Schedule branch lines, and all Model branch relations and Family::deleting guard', function () {
        $branch = FamilyBranch::query()->create(['family_id' => $this->family->id, 'name' => 'HQ', 'slug' => 'hq', 'is_head_office' => true]);
        $this->family->forceFill(['branches_enabled' => true])->save();

        $contrib = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'branch_id' => $branch->id,
            'year' => 2026,
            'month' => 7,
            'expected_amount' => 3000,
        ]);
        $expense = Expense::factory()->create(['family_id' => $this->family->id, 'recorded_by' => $this->owner->id, 'branch_id' => $branch->id]);
        $adjustment = FundAdjustment::query()->create([
            'family_id' => $this->family->id,
            'branch_id' => $branch->id,
            'amount' => 100,
            'description' => 'Adj',
            'recorded_at' => now()->toDateString(),
            'recorded_by' => $this->owner->id,
        ]);
        $period = ReconciliationPeriod::factory()->create(['family_id' => $this->family->id, 'branch_id' => $branch->id]);
        $batch = PaymentBatch::query()->create([
            'family_id' => $this->family->id,
            'branch_id' => $branch->id,
            'family_membership_id' => $this->member->membershipForFamily($this->family)?->id,
            'member_name' => $this->member->name,
            'total_amount' => 1000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::Cash,
            'source' => PaymentSource::Manual,
            'recorded_by' => $this->owner->id,
            'receipt_number' => 99,
            'idempotency_key' => 'rev-batch-1',
        ]);

        // Model relation getters
        expect($contrib->branch?->is($branch))->toBeTrue()
            ->and($expense->branch?->is($branch))->toBeTrue()
            ->and($adjustment->branch?->is($branch))->toBeTrue()
            ->and($period->branch?->is($branch))->toBeTrue()
            ->and($batch->branch?->is($branch))->toBeTrue()
            ->and($this->family->paymentProofs()->count())->toBe(0)
            ->and($this->family->paymentDisputes()->count())->toBe(0)
            ->and(fn () => $this->family->delete())->toThrow(LogicException::class);

        // ReversePaymentBatch guards (32, 36, 42, 51, 55)
        $reverser = app(ReversePaymentBatch::class);
        expect(fn () => $reverser->handle($batch, $this->owner, '   '))->toThrow(InvalidArgumentException::class);

        $otherFamily = Family::factory()->create();
        $otherBatch = PaymentBatch::query()->create([
            'family_id' => $otherFamily->id,
            'member_name' => 'External',
            'total_amount' => 500,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::Cash,
            'source' => PaymentSource::Manual,
            'recorded_by' => $this->owner->id,
            'receipt_number' => 1,
            'idempotency_key' => 'other-batch-1',
        ]);
        expect(fn () => $reverser->handle($batch, $this->owner, 'Wrong replacement', $otherBatch))
            ->toThrow(InvalidArgumentException::class);

        // Link to bank transaction -> reconciliationLinks check (42)
        $import = ReconciliationImport::factory()->create(['family_id' => $this->family->id, 'uploaded_by' => $this->owner->id]);
        $bankTx = BankTransaction::factory()->create(['family_id' => $this->family->id, 'reconciliation_import_id' => $import->id, 'amount' => 1000]);
        $link = ReconciliationLink::factory()->create([
            'family_id' => $this->family->id,
            'bank_transaction_id' => $bankTx->id,
            'reconcilable_type' => PaymentBatch::MORPH_TYPE,
            'reconcilable_id' => $batch->id,
            'amount' => 1000,
            'created_by' => $this->owner->id,
        ]);
        expect(fn () => $reverser->handle($batch, $this->owner, 'Linked'))->toThrow(InvalidArgumentException::class);
        $link->delete();

        // Settled Paystack item check (51)
        $psTx = PaystackTransaction::query()->create([
            'reference' => 'REV_SETTLED_TX',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'payment_batch_id' => $batch->id,
            'type' => TransactionType::Contribution,
            'amount' => 1000,
            'gross_amount_kobo' => 100000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 100000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Success,
        ]);
        $group = ProviderSettlementGroup::factory()->create(['family_id' => $this->family->id, 'bank_transaction_id' => $bankTx->id, 'created_by' => $this->owner->id]);
        $item = ProviderSettlementItem::factory()->create([
            'provider_settlement_group_id' => $group->id,
            'paystack_transaction_id' => $psTx->id,
            'payment_batch_id' => $batch->id,
        ]);
        expect(fn () => $reverser->handle($batch, $this->owner, 'Settled Paystack'))->toThrow(InvalidArgumentException::class);
        $item->delete();

        // Reverse succeeds and second call returns existing idempotently (32)
        $rev1 = $reverser->handle($batch, $this->owner, 'Legitimate reversal');
        $rev2 = $reverser->handle($batch, $this->owner, 'Legitimate reversal again');
        expect($rev2->id)->toBe($rev1->id);

        // Reporting: ReportScheduleController with branch_id (31) & branch_ids (37-46), GenerateScheduledReport branch_id (60), ReportArtifactService branch_ids (152), ReportArtifactController self artifact (26), Model branch getters
        Bus::fake([GenerateScheduledReport::class]);
        $this->actingAs($this->owner)
            ->post(route('reports.schedules.store', ['current_family' => $this->family->slug]), [
                'name' => 'Branch Schedule',
                'report_type' => ReportType::ContributionRegister->value,
                'format' => ReportFormat::Csv->value,
                'branch_id' => $branch->id,
                'filters' => ['date_from' => '2026-07-01', 'date_to' => '2026-07-31'],
                'channels' => ['email'],
                'recipients' => ['ops@example.test'],
                'frequency' => ReportScheduleFrequency::Monthly->value,
                'timezone' => 'UTC',
                'next_run_at' => now('UTC')->addDay()->toDateTimeString(),
            ])->assertRedirect();

        $schedule = ReportSchedule::query()->where('family_id', $this->family->id)->firstOrFail();
        expect($schedule->branch?->is($branch))->toBeTrue();

        // ReportScheduleController without requestedBranchId as branch-restricted officer (41-42)
        $roleService = app(FamilyRoleService::class);
        $schedRole = $roleService->createCustomRole($this->family, 'Branch Scheduler', [
            FamilyPermission::ReportsView->value,
            FamilyPermission::SchedulesManage->value,
        ], allBranches: false);
        $officerMembership = $this->officer->membershipForFamily($this->family);
        assert($officerMembership instanceof FamilyMembership);
        $roleService->assignRole($officerMembership, $schedRole);
        app(AssignBranchMembers::class)->handle($branch, [$this->officer->id], [$this->officer->id], true);
        $freshOfficerSched = $this->officer->fresh();
        assert($freshOfficerSched instanceof User);
        $this->actingAs($freshOfficerSched)
            ->post(route('reports.schedules.store', ['current_family' => $this->family->slug]), [
                'name' => 'Officer Auto-Branch Schedule',
                'report_type' => ReportType::ContributionRegister->value,
                'format' => ReportFormat::Csv->value,
                'filters' => ['date_from' => '2026-07-01', 'date_to' => '2026-07-31'],
                'channels' => ['email'],
                'recipients' => ['ops@example.test'],
                'frequency' => ReportScheduleFrequency::Monthly->value,
                'timezone' => 'UTC',
                'next_run_at' => now('UTC')->addDay()->toDateTimeString(),
            ])->assertRedirect();

        // Run GenerateScheduledReport when schedule has branch_id but filters does not (60)
        $directSchedule = ReportSchedule::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->owner->id,
            'branch_id' => $branch->id,
            'report_type' => ReportType::ContributionRegister,
            'format' => ReportFormat::Csv,
            'filters' => ['date_from' => '2026-07-01', 'date_to' => '2026-07-31'],
            'channels' => ['email'],
            'recipients' => ['ops@example.test'],
        ]);
        app()->call([new GenerateScheduledReport($directSchedule->id, '2026-07-01', '2026-07-31'), 'handle']);
        $delivery = ReportDelivery::query()->where('report_schedule_id', $directSchedule->id)->firstOrFail();
        expect($delivery->branch?->is($branch))->toBeTrue();

        // ReportArtifactService with branch_ids filter & no branch_id (152)
        $artifact = app(ReportArtifactService::class)->generate(
            $this->family,
            ReportType::ContributionRegister,
            ReportFormat::Csv,
            ['date_from' => '2026-07-01', 'date_to' => '2026-07-31', 'branch_ids' => [$branch->id]],
            $this->owner,
        );
        expect($artifact->branch?->is($branch))->toBeTrue();

        // ReportArtifactController self MemberStatement download (26)
        $selfArtifact = app(ReportArtifactService::class)->generate(
            $this->family,
            ReportType::MemberStatement,
            ReportFormat::Csv,
            ['date_from' => '2026-07-01', 'date_to' => '2026-07-31', 'member_id' => $this->owner->id],
            $this->owner,
        );
        Storage::disk($selfArtifact->disk)->put($selfArtifact->path, 'csv-bytes');
        $this->actingAs($this->owner)
            ->get(route('reports.artifacts.show', ['current_family' => $this->family->slug, 'reportArtifact' => $selfArtifact]))
            ->assertOk();
    });
});
