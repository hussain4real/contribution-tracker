<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\PaymentMethod;
use App\Enums\PaymentSource;
use App\Jobs\SendPaymentReceipt;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyMembership;
use App\Models\FinancialReversal;
use App\Models\Payment;
use App\Models\PaymentBatch;
use App\Models\User;
use DateTimeInterface;
use Illuminate\Support\Carbon;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use InvalidArgumentException;

class PaymentAllocationService
{
    /**
     * Compatibility entry point for callers that only need allocation rows.
     *
     * @return Collection<int, Payment>
     */
    public function allocate(
        User $member,
        int $amount,
        DateTimeInterface|string $paidAt,
        User $recordedBy,
        ?string $notes = null,
        ?int $targetYear = null,
        ?int $targetMonth = null,
        ?Family $family = null,
    ): Collection {
        return $this->createBatch(
            member: $member,
            amount: $amount,
            paidAt: $paidAt,
            recordedBy: $recordedBy,
            notes: $notes,
            targetYear: $targetYear,
            targetMonth: $targetMonth,
            family: $family,
        )->allocations;
    }

    /** @param list<array{year: int, month: int, period: string, amount: int}>|null $expectedAllocations */
    public function createBatch(
        User $member,
        int $amount,
        DateTimeInterface|string $paidAt,
        User $recordedBy,
        ?string $notes = null,
        ?int $targetYear = null,
        ?int $targetMonth = null,
        ?Family $family = null,
        PaymentMethod $method = PaymentMethod::Cash,
        PaymentSource $source = PaymentSource::Manual,
        ?string $reference = null,
        ?string $idempotencyKey = null,
        ?PaymentBatch $replaces = null,
        ?array $expectedAllocations = null,
        ?int $reviewExpiresAt = null,
    ): PaymentBatch {
        $family ??= $recordedBy->currentFamily ?? $recordedBy->family;

        if (! $family instanceof Family) {
            throw new InvalidArgumentException('A family context is required to allocate a payment.');
        }

        if ($amount < 1) {
            throw new InvalidArgumentException('The payment amount must be at least one whole currency unit.');
        }

        $idempotencyKey ??= (string) Str::uuid();

        return DB::transaction(function () use (
            $member,
            $amount,
            $paidAt,
            $recordedBy,
            $notes,
            $targetYear,
            $targetMonth,
            $family,
            $method,
            $source,
            $reference,
            $idempotencyKey,
            $replaces,
            $expectedAllocations,
            $reviewExpiresAt,
        ): PaymentBatch {
            $lockedFamily = Family::query()->lockForUpdate()->findOrFail($family->id);
            $existing = PaymentBatch::query()->where('family_id', $family->id)
                ->where('idempotency_key', $idempotencyKey)
                ->lockForUpdate()->first();
            if ($existing instanceof PaymentBatch) {
                $existing->setRelation('allocations', $existing->allocations()->lockForUpdate()->get());
                if ($expectedAllocations !== null) {
                    $this->verifyReviewedReplay($existing, $member, $amount, $paidAt, $recordedBy, $method, $reference, $notes, $expectedAllocations);
                }

                return $existing;
            }
            if ($reviewExpiresAt !== null && $reviewExpiresAt < now()->timestamp) {
                throw ValidationException::withMessages(['review' => 'The payment details changed or the review expired. Review it again.']);
            }
            if ($targetYear !== null && $targetMonth !== null) {
                $maximumAdvanceDate = now()->startOfMonth()->addMonths(6);
                if (($targetYear * 12) + $targetMonth > ($maximumAdvanceDate->year * 12) + $maximumAdvanceDate->month) {
                    throw new InvalidArgumentException('The payment exceeds the six-month advance-payment limit.');
                }
            }
            $membership = FamilyMembership::query()
                ->where('family_id', $lockedFamily->id)
                ->where('user_id', $member->id)
                ->active()
                ->lockForUpdate()
                ->first();

            if (! $membership instanceof FamilyMembership) {
                throw new InvalidArgumentException('The selected member does not belong to the active family.');
            }

            if ($replaces instanceof PaymentBatch
                && ($replaces->family_id !== $lockedFamily->id
                    || $replaces->family_membership_id !== $membership->id)) {
                throw new InvalidArgumentException('A corrected receipt must replace a receipt for the same family membership.');
            }

            $maximumReceiptNumber = PaymentBatch::query()
                ->where('family_id', $lockedFamily->id)
                ->orderByDesc('receipt_number')
                ->lockForUpdate()
                ->value('receipt_number');
            $nextReceiptNumber = is_numeric($maximumReceiptNumber)
                ? ((int) $maximumReceiptNumber) + 1
                : 1;

            $branchId = $lockedFamily->branches_enabled
                ? ($membership->primary_branch_id ?? FamilyBranch::query()
                    ->where('family_id', $lockedFamily->id)
                    ->orderByDesc('is_head_office')
                    ->orderBy('id')
                    ->value('id'))
                : null;

            $batch = PaymentBatch::query()->create([
                'family_id' => $lockedFamily->id,
                'branch_id' => $branchId,
                'family_membership_id' => $membership->id,
                'member_name' => $membership->displayName(),
                'total_amount' => $amount,
                'paid_at' => $paidAt,
                'method' => $method,
                'source' => $source,
                'reference' => $reference,
                'recorded_by' => $recordedBy->id,
                'notes' => $notes,
                'receipt_number' => $nextReceiptNumber,
                'idempotency_key' => $idempotencyKey,
            ]);

            $remainingAmount = $this->allocateToContributions(
                batch: $batch,
                member: $member,
                family: $lockedFamily,
                membership: $membership,
                amount: $amount,
                paidAt: $paidAt,
                recordedBy: $recordedBy,
                notes: $notes,
                targetYear: $targetYear,
                targetMonth: $targetMonth,
                replaces: $replaces,
            );

            if ($remainingAmount !== 0) {
                throw new InvalidArgumentException('The payment exceeds the six-month advance-payment limit.');
            }

            if ($expectedAllocations !== null) {
                $actualAllocations = array_values($batch->allocations()->with('contribution')->get()->map(function (Payment $payment): array {
                    $contribution = $payment->contribution;
                    if (! $contribution instanceof Contribution) {
                        throw new InvalidArgumentException('The payment allocation has no contribution.');
                    }

                    return ['year' => $contribution->year, 'month' => $contribution->month,
                        'period' => $contribution->period_label, 'amount' => $payment->amount];
                })->all());
                if (! $this->allocationsMatch($actualAllocations, $expectedAllocations)) {
                    throw ValidationException::withMessages(['review' => 'Contribution balances changed. Review the payment again before recording it.']);
                }
            }

            if ($source !== PaymentSource::Backfill) {
                $batch->receiptDeliveries()->create(['channel' => 'mail', 'status' => 'queued']);
                $batch->receiptDeliveries()->create([
                    'channel' => 'whatsapp',
                    'status' => $member->hasVerifiedWhatsApp() ? 'queued' : 'unavailable',
                ]);
                SendPaymentReceipt::dispatch($batch->id, $member->id, 'mail');

                if ($member->hasVerifiedWhatsApp()) {
                    SendPaymentReceipt::dispatch($batch->id, $member->id, 'whatsapp');
                }
            }

            return $batch->load('allocations');
        }, 3);
    }

