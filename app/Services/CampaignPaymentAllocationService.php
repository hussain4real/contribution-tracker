<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\CampaignStatus;
use App\Enums\PaymentMethod;
use App\Enums\PaymentSource;
use App\Jobs\SendPaymentReceipt;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\CampaignPaymentAllocation;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\PaymentBatch;
use App\Models\User;
use App\Support\AuditEventRecorder;
use DateTimeInterface;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;

class CampaignPaymentAllocationService
{
    public function __construct(
        private readonly ReconciliationPeriodGuard $periodGuard,
        private readonly AuditEventRecorder $audit,
    ) {}

    public function record(
        CampaignObligation $obligation,
        int $amount,
        DateTimeInterface|string $paidAt,
        User $recordedBy,
        PaymentMethod $method = PaymentMethod::Cash,
        PaymentSource $source = PaymentSource::Manual,
        ?string $reference = null,
        ?string $notes = null,
        ?string $idempotencyKey = null,
        ?FamilyMembership $payingMembership = null,
    ): PaymentBatch {
        if ($amount < 1) {
            throw ValidationException::withMessages([
                'amount' => 'Payment amount must be at least 1.',
            ]);
        }

        $paidDate = Carbon::parse($paidAt);
        $idempotencyKey ??= (string) Str::uuid();

        return DB::transaction(function () use (
            $obligation,
            $amount,
            $paidDate,
            $recordedBy,
            $method,
            $source,
            $reference,
            $notes,
            $idempotencyKey,
            $payingMembership,
        ): PaymentBatch {
            $lockedFamily = Family::query()->lockForUpdate()->findOrFail($obligation->family_id);

            $existing = PaymentBatch::query()
                ->where('family_id', $lockedFamily->id)
                ->where('idempotency_key', $idempotencyKey)
                ->lockForUpdate()
                ->first();

            if ($existing instanceof PaymentBatch) {
                return $existing->load('campaignAllocations');
            }

            $lockedObligation = CampaignObligation::query()->lockForUpdate()->findOrFail($obligation->id);
            $campaign = Campaign::query()->lockForUpdate()->findOrFail($lockedObligation->campaign_id);

            if ($campaign->status !== CampaignStatus::Active) {
                throw ValidationException::withMessages([
                    'campaign' => 'Payments can only be recorded for active campaigns.',
                ]);
            }

            $this->periodGuard->ensureDateIsWritable($lockedFamily->id, $paidDate);

            $remaining = $lockedObligation->remainingAmount();
            if ($amount > $remaining) {
                throw ValidationException::withMessages([
                    'amount' => "Payment amount cannot exceed the remaining balance ({$remaining}).",
                ]);
            }

            $resolvedMembership = $this->resolvePayerMembership($lockedObligation, $payingMembership);

            $maximumReceiptNumber = PaymentBatch::query()
                ->where('family_id', $lockedFamily->id)
                ->orderByDesc('receipt_number')
                ->lockForUpdate()
                ->value('receipt_number');
            $nextReceiptNumber = is_numeric($maximumReceiptNumber)
                ? ((int) $maximumReceiptNumber) + 1
                : 1;

            $batch = PaymentBatch::query()->create([
                'family_id' => $lockedFamily->id,
                'family_membership_id' => $resolvedMembership?->id,
                'member_name' => $lockedObligation->subject_name,
                'total_amount' => $amount,
                'paid_at' => $paidDate->toDateString(),
                'method' => $method,
                'source' => $source,
                'reference' => $reference,
                'recorded_by' => $recordedBy->id,
                'notes' => $notes,
                'receipt_number' => $nextReceiptNumber,
                'idempotency_key' => $idempotencyKey,
            ]);

            $allocation = CampaignPaymentAllocation::query()->create([
                'family_id' => $lockedFamily->id,
                'campaign_id' => $campaign->id,
                'campaign_obligation_id' => $lockedObligation->id,
                'payment_batch_id' => $batch->id,
                'amount' => $amount,
                'paid_at' => $paidDate->toDateString(),
                'recorded_by' => $recordedBy->id,
                'notes' => $notes,
            ]);

            $recipient = $resolvedMembership?->user;
            if ($recipient instanceof User && $source !== PaymentSource::Backfill) {
                $batch->receiptDeliveries()->create(['channel' => 'mail', 'status' => 'queued']);
                $batch->receiptDeliveries()->create([
                    'channel' => 'whatsapp',
                    'status' => $recipient->hasVerifiedWhatsApp() ? 'queued' : 'unavailable',
                ]);
                SendPaymentReceipt::dispatch($batch->id, $recipient->id, 'mail');

                if ($recipient->hasVerifiedWhatsApp()) {
                    SendPaymentReceipt::dispatch($batch->id, $recipient->id, 'whatsapp');
                }
            }

            $this->audit->record(
                $allocation,
                'campaign_payment.recorded',
                $lockedFamily->id,
                actorId: $recordedBy->id,
                after: [
                    'payment_batch_id' => $batch->id,
                    'receipt_number' => $batch->receipt_number,
                    'campaign_id' => $campaign->id,
                    'campaign_obligation_id' => $lockedObligation->id,
                    'amount' => $amount,
                    'paid_at' => $paidDate->toDateString(),
                ],
            );

            return $batch->load('campaignAllocations');
        }, 3);
    }

    private function resolvePayerMembership(
        CampaignObligation $obligation,
        ?FamilyMembership $payingMembership,
    ): ?FamilyMembership {
        if ($obligation->family_membership_id !== null) {
            return FamilyMembership::query()
                ->with('user')
                ->where('family_id', $obligation->family_id)
                ->find($obligation->family_membership_id);
        }

        if ($payingMembership instanceof FamilyMembership && $payingMembership->family_id === $obligation->family_id) {
            return $payingMembership->loadMissing('user');
        }

        if ($obligation->household_id !== null) {
            $household = Household::query()
                ->with(['primaryPayer.user', 'memberships.familyMembership.user'])
                ->find($obligation->household_id);

            if ($household instanceof Household) {
                if ($household->primaryPayer instanceof FamilyMembership && ! $household->primaryPayer->isArchived()) {
                    return $household->primaryPayer;
                }

                $firstMember = $household->memberships
                    ->map(fn ($membership) => $membership->familyMembership)
                    ->first(fn ($membership) => ! $membership->isArchived());

                return $firstMember instanceof FamilyMembership ? $firstMember : null;
            }
        }

        return null;
    }
}
