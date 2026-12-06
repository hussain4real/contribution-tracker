<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\OfflineMutationType;
use App\Enums\PaymentMethod;
use App\Enums\PaymentSource;
use App\Exceptions\ClosedFinancialPeriod;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExpenseRequest;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\FundAdjustment;
use App\Models\Payment;
use App\Models\PaymentBatch;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Auth\Access\AuthorizationException;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Validator;
use Illuminate\Validation\Rule;
use Illuminate\Validation\Rules\Enum;
use Illuminate\Validation\ValidationException;
use InvalidArgumentException;

/**
 * @phpstan-type OfflineSyncBody array{
 *     status: 'completed'|'conflict',
 *     duplicate?: bool,
 *     code?: string,
 *     message?: string,
 *     errors?: array<string, list<string>>,
 *     record?: array{id: int, type: string, label: string, amount: int}
 * }
 * @phpstan-type OfflineSyncResult array{http_status: int, body: OfflineSyncBody}
 */
class OfflineSyncService
{
    public function __construct(
        private PaymentAllocationService $allocationService,
        private ExpenseGovernance $governance,
        private ReconciliationPeriodGuard $periodGuard,
        private AuditEventRecorder $auditRecorder,
        private BranchScope $branchScope,
    ) {}

    /**
     * Synchronize one offline manual mutation with full server reauthorization and idempotency.
     *
     * @param  array<string, mixed>  $payload
     * @return OfflineSyncResult
     */
    public function sync(
        User $user,
        Family $family,
        string $clientRequestId,
        OfflineMutationType $type,
        array $payload,
    ): array {
        $actorMembership = FamilyMembership::query()
            ->where('family_id', $family->id)
            ->where('user_id', $user->id)
            ->active()
            ->first();

        if (! $actorMembership instanceof FamilyMembership) {
            return $this->conflict(
                httpStatus: 403,
                code: 'forbidden',
                message: 'You are no longer an active member of this family.',
            );
        }

        try {
            return match ($type) {
                OfflineMutationType::ManualPayment => $this->syncManualPayment($user, $family, $clientRequestId, $payload),
                OfflineMutationType::Expense => $this->syncExpense($user, $family, $clientRequestId, $payload),
                OfflineMutationType::ExpenseRequest => $this->syncExpenseRequest($user, $family, $clientRequestId, $payload),
                OfflineMutationType::FundAdjustment => $this->syncFundAdjustment($user, $family, $clientRequestId, $payload),
            };
        } catch (ClosedFinancialPeriod $exception) {
            return $this->conflict(
                httpStatus: 409,
                code: 'closed_period',
                message: $exception->getMessage(),
            );
        } catch (AuthorizationException $exception) {
            return $this->conflict(
                httpStatus: 403,
                code: 'forbidden',
                message: $exception->getMessage() !== '' ? $exception->getMessage() : 'You do not have permission to perform this action.',
            );
        } catch (ValidationException $exception) {
            $errors = $this->normalizeValidationErrors($exception->errors());
            $firstMessage = collect($errors)->flatten()->first();

            return $this->conflict(
                httpStatus: 422,
                code: 'validation_error',
                message: is_string($firstMessage) ? $firstMessage : 'The submitted entry failed validation.',
                errors: $errors,
            );
        } catch (InvalidArgumentException $exception) {
            return $this->conflict(
                httpStatus: 409,
                code: 'validation_error',
                message: $exception->getMessage(),
            );
        }
    }

