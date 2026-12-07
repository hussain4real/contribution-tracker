<?php

declare(strict_types=1);

namespace App\Http\Middleware;

use App\Enums\FamilyPermission;
use App\Features\AiAssistant;
use App\Features\PaystackAutopay;
use App\Features\PredictiveAnalytics;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\User;
use App\Services\AiFamilyWorkflows;
use App\Services\BranchScope;
use App\Services\FamilyEntitlements;
use App\Services\FamilyFinancialVisibility;
use App\Services\GitHubReleaseService;
use Illuminate\Foundation\Inspiring;
use Illuminate\Http\Request;
use Inertia\Inertia;
use Inertia\Middleware;
use Laravel\Pennant\Feature;

class HandleInertiaRequests extends Middleware
{
    /**
     * The root template that's loaded on the first page visit.
     *
     * @see https://inertiajs.com/server-side-setup#root-template
     *
     * @var string
     */
    protected $rootView = 'app';

    /**
     * Define the props that are shared by default.
     *
     * @see https://inertiajs.com/shared-data
     *
     * @return array<string, mixed>
     */
    public function share(Request $request): array
    {
        $quote = Inspiring::quotes()->random();
        $quote = is_string($quote) ? $quote : '';
        [$message, $author] = array_pad(explode('-', $quote, 2), 2, '');

        $user = $request->user();

        if ($user instanceof User) {
            $user->loadMissing([
                'currentFamily:id,name,slug,currency,due_day,bank_name,bank_code,account_name,account_number,platform_plan_id,platform_plan_override_id,subscription_status,current_period_end,trial_started_at,trial_ends_at,member_financial_visibility,expense_approval_settings,branches_enabled,created_by',
                'family:id,name,slug,currency,due_day,bank_name,bank_code,account_name,account_number,platform_plan_id,platform_plan_override_id,subscription_status,current_period_end,trial_started_at,trial_ends_at,member_financial_visibility,expense_approval_settings,branches_enabled,created_by',
                'familyCategory:id,name,monthly_amount',
            ]);
            $user->load([
                'familyMemberships.family:id,name,slug',
                'familyMemberships.familyCategory:id,name,monthly_amount',
            ]);
            $request->attributes->set('family_memberships_refreshed', true);
        }

        $boundFamily = app()->bound('current-family') ? app('current-family') : null;
        $currentFamily = $boundFamily instanceof Family
            ? $boundFamily
            : ($user instanceof User ? ($user->currentFamily ?? $user->family) : null);
        $currentMembership = $user instanceof User ? $user->currentFamilyMembership() : null;
        $activeRole = $currentMembership instanceof FamilyMembership
            ? $currentMembership->role
            : ($user instanceof User ? $user->role : null);
        $activeCategoryValue = $currentMembership instanceof FamilyMembership
            ? $currentMembership->category?->value
            : ($user instanceof User ? $user->category?->value : null);
        $activeCategoryLabel = null;

        if ($currentMembership instanceof FamilyMembership) {
            $activeCategoryLabel = $currentMembership->category?->label();

            if (
                $currentMembership->family_category_id !== null
                && $currentMembership->familyCategory instanceof FamilyCategory
            ) {
                $activeCategoryLabel = $currentMembership->familyCategory->name;
            }
        } elseif ($user instanceof User) {
            $activeCategoryLabel = $user->category?->label();

            if (
                $user->family_category_id !== null
                && $user->familyCategory instanceof FamilyCategory
            ) {
                $activeCategoryLabel = $user->familyCategory->name;
            }
        }

        $authUser = null;
        $permissions = null;
        $featureFlags = null;
        $notifications = null;

        if ($user instanceof User) {
            $authUser = [
                'id' => $user->id,
                'name' => $currentMembership?->displayName() ?? $user->name,
                'email' => $user->email,
                'email_verified_at' => $user->email_verified_at,
                'role' => $activeRole?->value,
                'role_label' => $activeRole?->label(),
                'category' => $activeCategoryValue,
                'category_label' => $activeCategoryLabel,
                'family_id' => $currentFamily?->id,
                'current_family_id' => $user->current_family_id,
                'family_category_id' => $currentMembership?->family_category_id,
                'is_super_admin' => $user->is_super_admin,
                'whatsapp_phone' => $user->whatsapp_phone,
                'whatsapp_verified_at' => $user->whatsapp_verified_at,
            ];
            $canViewTransactions = $currentFamily instanceof Family && app(FamilyFinancialVisibility::class)->transactions($user, $currentFamily);
            $permissions = [
                'view_financial_transactions' => $canViewTransactions,
                'view_family_totals' => $canViewTransactions || ($currentFamily instanceof Family
                    && app(FamilyFinancialVisibility::class)->totals($user, $currentFamily)),
                'add_members' => $currentFamily instanceof Family
                    ? ($user->hasFamilyPermission(FamilyPermission::MembersManage, $currentFamily)
                        || $user->hasFamilyPermission(FamilyPermission::PaymentsRecord, $currentFamily))
                    : $user->canAddMembers(),
                'manage_members' => $currentFamily instanceof Family
                    ? $user->hasFamilyPermission(FamilyPermission::MembersManage, $currentFamily)
                    : $user->canManageMembers(),
                'record_payments' => $currentFamily instanceof Family
                    ? ($user->hasFamilyPermission(FamilyPermission::PaymentsRecord, $currentFamily)
                        || $user->hasFamilyPermission(FamilyPermission::ExpensesRecord, $currentFamily))
                    : $user->canRecordPayments(),
                'generate_reports' => $currentFamily instanceof Family
                    ? $user->hasFamilyPermission(FamilyPermission::ReportsView, $currentFamily)
                    : ($activeRole?->canGenerateReports() ?? false),
                'manage_branches' => $currentFamily instanceof Family
                    && $user->hasFamilyPermission(FamilyPermission::BranchesManage, $currentFamily),
                'manage_roles' => $currentFamily instanceof Family
                    && $user->hasFamilyPermission(FamilyPermission::RolesManage, $currentFamily),
                'cross_branch_reports' => $currentFamily instanceof Family
                    && $user->hasFamilyPermission(FamilyPermission::ReportsCrossBranch, $currentFamily),
            ];
            $featureFlags = fn (): array => $this->featureFlags($user);
            $notifications = [
                'unread_count' => fn () => $user->unreadNotifications()->count(),
                'recent' => fn () => $user->unreadNotifications()->latest()->limit(10)->get()->map(fn ($n) => [
                    'id' => $n->id,
                    'type' => $n->type,
                    'data' => $n->data,
                    'read_at' => $n->read_at,
                    'created_at' => $n->created_at?->diffForHumans(),
                ]),
            ];
        }

        $familyData = null;

        if ($currentFamily instanceof Family) {
            $familyData = [
                'id' => $currentFamily->id,
                'name' => $currentFamily->name,
                'slug' => $currentFamily->slug,
                'currency' => $currentFamily->currency,
                'due_day' => $currentFamily->due_day,
                'bank_name' => $currentFamily->bank_name,
                'account_name' => $currentFamily->account_name,
                'account_number' => $currentFamily->account_number,
                'branches_enabled' => $currentFamily->branches_enabled,
            ];
        }

        $changelogUpdate = null;

        if ($user) {
            $changelogUpdate = $request->routeIs('changelog')
                ? fn () => app(GitHubReleaseService::class)->updateDataFor($user)
                : Inertia::defer(fn () => app(GitHubReleaseService::class)->updateDataFor($user), 'changelog');
        }

        $aiWorkflowReview = null;
        if ($currentFamily instanceof Family && $user instanceof User && $request->query->has('ai_review')) {
            $aiWorkflowReview = app(AiFamilyWorkflows::class)->review($user, $currentFamily, $request);
        }

        return [
            ...parent::share($request),
            'name' => config('app.name'),
            'quote' => ['message' => trim($message), 'author' => trim($author)],
            'auth' => [
                'user' => $authUser,
                'can' => $permissions,
            ],
            'family' => $familyData,
            'branches' => $currentFamily instanceof Family && $user instanceof User
                ? fn (): array => $currentFamily->branches_enabled
                    ? app(BranchScope::class)
                        ->authorizedBranches($user, $currentFamily, $request->routeIs('reports.*'))
                        ->map(fn (FamilyBranch $branch): array => [
                            'id' => $branch->id,
                            'name' => $branch->name,
                            'code' => $branch->code,
                            'is_head_office' => $branch->is_head_office,
                        ])
                        ->values()
                        ->all()
                    : []
                : [],
            'families' => $user ? fn () => $user->toUserFamilies() : null,
            'flash' => [
                'success' => fn () => $request->hasSession() ? $request->session()->get('success') : null,
                'error' => fn () => $request->hasSession() ? $request->session()->get('error') : null,
                'warning' => fn () => $request->hasSession() ? $request->session()->get('warning') : null,
            ],
            'subscription' => $currentFamily && $user instanceof User ? fn () => $this->subscriptionData($currentFamily) : null,
            'sidebarOpen' => ! $request->hasCookie('sidebar_state') || $request->cookie('sidebar_state') === 'true',
            'impersonating' => $request->hasSession() && $request->session()->has('impersonating_from'),
            'featureFlags' => $featureFlags,
            'aiWorkflowReview' => $aiWorkflowReview,
            'changelogUpdate' => $changelogUpdate,
            'webPush' => $user ? fn () => $this->webPushData($user) : null,
            'notifications' => $notifications,
        ];
    }

