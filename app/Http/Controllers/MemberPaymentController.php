<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\CampaignStatus;
use App\Enums\TransactionStatus;
use App\Enums\TransactionType;
use App\Features\PaystackAutopay;
use App\Http\Requests\InitiatePaymentRequest;
use App\Models\CampaignObligation;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\PaystackTransaction;
use App\Models\User;
use App\Services\FamilyEntitlements;
use App\Services\PaystackContributionSettlementService;
use App\Services\PaystackFeeCalculator;
use App\Services\PaystackService;
use App\Support\CurrencyFormatter;
use App\Support\PlatformPlanCatalog;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Str;
use Inertia\Inertia;
use Inertia\Response;
use Laravel\Pennant\Feature;
use RuntimeException;
use Throwable;

class MemberPaymentController extends Controller
{
    public function __construct(
        private PaystackService $paystack,
        private PaystackContributionSettlementService $settlementService,
        private PaystackFeeCalculator $feeCalculator,
        private FamilyEntitlements $entitlements,
    ) {}

    /**
     * Show the member's pending contributions for self-pay.
     */
    public function show(): Response
    {
        $user = $this->authUser();
        $family = app(Family::class);
        $maximumAdvanceDate = now()->startOfMonth()->addMonths(6);

        $pendingContributions = $user->contributions()
            ->where('family_id', $family->id)
            ->incomplete()
            ->oldestFirst()
            ->get()
            ->map(fn (Contribution $contribution): array => [
                'id' => $contribution->id,
                'year' => $contribution->year,
                'month' => $contribution->month,
                'expected_amount' => $contribution->expected_amount,
                'total_paid' => $contribution->total_paid,
                'balance' => $contribution->balance,
                'status' => $contribution->status,
                'period_label' => $contribution->period_label,
                'can_pay_online' => ($contribution->year * 12) + $contribution->month <= ($maximumAdvanceDate->year * 12) + $maximumAdvanceDate->month,
            ]);

        $paystackPublicKey = $this->stringConfig('services.paystack.public_key');
        $bankSetupStatus = $this->bankSetupStatus($family);

        $pendingCampaignObligations = [];
        if ($this->entitlements->allows($family, PlatformPlanCatalog::Campaigns)) {
            $membership = $user->membershipForFamily($family);
            if ($membership instanceof FamilyMembership) {
                $householdId = $membership->householdMembership?->household_id;
                $pendingCampaignObligations = CampaignObligation::query()
                    ->where('family_id', $family->id)
                    ->whereHas('campaign', fn ($q) => $q->where('status', CampaignStatus::Active))
                    ->where(function ($query) use ($membership, $householdId): void {
                        $query->where('family_membership_id', $membership->id);
                        if ($householdId !== null) {
                            $query->orWhere('household_id', $householdId);
                        }
                    })
                    ->with(['campaign:id,name', 'allocations.batch.reversal', 'waivers'])
                    ->orderBy('due_date')
                    ->orderBy('installment_number')
                    ->get()
                    ->filter(fn (CampaignObligation $obligation): bool => $obligation->remainingAmount() > 0)
                    ->map(fn (CampaignObligation $obligation): array => [
                        'id' => $obligation->id,
                        'campaign_id' => $obligation->campaign_id,
                        'campaign_name' => $obligation->campaign->name,
                        'installment_number' => $obligation->installment_number,
                        'subject_type' => $obligation->subject_type,
                        'subject_name' => $obligation->subject_name,
                        'expected_amount' => $obligation->expected_amount,
                        'paid_amount' => $obligation->effectivePaidAmount(),
                        'waived_amount' => $obligation->totalWaivedAmount(),
                        'remaining_amount' => $obligation->remainingAmount(),
                        'due_date' => $obligation->due_date->toDateString(),
                    ])
                    ->values()
                    ->all();
            }
        }

        $canSaveCard = $this->entitlements->allows($family, PlatformPlanCatalog::Autopay)
            && Feature::for($user)->active(PaystackAutopay::class);

        return Inertia::render('Pay/Index', [
            'pending_contributions' => $pendingContributions,
            'pending_campaign_obligations' => $pendingCampaignObligations,
            'category_amount' => $user->getMonthlyAmount() ?? 0,
            'formatted_amount' => CurrencyFormatter::format($user->getMonthlyAmount() ?? 0, $family->currency),
            'has_paystack' => $bankSetupStatus === 'ready',
            'bank_setup_status' => $bankSetupStatus,
            'paystack_public_key' => $paystackPublicKey,
            'paystack_fee' => $this->feeCalculator->publicConfig(),
            'can_save_card' => $canSaveCard,
        ]);
    }

