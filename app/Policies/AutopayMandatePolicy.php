<?php

declare(strict_types=1);

namespace App\Policies;

use App\Models\AutopayMandate;
use App\Models\Family;
use App\Models\User;

class AutopayMandatePolicy
{
    public function viewAny(User $user): bool
    {
        $family = $user->currentFamily ?? $user->family;

        return $family instanceof Family && $user->belongsToFamily($family);
    }

    public function manage(User $user, AutopayMandate $mandate): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $mandate->family_id
            && $mandate->user_id === $user->id
            && $user->membershipForFamilyId($mandate->family_id) !== null;
    }
}
