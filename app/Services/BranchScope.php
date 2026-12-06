<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\FamilyPermission;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyMembership;
use App\Models\User;
use Illuminate\Database\Eloquent\Collection as EloquentCollection;

class BranchScope
{
    /**
     * Resolve authorized branch IDs for a request filter, aborting with 403 on unauthorized branch manipulation.
     *
     * @return list<int>|null
     */
    public function resolveForRequest(
        User $user,
        Family $family,
        ?int $requestedBranchId = null,
        bool $forCrossBranchReport = false,
    ): ?array {
        if (! $family->branches_enabled) {
            return null;
        }

        if ($requestedBranchId !== null) {
            $branchExists = FamilyBranch::query()
                ->where('family_id', $family->id)
                ->whereKey($requestedBranchId)
                ->exists();

            abort_unless($branchExists, 403, 'The selected branch does not belong to this family.');
        }

        if ($forCrossBranchReport && $user->hasFamilyPermission(FamilyPermission::ReportsCrossBranch, $family)) {
            return $requestedBranchId !== null ? [$requestedBranchId] : null;
        }

        $allowed = $user->accessibleBranchIds($family);

        if ($allowed === null) {
            return $requestedBranchId !== null ? [$requestedBranchId] : null;
        }

        if ($requestedBranchId !== null) {
            abort_unless(
                in_array($requestedBranchId, $allowed, true),
                403,
                'You do not have permission to access this branch.',
            );

            return [$requestedBranchId];
        }

        return $allowed;
    }

    /**
     * Ensure an existing branch-owned record is accessible to the actor.
     */
    public function ensureBranchAccessible(
        User $user,
        Family $family,
        ?int $branchId,
        bool $forCrossBranchReport = false,
    ): void {
        if (! $family->branches_enabled) {
            return;
        }

        if ($forCrossBranchReport && $user->hasFamilyPermission(FamilyPermission::ReportsCrossBranch, $family)) {
            return;
        }

        $allowed = $user->accessibleBranchIds($family);

        if ($allowed === null) {
            return;
        }

        if ($branchId === null || ! in_array($branchId, $allowed, true)) {
            abort(403, 'You do not have permission to access records in this branch.');
        }
    }

    /**
     * Determine the branch ID to stamp onto a newly created financial or reporting record.
     */
    public function resolveWriteBranchId(
        User $user,
        Family $family,
        ?int $requestedBranchId = null,
        ?FamilyMembership $subjectMembership = null,
    ): ?int {
        if (! $family->branches_enabled) {
            return null;
        }

        if ($requestedBranchId !== null) {
            $branch = FamilyBranch::query()
                ->where('family_id', $family->id)
                ->active()
                ->find($requestedBranchId);

            abort_unless($branch instanceof FamilyBranch, 403, 'The selected branch is invalid or archived.');
            $this->ensureBranchAccessible($user, $family, $branch->id);

            return $branch->id;
        }

        if ($subjectMembership instanceof FamilyMembership && $subjectMembership->primary_branch_id !== null) {
            $this->ensureBranchAccessible($user, $family, $subjectMembership->primary_branch_id);

            return $subjectMembership->primary_branch_id;
        }

        $allowed = $user->accessibleBranchIds($family);

        if ($allowed !== null) {
            abort_if($allowed === [], 403, 'You are not assigned to any branch.');

            $actorMembership = $user->membershipForFamily($family);

            if ($actorMembership?->primary_branch_id !== null && in_array($actorMembership->primary_branch_id, $allowed, true)) {
                return $actorMembership->primary_branch_id;
            }

            return $allowed[0];
        }

        $actorMembership = $user->membershipForFamily($family);

        if ($actorMembership?->primary_branch_id !== null) {
            return $actorMembership->primary_branch_id;
        }

        $branchId = FamilyBranch::query()
            ->where('family_id', $family->id)
            ->orderByDesc('is_head_office')
            ->orderBy('id')
            ->value('id');

        return is_numeric($branchId) ? (int) $branchId : null;
    }

    /**
     * @return EloquentCollection<int, FamilyBranch>
     */
    public function authorizedBranches(User $user, Family $family, bool $forCrossBranchReport = false): EloquentCollection
    {
        if (! $family->branches_enabled) {
            return new EloquentCollection;
        }

        $query = FamilyBranch::query()
            ->where('family_id', $family->id)
            ->active()
            ->orderByDesc('is_head_office')
            ->orderBy('name');

        if (! ($forCrossBranchReport && $user->hasFamilyPermission(FamilyPermission::ReportsCrossBranch, $family))) {
            $allowed = $user->accessibleBranchIds($family);

            if ($allowed !== null) {
                $query->whereIntegerInRaw('id', $allowed);
            }
        }

        return $query->get();
    }
}