    /**
     * @return array{ai_assistant: bool, paystack_autopay: bool, predictive_analytics: bool}
     */
    private function featureFlags(User $user): array
    {
        $values = Feature::for($user)->values([
            AiAssistant::class,
            PaystackAutopay::class,
            PredictiveAnalytics::class,
        ]);

        return [
            'ai_assistant' => ($values[AiAssistant::class] ?? false) !== false,
            'paystack_autopay' => ($values[PaystackAutopay::class] ?? false) !== false,
            'predictive_analytics' => ($values[PredictiveAnalytics::class] ?? false) !== false,
        ];
    }

    /**
     * Get the subscription/plan data for a user's family.
     *
     * @return array<string, mixed>
     */
    private function subscriptionData(Family $family): array
    {
        $access = app(FamilyEntitlements::class)->forFamily($family);
        $memberCount = $family->memberships()->active()->count();
        $limit = $access['max_members'];

        return [
            'plan_name' => ($access['trial']['active'] ?? false) ? 'Family plan trial' : $access['plan']?->name,
            'member_count' => $memberCount,
            'max_members' => $limit,
            'can_add_members' => ! $access['inactive'] && ($limit === null || $memberCount < $limit),
            'features' => $access['inactive'] ? [] : $access['features'],
            'trial' => $access['trial'],
        ];
    }

    /**
     * Get safe web push data for the authenticated user's browser.
     *
     * @return array{enabled: bool, publicKey: string|null, subscribed: bool}
     */
    private function webPushData(User $user): array
    {
        $publicKey = config('webpush.vapid.public_key');

        if (! is_string($publicKey) || blank($publicKey)) {
            return [
                'enabled' => false,
                'publicKey' => null,
                'subscribed' => false,
            ];
        }

        return [
            'enabled' => true,
            'publicKey' => $publicKey,
            'subscribed' => $user->hasWebPushSubscription(),
        ];
    }
}
