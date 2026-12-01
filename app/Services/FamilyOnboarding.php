<?php

declare(strict_types=1);

namespace App\Services;

use App\Models\Family;
use App\Support\EffectiveLedger;

class FamilyOnboarding
{
    public function __construct(private readonly EffectiveLedger $ledger) {}

    /** @return array{completed: int, total: int, next: array{title: string, url: string}|null, steps: list<array{key: string, title: string, description: string, completed: bool, optional: bool, url: string}>, invitations: array{pending: int, expired: int, accepted: int}, rules: list<array{name: string, monthly_amount: int}>} */
    public function forFamily(Family $family): array
    {
        $parameters = ['current_family' => $family->slug];
        $settings = route('family.settings', $parameters);
        $invitationsUrl = route('family.invitations', [...$parameters, 'invite' => 1]);
        $rules = [];
        foreach ($family->categories()->orderBy('sort_order')->orderBy('name')->get(['name', 'monthly_amount']) as $category) {
            $rules[] = ['name' => $category->name, 'monthly_amount' => $category->monthly_amount];
        }
        $legacy = $family->trial_started_at === null;
        $invitations = [
            'pending' => $family->invitations()->pending()->count(),
            'expired' => $family->invitations()->expired()->count(),
            'accepted' => $family->invitations()->whereNotNull('accepted_at')->count(),
        ];

        $steps = [
            $this->step('workspace', 'Review family details', "Check your family name ({$family->name}), currency ({$family->currency}), and contribution due day ({$family->due_day}).", $settings, $legacy || $family->details_reviewed_at !== null),
            $this->step('rules', 'Review contribution rules', 'Check the categories and monthly amounts that apply to your family.', $settings.'#contribution-categories', $rules !== [] && ($legacy || $family->contribution_rules_reviewed_at !== null)),
            $this->step('members', 'Invite or add a member', 'Send an invitation so your family member can create their own password or sign in with an existing account.', $invitationsUrl, $family->memberships()->active()->count() > 1 || $invitations['pending'] > 0),
            $this->step('payment', 'Receive the first contribution', 'Record a real payment or let a member pay online.', route('payments.index', $parameters), $this->ledger->paymentsTotal($family->id) > 0, optional: true),
            $this->step('bank', 'Add bank details', 'Set up the bank details needed for online payments.', $settings, $family->hasBankDetails(), optional: true),
            $this->step('reminders', 'Choose a reminder schedule', 'Choose reminder days, a time, and delivery channels.', $settings.'#reminder-settings', $family->reminder_settings !== null, optional: true),
        ];
        $required = array_filter($steps, fn (array $step): bool => ! $step['optional']);
        $next = array_find($required, fn (array $step): bool => ! $step['completed']);

        return [
            'completed' => count(array_filter($required, fn (array $step): bool => $step['completed'])),
            'total' => count($required),
            'next' => $next === null ? null : ['title' => $next['title'], 'url' => $next['url']],
            'steps' => $steps,
            'invitations' => $invitations,
            'rules' => $rules,
        ];
    }

    /** @return array{key: string, title: string, description: string, completed: bool, optional: bool, url: string} */
    private function step(string $key, string $title, string $description, string $url, bool $completed, bool $optional = false): array
    {
        return compact('key', 'title', 'description', 'url', 'completed', 'optional');
    }
}