    /**
     * Initialize a Paystack transaction for contribution payment.
     */
    public function initiate(InitiatePaymentRequest $request): JsonResponse
    {
        $validated = $request->validated();

        $user = $this->authUser();
        $family = app(Family::class);

        if (! $family->hasBankDetails()) {
            return response()->json([
                'message' => 'Online payments are not set up for your family. Ask your admin to configure bank details.',
            ], 422);
        }

        if (! $this->paystack->isConfigured()) {
            return response()->json(['message' => 'Online payments are currently unavailable.'], 422);
        }

        $saveAuthorization = (bool) ($validated['save_authorization'] ?? false)
            && $this->entitlements->allows($family, PlatformPlanCatalog::Autopay)
            && Feature::for($user)->active(PaystackAutopay::class);

        $customAmount = isset($validated['custom_amount']) && is_numeric($validated['custom_amount'])
            ? (int) $validated['custom_amount']
            : null;

        if (isset($validated['campaign_obligation_id']) && is_numeric($validated['campaign_obligation_id'])) {
            return $this->initiateCampaignCheckout(
                $request,
                $user,
                $family,
                (int) $validated['campaign_obligation_id'],
                $customAmount,
                $saveAuthorization,
            );
        }

        $contributionIds = array_values(array_unique($this->integerList($validated['contribution_ids'] ?? [])));

        // Calculate total from selected contributions
        $contributions = $user->contributions()
            ->where('family_id', $family->id)
            ->whereIn('id', $contributionIds)
            ->incomplete()
            ->get();

        if ($contributions->isEmpty()) {
            return response()->json([
                'message' => 'No unpaid contributions selected.',
            ], 422);
        }

        if ($contributions->count() !== count($contributionIds)) {
            return response()->json(['message' => 'Some selected contributions are no longer available. Refresh and try again.'], 422);
        }

        $balances = $contributions->map(fn (Contribution $contribution): int => $contribution->balance);
        if ($balances->contains(fn (int $balance): bool => $balance <= 0) && $balances->contains(fn (int $balance): bool => $balance > 0)) {
            return response()->json(['message' => 'Some selected contributions are no longer available. Refresh and try again.'], 422);
        }

        $totalBalance = $balances->reduce(fn (int $total, int $balance): int => $total + $balance, 0);

        if ($totalBalance <= 0) {
            return response()->json([
                'message' => 'Selected contributions are already paid.',
            ], 422);
        }

        $maximumAdvanceDate = now()->startOfMonth()->addMonths(6);
        if ($contributions->contains(fn (Contribution $contribution): bool => ($contribution->year * 12) + $contribution->month > ($maximumAdvanceDate->year * 12) + $maximumAdvanceDate->month
        )) {
            return response()->json(['message' => 'Advance payments are limited to 6 months ahead.'], 422);
        }

        $minimumPartial = min(100, $totalBalance);
        if ($customAmount !== null && ($customAmount < $minimumPartial || $customAmount > $totalBalance)) {
            return response()->json([
                'message' => "Partial payment amount must be between {$minimumPartial} and {$totalBalance}.",
            ], 422);
        }

        $chargeAmount = $customAmount ?? $totalBalance;
        $feeEstimate = $this->feeCalculator->estimateForContributionAmount($chargeAmount);

        if ($request->integer('expected_contribution_amount_kobo') !== $feeEstimate['contribution_amount_kobo']
            || $request->integer('expected_gross_amount_kobo') !== $feeEstimate['gross_amount_kobo']) {
            return response()->json(['message' => 'Your payment amount has changed. Refresh and review it before trying again.'], 422);
        }

        $oldest = $contributions->sortBy([['year', 'asc'], ['month', 'asc']])->firstOrFail();

        return $this->initializePaystackCheckout(
            user: $user,
            family: $family,
            type: TransactionType::Contribution,
            chargeAmount: $chargeAmount,
            feeEstimate: $feeEstimate,
            transactionMetadata: [
                'contribution_ids' => $contributions->pluck('id')->toArray(),
                'target_year' => $oldest->year,
                'target_month' => $oldest->month,
                'is_partial' => $customAmount !== null && $customAmount < $totalBalance,
                'save_authorization' => $saveAuthorization,
            ],
            providerExtraMetadata: [
                'contribution_ids' => $contributions->pluck('id')->toArray(),
            ],
        );
    }

