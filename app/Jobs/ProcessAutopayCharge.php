<?php

declare(strict_types=1);

namespace App\Jobs;

use App\Enums\AutopayAttemptStatus;
use App\Enums\AutopayStatus;
use App\Enums\TransactionStatus;
use App\Enums\TransactionType;
use App\Features\PaystackAutopay;
use App\Models\AutopayAttempt;
use App\Models\AutopayMandate;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\PaystackAuthorization;
use App\Models\PaystackTransaction;
use App\Models\User;
use App\Services\AutopayChargeCalculator;
use App\Services\FamilyEntitlements;
use App\Services\PaystackFeeCalculator;
use App\Services\PaystackService;
use App\Support\PlatformPlanCatalog;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Laravel\Pennant\Feature;
use RuntimeException;

class ProcessAutopayCharge implements ShouldQueue
{
    use Queueable;

    public const MaxAttemptsPerPeriod = 3;

    public function __construct(
        public readonly int $familyId,
        public readonly int $autopayMandateId,
    ) {}

    public function handle(
        PaystackService $paystack,
        PaystackFeeCalculator $feeCalculator,
        AutopayChargeCalculator $calculator,
        FamilyEntitlements $entitlements,
    ): void {
        if (! $paystack->isConfigured()) {
            return;
        }

        $family = Family::query()->find($this->familyId);
        if (! $family instanceof Family || $family->isArchived() || ! $family->hasBankDetails()) {
            return;
        }

        if (! $entitlements->allows($family, PlatformPlanCatalog::Autopay)) {
            return;
        }

        $mandate = AutopayMandate::query()
            ->where('family_id', $family->id)
            ->find($this->autopayMandateId);

        if (! $mandate instanceof AutopayMandate || $mandate->status !== AutopayStatus::Active) {
            return;
        }

        $user = User::query()->find($mandate->user_id);
        if (! $user instanceof User || ! $user->belongsToFamily($family)) {
            return;
        }

        if (! Feature::for($user)->active(PaystackAutopay::class)) {
            return;
        }

        $authorization = PaystackAuthorization::query()
            ->where('family_id', $family->id)
            ->where('family_membership_id', $mandate->family_membership_id)
            ->find($mandate->paystack_authorization_id);

        if (! $authorization instanceof PaystackAuthorization
            || $authorization->revoked_at !== null
            || ! $authorization->reusable) {
            return;
        }

        $now = now('UTC');
        $billingPeriod = $now->format('Y-m');

        $attemptContext = DB::transaction(function () use (
            $mandate,
            $family,
            $user,
            $feeCalculator,
            $calculator,
            $billingPeriod,
            $now,
        ): ?array {
            $lockedMandate = AutopayMandate::query()->lockForUpdate()->find($mandate->id);
            if (! $lockedMandate instanceof AutopayMandate || $lockedMandate->status !== AutopayStatus::Active) {
                return null;
            }

            $existingAttempts = AutopayAttempt::query()
                ->where('autopay_mandate_id', $lockedMandate->id)
                ->where('billing_period', $billingPeriod)
                ->lockForUpdate()
                ->get();

            $hasTerminalOrActive = $existingAttempts->contains(fn (AutopayAttempt $item): bool => in_array($item->status, [
                AutopayAttemptStatus::Processing,
                AutopayAttemptStatus::ChallengeRequired,
                AutopayAttemptStatus::Succeeded,
            ], true));

            if ($hasTerminalOrActive) {
                return null;
            }

            $failedCount = $existingAttempts->where('status', AutopayAttemptStatus::Failed)->count();
            if ($failedCount >= self::MaxAttemptsPerPeriod) {
                $lockedMandate->forceFill([
                    'next_attempt_at' => $calculator->nextMonthlyAttemptAt($lockedMandate->charge_day_of_month, $now),
                ])->save();

                return null;
            }

            $openContributions = Contribution::query()
                ->where('family_id', $family->id)
                ->where('user_id', $user->id)
                ->incomplete()
                ->with('payments')
                ->get();

            $totalOutstanding = $openContributions->sum(fn (Contribution $c): int => $c->balance);
            $monthlyDue = $openContributions
                ->filter(fn (Contribution $c): bool => $c->year === (int) $now->year && $c->month === (int) $now->month)
                ->sum(fn (Contribution $c): int => $c->balance);

            $chargeAmount = $calculator->computeAmount($lockedMandate, $monthlyDue, $totalOutstanding);
            if ($chargeAmount < 1) {
                $lockedMandate->forceFill([
                    'next_attempt_at' => $calculator->nextMonthlyAttemptAt($lockedMandate->charge_day_of_month, $now),
                ])->save();

                return null;
            }

            $feeEstimate = $feeCalculator->estimateForContributionAmount($chargeAmount);
            $reference = 'AUTO_'.Str::upper(Str::random(16));

            $transaction = PaystackTransaction::query()->create([
                'reference' => $reference,
                'user_id' => $user->id,
                'family_id' => $family->id,
                'type' => TransactionType::Autopay,
                'amount' => $chargeAmount,
                'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
                'estimated_fee_kobo' => $feeEstimate['estimated_fee_kobo'],
                'settled_amount_kobo' => $feeEstimate['settled_amount_kobo'],
                'fee_policy' => $feeEstimate['fee_policy'],
                'status' => TransactionStatus::Initiated,
                'metadata' => [
                    'autopay_mandate_id' => $lockedMandate->id,
                    'billing_period' => $billingPeriod,
                    'contribution_amount_kobo' => $feeEstimate['contribution_amount_kobo'],
                    'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
                    'estimated_fee_kobo' => $feeEstimate['estimated_fee_kobo'],
                    'fee_policy' => $feeEstimate['fee_policy'],
                ],
            ]);

            $attempt = AutopayAttempt::query()->create([
                'autopay_mandate_id' => $lockedMandate->id,
                'family_id' => $family->id,
                'billing_period' => $billingPeriod,
                'attempt_number' => $existingAttempts->count() + 1,
                'reference' => $reference,
                'amount' => $chargeAmount,
                'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
                'status' => AutopayAttemptStatus::Processing,
                'paystack_transaction_id' => $transaction->id,
                'attempted_at' => $now,
            ]);

            return [
                'attempt' => $attempt,
                'transaction' => $transaction,
                'fee_estimate' => $feeEstimate,
                'attempt_number' => $existingAttempts->count() + 1,
            ];
        }, 5);

        if ($attemptContext === null) {
            return;
        }

        /** @var AutopayAttempt $attempt */
        $attempt = $attemptContext['attempt'];
        /** @var PaystackTransaction $transaction */
        $transaction = $attemptContext['transaction'];
        $feeEstimate = $attemptContext['fee_estimate'];
        $attemptNumber = $attemptContext['attempt_number'];

        try {
            $payload = [
                'authorization_code' => $authorization->authorization_code_encrypted,
                'email' => $authorization->authorization_email,
                'amount' => $feeEstimate['gross_amount_kobo'],
                'reference' => $attempt->reference,
                'metadata' => [
                    'member_id' => $user->id,
                    'family_id' => $family->id,
                    'autopay_mandate_id' => $mandate->id,
                ],
            ];

            if ($family->paystack_subaccount_code) {
                $payload['subaccount'] = $family->paystack_subaccount_code;
                $payload['bearer'] = 'subaccount';
            }

            $response = $paystack->chargeAuthorization($payload);
            $data = is_array($response['data'] ?? null) ? $response['data'] : [];
            $providerStatus = is_string($data['status'] ?? null) ? $data['status'] : '';

            if (in_array($providerStatus, ['send_otp', 'send_pin', 'send_phone', 'send_birthday', 'send_address', 'open_url', 'paused', 'pending'], true)) {
                $challengeUrl = is_string($data['url'] ?? null)
                    ? $data['url']
                    : (is_string($data['authorization_url'] ?? null) ? $data['authorization_url'] : null);

                $attempt->forceFill([
                    'status' => AutopayAttemptStatus::ChallengeRequired,
                    'provider_status' => $providerStatus,
                    'challenge_url' => $challengeUrl,
                ])->save();

                return;
            }

            if ($providerStatus === 'success') {
                // Settlement happens exclusively upon verified charge.success webhook delivery.
                $attempt->forceFill([
                    'provider_status' => 'success',
                ])->save();

                return;
            }

            $this->recordFailure($attempt, $transaction, $mandate, $calculator, $attemptNumber, $providerStatus !== '' ? "Paystack returned status: {$providerStatus}" : 'Unexpected Paystack charge status.');
        } catch (RuntimeException $exception) {
            $this->recordFailure($attempt, $transaction, $mandate, $calculator, $attemptNumber, mb_substr($exception->getMessage(), 0, 450));
        }
    }

    private function recordFailure(
        AutopayAttempt $attempt,
        PaystackTransaction $transaction,
        AutopayMandate $mandate,
        AutopayChargeCalculator $calculator,
        int $attemptNumber,
        string $reason,
    ): void {
        DB::transaction(function () use ($attempt, $transaction, $mandate, $calculator, $attemptNumber, $reason): void {
            $attempt->forceFill([
                'status' => AutopayAttemptStatus::Failed,
                'failure_reason' => $reason,
                'completed_at' => now('UTC'),
            ])->save();

            $transaction->forceFill([
                'status' => TransactionStatus::Failed,
                'failed_at' => now('UTC'),
                'failure_reason' => mb_substr($reason, 0, 250),
            ])->save();

            $nextAttempt = $attemptNumber < self::MaxAttemptsPerPeriod
                ? now('UTC')->addDay()
                : $calculator->nextMonthlyAttemptAt($mandate->charge_day_of_month);

            $mandate->forceFill([
                'consecutive_failures' => $mandate->consecutive_failures + 1,
                'next_attempt_at' => $nextAttempt,
            ])->save();
        }, 5);
    }
}
