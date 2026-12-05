<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\AutopayAttemptStatus;
use App\Enums\PaymentMethod;
use App\Enums\PaymentSource;
use App\Enums\TransactionStatus;
use App\Enums\TransactionType;
use App\Models\AutopayAttempt;
use App\Models\AutopayMandate;
use App\Models\CampaignObligation;
use App\Models\Expense;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\PaystackAuthorization;
use App\Models\PaystackTransaction;
use App\Models\User;
use Illuminate\Support\Facades\DB;
use RuntimeException;
use Throwable;

class PaystackContributionSettlementService
{
    public function __construct(
        private readonly PaymentAllocationService $paymentAllocationService,
        private readonly CampaignPaymentAllocationService $campaignAllocationService,
        private readonly AutopayChargeCalculator $autopayCalculator,
    ) {}

    public function recordProviderFailure(string $reference): PaystackTransaction
    {
        return DB::transaction(function () use ($reference): PaystackTransaction {
            $transaction = PaystackTransaction::query()
                ->where('reference', $reference)
                ->whereIn('type', [
                    TransactionType::Contribution,
                    TransactionType::Campaign,
                    TransactionType::Autopay,
                ])
                ->lockForUpdate()
                ->firstOrFail();

            if (in_array($transaction->status, [TransactionStatus::Initiated, TransactionStatus::Pending, TransactionStatus::Abandoned], true)
                && $transaction->payment_batch_id === null && $transaction->allocated_at === null) {
                $transaction->forceFill([
                    'status' => TransactionStatus::Failed,
                    'failed_at' => now(),
                    'failure_reason' => 'Paystack reported the transaction as failed.',
                ])->save();

                $attempt = AutopayAttempt::query()
                    ->where('paystack_transaction_id', $transaction->id)
                    ->whereNotIn('status', [AutopayAttemptStatus::Succeeded->value])
                    ->lockForUpdate()
                    ->first();

                if ($attempt instanceof AutopayAttempt) {
                    $attempt->forceFill([
                        'status' => AutopayAttemptStatus::Failed,
                        'failure_reason' => 'Paystack reported charge failure via webhook.',
                        'completed_at' => now(),
                    ])->save();

                    $mandate = AutopayMandate::query()->lockForUpdate()->find($attempt->autopay_mandate_id);
                    if ($mandate instanceof AutopayMandate) {
                        $mandate->forceFill([
                            'consecutive_failures' => $mandate->consecutive_failures + 1,
                        ])->save();
                    }
                }
            }

            return $transaction;
        }, 5);
    }

