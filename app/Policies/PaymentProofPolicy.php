<?php

declare(strict_types=1);

namespace App\Policies;

use App\Models\Family;
use App\Models\PaymentProof;
use App\Models\User;

class PaymentProofPolicy
{
    public function viewAny(User $user): bool
    {
        $family = $user->currentFamily ?? $user->family;

        return $family instanceof Family && $user->belongsToFamily($family);
    }

    public function view(User $user, PaymentProof $paymentProof): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $paymentProof->family_id
            && $user->membershipForFamilyId($paymentProof->family_id) !== null
            && ($user->canRecordPayments() || $paymentProof->submitted_by === $user->id);
    }

    public function create(User $user): bool
    {
        return $this->viewAny($user);
    }

    public function review(User $user, PaymentProof $paymentProof): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $paymentProof->family_id
            && ($user->membershipForFamilyId($paymentProof->family_id)?->role->canRecordPayments() ?? false);
    }
}