    /** @param list<array{year: int, month: int, period: string, amount: int}> $expectedAllocations */
    private function verifyReviewedReplay(PaymentBatch $batch, User $member, int $amount, DateTimeInterface|string $paidAt, User $recordedBy, PaymentMethod $method, ?string $reference, ?string $notes, array $expectedAllocations): void
    {
        $matches = $batch->membership?->user_id === $member->id && $batch->total_amount === $amount
            && $batch->paid_at->toDateString() === Carbon::parse($paidAt)->toDateString()
            && $batch->recorded_by === $recordedBy->id && $batch->method === $method
            && $batch->reference === $reference && $batch->notes === $notes;
        $allocations = $batch->allocations()->lockForUpdate()->get();
        $contributions = Contribution::query()->whereIntegerInRaw('id', $allocations->pluck('contribution_id')->all())
            ->lockForUpdate()->get()->keyBy('id');
        $actual = array_values($allocations->map(function (Payment $payment) use ($contributions): array {
            $contribution = $contributions->get($payment->contribution_id);
            if (! $contribution instanceof Contribution) {
                throw new InvalidArgumentException('The payment allocation has no contribution.');
            }

            return ['year' => $contribution->year, 'month' => $contribution->month,
                'period' => $contribution->period_label, 'amount' => $payment->amount];
        })->all());
        if (! $matches || ! $this->allocationsMatch($actual, $expectedAllocations)) {
            throw ValidationException::withMessages(['review' => 'This payment request key was already used for different details.']);
        }
    }

