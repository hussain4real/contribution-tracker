<?php

declare(strict_types=1);

namespace App\Policies;

use App\Enums\FamilyPermission;
use App\Models\PaymentBatch;
use App\Models\User;

class PaymentBatchPolicy
{
    public function view(User $user, PaymentBatch $batch): bool
    {
        if (($user->current_family_id ?? $user->family_id) !== $batch->family_id) {
            return false;
        }

        $membership = $user->membershipForFamilyId($batch->family_id);

        if ($membership === null) {
            return false;
        }

        return $user->hasFamilyPermission(FamilyPermission::ReportsView)
            || $batch->membership?->user_id === $user->id
            || $batch->campaignAllocations()
                ->whereHas('obligation.household.memberships', fn ($query) => $query->where('family_membership_id', $membership->id))
                ->exists();
    }

    public function reverse(User $user, PaymentBatch $batch): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $batch->family_id
            && $user->hasFamilyPermission(FamilyPermission::PaymentsReverse);
    }
}