    /**
     * @param  array<string, mixed>  $payload
     * @return OfflineSyncResult
     */
    private function syncManualPayment(
        User $user,
        Family $family,
        string $clientRequestId,
        array $payload,
    ): array {
        if (! Gate::forUser($user)->allows('create', Payment::class)) {
            throw new AuthorizationException('You do not have permission to record manual payments.');
        }

        /** @var array<string, mixed> $validated */
        $validated = Validator::make($payload, [
            'member_id' => ['required', 'integer'],
            'amount' => ['required', 'integer', 'min:1'],
            'paid_at' => ['required', 'date'],
            'notes' => ['nullable', 'string', 'max:500'],
            'method' => ['sometimes', new Enum(PaymentMethod::class)],
            'reference' => ['nullable', 'string', 'max:255'],
            'target_year' => ['nullable', 'integer', 'min:2020', 'max:2100'],
            'target_month' => ['nullable', 'integer', 'min:1', 'max:12'],
        ], [
            'member_id.required' => 'Please select a family member.',
            'amount.required' => 'Please enter the payment amount.',
            'amount.integer' => 'The amount must be a whole number.',
            'amount.min' => 'The amount must be at least 1.',
            'paid_at.required' => 'Please enter the payment date.',
            'paid_at.date' => 'Please enter a valid payment date.',
        ])->validate();

        $memberId = $this->intValue($validated, 'member_id');
        $amount = $this->intValue($validated, 'amount');
        $paidAt = Carbon::parse($this->stringValue($validated, 'paid_at'))->toDateString();
        $methodValue = $this->nullableStringValue($validated, 'method') ?? PaymentMethod::Cash->value;
        $method = PaymentMethod::from($methodValue);
        $reference = $this->nullableStringValue($validated, 'reference');
        $notes = $this->nullableStringValue($validated, 'notes');
        $targetYear = $this->nullableIntValue($validated, 'target_year');
        $targetMonth = $this->nullableIntValue($validated, 'target_month');

        if ($targetYear !== null && $targetMonth !== null) {
            $targetDate = now()->startOfMonth()->setYear($targetYear)->setMonth($targetMonth);
            $maxAdvanceDate = now()->startOfMonth()->addMonths(6);

            if ($targetDate->gt($maxAdvanceDate)) {
                throw ValidationException::withMessages([
                    'target_month' => ['Advance payments are limited to 6 months ahead.'],
                ]);
            }
        }

        $existing = PaymentBatch::query()
            ->where('family_id', $family->id)
            ->where('idempotency_key', $clientRequestId)
            ->with('membership')
            ->first();

        if ($existing instanceof PaymentBatch) {
            $matches = $existing->membership?->user_id === $memberId
                && $existing->total_amount === $amount
                && $existing->paid_at->toDateString() === $paidAt
                && $existing->recorded_by === $user->id
                && $existing->method === $method
                && $existing->reference === $reference
                && $existing->notes === $notes;

            if (! $matches) {
                return $this->conflict(
                    httpStatus: 409,
                    code: 'idempotency_mismatch',
                    message: 'This offline request ID was already used for a different payment.',
                );
            }

            return $this->completed(
                duplicate: true,
                id: $existing->id,
                type: OfflineMutationType::ManualPayment,
                label: "Receipt #{$existing->receipt_number}",
                amount: $existing->total_amount,
            );
        }

        $this->periodGuard->ensureDateIsWritable($family->id, $paidAt);

        $member = User::query()->find($memberId);
        $membership = $member instanceof User
            ? FamilyMembership::query()
                ->where('family_id', $family->id)
                ->where('user_id', $member->id)
                ->active()
                ->first()
            : null;

        if (! $member instanceof User || ! $membership instanceof FamilyMembership) {
            return $this->conflict(
                httpStatus: 409,
                code: 'archived_member',
                message: 'The selected member is archived or no longer active in this family.',
            );
        }

        if ($family->branches_enabled) {
            $allowedBranches = $user->accessibleBranchIds($family);

            if ($allowedBranches !== null && ($membership->primary_branch_id === null || ! in_array($membership->primary_branch_id, $allowedBranches, true))) {
                throw new AuthorizationException('You do not have permission to record payments for members in this branch.');
            }
        }

        if ($membership->monthlyAmount() === null) {
            return $this->conflict(
                httpStatus: 422,
                code: 'validation_error',
                message: 'This member does not have a contribution category assigned.',
                errors: ['member_id' => ['This member does not have a contribution category assigned.']],
            );
        }

        $batch = $this->allocationService->createBatch(
            member: $member,
            amount: $amount,
            paidAt: $paidAt,
            recordedBy: $user,
            notes: $notes,
            targetYear: $targetYear,
            targetMonth: $targetMonth,
            family: $family,
            method: $method,
            source: PaymentSource::Manual,
            reference: $reference,
            idempotencyKey: $clientRequestId,
        );

        return $this->completed(
            duplicate: false,
            id: $batch->id,
            type: OfflineMutationType::ManualPayment,
            label: "Receipt #{$batch->receipt_number}",
            amount: $batch->total_amount,
        );
    }

