<?php

declare(strict_types=1);

use App\Enums\FamilyPermission;
use App\Enums\MemberCategory;
use App\Enums\OfflineMutationType;
use App\Enums\PaymentMethod;
use App\Models\BranchMembership;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExpenseRequest;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyRole;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Services\OfflineSyncService;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

describe('Phase 8 coverage', function () {
    beforeEach(function () {
        $this->seed(PlatformPlanSeeder::class);
        $orgPlan = PlatformPlan::query()->where('slug', 'organization')->firstOrFail();

        $this->family = Family::factory()->create([
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
            'expense_approval_settings' => ['enabled' => true, 'threshold' => 2000, 'approvers' => 1],
        ]);
        $this->admin = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->secretary = User::factory()->financialSecretary()->create(['family_id' => $this->family->id]);
        $this->member = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);
        Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'year' => (int) now()->format('Y'),
            'month' => (int) now()->format('m'),
            'expected_amount' => MemberCategory::Employed->monthlyAmount(),
        ]);
    });

    it('covers OfflineMutationType labels and OfflineSyncService authorization, validation, idempotency, and conflict guards', function () {
        foreach (OfflineMutationType::cases() as $case) {
            expect($case->label())->not->toBeEmpty();
        }

        $service = app(OfflineSyncService::class);

        // 1. Non-active actor membership guard (72-76)
        $archivedOfficer = User::factory()->financialSecretary()->create(['family_id' => $this->family->id]);
        $archivedOfficer->membershipForFamily($this->family)?->forceFill([
            'archived_at' => now(),
            'archived_by' => $this->admin->id,
        ])->save();
        $archivedResult = $service->sync(
            $archivedOfficer,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::Expense,
            ['amount' => 100, 'description' => 'X', 'spent_at' => now()->toDateString()],
        );
        expect($archivedResult['http_status'])->toBe(403);

        // 2. Member without permission cannot sync ManualPayment (128), Expense, ExpenseRequest (382), or FundAdjustment
        $deniedPay = $service->sync(
            $this->member,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ManualPayment,
            [],
        );
        $deniedReq = $service->sync(
            $this->member,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ExpenseRequest,
            [],
        );
        expect($deniedPay['http_status'])->toBe(403)
            ->and($deniedReq['http_status'])->toBe(403);

        // 3. InvalidArgumentException catch in sync (108-113): member without category for advance payment
        $noCatMember = User::factory()->member()->create([
            'family_id' => $this->family->id,
            'family_category_id' => null,
            'category' => null,
        ]);
        $noCatMembership = $noCatMember->membershipForFamily($this->family);
        $noCatMembership?->forceFill(['family_category_id' => null, 'category' => null])->save();
        $noCatResult = $service->sync(
            $this->secretary,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ManualPayment,
            [
                'member_id' => $noCatMember->id,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
            ],
        );
        expect($noCatResult['http_status'])->toBe(422);

        // 4. Advance > 6 months limit (161-191) & idempotency mismatch on ManualPayment
        $futureDate = now()->addMonths(8);
        $tooFarResult = $service->sync(
            $this->secretary,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ManualPayment,
            [
                'member_id' => $this->member->id,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
                'target_year' => (int) $futureDate->format('Y'),
                'target_month' => (int) $futureDate->format('m'),
            ],
        );
        expect($tooFarResult['body']['status'])->toBe('conflict');

        $payId = (string) Str::uuid();
        $firstPay = $service->sync(
            $this->secretary,
            $this->family,
            $payId,
            OfflineMutationType::ManualPayment,
            [
                'member_id' => $this->member->id,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
            ],
        );
        expect($firstPay['http_status'])->toBe(200);

        $mismatchPay = $service->sync(
            $this->secretary,
            $this->family,
            $payId,
            OfflineMutationType::ManualPayment,
            [
                'member_id' => $this->member->id,
                'amount' => 1500,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
            ],
        );
        expect($mismatchPay['http_status'])->toBe(409)
            ->and($mismatchPay['body']['code'] ?? null)->toBe('idempotency_mismatch');

        // 5. Cross-entity idempotency collisions & mismatches: Expense <-> ExpenseRequest, FundAdjustment mismatch
        $cat = ExpenseCategory::query()->create(['family_id' => $this->family->id, 'name' => 'Power']);
        $expReqId = (string) Str::uuid();
        $reqRes = $service->sync(
            $this->secretary,
            $this->family,
            $expReqId,
            OfflineMutationType::ExpenseRequest,
            [
                'expense_category_id' => $cat->id,
                'amount' => 5000,
                'description' => 'Diesel tank',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($reqRes['http_status'])->toBe(200);

        // Reuse ExpenseRequest UUID with different payload -> idempotency_mismatch (418-422)
        $reqMismatch = $service->sync(
            $this->secretary,
            $this->family,
            $expReqId,
            OfflineMutationType::ExpenseRequest,
            [
                'expense_category_id' => $cat->id,
                'amount' => 6000,
                'description' => 'Diesel tank',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($reqMismatch['http_status'])->toBe(409);

        // Reuse ExpenseRequest UUID as Expense -> idempotency_mismatch (327-331)
        $crossExp = $service->sync(
            $this->secretary,
            $this->family,
            $expReqId,
            OfflineMutationType::Expense,
            [
                'expense_category_id' => $cat->id,
                'amount' => 5000,
                'description' => 'Diesel tank',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($crossExp['http_status'])->toBe(409);

        // Create Expense first, then reuse its UUID as ExpenseRequest -> idempotency_mismatch (435-439)
        $expId = (string) Str::uuid();
        $expRes = $service->sync(
            $this->secretary,
            $this->family,
            $expId,
            OfflineMutationType::Expense,
            [
                'amount' => 500,
                'description' => 'Light bulbs',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($expRes['http_status'])->toBe(200);

        $crossReq = $service->sync(
            $this->secretary,
            $this->family,
            $expId,
            OfflineMutationType::ExpenseRequest,
            [
                'amount' => 500,
                'description' => 'Light bulbs',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($crossReq['http_status'])->toBe(409);

        // ExpenseRequest on non-Organization plan (449)
        $growthPlan = PlatformPlan::query()->where('slug', 'growth')->firstOrFail();
        $this->family->forceFill(['platform_plan_id' => $growthPlan->id])->save();
        $this->family->unsetRelation('platformPlan');
        $nonOrgReq = $service->sync(
            $this->secretary,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ExpenseRequest,
            [
                'amount' => 200,
                'description' => 'Non org request',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($nonOrgReq['http_status'])->toBe(403);
        $orgPlan = PlatformPlan::query()->where('slug', 'organization')->firstOrFail();
        $this->family->forceFill(['platform_plan_id' => $orgPlan->id])->save();
        $this->family->unsetRelation('platformPlan');

        // FundAdjustment mismatch (523-527)
        $adjId = (string) Str::uuid();
        $service->sync(
            $this->secretary,
            $this->family,
            $adjId,
            OfflineMutationType::FundAdjustment,
            ['amount' => 300, 'description' => 'Opening', 'recorded_at' => now()->toDateString()],
        );
        $adjMismatch = $service->sync(
            $this->secretary,
            $this->family,
            $adjId,
            OfflineMutationType::FundAdjustment,
            ['amount' => 400, 'description' => 'Opening', 'recorded_at' => now()->toDateString()],
        );
        expect($adjMismatch['http_status'])->toBe(409);

        // Validation failure normalizer (missing required fields -> 422)
        $invalidExpense = $service->sync(
            $this->secretary,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::Expense,
            ['amount' => 0],
        );
        expect($invalidExpense['http_status'])->toBe(422);
    });

    it('closes remaining OfflineSyncService branches, branch-scoped syncs, and defensive helper guards', function () {
        $service = app(OfflineSyncService::class);
        $cat = ExpenseCategory::query()->create(['family_id' => $this->family->id, 'name' => 'Ops']);

        // 1. Over 6-month advance amount via total amount exceeding 6 months -> InvalidArgumentException catch (108-113)
        $overAdvance = $service->sync(
            $this->secretary,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ManualPayment,
            [
                'member_id' => $this->member->id,
                'amount' => MemberCategory::Employed->monthlyAmount() * 10,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
            ],
        );
        expect($overAdvance['http_status'])->toBe(409)
            ->and($overAdvance['body']['code'] ?? null)->toBe('validation_error');

        // 2. Non-existent member_id (212) -> archived_member conflict (or validation)
        $missingMember = $service->sync(
            $this->secretary,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ManualPayment,
            [
                'member_id' => 999999,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
            ],
        );
        expect($missingMember['http_status'])->toBeIn([409, 422]);

        // 3. Deleted user id directly passed in payload after validation (212): delete user after lookup? Or check branch-scoped user (223-226)
        $branchA = FamilyBranch::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Branch A',
            'slug' => 'branch-a',
        ]);
        $branchB = FamilyBranch::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Branch B',
            'slug' => 'branch-b',
        ]);
        $this->family->forceFill(['branches_enabled' => true])->save();
        $branchRole = FamilyRole::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Branch Officer',
            'slug' => 'branch-officer',
            'all_branches' => false,
            'permissions' => [FamilyPermission::PaymentsRecord->value],
        ]);
        $secMembership = $this->secretary->membershipForFamily($this->family);
        $secMembership?->forceFill(['family_role_id' => $branchRole->id, 'primary_branch_id' => $branchA->id])->save();
        BranchMembership::query()->create([
            'family_id' => $this->family->id,
            'branch_id' => $branchA->id,
            'family_membership_id' => $secMembership?->id,
            'is_primary' => true,
        ]);
        $this->member->membershipForFamily($this->family)?->forceFill(['primary_branch_id' => $branchB->id])->save();

        $freshSec = $this->secretary->fresh();
        assert($freshSec instanceof User);
        $wrongBranch = $service->sync(
            $freshSec,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ManualPayment,
            [
                'member_id' => $this->member->id,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
            ],
        );
        expect($wrongBranch['http_status'])->toBe(403);

        // 4. ExpenseRequest when supportsApprovals becomes false inside locked transaction (449)
        $this->family->forceFill([
            'branches_enabled' => false,
            'subscription_status' => 'active',
            'trial_started_at' => null,
            'trial_ends_at' => null,
        ])->save();
        $secMembership?->forceFill(['family_role_id' => null])->save();
        $this->family->unsetRelation('platformPlan');
        $growthPlan = PlatformPlan::query()->where('slug', 'growth')->firstOrFail();
        $baseTxLevel = DB::transactionLevel();
        $downgradedInsideTx = false;
        Family::retrieved(function (Family $f) use ($growthPlan, $baseTxLevel, &$downgradedInsideTx): void {
            if ($f->id === $this->family->id && DB::transactionLevel() > $baseTxLevel && ! $downgradedInsideTx) {
                $downgradedInsideTx = true;
                $f->platform_plan_id = $growthPlan->id;
                $f->unsetRelation('platformPlan');
            }
        });
        $freshSec2 = $this->secretary->fresh();
        assert($freshSec2 instanceof User);
        $expReqUnsupported = $service->sync(
            $freshSec2,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::ExpenseRequest,
            [
                'expense_category_id' => (string) $cat->id,
                'amount' => '3000',
                'description' => 'After downgrade',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($expReqUnsupported['http_status'])->toBe(403);
        $this->family->forceFill(['subscription_status' => 'active'])->save();

        // 5. Numeric string values in syncExpense (hits intValue 578-580 & nullableIntValue 600-602)
        $freshSec3 = $this->secretary->fresh();
        assert($freshSec3 instanceof User);
        $strRes = $service->sync(
            $freshSec3,
            $this->family,
            (string) Str::uuid(),
            OfflineMutationType::Expense,
            [
                'expense_category_id' => (string) $cat->id,
                'amount' => '150',
                'description' => 'String number inputs',
                'spent_at' => now()->toDateString(),
            ],
        );
        expect($strRes['http_status'])->toBe(200);

        // 6. Direct invocation of private type/normalization helpers for defensive branches (582, 604, 618-622, 649-651, 655) & User::find returns null (212)
        $syncExpenseRef = new ReflectionMethod(OfflineSyncService::class, 'syncManualPayment');
        $noUser = $syncExpenseRef->invoke($service, $freshSec3, $this->family, (string) Str::uuid(), [
            'member_id' => 999999,
            'amount' => 100,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::Cash->value,
        ]);
        assert(is_array($noUser));
        expect($noUser['http_status'])->toBe(409);

        $intRef = new ReflectionMethod(OfflineSyncService::class, 'intValue');
        $nullableIntRef = new ReflectionMethod(OfflineSyncService::class, 'nullableIntValue');
        $strRef = new ReflectionMethod(OfflineSyncService::class, 'stringValue');
        $normRef = new ReflectionMethod(OfflineSyncService::class, 'normalizeValidationErrors');

        expect($nullableIntRef->invoke($service, ['x' => 'abc'], 'x'))->toBeNull()
            ->and($strRef->invoke($service, ['x' => 42], 'x'))->toBe('42')
            ->and($normRef->invoke($service, ['a' => 'single string', 'b' => 123, 'c' => ['ok']]))->toBe([
                'a' => ['single string'],
                'c' => ['ok'],
            ])
            ->and(fn () => $intRef->invoke($service, ['x' => 'bad'], 'x'))->toThrow(InvalidArgumentException::class)
            ->and(fn () => $strRef->invoke($service, ['x' => []], 'x'))->toThrow(InvalidArgumentException::class);
    });
});
