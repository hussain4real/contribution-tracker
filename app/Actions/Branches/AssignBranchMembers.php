<?php

declare(strict_types=1);

namespace App\Actions\Branches;

use App\Models\BranchMembership;
use App\Models\FamilyBranch;
use App\Models\FamilyMembership;
use Illuminate\Support\Facades\DB;

class AssignBranchMembers
{
    /**
     * @param  list<int>  $memberUserIds
     * @param  list<int>  $officerUserIds
     */
    public function handle(
        FamilyBranch $branch,
        array $memberUserIds,
        array $officerUserIds = [],
        bool $makePrimary = true,
    ): void {
        DB::transaction(function () use ($branch, $memberUserIds, $officerUserIds, $makePrimary): void {
            $allUserIds = array_values(array_unique([...$memberUserIds, ...$officerUserIds]));

            $memberships = FamilyMembership::query()
                ->where('family_id', $branch->family_id)
                ->whereIntegerInRaw('user_id', $allUserIds)
                ->active()
                ->get()
                ->keyBy('user_id');

            $keptMembershipIds = [];

            foreach ($allUserIds as $userId) {
                $membership = $memberships->get($userId);

                if (! $membership instanceof FamilyMembership) {
                    continue;
                }

                $keptMembershipIds[] = $membership->id;
                $isOfficer = in_array($userId, $officerUserIds, true);

                if ($makePrimary) {
                    BranchMembership::query()
                        ->where('family_membership_id', $membership->id)
                        ->where('is_primary', true)
                        ->where('branch_id', '!=', $branch->id)
                        ->delete();
                }

                BranchMembership::query()->updateOrCreate(
                    [
                        'branch_id' => $branch->id,
                        'family_membership_id' => $membership->id,
                    ],
                    [
                        'family_id' => $branch->family_id,
                        'is_primary' => $makePrimary || $membership->primary_branch_id === null || $membership->primary_branch_id === $branch->id,
                        'is_branch_officer' => $isOfficer,
                    ],
                );

                if ($makePrimary || $membership->primary_branch_id === null) {
                    $membership->forceFill(['primary_branch_id' => $branch->id])->save();
                }
            }

            BranchMembership::query()
                ->where('branch_id', $branch->id)
                ->whereNotIn('family_membership_id', $keptMembershipIds)
                ->delete();
        });
    }
}
