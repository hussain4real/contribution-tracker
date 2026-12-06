<?php

declare(strict_types=1);

namespace App\Policies;

use App\Models\PaystackAuthorization;
use App\Models\User;

class PaystackAuthorizationPolicy
{
    public function delete(User $user, PaystackAuthorization $authorization): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $authorization->family_id
            && $authorization->user_id === $user->id
            && $user->membershipForFamilyId($authorization->family_id) !== null;
    }
}