    private function initiateCampaignCheckout(
        InitiatePaymentRequest $request,
        User $user,
        Family $family,
        int $obligationId,
        ?int $customAmount,
        bool $saveAuthorization,
    ): JsonResponse {
        if (! $this->entitlements->allows($family, PlatformPlanCatalog::Campaigns)) {
            return response()->json(['message' => 'Campaigns are not enabled for your family plan.'], 403);
        }

        $membership = $user->membershipForFamily($family);
        if (! $membership instanceof FamilyMembership) {
            return response()->json(['message' => 'Active family membership is required.'], 403);
        }

        $obligation = CampaignObligation::query()
            ->where('family_id', $family->id)
            ->with('campaign')
            ->find($obligationId);

        if (! $obligation instanceof CampaignObligation || $obligation->campaign->status !== CampaignStatus::Active) {
            return response()->json(['message' => 'This campaign obligation is not available for online payment.'], 422);
        }

        $householdId = $membership->householdMembership?->household_id;
        $ownsObligation = $obligation->family_membership_id === $membership->id
            || ($householdId !== null && $obligation->household_id === $householdId);

        if (! $ownsObligation) {
            return response()->json(['message' => 'You can only pay your own or your household campaign obligations.'], 403);
        }

        $remaining = $obligation->remainingAmount();
        if ($remaining <= 0) {
            return response()->json(['message' => 'This campaign obligation is already settled.'], 422);
        }

        $minimumPartial = min(100, $remaining);
        if ($customAmount !== null && ($customAmount < $minimumPartial || $customAmount > $remaining)) {
            return response()->json([
                'message' => "Campaign payment amount must be between {$minimumPartial} and {$remaining}.",
            ], 422);
        }

        $chargeAmount = $customAmount ?? $remaining;
        $feeEstimate = $this->feeCalculator->estimateForContributionAmount($chargeAmount);

        if ($request->integer('expected_contribution_amount_kobo') !== $feeEstimate['contribution_amount_kobo']
            || $request->integer('expected_gross_amount_kobo') !== $feeEstimate['gross_amount_kobo']) {
            return response()->json(['message' => 'Your payment amount has changed. Refresh and review it before trying again.'], 422);
        }

        return $this->initializePaystackCheckout(
            user: $user,
            family: $family,
            type: TransactionType::Campaign,
            chargeAmount: $chargeAmount,
            feeEstimate: $feeEstimate,
            transactionMetadata: [
                'campaign_obligation_id' => $obligation->id,
                'campaign_id' => $obligation->campaign_id,
                'campaign_name' => $obligation->campaign->name,
                'save_authorization' => $saveAuthorization,
            ],
            providerExtraMetadata: [
                'campaign_obligation_id' => $obligation->id,
                'campaign_id' => $obligation->campaign_id,
            ],
        );
    }

