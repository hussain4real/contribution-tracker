<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\FamilyPermission;
use App\Http\Requests\Roles\AssignMemberRoleRequest;
use App\Http\Requests\Roles\StoreFamilyRoleRequest;
use App\Http\Requests\Roles\UpdateFamilyRoleRequest;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\FamilyRole;
use App\Services\FamilyRoleService;
use Illuminate\Http\RedirectResponse;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Inertia\Response;
use InvalidArgumentException;

class FamilyRoleController extends Controller
{
    public function index(FamilyRoleService $roleService): Response
    {
        $user = $this->authUser();
        $family = $this->currentFamily();

        abort_unless($user->canManageRoles(), 403);

        $roleService->ensureBuiltInRoles($family);
        $roleService->migrateLegacyRoles($family);

        $roles = $family->familyRoles()
            ->withCount('memberships')
            ->orderByDesc('is_system')
            ->orderBy('id')
            ->get()
            ->map(fn (FamilyRole $role): array => [
                'id' => $role->id,
                'name' => $role->name,
                'slug' => $role->slug,
                'is_system' => $role->is_system,
                'system_key' => $role->system_key,
                'all_branches' => $role->all_branches,
                'permissions' => $role->permissions,
                'members_count' => $role->memberships_count ?? 0,
            ])
            ->values()
            ->all();

        $permissionGroups = collect(FamilyPermission::cases())
            ->groupBy(fn (FamilyPermission $permission): string => $permission->group())
            ->map(fn ($groupPermissions, string $group): array => [
                'group' => $group,
                'permissions' => $groupPermissions->map(fn (FamilyPermission $permission): array => [
                    'value' => $permission->value,
                    'label' => $permission->label(),
                ])->values()->all(),
            ])
            ->values()
            ->all();

        $members = $family->memberships()
            ->active()
            ->with(['user:id,name,email', 'familyRole:id,name'])
            ->join('users', 'users.id', '=', 'family_members.user_id')
            ->orderBy('users.name')
            ->select('family_members.*')
            ->get()
            ->map(fn (FamilyMembership $membership): array => [
                'membership_id' => $membership->id,
                'user_id' => $membership->user_id,
                'name' => $membership->displayName(),
                'email' => $membership->user->email,
                'family_role_id' => $membership->family_role_id,
                'role_name' => $membership->familyRole instanceof FamilyRole
                    ? $membership->familyRole->name
                    : $membership->role->label(),
            ])
            ->values()
            ->all();

        return Inertia::render('Roles/Index', [
            'roles' => $roles,
            'permission_groups' => $permissionGroups,
            'members' => $members,
        ]);
    }

    public function store(StoreFamilyRoleRequest $request, FamilyRoleService $roleService): RedirectResponse
    {
        $family = $this->currentFamily();

        try {
            $role = $roleService->createCustomRole(
                $family,
                $request->string('name')->toString(),
                $this->validatedPermissions($request->validated('permissions', [])),
                $request->boolean('all_branches'),
            );
        } catch (InvalidArgumentException $exception) {
            throw ValidationException::withMessages(['name' => $exception->getMessage()]);
        }

        return back()->with('success', "Custom role {$role->name} created.");
    }

    public function update(
        UpdateFamilyRoleRequest $request,
        FamilyRole $familyRole,
        FamilyRoleService $roleService,
    ): RedirectResponse {
        $family = $this->currentFamily();
        abort_unless($familyRole->family_id === $family->id, 404);

        try {
            $updated = $roleService->updateCustomRole(
                $familyRole,
                $request->string('name')->toString(),
                $this->validatedPermissions($request->validated('permissions', [])),
                $request->boolean('all_branches'),
            );
        } catch (InvalidArgumentException $exception) {
            throw ValidationException::withMessages(['name' => $exception->getMessage()]);
        }

        return back()->with('success', "Custom role {$updated->name} updated.");
    }

    public function destroy(FamilyRole $familyRole, FamilyRoleService $roleService): RedirectResponse
    {
        $user = $this->authUser();
        $family = $this->currentFamily();

        abort_unless($user->canManageRoles(), 403);
        abort_unless($familyRole->family_id === $family->id, 404);

        try {
            $roleName = $familyRole->name;
            $roleService->deleteCustomRole($familyRole);
        } catch (InvalidArgumentException $exception) {
            throw ValidationException::withMessages(['role' => $exception->getMessage()]);
        }

        return back()->with('success', "Custom role {$roleName} deleted.");
    }

    public function assignMember(
        AssignMemberRoleRequest $request,
        FamilyMembership $membership,
        FamilyRoleService $roleService,
    ): RedirectResponse {
        $family = $this->currentFamily();
        abort_unless($membership->family_id === $family->id, 404);

        $role = FamilyRole::query()
            ->where('family_id', $family->id)
            ->find($request->integer('family_role_id'));

        if (! $role instanceof FamilyRole) {
            throw ValidationException::withMessages(['family_role_id' => 'The selected role does not belong to this family.']);
        }

        try {
            $roleService->assignRole($membership, $role);
        } catch (InvalidArgumentException $exception) {
            throw ValidationException::withMessages(['family_role_id' => $exception->getMessage()]);
        }

        return back()->with('success', "Assigned {$role->name} to {$membership->displayName()}.");
    }

    /**
     * @return list<string>
     */
    private function validatedPermissions(mixed $raw): array
    {
        if (! is_array($raw)) {
            return [];
        }

        $permissions = [];

        foreach ($raw as $item) {
            if (is_string($item)) {
                $permissions[] = $item;
            }
        }

        return $permissions;
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }
}