    /**
     * @param  array<string, mixed>  $payload
     * @return OfflineSyncResult
     */
    private function syncExpense(
        User $user,
        Family $family,
        string $clientRequestId,
        array $payload,
    ): array {
        if (! Gate::forUser($user)->allows('create', Expense::class)) {
            throw new AuthorizationException('You do not have permission to record expenses.');
        }

        /** @var array<string, mixed> $validated */
        $validated = Validator::make($payload, [
            'expense_category_id' => ['nullable', 'integer', Rule::exists(ExpenseCategory::class, 'id')->where('family_id', $family->id)],
            'amount' => ['required', 'integer', 'min:1'],
            'description' => ['required', 'string', 'max:1000'],
            'spent_at' => ['required', 'date'],
        ], [
            'amount.required' => 'Please enter the expense amount.',
            'amount.integer' => 'The amount must be a whole number.',
            'amount.min' => 'The amount must be at least 1.',
            'description.required' => 'Please enter a description for the expense.',
            'spent_at.required' => 'Please enter the date the expense was incurred.',
            'spent_at.date' => 'Please enter a valid expense date.',
        ])->validate();

        $amount = $this->intValue($validated, 'amount');
        $categoryId = $this->nullableIntValue($validated, 'expense_category_id');
        $description = $this->stringValue($validated, 'description');
        $spentAt = Carbon::parse($this->stringValue($validated, 'spent_at'))->toDateString();

        $existing = Expense::query()
            ->where('family_id', $family->id)
            ->where('idempotency_key', $clientRequestId)
            ->first();

        if ($existing instanceof Expense) {
            if (
                $existing->recorded_by !== $user->id
                || $existing->amount !== $amount
                || $existing->expense_category_id !== $categoryId
                || $existing->description !== $description
                || $existing->spent_at->toDateString() !== $spentAt
            ) {
                return $this->conflict(
                    httpStatus: 409,
                    code: 'idempotency_mismatch',
                    message: 'This offline request ID was already used for a different expense.',
                );
            }

            return $this->completed(
                duplicate: true,
                id: $existing->id,
                type: OfflineMutationType::Expense,
                label: $existing->description,
                amount: $existing->amount,
            );
        }

        if (ExpenseRequest::query()->where('family_id', $family->id)->where('idempotency_key', $clientRequestId)->exists()) {
            return $this->conflict(
                httpStatus: 409,
                code: 'idempotency_mismatch',
                message: 'This offline request ID already belongs to an expense request.',
            );
        }

        $this->periodGuard->ensureDateIsWritable($family->id, $spentAt);

        if ($this->governance->requiredApprovals($family, $amount) > 0) {
            return $this->conflict(
                httpStatus: 409,
                code: 'approval_required',
                message: 'This expense exceeds your family approval threshold and must be submitted as an expense request.',
            );
        }

        $branchId = $this->branchScope->resolveWriteBranchId($user, $family);

        /** @var Expense $expense */
        $expense = DB::transaction(function () use ($family, $branchId, $categoryId, $amount, $description, $spentAt, $user, $clientRequestId): Expense {
            Family::query()->lockForUpdate()->findOrFail($family->id);

            return Expense::query()->create([
                'family_id' => $family->id,
                'branch_id' => $branchId,
                'expense_category_id' => $categoryId,
                'amount' => $amount,
                'description' => $description,
                'spent_at' => $spentAt,
                'recorded_by' => $user->id,
                'idempotency_key' => $clientRequestId,
            ]);
        }, attempts: 3);

        return $this->completed(
            duplicate: false,
            id: $expense->id,
            type: OfflineMutationType::Expense,
            label: $expense->description,
            amount: $expense->amount,
        );
    }

