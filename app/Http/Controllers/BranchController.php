<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Actions\Branches\AssignBranchMembers;
use App\Actions\Branches\EnableFamilyBranches;
use App\Enums\FamilyPermission;
use App\Http\Requests\Branches\StoreBranchRequest;
use App\Http\Requests\Branches\SyncBranchMembersRequest;
use App\Http\Requests\Branches\UpdateBranchRequest;
use App\Models\BranchMembership;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyMembership;
use Illuminate\Http\RedirectResponse;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Inertia\Response;

class BranchController extends Controller
{
    public function index(): Response
    {
        $user = $this->authUser();
        $family = $this->currentFamily();

        abort_unless($user->hasFamilyPermission(FamilyPermission::BranchesManage, $family), 403);

        $branches = $family->branches()
            ->with(['memberships.familyMembership:id,user_id'])
            ->withCount('primaryMemberships')
            ->orderByDesc('is_head_office')
            ->orderByRaw('case when archived_at is null then 0 else 1 end')
            ->orderBy('name')
            ->get()
            ->map(function (FamilyBranch $branch): array {
                $memberUserIds = $branch->memberships
                    ->map(fn (BranchMembership $link): int => $link->familyMembership->user_id)
                    ->values()
                    ->all();

                $officerUserIds = $branch->memberships
                    ->filter(fn (BranchMembership $link): bool => $link->is_branch_officer)
                    ->map(fn (BranchMembership $link): int => $link->familyMembership->user_id)
                    ->values()
                    ->all();

                return [
                    'id' => $branch->id,
                    'name' => $branch->name,
                    'slug' => $branch->slug,
                    'code' => $branch->code,
                    'is_head_office' => $branch->is_head_office,
                    'archived_at' => $branch->archived_at?->toIso8601String(),
                    'members_count' => $branch->primary_memberships_count ?? 0,
                    'member_user_ids' => $memberUserIds,
                    'officer_user_ids' => $officerUserIds,
                ];
            })
            ->values()
            ->all();

        $members = $family->memberships()
            ->active()
            ->with(['user:id,name,email', 'primaryBranch:id,name'])
            ->join('users', 'users.id', '=', 'family_members.user_id')
            ->orderBy('users.name')
            ->select('family_members.*')
            ->get()
            ->map(fn (FamilyMembership $membership): array => [
                'membership_id' => $membership->id,
                'user_id' => $membership->user_id,
                'name' => $membership->displayName(),
                'email' => $membership->user->email,
                'primary_branch_id' => $membership->primary_branch_id,
                'primary_branch_name' => $membership->primaryBranch?->name,
            ])
            ->values()
            ->all();

        return Inertia::render('Branches/Index', [
            'branches_enabled' => $family->branches_enabled,
            'branches_list' => $branches,
            'members' => $members,
        ]);
    }

    public function enable(EnableFamilyBranches $action): RedirectResponse
    {
        $user = $this->authUser();
        $family = $this->currentFamily();

        abort_unless($user->hasFamilyPermission(FamilyPermission::BranchesManage, $family), 403);

        $headOffice = $action->handle($family);

        return back()->with('success', "Multi-branch mode enabled. {$headOffice->name} is now Head Office.");
    }

    public function store(StoreBranchRequest $request, EnableFamilyBranches $enableBranches): RedirectResponse
    {
        $family = $this->currentFamily();

        if (! $family->branches_enabled) {
            $enableBranches->handle($family);
            $family->refresh();
        }

        $name = trim($request->string('name')->toString());
        $code = $request->filled('code') ? Str::upper(trim($request->string('code')->toString())) : null;

        if ($family->branches()->where('name', $name)->exists()) {
            throw ValidationException::withMessages(['name' => 'A branch with this name already exists.']);
        }

        $baseSlug = Str::slug($name);
        if ($baseSlug === '') {
            throw ValidationException::withMessages(['name' => 'Branch name must contain letters or numbers.']);
        }

        $slug = $baseSlug;
        $suffix = 2;

        while ($family->branches()->where('slug', $slug)->exists()) {
            $slug = "{$baseSlug}-{$suffix}";
            $suffix++;
        }

        FamilyBranch::query()->create([
            'family_id' => $family->id,
            'name' => $name,
            'slug' => $slug,
            'code' => $code,
            'is_head_office' => false,
        ]);

        return back()->with('success', "Branch {$name} created.");
    }

    public function update(UpdateBranchRequest $request, FamilyBranch $branch): RedirectResponse
    {
        $family = $this->currentFamily();
        abort_unless($branch->family_id === $family->id, 404);

        $name = trim($request->string('name')->toString());
        $code = $request->filled('code') ? Str::upper(trim($request->string('code')->toString())) : null;

        if ($family->branches()->where('name', $name)->whereKeyNot($branch->id)->exists()) {
            throw ValidationException::withMessages(['name' => 'A branch with this name already exists.']);
        }

        $branch->forceFill([
            'name' => $name,
            'code' => $code,
        ])->save();

        return back()->with('success', "Branch {$branch->name} updated.");
    }

    public function archive(FamilyBranch $branch): RedirectResponse
    {
        $user = $this->authUser();
        $family = $this->currentFamily();

        abort_unless($user->hasFamilyPermission(FamilyPermission::BranchesManage, $family), 403);
        abort_unless($branch->family_id === $family->id, 404);

        if ($branch->is_head_office) {
            throw ValidationException::withMessages(['branch' => 'The Head Office branch cannot be archived.']);
        }

        if ($branch->isArchived()) {
            return back()->with('success', "Branch {$branch->name} is already archived.");
        }

        $branch->forceFill([
            'archived_at' => now(),
            'archived_by' => $user->id,
        ])->save();

        return back()->with('success', "Branch {$branch->name} archived.");
    }

    public function syncMembers(
        SyncBranchMembersRequest $request,
        FamilyBranch $branch,
        AssignBranchMembers $action,
    ): RedirectResponse {
        $family = $this->currentFamily();
        abort_unless($branch->family_id === $family->id, 404);

        if ($branch->isArchived()) {
            throw ValidationException::withMessages(['branch' => 'Archived branches cannot receive member assignments.']);
        }

        $memberUserIds = $this->integerList($request->validated('member_user_ids', []));
        $officerUserIds = $this->integerList($request->validated('officer_user_ids', []));

        $action->handle(
            $branch,
            $memberUserIds,
            $officerUserIds,
            $request->boolean('make_primary', true),
        );

        return back()->with('success', "Members updated for {$branch->name}.");
    }

    /**
     * @return list<int>
     */
    private function integerList(mixed $raw): array
    {
        if (! is_array($raw)) {
            return [];
        }

        $ids = [];

        foreach ($raw as $item) {
            if (is_numeric($item)) {
                $id = (int) $item;

                if ($id > 0) {
                    $ids[] = $id;
                }
            }
        }

        return $ids;
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }
}
