<?php

declare(strict_types=1);

namespace App\Actions\Payments;

use App\Enums\PaymentProofStatus;
use App\Models\PaymentProof;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class RejectPaymentProof
{
    public function __construct(
        private readonly AuditEventRecorder $audit,
    ) {}

    public function handle(PaymentProof $proof, User $reviewer, string $reason): PaymentProof
    {
        return DB::transaction(function () use ($proof, $reviewer, $reason): PaymentProof {
            $lockedProof = PaymentProof::query()->lockForUpdate()->findOrFail($proof->id);

            if ($lockedProof->status !== PaymentProofStatus::Pending) {
                throw ValidationException::withMessages([
                    'proof' => 'Only pending payment proofs can be rejected.',
                ]);
            }

            $cleanReason = trim($reason);

            $lockedProof->forceFill([
                'status' => PaymentProofStatus::Rejected,
                'reviewed_by' => $reviewer->id,
                'reviewed_at' => now(),
                'rejection_reason' => $cleanReason,
            ])->save();

            $this->audit->record(
                auditable: $lockedProof,
                action: 'payment_proof.rejected',
                familyId: $lockedProof->family_id,
                actorId: $reviewer->id,
                before: ['status' => PaymentProofStatus::Pending->value],
                after: [
                    'status' => PaymentProofStatus::Rejected->value,
                    'rejection_reason' => $cleanReason,
                ],
            );

            return $lockedProof;
        }, 5);
    }
}
