<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\FamilyPermission;
use App\Enums\Role;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\FamilyRole;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use InvalidArgumentException;

class FamilyRoleService
{
    /**
     * Built-in role templates with their immutable system keys and default permissions.
     *
     * @return array<string, array{name: string, slug: string, all_branches: bool, permissions: list<string>}>
     */
    public static function systemTemplates(): array
    {
        $allPermissions = FamilyPermission::allValues();

        return [
            FamilyRole::SystemOwner => [
                'name' => 'Owner',
                'slug' => 'owner',
                'all_branches' => true,
                'permissions' => $allPermissions,
            ],
            FamilyRole::SystemAdmin => [
                'name' => 'Administrator',
                'slug' => 'administrator',
                'all_branches' => true,
                'permissions' => $allPermissions,
            ],
            FamilyRole::SystemFinancialSecretary => [
                'name' => 'Financial Secretary',
                'slug' => 'financial-secretary',
                'all_branches' => true,
                'permissions' => [
                    FamilyPermission::MembersView->value,
                    FamilyPermission::PaymentsRecord->value,
                    FamilyPermission::ExpensesRecord->value,
                    FamilyPermission::ExpensesApprove->value,
                    FamilyPermission::ReportsView->value,
                    FamilyPermission::ExportsDownload->value,
                    FamilyPermission::ReconciliationManage->value,
                    FamilyPermission::CampaignsManage->value,
                    FamilyPermission::SchedulesManage->value,
                    FamilyPermission::AuditsView->value,
                ],
            ],
            FamilyRole::SystemMember => [
                'name' => 'Member',
                'slug' => 'member',
                'all_branches' => false,
                'permissions' => [],
            ],
        ];
    }

    /**
     * Ensure all four immutable built-in role templates exist for the family.
     *
     * @return array<string, FamilyRole>
     */
    public function ensureBuiltInRoles(Family $family): array
    {
        $roles = [];

        foreach (self::systemTemplates() as $systemKey => $template) {
            /** @var FamilyRole $role */
            $role = FamilyRole::query()->firstOrCreate(
                [
                    'family_id' => $family->id,
                    'system_key' => $systemKey,
                ],
                [
                    'name' => $template['name'],
                    'slug' => $template['slug'],
                    'is_system' => true,
                    'all_branches' => $template['all_branches'],
                    'permissions' => $template['permissions'],
                ],
            );

            $roles[$systemKey] = $role;
        }

        return $roles;
    }

    /**
     * Backfill legacy enum roles on family_members into canonical built-in FamilyRole records.
     */
    public function migrateLegacyRoles(Family $family): int
    {
        return DB::transaction(function () use ($family): int {
            $roles = $this->ensureBuiltInRoles($family);
            $ownerRole = $roles[FamilyRole::SystemOwner];
            $updatedCount = 0;

            $memberships = $family->memberships()->orderBy('id')->get();

            foreach ($memberships as $membership) {
                if ($membership->family_role_id !== null) {
                    continue;
                }

                $systemKey = match ($membership->role) {
                    Role::Admin => $family->created_by === $membership->user_id
                        ? FamilyRole::SystemOwner
                        : FamilyRole::SystemAdmin,
                    Role::FinancialSecretary => FamilyRole::SystemFinancialSecretary,
                    Role::Member => FamilyRole::SystemMember,
                };

                $membership->forceFill([
                    'family_role_id' => $roles[$systemKey]->id,
                ])->save();
                $updatedCount++;
            }

            $hasOwner = $family->memberships()
                ->active()
                ->where('family_role_id', $ownerRole->id)
                ->exists();

            if (! $hasOwner) {
                $fallbackAdmin = $family->memberships()
                    ->active()
                    ->where('role', Role::Admin)
                    ->orderBy('id')
                    ->first();

                if ($fallbackAdmin instanceof FamilyMembership) {
                    $fallbackAdmin->forceFill([
                        'family_role_id' => $ownerRole->id,
                    ])->save();
                }
            }

            return $updatedCount;
        });
    }

