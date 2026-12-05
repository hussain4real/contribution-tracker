<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Http\Requests\StoreHouseholdRequest;
use App\Http\Requests\SyncHouseholdMembersRequest;
use App\Http\Requests\UpdateHouseholdRequest;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\HouseholdMembership;
use App\Support\AuditEventRecorder;
use Illuminate\Http\RedirectResponse;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Inertia\Response;

class HouseholdController extends Controller
{
    public function __construct(private readonly AuditEventRecorder $audit) {}

    public function index(): Response
    {
        $this->authorize('viewAny', Household::class);

        $user = $this->authUser();
        $family = $this->currentFamily();

        $households = Household::query()
            ->where('family_id', $family->id)
            ->active()
            ->with(['primaryPayer.user:id,name', 'memberships.familyMembership.user:id,name'])
            ->orderBy('name')
            ->get()
            ->map(fn (Household $household): array => [
                'id' => $household->id,
                'name' => $household->name,
                'primary_payer_membership_id' => $household->primary_payer_membership_id,
                'primary_payer_name' => $household->primaryPayer?->displayName(),
                'members' => $household->memberships
                    ->map(fn (HouseholdMembership $link): array => [
                        'id' => $link->family_membership_id,
                        'name' => $link->familyMembership->displayName(),
                    ])
                    ->values()
                    ->all(),
            ])
            ->values()
            ->all();

        $memberships = $family->memberships()
            ->active()
            ->with(['user:id,name', 'householdMembership.household:id,name'])
            ->orderBy('id')
            ->get()
            ->map(fn (FamilyMembership $membership): array => [
                'id' => $membership->id,
                'name' => $membership->displayName(),
                'household_id' => $membership->householdMembership?->household_id,
                'household_name' => $membership->householdMembership?->household->name,
            ])
            ->values()
            ->all();

        return Inertia::render('Households/Index', [
            'households' => $households,
            'memberships' => $memberships,
            'can_manage' => $user->can('create', Household::class),
        ]);
    }

    public function store(StoreHouseholdRequest $request): RedirectResponse
    {
        $this->authorize('create', Household::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $name = trim($request->string('name')->toString());
        $primaryId = $request->filled('primary_payer_membership_id')
            ? $request->integer('primary_payer_membership_id')
            : null;

        DB::transaction(function () use ($family, $user, $name, $primaryId): void {
            Family::query()->lockForUpdate()->findOrFail($family->id);

            if (Household::query()->where('family_id', $family->id)->where('name', $name)->exists()) {
                throw ValidationException::withMessages(['name' => 'A household with this name already exists.']);
            }

            if ($primaryId !== null) {
                $this->validateMembershipAvailable($family, $primaryId);
            }

            $household = Household::query()->create([
                'family_id' => $family->id,
                'name' => $name,
                'primary_payer_membership_id' => $primaryId,
                'created_by' => $user->id,
            ]);

            if ($primaryId !== null) {
                HouseholdMembership::query()->create([
                    'family_id' => $family->id,
                    'household_id' => $household->id,
                    'family_membership_id' => $primaryId,
                ]);
            }

            $this->audit->record($household, 'household.created', $family->id, actorId: $user->id, after: [
                'name' => $household->name,
                'primary_payer_membership_id' => $primaryId,
            ]);
        });

        return back()->with('success', 'Household created.');
    }

    public function update(UpdateHouseholdRequest $request, Household $household): RedirectResponse
    {
        $this->authorize('update', $household);

        $family = $this->currentFamily();
        $user = $this->authUser();
        $name = trim($request->string('name')->toString());
        $primaryId = $request->filled('primary_payer_membership_id')
            ? $request->integer('primary_payer_membership_id')
            : null;

        DB::transaction(function () use ($household, $family, $user, $name, $primaryId): void {
            $locked = Household::query()->lockForUpdate()->findOrFail($household->id);

            if (Household::query()->where('family_id', $family->id)->where('name', $name)->where('id', '!=', $locked->id)->exists()) {
                throw ValidationException::withMessages(['name' => 'A household with this name already exists.']);
            }

            if ($primaryId !== null) {
                $this->validateMembershipAvailable($family, $primaryId, $locked->id);
                HouseholdMembership::query()->firstOrCreate([
                    'family_id' => $family->id,
                    'family_membership_id' => $primaryId,
                ], [
                    'household_id' => $locked->id,
                ]);
            }

            $before = $locked->only(['name', 'primary_payer_membership_id']);
            $locked->forceFill([
                'name' => $name,
                'primary_payer_membership_id' => $primaryId,
            ])->save();

            $this->audit->record($locked, 'household.updated', $family->id, actorId: $user->id, before: $before, after: [
                'name' => $locked->name,
                'primary_payer_membership_id' => $primaryId,
            ]);
        });

        return back()->with('success', 'Household updated.');
    }

    public function syncMembers(SyncHouseholdMembersRequest $request, Household $household): RedirectResponse
    {
        $this->authorize('update', $household);

        $family = $this->currentFamily();
        $user = $this->authUser();
        /** @var list<int> $rawIds */
        $rawIds = $request->input('membership_ids', []);
        $membershipIds = array_values(array_unique(array_filter(array_map('intval', $rawIds), fn (int $id): bool => $id > 0)));

        DB::transaction(function () use ($household, $family, $user, $membershipIds): void {
            $locked = Household::query()->lockForUpdate()->findOrFail($household->id);

            foreach ($membershipIds as $membershipId) {
                $this->validateMembershipAvailable($family, $membershipId, $locked->id, 'membership_ids');
            }

            $locked->memberships()->whereNotIn('family_membership_id', $membershipIds)->delete();

            foreach ($membershipIds as $membershipId) {
                HouseholdMembership::query()->firstOrCreate([
                    'family_id' => $family->id,
                    'family_membership_id' => $membershipId,
                ], [
                    'household_id' => $locked->id,
                ]);
            }

            if ($locked->primary_payer_membership_id !== null && ! in_array($locked->primary_payer_membership_id, $membershipIds, true)) {
                $locked->forceFill(['primary_payer_membership_id' => null])->save();
            }

            $this->audit->record($locked, 'household.members_synced', $family->id, actorId: $user->id, after: [
                'membership_ids' => $membershipIds,
            ]);
        });

        return back()->with('success', 'Household members updated.');
    }

    public function archive(Household $household): RedirectResponse
    {
        $this->authorize('archive', $household);

        $family = $this->currentFamily();
        $user = $this->authUser();

        DB::transaction(function () use ($household, $family, $user): void {
            $locked = Household::query()->lockForUpdate()->findOrFail($household->id);
            $locked->memberships()->delete();
            $locked->forceFill([
                'archived_at' => now(),
                'primary_payer_membership_id' => null,
            ])->save();

            $this->audit->record($locked, 'household.archived', $family->id, actorId: $user->id);
        });

        return back()->with('success', 'Household archived.');
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }

    private function validateMembershipAvailable(Family $family, int $membershipId, ?int $allowHouseholdId = null, string $errorKey = 'primary_payer_membership_id'): void
    {
        $membership = $family->memberships()->active()->find($membershipId);
        if (! $membership instanceof FamilyMembership) {
            throw ValidationException::withMessages([$errorKey => 'The selected member does not belong to this family.']);
        }

        $existing = HouseholdMembership::query()
            ->where('family_id', $family->id)
            ->where('family_membership_id', $membershipId)
            ->first();

        if ($existing instanceof HouseholdMembership && $existing->household_id !== $allowHouseholdId) {
            throw ValidationException::withMessages([$errorKey => "{$membership->displayName()} already belongs to another household."]);
        }
    }
}
