<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\InvitationDeliveryMethod;
use App\Enums\Role;
use App\Mail\FamilyInvitationMail;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyInvitation;
use App\Models\User;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Validator;
use Illuminate\Support\Str;
use Illuminate\Validation\Rule;
use Illuminate\Validation\ValidationException;
use RuntimeException;

class FamilyInvitations
{
    public function __construct(private FamilyEntitlements $entitlements, private WhatsAppService $whatsapp) {}

    /** @param array<string, mixed> $input
     * @return array{delivery_method: InvitationDeliveryMethod, email: ?string, whatsapp_phone: ?string, role: Role, category: FamilyCategory}
     */
    public function prepare(User $actor, Family $family, array $input): array
    {
        $membership = $actor->membershipForFamily($family);
        abort_unless($membership?->role->canAddMembers() && ! $family->isSuspended() && ! $family->isArchived(), 403);

        $input['delivery_method'] ??= InvitationDeliveryMethod::Email->value;
        $data = Validator::make($input, [
            'delivery_method' => ['required', Rule::enum(InvitationDeliveryMethod::class)],
            'email' => ['required_if:delivery_method,email', 'nullable', 'string', 'email', 'max:255'],
            'whatsapp_phone' => ['required_if:delivery_method,whatsapp', 'nullable', 'string', 'regex:/^\+[1-9]\d{6,14}$/'],
            'role' => ['required', Rule::enum(Role::class)],
            'family_category_id' => ['required', 'integer', Rule::exists('family_categories', 'id')->where('family_id', $family->id)],
        ], [
            'email.required_if' => 'Enter an email address for email invitations.',
            'whatsapp_phone.required_if' => 'Enter a WhatsApp number for WhatsApp invitations.',
            'whatsapp_phone.regex' => 'Enter a valid WhatsApp number in international format (e.g. +2348012345678).',
        ])->validate();

        $request = new Request($data);
        $role = Role::from($request->string('role')->toString());
        if (! $membership->role->canManageRoles() && $role !== Role::Member) {
            throw ValidationException::withMessages(['role' => 'Only family admins can invite admin or financial secretary roles.']);
        }

        if (($message = $this->entitlements->memberLimitError($family)) !== null) {
            throw ValidationException::withMessages(['invitation' => $message]);
        }

        $deliveryMethod = InvitationDeliveryMethod::from($request->string('delivery_method')->toString());
        $field = $deliveryMethod === InvitationDeliveryMethod::Email ? 'email' : 'whatsapp_phone';
        $contact = $request->string($field)->toString();
        $isEmail = $field === 'email';
        $members = $family->members();
        $pending = $family->invitations()->pending()->where('delivery_method', $deliveryMethod);
        if ($isEmail) {
            $contact = mb_strtolower($contact);
            $members->whereRaw('LOWER(users.email) = ?', [$contact]);
            $pending->whereRaw('LOWER(email) = ?', [$contact]);
        } else {
            $members->where('whatsapp_phone', $contact);
            $pending->where('whatsapp_phone', $contact);
        }

        if ($members->exists()) {
            throw ValidationException::withMessages(['invitation' => $isEmail
                ? 'This user is already a member of your family.'
                : 'This WhatsApp number already belongs to a member of your family.']);
        }

        if ($pending->exists()) {
            throw ValidationException::withMessages(['invitation' => $isEmail
                ? 'An invitation is already pending for this email.'
                : 'An invitation is already pending for this WhatsApp number.']);
        }

        return [
            'delivery_method' => $deliveryMethod,
            'email' => $isEmail ? $contact : null,
            'whatsapp_phone' => $isEmail ? null : $contact,
            'role' => $role,
            'category' => $family->categories()->findOrFail($request->integer('family_category_id')),
        ];
    }

    /** @param array<string, mixed> $input */
    public function send(User $actor, Family $family, array $input): FamilyInvitation
    {
        $invitation = DB::transaction(function () use ($actor, $family, $input): FamilyInvitation {
            $family = Family::query()->lockForUpdate()->findOrFail($family->id);
            $values = $this->prepare($actor, $family, $input);
            $category = $values['category'];
            unset($values['category']);

            return $family->invitations()->create([
                ...$values,
                'family_category_id' => $category->id,
                'token' => Str::random(64),
                'invited_by' => $actor->id,
                'expires_at' => now()->addDays(7),
            ]);
        });
        $url = route('invitations.accept', $invitation->token);

        if ($invitation->delivery_method === InvitationDeliveryMethod::Email) {
            try {
                Mail::to((string) $invitation->email)->send(new FamilyInvitationMail($invitation, $url));
            } catch (RuntimeException $exception) {
                report($exception);
                throw ValidationException::withMessages(['email' => 'Email delivery could not be confirmed. Check the pending invitation before trying again.']);
            }
        } else {
            $result = $this->whatsapp->sendInvitation(
                (string) $invitation->whatsapp_phone,
                $family->name,
                $invitation->role->label(),
                $url,
            );

            if (! $result['success']) {
                $invitation->delete();
                throw ValidationException::withMessages(['whatsapp_phone' => 'Could not send the WhatsApp invitation. Please check the number and try again.']);
            }
        }

        return $invitation;
    }

    public function cancel(User $actor, Family $family, FamilyInvitation $invitation): void
    {
        $membership = $actor->membershipForFamily($family);
        abort_unless($membership?->role->canAddMembers()
            && ! $family->isArchived() && ! $family->isSuspended()
            && $invitation->family_id === $family->id
            && ($membership->role->canManageRoles() || $invitation->role === Role::Member), 403);

        if ($family->invitations()->pending()->whereKey($invitation->id)->delete() === 0) {
            throw ValidationException::withMessages(['invitation' => 'Only invitations awaiting acceptance can be cancelled.']);
        }
    }

    public function checkAcceptance(Family $family, ?User $existingUser = null): void
    {
        abort_if($family->isArchived() || $family->isSuspended(), 403, 'This family is unavailable.');
        if ($existingUser?->membershipForFamily($family) !== null) {
            return;
        }

        if (($message = $this->entitlements->memberLimitError($family)) !== null) {
            throw ValidationException::withMessages(['invitation' => $message]);
        }
    }
}
