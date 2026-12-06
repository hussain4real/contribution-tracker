<?php

declare(strict_types=1);

namespace App\Policies;

use App\Enums\FamilyPermission;
use App\Models\User;

class ReconciliationPolicy
{
    public function manage(User $user): bool
    {
        return $user->hasFamilyPermission(FamilyPermission::ReconciliationManage);
    }

    public function reopen(User $user): bool
    {
        return $user->hasFamilyPermission(FamilyPermission::ReconciliationManage) && $user->canManageRoles();
    }
}
