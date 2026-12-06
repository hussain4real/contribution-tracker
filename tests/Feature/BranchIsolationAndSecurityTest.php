<?php

declare(strict_types=1);

use App\Actions\Branches\AssignBranchMembers;
use App\Actions\Branches\EnableFamilyBranches;
use App\Enums\FamilyPermission;
use App\Enums\OfflineMutationType;
use App\Enums\PaymentMethod;
use App\Enums\PaymentSource;
use App\Enums\ReportFormat;
use App\Enums\ReportScheduleFrequency;
use App\Enums\ReportType;
use App\Models\Campaign;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyCategory;
use App\Models\FundAdjustment;
use App\Models\PlatformPlan;
use App\Models\ReconciliationPeriod;
use App\Models\ReportArtifact;
use App\Models\ReportDelivery;
use App\Models\ReportSchedule;
use App\Models\User;
use App\Services\FamilyRoleService;
use App\Services\PaymentAllocationService;
use App\Services\ReportArtifactService;
use App\Support\EffectiveLedger;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Facades\URL;
use Illuminate\Support\Str;
use Inertia\Testing\AssertableInertia as Assert;

describe('Branch Enablement, Backfill & Strict Isolation', function () {
    beforeEach(function () {
        $this->seed(PlatformPlanSeeder::class);
        $orgPlan = PlatformPlan::query()->where('slug', 'organization')->firstOrFail();

        $this->family = Family::factory()->create([
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
        ]);
        $this->owner = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->family->update(['created_by' => $this->owner->id]);

        $this->category = FamilyCategory::factory()->create([
            'family_id' => $this->family->id,
            'name' => 'Employed',
            'slug' => 'employed',
            'monthly_amount' => 2000,
        ]);

        $this->memberHq = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);
        $this->memberWest = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);
        $this->officerWest = User::factory()->financialSecretary()->employed()->create(['family_id' => $this->family->id]);
    });

    it('creates Head Office and backfills memberships and financial/reporting records when enabled', function () {
        $contribution = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->memberHq->id,
            'year' => (int) now()->format('Y'),
            'month' => (int) now()->format('m'),
            'expected_amount' => 2000,
        ]);
        $batch = app(PaymentAllocationService::class)->createBatch(
            member: $this->memberHq,
            amount: 2000,
            paidAt: now()->toDateString(),
            recordedBy: $this->owner,
            family: $this->family,
            method: PaymentMethod::Cash,
            source: PaymentSource::Manual,
        );
        $expense = Expense::factory()->create(['family_id' => $this->family->id, 'recorded_by' => $this->owner->id]);
        $adjustment = FundAdjustment::factory()->create(['family_id' => $this->family->id, 'recorded_by' => $this->owner->id]);
        $campaign = Campaign::factory()->create(['family_id' => $this->family->id, 'created_by' => $this->owner->id]);
        $period = ReconciliationPeriod::factory()->create(['family_id' => $this->family->id]);
        $schedule = ReportSchedule::factory()->create(['family_id' => $this->family->id, 'created_by' => $this->owner->id]);
        $artifact = ReportArtifact::factory()->create(['family_id' => $this->family->id, 'requested_by' => $this->owner->id]);
        $delivery = ReportDelivery::factory()->create([
            'report_schedule_id' => $schedule->id,
            'report_artifact_id' => $artifact->id,
        ]);

        $headOffice = app(EnableFamilyBranches::class)->handle($this->family);

        expect($headOffice->name)->toBe('Head Office')
            ->and($headOffice->slug)->toBe('head-office')
            ->and($headOffice->is_head_office)->toBeTrue()
            ->and($this->family->refresh()->branches_enabled)->toBeTrue()
            ->and($this->memberHq->membershipForFamily($this->family)?->primary_branch_id)->toBe($headOffice->id)
            ->and($contribution->refresh()->branch_id)->toBe($headOffice->id)
            ->and($batch->refresh()->branch_id)->toBe($headOffice->id)
            ->and($expense->refresh()->branch_id)->toBe($headOffice->id)
            ->and($adjustment->refresh()->branch_id)->toBe($headOffice->id)
            ->and($campaign->refresh()->branch_id)->toBe($headOffice->id)
            ->and($period->refresh()->branch_id)->toBe($headOffice->id)
            ->and($schedule->refresh()->branch_id)->toBe($headOffice->id)
            ->and($artifact->refresh()->branch_id)->toBe($headOffice->id)
            ->and($delivery->refresh()->branch_id)->toBe($headOffice->id);

        // Idempotent re-invocation returns the same Head Office without duplicating
        $second = app(EnableFamilyBranches::class)->handle($this->family);
        expect($second->id)->toBe($headOffice->id)
            ->and(FamilyBranch::query()->where('family_id', $this->family->id)->count())->toBe(1);
    });

    it('isolates branch-restricted officers from viewing, exporting, downloading signed links, or posting to another branch', function () {
        Storage::fake('local');

        $headOffice = app(EnableFamilyBranches::class)->handle($this->family);
        $westBranch = FamilyBranch::factory()->create([
            'family_id' => $this->family->id,
            'name' => 'West Branch',
            'slug' => 'west-branch',
            'code' => 'WST',
        ]);

        // Assign memberWest and officerWest exclusively to West Branch
        app(AssignBranchMembers::class)->handle(
            branch: $westBranch,
            memberUserIds: [$this->memberWest->id, $this->officerWest->id],
            officerUserIds: [$this->officerWest->id],
            makePrimary: true,
        );

        // Assign custom branch-restricted role WITHOUT cross-branch reporting
        $roleService = app(FamilyRoleService::class);
        $branchOfficerRole = $roleService->createCustomRole(
            family: $this->family,
            name: 'Branch Officer',
            permissions: [
                FamilyPermission::MembersView->value,
                FamilyPermission::PaymentsRecord->value,
                FamilyPermission::ExpensesRecord->value,
                FamilyPermission::ReportsView->value,
                FamilyPermission::ExportsDownload->value,
            ],
            allBranches: false,
        );
        $officerMembership = $this->officerWest->membershipForFamily($this->family);
        assert($officerMembership !== null);
        $roleService->assignRole($officerMembership, $branchOfficerRole);

        // Seed HQ records + West records
        $hqContribution = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'branch_id' => $headOffice->id,
            'user_id' => $this->memberHq->id,
            'year' => (int) now()->format('Y'),
            'month' => (int) now()->format('m'),
            'expected_amount' => 2000,
        ]);
        $westContribution = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'branch_id' => $westBranch->id,
            'user_id' => $this->memberWest->id,
            'year' => (int) now()->format('Y'),
            'month' => (int) now()->format('m'),
            'expected_amount' => 3000,
        ]);

        $hqBatch = app(PaymentAllocationService::class)->createBatch(
            member: $this->memberHq,
            amount: 2000,
            paidAt: now()->toDateString(),
            recordedBy: $this->owner,
            family: $this->family,
            method: PaymentMethod::Cash,
            source: PaymentSource::Manual,
        );
        $westBatch = app(PaymentAllocationService::class)->createBatch(
            member: $this->memberWest,
            amount: 1500,
            paidAt: now()->toDateString(),
            recordedBy: $this->officerWest,
            family: $this->family,
            method: PaymentMethod::Cash,
            source: PaymentSource::Manual,
        );

        expect($hqBatch->branch_id)->toBe($headOffice->id)
            ->and($westBatch->branch_id)->toBe($westBranch->id)
            ->and(app(EffectiveLedger::class)->balance($this->family->id, [$westBranch->id]))->toBe(1500)
            ->and(app(EffectiveLedger::class)->balance($this->family->id, [$headOffice->id]))->toBe(2000);

        $this->officerWest->unsetRelation('familyMemberships');

        // 1. Dashboard shows ONLY West Branch totals (1500), never HQ (2000)
        $this->actingAs($this->officerWest)
            ->get("/{$this->family->slug}/dashboard")
            ->assertOk()
            ->assertInertia(fn (Assert $page) => $page->where('fund_balance', 1500));

        // 2. Manipulating ?branch_id=headOffice returns 403 across pages & exports
        $this->get("/{$this->family->slug}/dashboard?branch_id={$headOffice->id}")->assertForbidden();
        $this->get("/{$this->family->slug}/contributions?branch_id={$headOffice->id}")->assertForbidden();
        $this->get("/{$this->family->slug}/expenses?branch_id={$headOffice->id}")->assertForbidden();
        $this->get("/{$this->family->slug}/payments?branch_id={$headOffice->id}")->assertForbidden();
        $this->get("/{$this->family->slug}/reports/export?type=fund_statement&format=csv&date_from=2026-01-01&date_to=2026-12-31&branch_id={$headOffice->id}")
            ->assertForbidden();

        // 3. Direct model / route parameter access to HQ member, contribution, receipt, and artifact returns 403
        $this->get("/{$this->family->slug}/members/{$this->memberHq->id}")->assertForbidden();
        $this->get("/{$this->family->slug}/contributions/{$hqContribution->id}")->assertForbidden();
        $this->get("/{$this->family->slug}/members/{$this->memberHq->id}/payments/create")->assertForbidden();
        $this->get("/{$this->family->slug}/payment-batches/{$hqBatch->id}/receipt")->assertForbidden();

        // West member & contribution & receipt succeed
        $this->get("/{$this->family->slug}/members/{$this->memberWest->id}")->assertOk();
        $this->get("/{$this->family->slug}/contributions/{$westContribution->id}")->assertOk();
        $this->get("/{$this->family->slug}/payment-batches/{$westBatch->id}/receipt")->assertOk();

        // 4. Signed delivery link for HQ artifact is blocked when authenticated as West-restricted officer
        $hqSchedule = ReportSchedule::factory()->create([
            'family_id' => $this->family->id,
            'branch_id' => $headOffice->id,
            'created_by' => $this->owner->id,
            'report_type' => ReportType::FundStatement,
            'format' => ReportFormat::Csv,
            'frequency' => ReportScheduleFrequency::Monthly,
        ]);
        $hqArtifact = app(ReportArtifactService::class)->generate(
            $this->family,
            ReportType::FundStatement,
            ReportFormat::Csv,
            ['date_from' => '2026-01-01', 'date_to' => '2026-12-31', 'branch_id' => $headOffice->id],
            $this->owner,
        );
        $hqDelivery = ReportDelivery::factory()->create([
            'report_schedule_id' => $hqSchedule->id,
            'report_artifact_id' => $hqArtifact->id,
            'branch_id' => $headOffice->id,
        ]);

        $this->get("/{$this->family->slug}/reports/artifacts/{$hqArtifact->uuid}")->assertForbidden();
        $signedUrl = URL::temporarySignedRoute('reports.deliveries.download', now()->addHour(), ['reportDelivery' => $hqDelivery]);
        $this->get($signedUrl)->assertForbidden();

        // 5. Offline sync cannot record payment against HQ member or stamp HQ branch
        $this->postJson("/{$this->family->slug}/offline-sync", [
            'client_request_id' => (string) Str::uuid(),
            'type' => OfflineMutationType::ManualPayment->value,
            'payload' => [
                'member_id' => $this->memberHq->id,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
            ],
        ])->assertForbidden();

        // Expense recorded by West officer is stamped onto West Branch
        $this->postJson("/{$this->family->slug}/offline-sync", [
            'client_request_id' => (string) Str::uuid(),
            'type' => OfflineMutationType::Expense->value,
            'payload' => [
                'amount' => 250,
                'description' => 'West stationery',
                'spent_at' => now()->toDateString(),
            ],
        ])->assertOk();

        expect(Expense::query()->where('family_id', $this->family->id)->sole()->branch_id)->toBe($westBranch->id);

        // 6. Granting ReportsCrossBranch allows viewing/downloading HQ reports while still blocking write/member access to HQ
        $roleService->updateCustomRole(
            $branchOfficerRole,
            'Branch Officer + Cross-Branch Reports',
            [
                FamilyPermission::MembersView->value,
                FamilyPermission::PaymentsRecord->value,
                FamilyPermission::ExpensesRecord->value,
                FamilyPermission::ReportsView->value,
                FamilyPermission::ReportsCrossBranch->value,
                FamilyPermission::ExportsDownload->value,
            ],
            allBranches: false,
        );
        $this->officerWest->unsetRelation('familyMemberships');

        $this->get("/{$this->family->slug}/reports/export?type=fund_statement&format=csv&date_from=2026-01-01&date_to=2026-12-31&branch_id={$headOffice->id}")
            ->assertOk();
        $this->get("/{$this->family->slug}/reports/artifacts/{$hqArtifact->uuid}")->assertOk();
        $this->get($signedUrl)->assertOk();
        // Write isolation on HQ members stays enforced
        $this->get("/{$this->family->slug}/members/{$this->memberHq->id}/payments/create")->assertForbidden();
    });
});