    /**
     * @param  array<string, mixed>  $payload
     * @return OfflineSyncResult
     */
    private function syncExpenseRequest(
        User $user,
        Family $family,
        string $clientRequestId,
        array $payload,
    ): array {
        if (! $user->canRecordPayments() || ! $this->governance->supportsApprovals($family)) {
            throw new AuthorizationException('Expense requests require officer permissions and an active Organization plan.');
        }

        /** @var array<string, mixed> $validated */
        $validated = Validator::make($payload, [
            'expense_category_id' => ['nullable', 'integer', Rule::exists(ExpenseCategory::class, 'id')->where('family_id', $family->id)],
            'amount' => ['required', 'integer', 'min:1'],
            'description' => ['required', 'string', 'max:1000'],
            'spent_at' => ['required', 'date'],
        ], [
            'amount.required' => 'Please enter the expense amount.',
            'amount.integer' => 'The amount must be a whole number.',
            'amount.min' => 'The amount must be at least 1.',
            'description.required' => 'Please enter a description for the expense request.',
            'spent_at.required' => 'Please enter the expected expense date.',
            'spent_at.date' => 'Please enter a valid expense date.',
        ])->validate();

        $amount = $this->intValue($validated, 'amount');
        $categoryId = $this->nullableIntValue($validated, 'expense_category_id');
        $description = $this->stringValue($validated, 'description');
        $spentAt = Carbon::parse($this->stringValue($validated, 'spent_at'))->toDateString();

        $existing = ExpenseRequest::query()
            ->where('family_id', $family->id)
            ->where('idempotency_key', $clientRequestId)
            ->first();

        if ($existing instanceof ExpenseRequest) {
            if (
                $existing->requested_by !== $user->id
                || $existing->amount !== $amount
                || $existing->expense_category_id !== $categoryId
                || $existing->description !== $description
                || $existing->spent_at->toDateString() !== $spentAt
            ) {
                return $this->conflict(
                    httpStatus: 409,
                    code: 'idempotency_mismatch',
                    message: 'This offline request ID was already used for a different expense request.',
                );
            }

            return $this->completed(
                duplicate: true,
                id: $existing->id,
                type: OfflineMutationType::ExpenseRequest,
                label: $existing->description,
                amount: $existing->amount,
            );
        }

        if (Expense::query()->where('family_id', $family->id)->where('idempotency_key', $clientRequestId)->exists()) {
            return $this->conflict(
                httpStatus: 409,
                code: 'idempotency_mismatch',
                message: 'This offline request ID already belongs to a posted expense.',
            );
        }

        $this->periodGuard->ensureDateIsWritable($family->id, $spentAt);

        /** @var ExpenseRequest $expenseRequest */
        $expenseRequest = DB::transaction(function () use ($family, $user, $categoryId, $amount, $description, $spentAt, $clientRequestId): ExpenseRequest {
            $lockedFamily = Family::query()->lockForUpdate()->findOrFail($family->id);

            if (! $this->governance->supportsApprovals($lockedFamily)) {
                throw new AuthorizationException('Expense requests require an active Organization plan.');
            }

            $required = $this->governance->requiredApprovals($lockedFamily, $amount);
            $created = ExpenseRequest::query()->create([
                'family_id' => $lockedFamily->id,
                'requested_by' => $user->id,
                'expense_category_id' => $categoryId,
                'amount' => $amount,
                'description' => $description,
                'spent_at' => $spentAt,
                'status' => $required === 0 ? 'approved' : 'submitted',
                'required_approvals' => $required,
                'idempotency_key' => $clientRequestId,
            ]);

            $this->auditRecorder->record($created, 'expense_request.submitted', $lockedFamily->id, $user->id);

            return $created;
        }, attempts: 3);

        return $this->completed(
            duplicate: false,
            id: $expenseRequest->id,
            type: OfflineMutationType::ExpenseRequest,
            label: $expenseRequest->description,
            amount: $expenseRequest->amount,
        );
    }

    /**
     * @param  array<string, mixed>  $payload
     * @return OfflineSyncResult
     */
    private function syncFundAdjustment(
        User $user,
        Family $family,
        string $clientRequestId,
        array $payload,
    ): array {
        if (! Gate::forUser($user)->allows('create', FundAdjustment::class)) {
            throw new AuthorizationException('You do not have permission to record fund adjustments.');
        }

        /** @var array<string, mixed> $validated */
        $validated = Validator::make($payload, [
            'amount' => ['required', 'integer', 'not_in:0'],
            'description' => ['required', 'string', 'max:1000'],
            'recorded_at' => ['required', 'date'],
        ], [
            'amount.required' => 'Please enter the adjustment amount.',
            'amount.integer' => 'The amount must be a whole number.',
            'amount.not_in' => 'The adjustment amount cannot be zero.',
            'description.required' => 'Please enter a description for the adjustment.',
            'recorded_at.required' => 'Please enter the adjustment date.',
            'recorded_at.date' => 'Please enter a valid date.',
        ])->validate();

        $amount = $this->intValue($validated, 'amount');
        $description = $this->stringValue($validated, 'description');
        $recordedAt = Carbon::parse($this->stringValue($validated, 'recorded_at'))->toDateString();

        $existing = FundAdjustment::query()
            ->where('family_id', $family->id)
            ->where('idempotency_key', $clientRequestId)
            ->first();

        if ($existing instanceof FundAdjustment) {
            if (
                $existing->recorded_by !== $user->id
                || $existing->amount !== $amount
                || $existing->description !== $description
                || $existing->recorded_at->toDateString() !== $recordedAt
            ) {
                return $this->conflict(
                    httpStatus: 409,
                    code: 'idempotency_mismatch',
                    message: 'This offline request ID was already used for a different fund adjustment.',
                );
            }

            return $this->completed(
                duplicate: true,
                id: $existing->id,
                type: OfflineMutationType::FundAdjustment,
                label: $existing->description,
                amount: $existing->amount,
            );
        }

        $this->periodGuard->ensureDateIsWritable($family->id, $recordedAt);

        $branchId = $this->branchScope->resolveWriteBranchId($user, $family);

        /** @var FundAdjustment $adjustment */
        $adjustment = DB::transaction(function () use ($family, $branchId, $amount, $description, $recordedAt, $user, $clientRequestId): FundAdjustment {
            Family::query()->lockForUpdate()->findOrFail($family->id);

            return FundAdjustment::query()->create([
                'family_id' => $family->id,
                'branch_id' => $branchId,
                'amount' => $amount,
                'description' => $description,
                'recorded_at' => $recordedAt,
                'recorded_by' => $user->id,
                'idempotency_key' => $clientRequestId,
            ]);
        }, attempts: 3);

        return $this->completed(
            duplicate: false,
            id: $adjustment->id,
            type: OfflineMutationType::FundAdjustment,
            label: $adjustment->description,
            amount: $adjustment->amount,
        );
    }