    /**
     * @param  list<array{year: int, month: int, period: string, amount: int}>  $actual
     * @param  list<array{year: int, month: int, period: string, amount: int}>  $expected
     */
    private function allocationsMatch(array $actual, array $expected): bool
    {
        $compare = fn (array $left, array $right): int => [$left['year'], $left['month'], $left['period'], $left['amount']]
            <=> [$right['year'], $right['month'], $right['period'], $right['amount']];
        usort($actual, $compare);
        usort($expected, $compare);

        return $actual === $expected;
    }

    private function allocateToContributions(
        PaymentBatch $batch,
        User $member,
        Family $family,
        FamilyMembership $membership,
        int $amount,
        DateTimeInterface|string $paidAt,
        User $recordedBy,
        ?string $notes,
        ?int $targetYear,
        ?int $targetMonth,
        ?PaymentBatch $replaces,
    ): int {
        $remainingAmount = $amount;
        $allContributions = Contribution::query()
            ->forUser($member)
            ->where('family_id', $family->id)
            ->oldestFirst()
            ->lockForUpdate()
            ->get();
        $allPayments = Payment::query()
            ->whereIntegerInRaw('contribution_id', $allContributions->modelKeys())
            ->lockForUpdate()
            ->get();
        $batchIds = $allPayments->map(fn (Payment $payment): ?int => $payment->payment_batch_id)
            ->filter(fn (?int $id): bool => $id !== null)->unique()->all();
        $existingBatchIds = PaymentBatch::query()->whereIntegerInRaw('id', $batchIds)->lockForUpdate()->pluck('id');
        $reversedBatchIds = FinancialReversal::query()->where('reversible_type', PaymentBatch::MORPH_TYPE)
            ->whereIntegerInRaw('reversible_id', $batchIds)->lockForUpdate()->pluck('reversible_id');
        $payments = $allPayments->filter(fn (Payment $payment): bool => $payment->payment_batch_id === null
            || ($existingBatchIds->contains($payment->payment_batch_id) && ! $reversedBatchIds->contains($payment->payment_batch_id)))
            ->groupBy('contribution_id');
        $replacedContributions = $replaces instanceof PaymentBatch
            ? $replaces->allocations()->lockForUpdate()->pluck('contribution_id')->all()
            : [];
        $maximumAdvanceDate = now()->startOfMonth()->addMonths(6);
        $maximumPeriod = $maximumAdvanceDate->year * 100 + $maximumAdvanceDate->month;
        if ($allContributions->contains(fn (Contribution $contribution): bool => in_array($contribution->id, $replacedContributions, true)
            && $contribution->year * 100 + $contribution->month > $maximumPeriod)) {
            throw new InvalidArgumentException('The original receipt includes a contribution beyond the six-month advance-payment limit.');
        }
        $contributions = $allContributions->filter(function (Contribution $contribution) use ($payments, $replacedContributions, $maximumPeriod): bool {
            $contribution->setRelation('payments', $payments->get($contribution->id, new \Illuminate\Database\Eloquent\Collection));

            return $contribution->year * 100 + $contribution->month <= $maximumPeriod
                && ($contribution->balance > 0 || in_array($contribution->id, $replacedContributions, true));
        });

        if ($targetYear !== null && $targetMonth !== null) {
            $target = $allContributions->first(fn (Contribution $contribution): bool => $contribution->year === $targetYear && $contribution->month === $targetMonth)
                ?? $this->findOrCreateContribution($member, $family, $membership, $targetYear, $targetMonth);

            if (! $target->isPaid() && ! $contributions->contains('id', $target->id)) {
                $contributions->push($target);
            }
        }

        if ($contributions->isEmpty()) {
            $year = $targetYear ?? now()->year;
            $month = $targetMonth ?? now()->month;
            $contributions->push($allContributions->first(fn (Contribution $contribution): bool => $contribution->year === $year && $contribution->month === $month)
                ?? $this->findOrCreateContribution($member, $family, $membership, $year, $month));
        }

        $contributions = $contributions
            ->sortBy(fn (Contribution $contribution): int => ($contribution->year * 100) + $contribution->month)
            ->values();

        foreach ($contributions as $contribution) {
            $remainingAmount = $this->allocateLine(
                $batch,
                $contribution,
                $remainingAmount,
                $paidAt,
                $recordedBy,
                $notes,
                $replaces,
            );

            if ($remainingAmount === 0) {
                return 0;
            }
        }

        $lastContribution = $contributions->reverse()->firstOrFail();
        $cursor = Carbon::createFromDate($lastContribution->year, $lastContribution->month, 1)->startOfMonth()->addMonth();
        while ($remainingAmount > 0 && $cursor->lte($maximumAdvanceDate)) {
            $contribution = $allContributions->first(fn (Contribution $item): bool => $item->year === $cursor->year && $item->month === $cursor->month)
                ?? $this->findOrCreateContribution($member, $family, $membership, $cursor->year, $cursor->month);
            $remainingAmount = $this->allocateLine(
                $batch,
                $contribution,
                $remainingAmount,
                $paidAt,
                $recordedBy,
                $notes,
                $replaces,
            );
            $cursor->addMonth();
        }

        return $remainingAmount;
    }