    /**
     * @param  list<string>  $permissions
     */
    public function createCustomRole(
        Family $family,
        string $name,
        array $permissions,
        bool $allBranches,
    ): FamilyRole {
        $this->ensureBuiltInRoles($family);

        $normalizedName = trim($name);
        $baseSlug = Str::slug($normalizedName);

        if ($baseSlug === '') {
            throw new InvalidArgumentException('Role name must contain letters or numbers.');
        }

        $slug = $baseSlug;
        $suffix = 2;

        while (FamilyRole::query()->where('family_id', $family->id)->where('slug', $slug)->exists()) {
            $slug = "{$baseSlug}-{$suffix}";
            $suffix++;
        }

        return FamilyRole::query()->create([
            'family_id' => $family->id,
            'name' => $normalizedName,
            'slug' => $slug,
            'is_system' => false,
            'system_key' => null,
            'all_branches' => $allBranches,
            'permissions' => $this->sanitizePermissions($permissions),
        ]);
    }

    /**
     * @param  list<string>  $permissions
     */
    public function updateCustomRole(
        FamilyRole $role,
        string $name,
        array $permissions,
        bool $allBranches,
    ): FamilyRole {
        if ($role->is_system) {
            throw new InvalidArgumentException('Built-in role templates are immutable and cannot be modified.');
        }

        $normalizedName = trim($name);

        if ($normalizedName === '') {
            throw new InvalidArgumentException('Role name is required.');
        }

        $role->forceFill([
            'name' => $normalizedName,
            'all_branches' => $allBranches,
            'permissions' => $this->sanitizePermissions($permissions),
        ])->save();

        return $role->refresh();
    }

    public function deleteCustomRole(FamilyRole $role): void
    {
        if ($role->is_system) {
            throw new InvalidArgumentException('Built-in role templates cannot be deleted.');
        }

        if ($role->memberships()->exists()) {
            throw new InvalidArgumentException('Reassign members using this role before deleting it.');
        }

        $role->delete();
    }

    public function assignRole(FamilyMembership $membership, FamilyRole $role): FamilyMembership
    {
        $family = $membership->family;

        if ($role->family_id !== $family->id) {
            throw new InvalidArgumentException('The selected role does not belong to this family.');
        }

        return DB::transaction(function () use ($family, $membership, $role): FamilyMembership {
            $roles = $this->ensureBuiltInRoles($family);
            $this->migrateLegacyRoles($family);
            $membership->refresh();

            $ownerRole = $roles[FamilyRole::SystemOwner];

            if ($membership->family_role_id === $ownerRole->id && $role->id !== $ownerRole->id) {
                if ($family->created_by === $membership->user_id) {
                    throw new InvalidArgumentException('The family owner cannot be removed from the Owner role.');
                }

                $otherOwnerExists = $family->memberships()
                    ->active()
                    ->where('id', '!=', $membership->id)
                    ->where('family_role_id', $ownerRole->id)
                    ->exists();

                if (! $otherOwnerExists) {
                    throw new InvalidArgumentException('At least one active member must retain the Owner role.');
                }
            }

            $legacyRole = $this->deriveLegacyRole($role);

            $membership->forceFill([
                'family_role_id' => $role->id,
                'role' => $legacyRole,
            ])->save();

            $user = $membership->user;

            if (($user->current_family_id ?? $user->family_id) === $family->id) {
                $user->forceFill(['role' => $legacyRole])->save();
            }

            return $membership->refresh();
        });
    }

    public function deriveLegacyRole(FamilyRole $role): Role
    {
        if ($role->isOwnerTemplate() || $role->system_key === FamilyRole::SystemAdmin) {
            return Role::Admin;
        }

        if ($role->hasPermission(FamilyPermission::RolesManage)
            || $role->hasPermission(FamilyPermission::BranchesManage)
            || $role->hasPermission(FamilyPermission::MembersManage)) {
            return Role::Admin;
        }

        if ($role->hasPermission(FamilyPermission::PaymentsRecord)
            || $role->hasPermission(FamilyPermission::ExpensesRecord)
            || $role->hasPermission(FamilyPermission::ReportsView)) {
            return Role::FinancialSecretary;
        }

        return Role::Member;
    }

    /**
     * @param  list<string>  $permissions
     * @return list<string>
     */
    private function sanitizePermissions(array $permissions): array
    {
        $valid = FamilyPermission::allValues();

        return array_values(array_unique(array_filter(
            $permissions,
            static fn (string $permission): bool => in_array($permission, $valid, true),
        )));
    }
}
