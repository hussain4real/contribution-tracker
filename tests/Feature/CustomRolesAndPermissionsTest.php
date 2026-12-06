<?php

declare(strict_types=1);

use App\Enums\FamilyPermission;
use App\Enums\Role;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyMembership;
use App\Models\FamilyRole;
use App\Models\User;
use App\Services\FamilyRoleService;

describe('Built-in Role Templates & Custom Roles', function () {
    beforeEach(function () {
        $this->family = Family::factory()->create();
        $this->owner = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->family->update(['created_by' => $this->owner->id]);
        $this->admin = User::factory()->admin()->create(['family_id' => $this->family->id]);
        $this->finance = User::factory()->financialSecretary()->create(['family_id' => $this->family->id]);
        $this->member = User::factory()->member()->create(['family_id' => $this->family->id]);
        $this->service = app(FamilyRoleService::class);
    });

    it('migrates legacy membership roles to immutable built-in templates and protects owner role', function () {
        $migrated = $this->service->migrateLegacyRoles($this->family);

        expect($migrated)->toBe(4)
            ->and(FamilyRole::query()->where('family_id', $this->family->id)->count())->toBe(4);

        $ownerMembership = $this->owner->membershipForFamily($this->family);
        $adminMembership = $this->admin->membershipForFamily($this->family);
        $financeMembership = $this->finance->membershipForFamily($this->family);
        $memberMembership = $this->member->membershipForFamily($this->family);
        assert($ownerMembership instanceof FamilyMembership && $memberMembership instanceof FamilyMembership);

        expect($ownerMembership->familyRole?->system_key)->toBe(FamilyRole::SystemOwner)
            ->and($adminMembership?->familyRole?->system_key)->toBe(FamilyRole::SystemAdmin)
            ->and($financeMembership?->familyRole?->system_key)->toBe(FamilyRole::SystemFinancialSecretary)
            ->and($memberMembership->familyRole?->system_key)->toBe(FamilyRole::SystemMember);

        // Built-in templates cannot be modified or deleted
        $ownerRole = $ownerMembership->familyRole;
        $memberRole = $memberMembership->familyRole;
        assert($ownerRole instanceof FamilyRole && $memberRole instanceof FamilyRole);

        expect(fn () => $this->service->updateCustomRole(
            $ownerRole,
            'Modified Owner',
            [],
            false,
        ))->toThrow(InvalidArgumentException::class);

        expect(fn () => $this->service->deleteCustomRole($ownerRole))
            ->toThrow(InvalidArgumentException::class);

        // Owner cannot be stripped of the Owner role
        expect(fn () => $this->service->assignRole($ownerMembership, $memberRole))
            ->toThrow(InvalidArgumentException::class);
    });

    it('creates, updates, assigns, and deletes custom roles with granular permissions and branch restriction', function () {
        $this->service->migrateLegacyRoles($this->family);

        $branchLeadRole = $this->service->createCustomRole(
            family: $this->family,
            name: 'Branch Treasurer',
            permissions: [
                FamilyPermission::MembersView->value,
                FamilyPermission::PaymentsRecord->value,
                FamilyPermission::ExpensesRecord->value,
                FamilyPermission::ReportsView->value,
                'invalid.permission',
            ],
            allBranches: false,
        );

        expect($branchLeadRole->is_system)->toBeFalse()
            ->and($branchLeadRole->all_branches)->toBeFalse()
            ->and($branchLeadRole->permissions)->toBe([
                FamilyPermission::MembersView->value,
                FamilyPermission::PaymentsRecord->value,
                FamilyPermission::ExpensesRecord->value,
                FamilyPermission::ReportsView->value,
            ]);

        // Assigning custom role updates permissions and mirrors legacy compatibility role
        $memberMembership = $this->member->membershipForFamily($this->family);
        assert($memberMembership instanceof FamilyMembership);
        $this->service->assignRole($memberMembership, $branchLeadRole);

        $this->member->unsetRelation('familyMemberships');
        expect($this->member->hasFamilyPermission(FamilyPermission::PaymentsRecord, $this->family))->toBeTrue()
            ->and($this->member->hasFamilyPermission(FamilyPermission::ReportsCrossBranch, $this->family))->toBeFalse()
            ->and($this->member->hasFamilyPermission(FamilyPermission::MembersManage, $this->family))->toBeFalse()
            ->and($this->member->membershipForFamily($this->family)?->role)->toBe(Role::FinancialSecretary);

        // Cannot delete custom role while still in use
        expect(fn () => $this->service->deleteCustomRole($branchLeadRole))
            ->toThrow(InvalidArgumentException::class);

        // Update permissions cleanly
        $updated = $this->service->updateCustomRole(
            $branchLeadRole,
            'Regional Reviewer',
            [
                FamilyPermission::ReportsView->value,
                FamilyPermission::ReportsCrossBranch->value,
                FamilyPermission::AuditsView->value,
            ],
            false,
        );

        $this->member->unsetRelation('familyMemberships');
        expect($updated->name)->toBe('Regional Reviewer')
            ->and($this->member->hasFamilyPermission(FamilyPermission::ReportsCrossBranch, $this->family))->toBeTrue()
            ->and($this->member->hasFamilyPermission(FamilyPermission::PaymentsRecord, $this->family))->toBeFalse();

        // Reassign back to Member and delete custom role
        $builtInMember = FamilyRole::query()->where('family_id', $this->family->id)->where('system_key', FamilyRole::SystemMember)->firstOrFail();
        $reloadedMembership = $this->member->membershipForFamily($this->family);
        assert($reloadedMembership instanceof FamilyMembership);
        $this->service->assignRole($reloadedMembership, $builtInMember);
        $this->service->deleteCustomRole($updated);

        expect(FamilyRole::query()->whereKey($updated->id)->exists())->toBeFalse();
    });

    it('computes accessibleBranchIds based on branches_enabled and custom role scope', function () {
        $this->service->migrateLegacyRoles($this->family);

        expect($this->finance->accessibleBranchIds($this->family))->toBeNull();

        $hq = FamilyBranch::factory()->headOffice()->create(['family_id' => $this->family->id]);
        $west = FamilyBranch::factory()->create(['family_id' => $this->family->id, 'name' => 'West Branch', 'slug' => 'west']);
        $this->family->update(['branches_enabled' => true]);

        $restrictedRole = $this->service->createCustomRole(
            $this->family,
            'West Officer',
            [FamilyPermission::PaymentsRecord->value, FamilyPermission::ReportsView->value],
            allBranches: false,
        );
        $finMembership = $this->finance->membershipForFamily($this->family);
        assert($finMembership instanceof FamilyMembership);
        $finMembership->forceFill(['primary_branch_id' => $west->id])->save();
        $this->service->assignRole($finMembership, $restrictedRole);

        $this->finance->unsetRelation('familyMemberships');
        $this->admin->unsetRelation('familyMemberships');

        expect($this->finance->accessibleBranchIds($this->family))->toBe([$west->id])
            ->and($this->admin->accessibleBranchIds($this->family))->toBeNull()
            ->and($hq->id)->not->toBe($west->id);
    });
});
