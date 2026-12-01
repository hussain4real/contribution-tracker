<?php

declare(strict_types=1);

namespace App\Ai\Tools;

use App\Models\Family;
use App\Models\User;
use App\Services\AiToolApprovals;
use App\Services\FamilyInvitations;
use Illuminate\Contracts\JsonSchema\JsonSchema;
use Illuminate\Validation\ValidationException;
use Laravel\Ai\Approvals\Approval;
use Laravel\Ai\Concerns\InteractsWithApprovals;
use Laravel\Ai\Contracts\Approvable;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Tools\Request;

class SendInvitation implements Approvable, Tool
{
    use InteractsWithApprovals;

    /** @param array<string, string> $approved */
    public function __construct(private User $user, private array $approved = []) {}

    public function description(): string
    {
        return 'Propose sending a family invitation. Choose email or WhatsApp, a contact, an allowed role, and the family contribution category slug. An invitee sets up their own account. The app asks the user to approve delivery.';
    }

    protected function needsApproval(Request $request): Approval|bool
    {
        $family = $this->family();
        if ($family === null || ! $this->user->canAddMembers()) {
            return false;
        }

        try {
            $details = app(FamilyInvitations::class)->prepare($this->user, $family, $this->input($request, $family));
            $contact = $details['email'] ?? $details['whatsapp_phone'];

            return Approval::required("Invite {$contact} via {$details['delivery_method']->label()} as {$details['role']->label()}, in the {$details['category']->name} category.");
        } catch (ValidationException) {
            return false;
        }
    }

    public function handle(Request $request): string
    {
        $family = $this->family();
        if ($family === null) {
            return json_encode(['error' => 'User is not associated with a family.'], JSON_THROW_ON_ERROR);
        }
        if (! $this->user->canAddMembers()) {
            return json_encode(['error' => 'Only family admins and financial secretaries can send invitations.'], JSON_THROW_ON_ERROR);
        }
        $approvals = app(AiToolApprovals::class);
        $membership = $approvals->membership($this->user, $family);
        try {
            $input = $this->input($request, $family);
            $invitations = app(FamilyInvitations::class);
            $invitations->prepare($this->user, $family, $input);
            if (! $approvals->consume($membership, class_basename($this), $request, $this->approved)) {
                return json_encode(['error' => 'Use the app’s approval controls to send this invitation.'], JSON_THROW_ON_ERROR);
            }

            $invitation = $invitations->send($this->user, $family, $input);
        } catch (ValidationException $exception) {
            return json_encode([
                'error' => $exception->getMessage(),
                ...($exception->validator->errors()->has('family_category_id')
                    ? ['available_categories' => $family->categories()->orderBy('sort_order')->pluck('name', 'slug')->all()]
                    : []),
            ], JSON_THROW_ON_ERROR);
        }

        return json_encode([
            'status' => 'success',
            'message' => "Invitation sent to {$invitation->contact()} via {$invitation->delivery_method->label()}.",
            'source_url' => route('family.invitations', ['current_family' => $family->slug]),
        ], JSON_THROW_ON_ERROR);
    }

    public function schema(JsonSchema $schema): array
    {
        return [
            'delivery_method' => $schema->string()->enum(['email', 'whatsapp'])->required(),
            'email' => $schema->string(),
            'whatsapp_phone' => $schema->string(),
            'role' => $schema->string()->enum(['admin', 'financial_secretary', 'member'])->required(),
            'category' => $schema->string()->required(),
        ];
    }

    private function family(): ?Family
    {
        $family = $this->user->currentFamily ?? $this->user->family;

        return $family === null ? null : Family::query()->find($family->id);
    }

    /** @return array<string, mixed> */
    private function input(Request $request, Family $family): array
    {
        $input = $request->all(['delivery_method', 'email', 'whatsapp_phone', 'role']);
        $slug = $request['category'] ?? null;
        $input['family_category_id'] = is_string($slug)
            ? $family->categories()->where('slug', $slug)->value('id')
            : null;

        return $input;
    }
}