    /**
     * @param  array{contribution_amount_kobo: int, gross_amount_kobo: int, estimated_fee_kobo: int, settled_amount_kobo: int, fee_policy: string}  $feeEstimate
     * @param  array<string, mixed>  $transactionMetadata
     * @param  array<string, mixed>  $providerExtraMetadata
     */
    private function initializePaystackCheckout(
        User $user,
        Family $family,
        TransactionType $type,
        int $chargeAmount,
        array $feeEstimate,
        array $transactionMetadata,
        array $providerExtraMetadata,
    ): JsonResponse {
        $reference = 'TXN_'.Str::upper(Str::random(16));

        $transaction = PaystackTransaction::create([
            'reference' => $reference,
            'user_id' => $user->id,
            'family_id' => $family->id,
            'type' => $type,
            'amount' => $chargeAmount,
            'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
            'estimated_fee_kobo' => $feeEstimate['estimated_fee_kobo'],
            'settled_amount_kobo' => $feeEstimate['settled_amount_kobo'],
            'fee_policy' => $feeEstimate['fee_policy'],
            'status' => TransactionStatus::Initiated,
            'metadata' => [
                ...$transactionMetadata,
                'contribution_amount_kobo' => $feeEstimate['contribution_amount_kobo'],
                'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
                'estimated_fee_kobo' => $feeEstimate['estimated_fee_kobo'],
                'fee_policy' => $feeEstimate['fee_policy'],
            ],
        ]);

        try {
            $transactionData = [
                'email' => $user->email,
                'amount' => $feeEstimate['gross_amount_kobo'],
                'reference' => $reference,
                'callback_url' => route('pay.callback'),
                'metadata' => [
                    'member_id' => $user->id,
                    'family_id' => $family->id,
                    ...$providerExtraMetadata,
                    'contribution_amount_kobo' => $feeEstimate['contribution_amount_kobo'],
                    'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
                    'estimated_fee_kobo' => $feeEstimate['estimated_fee_kobo'],
                    'fee_policy' => $feeEstimate['fee_policy'],
                    'custom_fields' => [
                        [
                            'display_name' => 'Member',
                            'variable_name' => 'member_name',
                            'value' => $user->name,
                        ],
                        [
                            'display_name' => 'Family',
                            'variable_name' => 'family_name',
                            'value' => $family->name,
                        ],
                    ],
                ],
            ];

            if ($family->paystack_subaccount_code) {
                $transactionData['subaccount'] = $family->paystack_subaccount_code;
                $transactionData['bearer'] = 'subaccount';
            }

            $response = $this->paystack->initializeTransaction($transactionData);
            $data = $this->responseData($response);

            return response()->json([
                'access_code' => $this->requiredString($data, 'access_code'),
                'authorization_url' => $this->requiredString($data, 'authorization_url'),
                'reference' => $reference,
                'contribution_amount_kobo' => $feeEstimate['contribution_amount_kobo'],
                'gross_amount_kobo' => $feeEstimate['gross_amount_kobo'],
                'estimated_fee_kobo' => $feeEstimate['estimated_fee_kobo'],
            ]);
        } catch (RuntimeException $e) {
            $failureReason = 'Paystack initialization failed.';
            $paystackSecret = config('services.paystack.secret_key');
            if (config('services.paystack.staging_diagnostics')
                && is_string($paystackSecret) && str_starts_with($paystackSecret, 'sk_test_')) {
                $diagnostic = match (true) {
                    $e->getCode() >= 400 && $e->getCode() <= 599 => 'HTTP '.$e->getCode(),
                    $e->getMessage() === 'Paystack response did not include a data payload.' => 'invalid response data',
                    $e->getMessage() === 'Paystack response did not include access_code.' => 'missing access code',
                    $e->getMessage() === 'Paystack response did not include authorization_url.' => 'missing authorization URL',
                    default => 'runtime error: '.class_basename($e),
                };
                $failureReason = 'Paystack initialization failed ('.$diagnostic.').';
            }

            $transaction->update([
                'status' => TransactionStatus::Failed,
                'failed_at' => now(),
                'failure_reason' => $failureReason,
            ]);

            return response()->json([
                'message' => 'Failed to initialize payment. Please try again.',
            ], 500);
        }
    }

