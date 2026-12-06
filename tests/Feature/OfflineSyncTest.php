<?php

declare(strict_types=1);

use App\Enums\MemberCategory;
use App\Enums\OfflineMutationType;
use App\Enums\PaymentMethod;
use App\Enums\ReconciliationPeriodStatus;
use App\Enums\Role;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExpenseRequest;
use App\Models\Family;
use App\Models\FundAdjustment;
use App\Models\PaymentBatch;
use App\Models\PlatformPlan;
use App\Models\ReconciliationPeriod;
use App\Models\User;
use App\Support\EffectiveLedger;
use Illuminate\Support\Str;

describe('Offline Sync Endpoint', function () {
    beforeEach(function () {
        $this->family = Family::factory()->create();
        $this->admin = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->financialSecretary = User::factory()->financialSecretary()->create(['family_id' => $this->family->id]);
        $this->member = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);

        Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'year' => (int) now()->format('Y'),
            'month' => (int) now()->format('m'),
            'expected_amount' => MemberCategory::Employed->monthlyAmount(),
        ]);
    });

    it('synchronizes all four allowed manual entry types and deduplicates repeated client_request_id replays', function () {
        $category = ExpenseCategory::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Utilities',
        ]);

        $paymentUuid = (string) Str::uuid();
        $paymentPayload = [
            'client_request_id' => $paymentUuid,
            'type' => OfflineMutationType::ManualPayment->value,
            'payload' => [
                'member_id' => $this->member->id,
                'amount' => MemberCategory::Employed->monthlyAmount(),
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash->value,
                'reference' => 'OFFLINE-PAY-1',
                'notes' => 'Collected offline',
            ],
        ];

        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", $paymentPayload)
            ->assertOk()
            ->assertJsonPath('status', 'completed')
            ->assertJsonPath('duplicate', false)
            ->assertJsonPath('record.type', OfflineMutationType::ManualPayment->value)
            ->assertJsonPath('record.amount', MemberCategory::Employed->monthlyAmount());

        // Repeated replay returns original result without duplicating
        $this->postJson("/{$this->family->slug}/offline-sync", $paymentPayload)
            ->assertOk()
            ->assertJsonPath('status', 'completed')
            ->assertJsonPath('duplicate', true);

        expect(PaymentBatch::query()->where('family_id', $this->family->id)->count())->toBe(1);

        $expenseUuid = (string) Str::uuid();
        $expensePayload = [
            'client_request_id' => $expenseUuid,
            'type' => OfflineMutationType::Expense->value,
            'payload' => [
                'expense_category_id' => $category->id,
                'amount' => 1500,
                'description' => 'Offline generator fuel',
                'spent_at' => now()->toDateString(),
            ],
        ];

        $this->postJson("/{$this->family->slug}/offline-sync", $expensePayload)
            ->assertOk()
            ->assertJsonPath('status', 'completed')
            ->assertJsonPath('duplicate', false);

        $this->postJson("/{$this->family->slug}/offline-sync", $expensePayload)
            ->assertOk()
            ->assertJsonPath('duplicate', true);

        expect(Expense::query()->where('family_id', $this->family->id)->count())->toBe(1);

        $adjustmentUuid = (string) Str::uuid();
        $adjustmentPayload = [
            'client_request_id' => $adjustmentUuid,
            'type' => OfflineMutationType::FundAdjustment->value,
            'payload' => [
                'amount' => 500,
                'description' => 'Offline opening correction',
                'recorded_at' => now()->toDateString(),
            ],
        ];

        $this->postJson("/{$this->family->slug}/offline-sync", $adjustmentPayload)
            ->assertOk()
            ->assertJsonPath('status', 'completed')
            ->assertJsonPath('duplicate', false);

        $this->postJson("/{$this->family->slug}/offline-sync", $adjustmentPayload)
            ->assertOk()
            ->assertJsonPath('duplicate', true);

        expect(FundAdjustment::query()->where('family_id', $this->family->id)->count())->toBe(1);

        // Balance = payment (2000) - expense (1500) + adjustment (500)
        $expectedBalance = MemberCategory::Employed->monthlyAmount() - 1500 + 500;
        expect(app(EffectiveLedger::class)->balance($this->family->id))->toBe($expectedBalance);

        // Organization plan supports expense_request
        $orgPlan = PlatformPlan::query()->firstOrCreate(
            ['slug' => 'organization'],
            ['name' => 'Organization', 'price' => 10000, 'features' => [], 'is_active' => true]
        );
        $this->family->update([
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
            'created_by' => $this->admin->id,
            'expense_approval_settings' => ['enabled' => true, 'threshold' => 1000, 'approvers' => 1],
        ]);

        $reqUuid = (string) Str::uuid();
        $reqPayload = [
            'client_request_id' => $reqUuid,
            'type' => OfflineMutationType::ExpenseRequest->value,
            'payload' => [
                'expense_category_id' => $category->id,
                'amount' => 3000,
                'description' => 'Hall roof repair request',
                'spent_at' => now()->toDateString(),
            ],
        ];

        $this->postJson("/{$this->family->slug}/offline-sync", $reqPayload)
            ->assertOk()
            ->assertJsonPath('status', 'completed')
            ->assertJsonPath('duplicate', false);

        $this->postJson("/{$this->family->slug}/offline-sync", $reqPayload)
            ->assertOk()
            ->assertJsonPath('duplicate', true);

        expect(ExpenseRequest::query()->where('family_id', $this->family->id)->count())->toBe(1);
    });

    it('rejects reusing an existing client_request_id with different payload details', function () {
        $uuid = (string) Str::uuid();

        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => $uuid,
                'type' => OfflineMutationType::Expense->value,
                'payload' => [
                    'amount' => 500,
                    'description' => 'Stationery',
                    'spent_at' => now()->toDateString(),
                ],
            ])
            ->assertOk();

        $this->postJson("/{$this->family->slug}/offline-sync", [
            'client_request_id' => $uuid,
            'type' => OfflineMutationType::Expense->value,
            'payload' => [
                'amount' => 900,
                'description' => 'Stationery',
                'spent_at' => now()->toDateString(),
            ],
        ])
            ->assertStatus(409)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'idempotency_mismatch');
    });

    it('returns structured conflict when target member is archived or belongs to another family', function () {
        $this->member->membershipForFamily($this->family)?->forceFill([
            'archived_at' => now(),
            'archived_by' => $this->admin->id,
        ])->save();

        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => (string) Str::uuid(),
                'type' => OfflineMutationType::ManualPayment->value,
                'payload' => [
                    'member_id' => $this->member->id,
                    'amount' => 1000,
                    'paid_at' => now()->toDateString(),
                ],
            ])
            ->assertStatus(409)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'archived_member');

        $otherFamily = Family::factory()->create();
        $outsider = User::factory()->member()->employed()->create(['family_id' => $otherFamily->id]);

        $this->postJson("/{$this->family->slug}/offline-sync", [
            'client_request_id' => (string) Str::uuid(),
            'type' => OfflineMutationType::ManualPayment->value,
            'payload' => [
                'member_id' => $outsider->id,
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
            ],
        ])
            ->assertStatus(409)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'archived_member');
    });

    it('returns closed_period conflict when entry date falls in a closed reconciliation period', function () {
        $closedDate = now()->subDays(5)->toDateString();

        ReconciliationPeriod::factory()->create([
            'family_id' => $this->family->id,
            'starts_at' => now()->subDays(10)->toDateString(),
            'ends_at' => now()->toDateString(),
            'status' => ReconciliationPeriodStatus::Closed,
        ]);

        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => (string) Str::uuid(),
                'type' => OfflineMutationType::Expense->value,
                'payload' => [
                    'amount' => 500,
                    'description' => 'Closed period expense',
                    'spent_at' => $closedDate,
                ],
            ])
            ->assertStatus(409)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'closed_period');
    });

    it('reauthorizes permissions and blocks downgraded or non-officer users', function () {
        $this->actingAs($this->member)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => (string) Str::uuid(),
                'type' => OfflineMutationType::FundAdjustment->value,
                'payload' => [
                    'amount' => 500,
                    'description' => 'Unauthorized adjustment',
                    'recorded_at' => now()->toDateString(),
                ],
            ])
            ->assertStatus(403)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'forbidden');

        // Demote financial secretary in active family
        $this->financialSecretary->membershipForFamily($this->family)?->update(['role' => Role::Member]);
        $this->financialSecretary->forceFill(['role' => Role::Member])->save();

        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => (string) Str::uuid(),
                'type' => OfflineMutationType::Expense->value,
                'payload' => [
                    'amount' => 500,
                    'description' => 'Post-demotion expense',
                    'spent_at' => now()->toDateString(),
                ],
            ])
            ->assertStatus(403)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'forbidden');
    });

    it('returns validation_error and approval_required conflicts cleanly', function () {
        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => (string) Str::uuid(),
                'type' => OfflineMutationType::FundAdjustment->value,
                'payload' => [
                    'amount' => 0,
                    'description' => 'Zero amount',
                    'recorded_at' => now()->toDateString(),
                ],
            ])
            ->assertStatus(422)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'validation_error');

        $orgPlan = PlatformPlan::query()->firstOrCreate(
            ['slug' => 'organization'],
            ['name' => 'Organization', 'price' => 10000, 'features' => [], 'is_active' => true]
        );
        $this->family->update([
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
            'created_by' => $this->admin->id,
            'expense_approval_settings' => ['enabled' => true, 'threshold' => 1000, 'approvers' => 1],
        ]);

        $this->actingAs($this->financialSecretary)
            ->postJson("/{$this->family->slug}/offline-sync", [
                'client_request_id' => (string) Str::uuid(),
                'type' => OfflineMutationType::Expense->value,
                'payload' => [
                    'amount' => 2500,
                    'description' => 'Above threshold direct expense',
                    'spent_at' => now()->toDateString(),
                ],
            ])
            ->assertStatus(409)
            ->assertJsonPath('status', 'conflict')
            ->assertJsonPath('code', 'approval_required');
    });
});
