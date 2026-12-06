<?php

declare(strict_types=1);

use Illuminate\Routing\Route;
use Illuminate\Support\Facades\Route as RouteFacade;
use Illuminate\Support\Str;

/**
 * @return list<string>
 */
function browserPageRouteNames(): array
{
    return [
        'ai.index',
        'appearance.edit',
        'branches.index',
        'campaigns.index',
        'campaigns.show',
        'changelog',
        'contributions.index',
        'contributions.my',
        'contributions.show',
        'dashboard',
        'data-deletion',
        'disputes.index',
        'disputes.show',
        'expenses.create',
        'expenses.index',
        'expense-requests.index',
        'expense-templates.index',
        'expense-budgets.index',
        'expense-budgets.details',
        'family.activity',
        'family.goals.index',
        'family.onboarding',
        'family.invitations',
        'family.archive.show',
        'family.settings',
        'fund-adjustments.index',
        'home',
        'households.index',
        'inbox.whatsapp.index',
        'inbox.whatsapp.show',
        'invitations.accept',
        'legacy.dashboard',
        'login',
        'members.create',
        'members.edit',
        'members.index',
        'members.show',
        'notifications.index',
        'password.confirm',
        'password.request',
        'password.reset',
        'pay.autopay.index',
        'pay.index',
        'payment-proofs.index',
        'payment-risk.index',
        'payments.create',
        'payments.index',
        'filament.platform.auth.login',
        'filament.platform.pages.ai-usage',
        'filament.platform.pages.dashboard',
        'filament.platform.pages.feature-flags',
        'filament.platform.resources.families.index',
        'filament.platform.resources.families.view',
        'filament.platform.resources.plans.create',
        'filament.platform.resources.plans.edit',
        'filament.platform.resources.plans.index',
        'filament.platform.resources.users.index',
        'filament.platform.resources.users.view',
        'filament.platform.resources.whats-app-messages.index',
        'filament.platform.resources.whats-app-messages.view',
        'pricing',
        'privacy',
        'profile.edit',
        'register',
        'reconciliation.index',
        'reports.annual',
        'reports.index',
        'reports.monthly',
        'roles.index',
        'security.edit',
        'subscription.index',
        'terms',
        'two-factor.login',
        'verification.notice',
    ];
}

/**
 * @return list<string>
 */
function browserCoveredRouteNames(): array
{
    return array_keys(browserCoverageAssignments());
}

/**
 * @return array<string, list<string>>
 */