    /** @param array<string, mixed> $providerData */
    public function settle(string $reference, array $providerData): PaystackTransaction
    {
        try {
            return DB::transaction(function () use ($reference, $providerData): PaystackTransaction {
                $transaction = PaystackTransaction::query()
                    ->where('reference', $reference)
                    ->lockForUpdate()
                    ->firstOrFail();

                if (! in_array($transaction->type, [TransactionType::Contribution, TransactionType::Campaign, TransactionType::Autopay], true)) {
                    throw new RuntimeException('The Paystack transaction is not a contribution payment.');
                }

                if ($transaction->payment_batch_id !== null && $transaction->allocated_at !== null) {
                    return $transaction;
                }

                if ($transaction->status === TransactionStatus::Success) {
                    return $transaction;
                }

                if (($providerData['status'] ?? null) !== 'success') {
                    throw new RuntimeException('Paystack did not verify the charge as successful.');
                }

                $receivedAmountKobo = $this->integer($providerData['amount'] ?? null);

                if ($receivedAmountKobo !== $transaction->expectedGrossAmountKobo()) {
                    throw new RuntimeException('The verified Paystack amount does not match the initiated charge.');
                }

                $actualFeeKobo = $this->nullableInteger($providerData['fees'] ?? null);
                $effectiveFeeKobo = $actualFeeKobo
                    ?? $transaction->estimated_fee_kobo
                    ?? max(0, $receivedAmountKobo - $transaction->contributionAmountKobo());

                $transaction->forceFill([
                    'status' => TransactionStatus::Verified,
                    'verified_at' => now(),
                    'failed_at' => null,
                    'failure_reason' => null,
                    'paystack_response' => $providerData,
                    'gross_amount_kobo' => $receivedAmountKobo,
                    'actual_fee_kobo' => $actualFeeKobo,
                    'settled_amount_kobo' => max(0, $receivedAmountKobo - $effectiveFeeKobo),
                ])->save();

                $member = User::query()->findOrFail($transaction->user_id);
                $family = Family::query()->findOrFail($transaction->family_id);
                $metadata = $transaction->metadata ?? [];
                $paidAt = $providerData['paid_at'] ?? now()->toDateString();
                $paidAtString = is_scalar($paidAt) ? (string) $paidAt : now()->toDateString();

                if ($transaction->type === TransactionType::Campaign) {
                    $obligationId = $this->integer($metadata['campaign_obligation_id'] ?? null);
                    $obligation = CampaignObligation::query()
                        ->where('family_id', $family->id)
                        ->findOrFail($obligationId);

                    $batch = $this->campaignAllocationService->record(
                        obligation: $obligation,
                        amount: $transaction->amount,
                        paidAt: $paidAtString,
                        recordedBy: $member,
                        method: PaymentMethod::Paystack,
                        source: PaymentSource::Paystack,
                        reference: $transaction->reference,
                        notes: "Online campaign payment via Paystack (Ref: {$transaction->reference})",
                        idempotencyKey: "paystack:{$transaction->reference}",
                        payingMembership: $member->membershipForFamily($family),
                    );
                } else {
                    $batch = $this->paymentAllocationService->createBatch(
                        member: $member,
                        amount: $transaction->amount,
                        paidAt: $paidAtString,
                        recordedBy: $member,
                        notes: $transaction->type === TransactionType::Autopay
                            ? "Autopay via Paystack (Ref: {$transaction->reference})"
                            : "Online payment via Paystack (Ref: {$transaction->reference})",
                        targetYear: $this->nullableInteger($metadata['target_year'] ?? null),
                        targetMonth: $this->nullableInteger($metadata['target_month'] ?? null),
                        family: $family,
                        method: PaymentMethod::Paystack,
                        source: PaymentSource::Paystack,
                        reference: $transaction->reference,
                        idempotencyKey: "paystack:{$transaction->reference}",
                    );
                }

                $feeExpense = $this->recordFeeShortfall($transaction, $providerData);

                $transaction->forceFill([
                    'status' => TransactionStatus::Allocated,
                    'payment_batch_id' => $batch->id,
                    'fee_expense_id' => $feeExpense?->id,
                    'allocated_at' => now(),
                ])->save();

                if ((bool) ($metadata['save_authorization'] ?? false)) {
                    $this->captureReusableAuthorization($family, $member, $providerData);
                }

                if ($transaction->type === TransactionType::Autopay) {
                    $this->markAutopayAttemptSucceeded($transaction, $providerData);
                }

                return $transaction->fresh(['paymentBatch', 'feeExpense']) ?? $transaction;
            }, 5);
        } catch (Throwable $exception) {
            DB::transaction(function () use ($reference, $exception): void {
                $failedTransaction = PaystackTransaction::query()
                    ->where('reference', $reference)
                    ->whereNull('allocated_at')
                    ->lockForUpdate()
                    ->first();

                $failedTransaction?->forceFill([
                    'status' => TransactionStatus::Failed,
                    'failed_at' => now(),
                    'failure_reason' => mb_substr($exception->getMessage(), 0, 255),
                ])->save();
            }, 5);

            throw $exception;
        }
    }

