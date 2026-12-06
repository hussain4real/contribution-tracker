<?php

declare(strict_types=1);

namespace App\Policies;

use App\Models\Family;
use App\Models\PaymentDispute;
use App\Models\User;

class PaymentDisputePolicy
{
    public function viewAny(User $user): bool
    {
        $family = $user->currentFamily ?? $user->family;

        return $family instanceof Family && $user->belongsToFamily($family);
    }

    public function view(User $user, PaymentDispute $paymentDispute): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $paymentDispute->family_id
            && $user->membershipForFamilyId($paymentDispute->family_id) !== null
            && ($user->canRecordPayments() || $paymentDispute->opened_by === $user->id);
    }

    public function create(User $user): bool
    {
        return $this->viewAny($user);
    }

    public function reply(User $user, PaymentDispute $paymentDispute): bool
    {
        return $this->view($user, $paymentDispute) && ! $paymentDispute->status->isClosed();
    }

    public function resolve(User $user, PaymentDispute $paymentDispute): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $paymentDispute->family_id
            && ($user->membershipForFamilyId($paymentDispute->family_id)?->role->canRecordPayments() ?? false)
            && ! $paymentDispute->status->isClosed();
    }
}