    /**
     * @param  array<string, mixed>  $data
     */
    private function intValue(array $data, string $key): int
    {
        $value = $data[$key] ?? null;

        if (is_int($value)) {
            return $value;
        }

        if (is_string($value) && is_numeric($value)) {
            return (int) $value;
        }

        throw new InvalidArgumentException("Invalid integer value for {$key}.");
    }

    /**
     * @param  array<string, mixed>  $data
     */
    private function nullableIntValue(array $data, string $key): ?int
    {
        $value = $data[$key] ?? null;

        if ($value === null || $value === '') {
            return null;
        }

        if (is_int($value)) {
            return $value;
        }

        if (is_string($value) && is_numeric($value)) {
            return (int) $value;
        }

        return null;
    }

    /**
     * @param  array<string, mixed>  $data
     */
    private function stringValue(array $data, string $key): string
    {
        $value = $data[$key] ?? null;

        if (is_string($value)) {
            return $value;
        }

        if (is_int($value) || is_float($value)) {
            return (string) $value;
        }

        throw new InvalidArgumentException("Invalid string value for {$key}.");
    }

    /**
     * @param  array<string, mixed>  $data
     */
    private function nullableStringValue(array $data, string $key): ?string
    {
        $value = $data[$key] ?? null;

        if (! is_string($value) || trim($value) === '') {
            return null;
        }

        return $value;
    }

    /**
     * @param  array<array-key, mixed>  $errors
     * @return array<string, list<string>>
     */
    private function normalizeValidationErrors(array $errors): array
    {
        $normalized = [];

        foreach ($errors as $field => $messages) {
            if (is_string($messages)) {
                $normalized[(string) $field] = [$messages];

                continue;
            }

            if (! is_array($messages)) {
                continue;
            }

            $list = [];
            foreach ($messages as $message) {
                if (is_string($message)) {
                    $list[] = $message;
                }
            }

            if ($list !== []) {
                $normalized[(string) $field] = $list;
            }
        }

        return $normalized;
    }

    /**
     * @return OfflineSyncResult
     */
    private function completed(
        bool $duplicate,
        int $id,
        OfflineMutationType $type,
        string $label,
        int $amount,
    ): array {
        return [
            'http_status' => 200,
            'body' => [
                'status' => 'completed',
                'duplicate' => $duplicate,
                'record' => [
                    'id' => $id,
                    'type' => $type->value,
                    'label' => $label,
                    'amount' => $amount,
                ],
            ],
        ];
    }

    /**
     * @param  array<string, list<string>>  $errors
     * @return OfflineSyncResult
     */
    private function conflict(
        int $httpStatus,
        string $code,
        string $message,
        array $errors = [],
    ): array {
        $body = [
            'status' => 'conflict',
            'code' => $code,
            'message' => $message,
        ];

        if ($errors !== []) {
            $body['errors'] = $errors;
        }

        return [
            'http_status' => $httpStatus,
            'body' => $body,
        ];
    }
}
