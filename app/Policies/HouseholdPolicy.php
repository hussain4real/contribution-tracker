<?php

declare(strict_types=1);

namespace App\Policies;

use App\Enums\Role;
use App\Models\Family;
use App\Models\Household;
use App\Models\User;

class HouseholdPolicy
{
    public function viewAny(User $user): bool
    {
        $family = $user->currentFamily ?? $user->family;

        return $family instanceof Family && $user->belongsToFamily($family);
    }

    public function view(User $user, Household $household): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $household->family_id
            && $user->membershipForFamilyId($household->family_id) !== null;
    }

    public function create(User $user): bool
    {
        return $user->canManageMembers();
    }

    public function update(User $user, Household $household): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $household->family_id
            && $user->membershipForFamilyId($household->family_id)?->role === Role::Admin;
    }

    public function archive(User $user, Household $household): bool
    {
        return $this->update($user, $household);
    }
}
