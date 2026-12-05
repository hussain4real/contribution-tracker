<?php

declare(strict_types=1);

namespace App\Actions\Payments;

use App\Enums\PaymentProofStatus;
use App\Enums\PaymentSource;
use App\Exceptions\ClosedFinancialPeriod;
use App\Models\CampaignObligation;
use App\Models\Family;
use App\Models\PaymentBatch;
use App\Models\PaymentProof;
use App\Models\User;
use App\Services\CampaignPaymentAllocationService;
use App\Services\PaymentAllocationService;
use App\Services\ReconciliationPeriodGuard;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;
use InvalidArgumentException;

class ApprovePaymentProof
{
    public function __construct(
        private readonly PaymentAllocationService $paymentAllocator,
        private readonly CampaignPaymentAllocationService $campaignAllocator,
        private readonly ReconciliationPeriodGuard $periodGuard,
        private readonly AuditEventRecorder $audit,
    ) {}

    public function handle(PaymentProof $proof, User $reviewer): PaymentBatch
    {
        return DB::transaction(function () use ($proof, $reviewer): PaymentBatch {
            $lockedProof = PaymentProof::query()->lockForUpdate()->findOrFail($proof->id);

            if ($lockedProof->status === PaymentProofStatus::Approved && $lockedProof->payment_batch_id !== null) {
                return PaymentBatch::query()->findOrFail($lockedProof->payment_batch_id);
            }

            if ($lockedProof->status !== PaymentProofStatus::Pending) {
                throw ValidationException::withMessages([
                    'proof' => 'Only pending payment proofs can be approved.',
                ]);
            }

            if (! $lockedProof->ready) {
                throw ValidationException::withMessages([
                    'proof' => 'The uploaded proof document is not ready.',
                ]);
            }

            $family = Family::query()->lockForUpdate()->findOrFail($lockedProof->family_id);
            abort_if($family->isArchived(), 403);

            $this->periodGuard->ensureDateIsWritable($family->id, $lockedProof->paid_at);

            try {
                if ($lockedProof->target_type === 'campaign_obligation') {
                    $obligation = CampaignObligation::query()
                        ->where('family_id', $family->id)
                        ->findOrFail((int) $lockedProof->campaign_obligation_id);

                    $batch = $this->campaignAllocator->record(
                        obligation: $obligation,
                        amount: $lockedProof->amount,
                        paidAt: $lockedProof->paid_at,
                        recordedBy: $reviewer,
                        method: $lockedProof->method,
                        source: PaymentSource::Manual,
                        reference: $lockedProof->reference,
                        notes: $lockedProof->notes ?? "Approved payment proof #{$lockedProof->id}",
                        idempotencyKey: "proof:{$lockedProof->id}",
                        payingMembership: $lockedProof->membership,
                    );
                } else {
                    $submitter = $lockedProof->submitter;
                    abort_unless($submitter instanceof User, 422);

                    $batch = $this->paymentAllocator->createBatch(
                        member: $submitter,
                        amount: $lockedProof->amount,
                        paidAt: $lockedProof->paid_at,
                        recordedBy: $reviewer,
                        notes: $lockedProof->notes ?? "Approved payment proof #{$lockedProof->id}",
                        family: $family,
                        method: $lockedProof->method,
                        source: PaymentSource::Manual,
                        reference: $lockedProof->reference,
                        idempotencyKey: "proof:{$lockedProof->id}",
                    );
                }
            } catch (ClosedFinancialPeriod $exception) {
                throw $exception;
            } catch (InvalidArgumentException $exception) {
                throw ValidationException::withMessages([
                    'proof' => $exception->getMessage(),
                ]);
            }

            $lockedProof->forceFill([
                'status' => PaymentProofStatus::Approved,
                'reviewed_by' => $reviewer->id,
                'reviewed_at' => now(),
                'payment_batch_id' => $batch->id,
            ])->save();

            $this->audit->record(
                auditable: $lockedProof,
                action: 'payment_proof.approved',
                familyId: $family->id,
                actorId: $reviewer->id,
                before: ['status' => PaymentProofStatus::Pending->value],
                after: [
                    'status' => PaymentProofStatus::Approved->value,
                    'payment_batch_id' => $batch->id,
                ],
            );

            return $batch;
        }, 5);
    }
}