    private function allocateLine(
        PaymentBatch $batch,
        Contribution $contribution,
        int $remainingAmount,
        DateTimeInterface|string $paidAt,
        User $recordedBy,
        ?string $notes,
        ?PaymentBatch $replaces,
    ): int {
        $replacedAmount = $replaces instanceof PaymentBatch
            ? $replaces->allocations()->where('contribution_id', $contribution->id)->lockForUpdate()->get()->sum(fn (Payment $payment): int => $payment->amount)
            : 0;
        $amountToApply = min($remainingAmount, $contribution->balance + $replacedAmount);

        if ($amountToApply <= 0) {
            return $remainingAmount;
        }

        Payment::query()->create([
            'contribution_id' => $contribution->id,
            'payment_batch_id' => $batch->id,
            'amount' => $amountToApply,
            'paid_at' => $paidAt,
            'recorded_by' => $recordedBy->id,
            'notes' => $notes,
        ]);

        return $remainingAmount - $amountToApply;
    }

    private function findOrCreateContribution(
        User $member,
        Family $family,
        FamilyMembership $membership,
        int $year,
        int $month,
    ): Contribution {
        $contribution = Contribution::query()
            ->forUser($member)
            ->where('family_id', $family->id)
            ->forMonth($year, $month)
            ->lockForUpdate()
            ->first();

        if ($contribution instanceof Contribution) {
            return $contribution;
        }

        $snapshot = $membership->contributionCategorySnapshot($year, $month);
        $expectedAmount = $snapshot['category_amount'];

        if ($expectedAmount === null || $expectedAmount < 1) {
            throw new InvalidArgumentException('The member has no contribution category for this period.');
        }

        return Contribution::query()->create([
            'family_id' => $family->id,
            'user_id' => $member->id,
            'year' => $year,
            'month' => $month,
            'expected_amount' => $expectedAmount,
            'due_date' => Contribution::dueDateForMonth($year, $month, $family->due_day ?? Contribution::DUE_DAY),
            ...$snapshot,
        ]);
    }
}