function browserCoverageAssignments(): array
{
    return [
        'ai.index' => ['smoke:authenticated-family', 'workflow:mobile-ai-entrypoint'],
        'appearance.edit' => ['smoke:authenticated-family'],
        'branches.index' => ['workflow:branches-and-roles'],
        'campaigns.index' => ['smoke:authenticated-family'],
        'campaigns.show' => ['smoke:authenticated-family'],
        'changelog' => ['smoke:authenticated-family'],
        'contributions.index' => ['smoke:authenticated-family'],
        'contributions.my' => ['smoke:authenticated-family', 'workflow:member-history'],
        'contributions.show' => ['smoke:authenticated-family', 'workflow:member-history'],
        'dashboard' => ['smoke:authenticated-family', 'workflow:dashboard'],
        'data-deletion' => ['smoke:guest'],
        'disputes.index' => ['smoke:authenticated-family'],
        'disputes.show' => ['smoke:authenticated-family'],
        'expenses.create' => ['smoke:authenticated-family', 'workflow:financial-operations'],
        'expenses.index' => ['smoke:authenticated-family', 'workflow:financial-operations'],
        'expense-requests.index' => ['workflow:phase-two-financial-overview'],
        'expense-templates.index' => ['workflow:recurring-expense-templates'],
        'expense-budgets.index' => ['workflow:expense-budgets'],
        'expense-budgets.details' => ['workflow:expense-budgets'],
        'family.goals.index' => ['workflow:phase-three-engagement'],
        'family.onboarding' => ['workflow:phase-three-engagement'],
        'family.activity' => ['workflow:phase-two-financial-overview'],
        'family.invitations' => ['smoke:authenticated-family', 'workflow:family-admin'],
        'family.archive.show' => ['workflow:family-retention'],
        'family.settings' => ['smoke:authenticated-family', 'workflow:family-admin'],
        'fund-adjustments.index' => ['smoke:authenticated-family', 'workflow:financial-operations'],
        'home' => ['smoke:guest'],
        'households.index' => ['smoke:authenticated-family'],
        'inbox.whatsapp.index' => ['smoke:authenticated-family'],
        'inbox.whatsapp.show' => ['smoke:authenticated-family'],
        'invitations.accept' => ['smoke:guest'],
        'legacy.dashboard' => ['smoke:authenticated-family', 'workflow:pwa-launch'],
        'login' => ['smoke:guest', 'workflow:authentication'],
        'members.create' => ['smoke:authenticated-family', 'workflow:member-management'],
        'members.edit' => ['smoke:authenticated-family', 'workflow:member-management'],
        'members.index' => ['smoke:authenticated-family', 'workflow:member-management'],
        'members.show' => ['smoke:authenticated-family', 'workflow:member-management'],
        'notifications.index' => ['smoke:authenticated-family', 'workflow:mobile-shell'],
        'password.confirm' => ['smoke:authenticated-family'],
        'password.request' => ['smoke:guest'],
        'password.reset' => ['smoke:guest'],
        'pay.autopay.index' => ['smoke:authenticated-family'],
        'pay.index' => ['smoke:authenticated-family'],
        'payment-proofs.index' => ['smoke:authenticated-family'],
        'payment-risk.index' => ['workflow:payment-risk-insights'],
        'payments.create' => ['smoke:authenticated-family', 'workflow:payment-recording'],
        'payments.index' => ['smoke:authenticated-family', 'workflow:payment-recording'],
        'filament.platform.auth.login' => ['smoke:guest', 'workflow:authentication'],
        'filament.platform.pages.ai-usage' => ['smoke:platform-admin'],
        'filament.platform.pages.dashboard' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.pages.feature-flags' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.families.index' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.families.view' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.plans.create' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.plans.edit' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.plans.index' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.users.index' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.users.view' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.whats-app-messages.index' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'filament.platform.resources.whats-app-messages.view' => ['smoke:platform-admin', 'workflow:platform-navigation'],
        'pricing' => ['smoke:guest'],
        'privacy' => ['smoke:guest'],
        'profile.edit' => ['smoke:authenticated-family'],
        'register' => ['smoke:guest'],
        'reconciliation.index' => ['workflow:reconciliation'],
        'reports.annual' => ['smoke:authenticated-family'],
        'reports.index' => ['smoke:authenticated-family'],
        'reports.monthly' => ['smoke:authenticated-family'],
        'roles.index' => ['workflow:branches-and-roles'],
        'security.edit' => ['smoke:authenticated-family'],
        'subscription.index' => ['smoke:authenticated-family'],
        'terms' => ['smoke:guest'],
        'two-factor.login' => ['smoke:authentication-challenge'],
        'verification.notice' => ['smoke:authentication-challenge'],
    ];
}

function browserCoverageExcludedRouteName(string $routeName): bool
{
    if (Str::startsWith($routeName, [
        'debugbar.',
        'filament.exports.',
        'filament.imports.',
        'livewire.',
        'mcp.',
        'passport.',
        'storage.',
    ])) {
        return true;
    }

    return in_array($routeName, [
        'family.banks',
        'family.archive.export',
        'expense-documents.download',
        'expense-budgets.preview',
        'passkey.confirm-options',
        'passkey.login-options',
        'passkey.registration-options',
        'password.confirmation',
        'pay.callback',
        'platform.families.export',
        'platform.users.export',
        'contributions.my-statement',
        'payment-batches.receipt',
        'payment-proofs.download',
        'reports.artifacts.show',
        'reports.deliveries.download',
        'reports.export',
        'subscription.callback',
        'two-factor.qr-code',
        'two-factor.recovery-codes',
        'two-factor.secret-key',
        'verification.verify',
        'well-known.passkeys',
        'webhooks.whatsapp.verify',
    ], true);
}

it('classifies every browser reachable GET page route', function () {
    $getRouteNames = collect(RouteFacade::getRoutes()->getRoutes())
        ->filter(fn (Route $route): bool => in_array('GET', $route->methods(), true))
        ->map(fn (Route $route): ?string => $route->getName())
        ->filter(fn (?string $routeName): bool => is_string($routeName) && $routeName !== '')
        ->values();

    $classifiedRouteNames = collect([
        ...browserPageRouteNames(),
        ...$getRouteNames
            ->filter(fn (string $routeName): bool => browserCoverageExcludedRouteName($routeName))
            ->all(),
    ]);

    $missingRouteNames = array_values(array_diff($getRouteNames->all(), $classifiedRouteNames->all()));

    expect($missingRouteNames)->toBe([]);
});

it('has browser coverage assigned for every browser page route', function () {
    expect(browserCoveredRouteNames())->toEqualCanonicalizing(browserPageRouteNames());

    expect(collect(browserCoverageAssignments())
        ->filter(fn (array $assignments): bool => $assignments === [])
        ->keys()
        ->all())->toBe([]);
});
