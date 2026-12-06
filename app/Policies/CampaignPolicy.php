<?php

declare(strict_types=1);

namespace App\Policies;

use App\Enums\Role;
use App\Models\Campaign;
use App\Models\Family;
use App\Models\User;

class CampaignPolicy
{
    public function viewAny(User $user): bool
    {
        $family = $user->currentFamily ?? $user->family;

        return $family instanceof Family && $user->belongsToFamily($family);
    }

    public function view(User $user, Campaign $campaign): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $campaign->family_id
            && $user->membershipForFamilyId($campaign->family_id) !== null;
    }

    public function create(User $user): bool
    {
        return $user->canRecordPayments();
    }

    public function update(User $user, Campaign $campaign): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $campaign->family_id
            && ($user->membershipForFamilyId($campaign->family_id)?->role->canRecordPayments() ?? false);
    }

    public function activate(User $user, Campaign $campaign): bool
    {
        return $this->update($user, $campaign);
    }

    public function recordPayment(User $user, Campaign $campaign): bool
    {
        return $this->update($user, $campaign);
    }

    public function waive(User $user, Campaign $campaign): bool
    {
        return ($user->current_family_id ?? $user->family_id) === $campaign->family_id
            && $user->membershipForFamilyId($campaign->family_id)?->role === Role::Admin;
    }

    public function close(User $user, Campaign $campaign): bool
    {
        return $this->waive($user, $campaign);
    }

    public function cancel(User $user, Campaign $campaign): bool
    {
        return $this->waive($user, $campaign);
    }
}