    /**
     * Handle Paystack callback redirect.
     */
    public function callback(Request $request): RedirectResponse
    {
        $reference = $request->query('reference');

        if (! is_string($reference) || $reference === '') {
            return $this->paymentResult('error', 'Invalid payment reference.');
        }

        $transaction = PaystackTransaction::query()
            ->where('reference', $reference)
            ->where('user_id', $this->authUser()->id)
            ->where('family_id', app(Family::class)->id)
            ->whereIn('type', [TransactionType::Contribution, TransactionType::Campaign])
            ->first();

        if (! $transaction) {
            return $this->paymentResult('error', 'Transaction not found.');
        }

        if ($transaction->status === TransactionStatus::Reversed) {
            return $this->paymentResult('error', 'This payment was reversed and no longer counts toward your contributions. Contact your family admin if you need help.');
        }

        if ($transaction->isSuccessful()) {
            if ($transaction->payment_batch_id !== null && $transaction->allocated_at !== null) {
                return $this->paymentResult('success', 'Payment already confirmed.');
            }

            return $this->paymentResult('error', 'Payment may have been successful, but we could not confirm it was recorded. Check your payment history or contact your family admin before trying again.');
        }

        try {
            $response = $this->paystack->verifyTransaction($reference);
            $data = $this->responseData($response);
            $status = $this->stringValue($data['status'] ?? null);

            if ($status !== 'success') {
                if ($status === 'failed' && $this->stringValue($data['reference'] ?? null) === $reference) {
                    $current = $this->settlementService->recordProviderFailure($reference);
                    if ($current->status === TransactionStatus::Allocated && $current->payment_batch_id !== null && $current->allocated_at !== null) {
                        return $this->paymentResult('success', 'Payment already confirmed.');
                    }
                    if ($current->status === TransactionStatus::Reversed) {
                        return $this->paymentResult('error', 'This payment was reversed and no longer counts toward your contributions. Contact your family admin if you need help.');
                    }
                    if ($current->status === TransactionStatus::Failed) {
                        return $this->paymentResult('error', 'Payment was not successful. Please try again.');
                    }
                }

                return $this->paymentResult('error', 'Could not confirm your payment. Check your payment history or contact your family admin before trying again.');
            }

            $settledTransaction = $this->settlementService->settle($reference, $data);

            if ($settledTransaction->isSuccessful() && $settledTransaction->payment_batch_id !== null && $settledTransaction->allocated_at !== null) {
                return $this->paymentResult('success', 'Payment successful! Your contributions have been updated.');
            }

            return $this->paymentResult('error', 'Payment was verified but not recorded. Contact your family admin before trying again.');
        } catch (Throwable) {
            return $this->paymentResult('error', 'Could not confirm your payment. Check your payment history or contact your family admin before trying again.');
        }
    }

    /** @param 'success'|'error' $kind */
    private function paymentResult(string $kind, string $message): RedirectResponse
    {
        Inertia::flash('payment_result', ['kind' => $kind, 'message' => $message]);

        return redirect()->route('contributions.my');
    }

    private function stringConfig(string $key): string
    {
        $value = config($key);

        return is_string($value) ? $value : '';
    }

    private function bankSetupStatus(Family $family): string
    {
        if (! $family->hasBankDetails()) {
            return filled($family->bank_name) || filled($family->account_name) || filled($family->account_number)
                ? 'incomplete_bank_details'
                : 'missing_bank_details';
        }

        if (! $this->paystack->isConfigured()) {
            return 'missing_paystack_key';
        }

        return 'ready';
    }

    /**
     * @return list<int>
     */
    private function integerList(mixed $value): array
    {
        $items = [];

        foreach (is_array($value) ? $value : [] as $item) {
            if (is_numeric($item)) {
                $items[] = (int) $item;
            }
        }

        return $items;
    }

    /**
     * @param  array<string, mixed>  $response
     * @return array<string, mixed>
     */
    private function responseData(array $response): array
    {
        $data = $response['data'] ?? null;

        if (! is_array($data)) {
            throw new RuntimeException('Paystack response did not include a data payload.');
        }

        $items = [];

        foreach ($data as $key => $value) {
            if (is_string($key)) {
                $items[$key] = $value;
            }
        }

        return $items;
    }

    /**
     * @param  array<string, mixed>  $data
     */
    private function requiredString(array $data, string $key): string
    {
        $value = $data[$key] ?? null;

        if (! is_string($value) || $value === '') {
            throw new RuntimeException("Paystack response did not include {$key}.");
        }

        return $value;
    }

    private function stringValue(mixed $value): string
    {
        return is_scalar($value) ? (string) $value : '';
    }
}