    /** @param array<string, mixed> $providerData */
    private function recordFeeShortfall(
        PaystackTransaction $transaction,
        array $providerData,
    ): ?Expense {
        if ($transaction->fee_expense_id !== null) {
            return Expense::query()->find($transaction->fee_expense_id);
        }

        $settledAmountKobo = $transaction->settled_amount_kobo ?? $transaction->expectedGrossAmountKobo();
        $shortfallKobo = $transaction->contributionAmountKobo() - $settledAmountKobo;

        if ($shortfallKobo <= 0) {
            return null;
        }

        $paidAt = $providerData['paid_at'] ?? now()->toDateString();

        return Expense::postPaystackFee($transaction, intdiv($shortfallKobo + 99, 100), is_scalar($paidAt) ? (string) $paidAt : now()->toDateString());
    }

    private function integer(mixed $value): int
    {
        if (! is_numeric($value)) {
            throw new RuntimeException('Paystack did not return a valid charge amount.');
        }

        return (int) $value;
    }

    private function nullableInteger(mixed $value): ?int
    {
        return is_numeric($value) ? (int) $value : null;
    }

    /** @param array<string, mixed> $providerData */
    private function captureReusableAuthorization(Family $family, User $member, array $providerData): void
    {
        $membership = $member->membershipForFamily($family);
        if (! $membership instanceof FamilyMembership) {
            return;
        }

        $auth = is_array($providerData['authorization'] ?? null) ? $providerData['authorization'] : null;
        if ($auth === null || ($auth['reusable'] ?? false) !== true) {
            return;
        }

        $code = $auth['authorization_code'] ?? null;
        if (! is_string($code) || $code === '') {
            return;
        }

        $customer = is_array($providerData['customer'] ?? null) ? $providerData['customer'] : [];
        $email = is_string($customer['email'] ?? null) && $customer['email'] !== ''
            ? $customer['email']
            : $member->email;

        $signature = is_string($auth['signature'] ?? null) && $auth['signature'] !== ''
            ? $auth['signature']
            : null;

        $existing = $signature !== null
            ? PaystackAuthorization::query()
                ->where('family_membership_id', $membership->id)
                ->where('signature', $signature)
                ->first()
            : null;

        $attributes = [
            'family_id' => $family->id,
            'family_membership_id' => $membership->id,
            'user_id' => $member->id,
            'authorization_code_encrypted' => $code,
            'authorization_email' => $email,
            'signature' => $signature,
            'card_type' => is_string($auth['card_type'] ?? null) ? $auth['card_type'] : null,
            'last4' => is_string($auth['last4'] ?? null) ? $auth['last4'] : null,
            'exp_month' => is_string($auth['exp_month'] ?? null) ? $auth['exp_month'] : null,
            'exp_year' => is_string($auth['exp_year'] ?? null) ? $auth['exp_year'] : null,
            'bank' => is_string($auth['bank'] ?? null) ? $auth['bank'] : null,
            'channel' => is_string($auth['channel'] ?? null) ? $auth['channel'] : 'card',
            'reusable' => true,
            'revoked_at' => null,
            'last_used_at' => now(),
        ];

        if ($existing instanceof PaystackAuthorization) {
            $existing->forceFill($attributes)->save();
        } else {
            PaystackAuthorization::query()->create($attributes);
        }
    }

    /** @param array<string, mixed> $providerData */
    private function markAutopayAttemptSucceeded(PaystackTransaction $transaction, array $providerData): void
    {
        $attempt = AutopayAttempt::query()
            ->where('paystack_transaction_id', $transaction->id)
            ->lockForUpdate()
            ->first();

        if (! $attempt instanceof AutopayAttempt) {
            return;
        }

        $attempt->forceFill([
            'status' => AutopayAttemptStatus::Succeeded,
            'provider_status' => is_string($providerData['status'] ?? null) ? $providerData['status'] : 'success',
            'completed_at' => now(),
        ])->save();

        $mandate = AutopayMandate::query()->lockForUpdate()->find($attempt->autopay_mandate_id);
        if ($mandate instanceof AutopayMandate) {
            $mandate->forceFill([
                'consecutive_failures' => 0,
                'next_attempt_at' => $this->autopayCalculator->nextMonthlyAttemptAt($mandate->charge_day_of_month),
            ])->save();

            $mandate->authorization()->update(['last_used_at' => now()]);
        }
    }
}
