<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\Role;
use App\Models\Family;
use App\Models\FamilyInvitation;
use App\Models\User;
use App\Services\FamilyInvitations;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Inertia\Response;

class InvitationController extends Controller
{
    public function __construct(
        private FamilyInvitations $invitations,
    ) {}

    public function index(Request $request): Response
    {
        $user = $this->authUser();

        if (! $user->canAddMembers()) {
            abort(403);
        }

        $family = $this->currentFamilyFor($user);

        $invitations = FamilyInvitation::query()
            ->where('family_id', $family->id)
            ->with(['inviter', 'familyCategory'])
            ->latest()
            ->get()
            ->map(fn (FamilyInvitation $invitation) => [
                'id' => $invitation->id,
                'email' => $invitation->email,
                'delivery_method' => $invitation->delivery_method->value,
                'delivery_method_label' => $invitation->delivery_method->label(),
                'whatsapp_phone' => $invitation->whatsapp_phone,
                'contact' => $invitation->contact(),
                'role' => $invitation->role->value,
                'role_label' => $invitation->role->label(),
                'family_category_id' => $invitation->family_category_id,
                'category_label' => $invitation->familyCategory?->name,
                'invited_by' => $invitation->inviter?->name,
                'is_accepted' => $invitation->isAccepted(),
                'is_expired' => $invitation->isExpired(),
                'is_pending' => $invitation->isPending(),
                'can_cancel' => $this->canCancelInvitation($user, $invitation),
                'expires_at' => $invitation->expires_at->toDateString(),
                'created_at' => $invitation->created_at?->toDateString(),
            ]);

        return Inertia::render('Family/Invitations', [
            'invitations' => $invitations,
            'family_name' => $family->name,
            'open_invite_form' => $request->boolean('invite'),
            'roles' => $this->getRoleOptions($user),
            'categories' => $family->categories()
                ->orderBy('sort_order')
                ->get(['id', 'name', 'slug', 'monthly_amount']),
        ]);
    }

    public function store(Request $request): RedirectResponse
    {
        $user = $this->authUser();

        try {
            $invitation = $this->invitations->send($user, $this->currentFamilyFor($user), [
                'email' => $request->input('email'),
                'delivery_method' => $request->input('delivery_method'),
                'whatsapp_phone' => $request->input('whatsapp_phone'),
                'role' => $request->input('role'),
                'family_category_id' => $request->input('family_category_id'),
            ]);
        } catch (ValidationException $exception) {
            $error = $exception->validator->errors()->first('invitation');
            if ($error !== '') {
                return back()->with('error', $error);
            }

            throw $exception;
        }

        return back()->with('success', "Invitation sent to {$invitation->contact()} via {$invitation->delivery_method->label()}.");
    }

    public function destroy(FamilyInvitation $invitation): RedirectResponse
    {
        $user = $this->authUser();
        $this->invitations->cancel($user, $this->currentFamilyFor($user), $invitation);

        return back()->with('success', 'Invitation cancelled.');
    }

    /**
     * Public route to show invitation acceptance page.
     */
    public function accept(string $token): Response|RedirectResponse
    {
        $invitation = FamilyInvitation::query()
            ->where('token', $token)
            ->with('family')
            ->first();

        if (! $invitation || $invitation->isAccepted()) {
            return redirect()->route('home')->with('error', 'This invitation is no longer valid.');
        }

        if ($invitation->isExpired()) {
            return redirect()->route('home')->with('error', 'This invitation has expired.');
        }

        $user = $this->nullableAuthUser();

        $family = $invitation->family;
        abort_unless($family instanceof Family, 404);
        try {
            $this->invitations->checkAcceptance($family, $user instanceof User && $this->invitationMatchesUser($invitation, $user) ? $user : null);
            if ($user instanceof User && $this->invitationMatchesUser($invitation, $user)) {
                DB::transaction(function () use ($family, $user, $invitation): void {
                    $family = Family::query()->lockForUpdate()->findOrFail($family->id);
                    $invitation = $family->invitations()->pending()->whereKey($invitation->id)->lockForUpdate()->firstOrFail();
                    $this->invitations->checkAcceptance($family, $user);
                    if ($user->membershipForFamily($family) === null) {
                        $user->ensureFamilyMembership($family, $invitation->role, familyCategoryId: $invitation->family_category_id);
                    }
                    $user->switchFamily($family);
                    $invitation->update(['accepted_at' => now()]);
                });

                return to_route('dashboard', ['current_family' => $family->slug])->with('success', "You joined {$family->name}.");
            }
        } catch (ValidationException $exception) {
            return redirect()->route('home')->with('error', $exception->validator->errors()->first('invitation'));
        }

        if ($user === null) {
            session()->put('url.intended', route('invitations.accept', $token));
        }

        return Inertia::render('auth/AcceptInvitation', [
            'invitation' => [
                'token' => $invitation->token,
                'email' => $invitation->email,
                'delivery_method' => $invitation->delivery_method->value,
                'whatsapp_phone' => $invitation->whatsapp_phone,
                'family_name' => $family->name,
                'role_label' => $invitation->role->label(),
            ],
        ]);
    }

    private function canCancelInvitation(User $user, FamilyInvitation $invitation): bool
    {
        return $user->canManageRoles() || $invitation->role === Role::Member;
    }

    private function currentFamilyFor(User $user): Family
    {
        $family = $user->currentFamily ?? $user->family;

        abort_unless($family instanceof Family, 403);

        return $family;
    }

    private function invitationMatchesUser(FamilyInvitation $invitation, User $user): bool
    {
        if ($invitation->email !== null && strcasecmp($invitation->email, $user->email) === 0) {
            return true;
        }

        return $invitation->whatsapp_phone !== null && $invitation->whatsapp_phone === $user->whatsapp_phone;
    }

    private function nullableAuthUser(): ?User
    {
        $user = auth()->user();

        return $user instanceof User ? $user : null;
    }

    /**
     * Get role options for invitation forms.
     *
     * @return array<int, array{value: string, label: string}>
     */
    private function getRoleOptions(User $user): array
    {
        $roles = $user->canManageRoles()
            ? Role::cases()
            : [Role::Member];

        return array_map(
            fn (Role $role): array => [
                'value' => $role->value,
                'label' => $role->label(),
            ],
            $roles,
        );
    }
}
