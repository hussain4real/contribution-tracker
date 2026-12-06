<?php

declare(strict_types=1);

use App\Features\AiAssistant;
use App\Features\PaystackAutopay;
use App\Features\PredictiveAnalytics;
use App\Http\Controllers\AiChatController;
use App\Http\Controllers\AutopayController;
use App\Http\Controllers\BranchController;
use App\Http\Controllers\CampaignController;
use App\Http\Controllers\CampaignObligationWaiverController;
use App\Http\Controllers\CampaignPaymentController;
use App\Http\Controllers\ChangelogController;
use App\Http\Controllers\ChangelogSeenController;
use App\Http\Controllers\ContributionController;
use App\Http\Controllers\ContributionEmailReminderController;
use App\Http\Controllers\ContributionReminderDeliveryRetryController;
use App\Http\Controllers\ContributionWebPushReminderController;
use App\Http\Controllers\ContributionWhatsAppReminderController;
use App\Http\Controllers\DashboardController;
use App\Http\Controllers\ExpenseBudgetController;
use App\Http\Controllers\ExpenseController;
use App\Http\Controllers\ExpenseDocumentController;
use App\Http\Controllers\ExpenseRequestController;
use App\Http\Controllers\ExpenseReversalController;
use App\Http\Controllers\ExpenseTemplateController;
use App\Http\Controllers\FamilyActivityController;
use App\Http\Controllers\FamilyArchiveController;
use App\Http\Controllers\FamilyGoalController;
use App\Http\Controllers\FamilyOnboardingController;
use App\Http\Controllers\FamilyRoleController;
use App\Http\Controllers\FamilySettingsController;
use App\Http\Controllers\FinancialGovernanceSettingsController;
use App\Http\Controllers\FundAdjustmentController;
use App\Http\Controllers\FundAdjustmentReversalController;
use App\Http\Controllers\HouseholdController;
use App\Http\Controllers\InvitationController;
use App\Http\Controllers\MemberController;
use App\Http\Controllers\MemberPaymentController;
use App\Http\Controllers\NotificationController;
use App\Http\Controllers\OfflineSyncController;
use App\Http\Controllers\PaymentBatchReversalController;
use App\Http\Controllers\PaymentController;
use App\Http\Controllers\PaymentDisputeController;
use App\Http\Controllers\PaymentProofController;
use App\Http\Controllers\PaymentReceiptController;
use App\Http\Controllers\PaymentReceiptDeliveryRetryController;
use App\Http\Controllers\PaymentRiskController;
use App\Http\Controllers\PaystackWebhookController;
use App\Http\Controllers\PlatformAdminController;
use App\Http\Controllers\PricingController;
use App\Http\Controllers\ProviderSettlementGroupController;
use App\Http\Controllers\ReconciliationController;
use App\Http\Controllers\ReconciliationImportController;
use App\Http\Controllers\ReconciliationLinkController;
use App\Http\Controllers\ReconciliationPeriodController;
use App\Http\Controllers\ReconciliationTransactionStatusController;
use App\Http\Controllers\ReportArtifactController;
use App\Http\Controllers\ReportController;
use App\Http\Controllers\ReportExportController;
use App\Http\Controllers\ReportScheduleController;
use App\Http\Controllers\SubscriptionController;
use App\Http\Controllers\WhatsAppInboxController;
use App\Http\Controllers\WhatsAppWebhookController;
use App\Models\Family;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Support\PlatformPlanCatalog;
use Illuminate\Foundation\Http\Middleware\HandlePrecognitiveRequests;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Route;
use Inertia\Inertia;
use Laravel\Fortify\Features;
use Laravel\Pennant\Middleware\EnsureFeaturesAreActive;

Route::get('/', function () {
    $pricingPreviewPlans = PlatformPlan::query()
        ->where('is_active', true)
        ->orderBy('sort_order')
        ->get()
        ->map(fn (PlatformPlan $plan): array => PlatformPlanCatalog::subscriptionCard($plan));

    return Inertia::render('Welcome', [
        'canRegister' => Features::enabled(Features::registration()),
        'pricingPreviewPlans' => $pricingPreviewPlans,
        'availableFeatures' => PlatformPlanCatalog::featureLabels(),
    ]);
})->name('home');

Route::get('/pricing', PricingController::class)->name('pricing');
Route::get('/privacy', fn () => Inertia::render('Legal/Privacy'))->name('privacy');
Route::get('/terms', fn () => Inertia::render('Legal/Terms'))->name('terms');
Route::get('/data-deletion', fn () => Inertia::render('Legal/DataDeletion'))->name('data-deletion');

// Public invitation acceptance
Route::get('invitations/{token}/accept', [InvitationController::class, 'accept'])->name('invitations.accept');

// =========================================================================
// Paystack Webhooks (no CSRF)
// =========================================================================

Route::post('webhooks/paystack', [PaystackWebhookController::class, 'handle'])->name('webhooks.paystack');

Route::get('webhooks/whatsapp', [WhatsAppWebhookController::class, 'verify'])->name('webhooks.whatsapp.verify');
Route::post('webhooks/whatsapp', [WhatsAppWebhookController::class, 'handle'])->name('webhooks.whatsapp');

Route::get('report-deliveries/{reportDelivery}', [ReportArtifactController::class, 'delivery'])
    ->name('reports.deliveries.download');

// =========================================================================
// Platform Super Admin Routes
// =========================================================================

Route::redirect('platform/families/export', 'platform/families')->name('platform.families.export');
Route::redirect('platform/users/export', 'platform/users')->name('platform.users.export');

// Stop impersonating route — accessible by the impersonated session (not behind super admin middleware)
Route::middleware(['auth'])
    ->post('platform/stop-impersonating', [PlatformAdminController::class, 'stopImpersonating'])
    ->name('platform.stop-impersonating');

require __DIR__.'/settings.php';

Route::middleware(['auth', 'verified'])->get('dashboard', function (Request $request) {
    $user = $request->user();

    abort_unless($user instanceof User, 403);

    $family = $user->currentFamily
        ?? $user->family
        ?? $user->families()->orderByRaw('LOWER(families.name)')->first();

    if (! $family instanceof Family) {
        return redirect()->route('home');
    }

    $membership = $user->membershipForFamily($family);

    if ($membership !== null && ($user->current_family_id !== $family->id || $user->family_id !== $family->id)) {
        $user->switchFamily($family, $membership);
    }

    return redirect()->route('dashboard', ['current_family' => $family->slug]);
})->name('legacy.dashboard');

// =========================================================================
// Family-Scoped Authenticated Routes
// =========================================================================

Route::prefix('{current_family}')
    ->where([
        'current_family' => '^(?!settings$|platform$|pricing$|privacy$|terms$|data-deletion$|webhooks$|invitations$|login$|logout$|register$|forgot-password$|reset-password$|email$|passkeys$|user$|oauth$|mcp$|up$)[A-Za-z0-9-]+$',
    ])
    ->middleware(['auth', 'verified', 'family.member', 'family.active'])
    ->group(function () {
        Route::get('activity', [FamilyActivityController::class, 'index'])->name('family.activity');
        Route::get('get-started', [FamilyOnboardingController::class, 'index'])->name('family.onboarding');
        Route::patch('get-started/reviews', [FamilyOnboardingController::class, 'review'])->name('family.onboarding.review');
        Route::get('goals', [FamilyGoalController::class, 'index'])->name('family.goals.index');
        Route::post('goals', [FamilyGoalController::class, 'store'])->name('family.goals.store');
        Route::put('goals/{family_goal}', [FamilyGoalController::class, 'update'])->name('family.goals.update');
        Route::patch('goals/{family_goal}/archive', [FamilyGoalController::class, 'archive'])->name('family.goals.archive');

        // Offline sync queue (manual financial entries only)
        Route::post('offline-sync', OfflineSyncController::class)->name('offline-sync.store');

        // Dashboard
        Route::get('dashboard', [DashboardController::class, 'index'])->name('dashboard');

        // Notifications
        Route::get('notifications', [NotificationController::class, 'index'])->name('notifications.index');
        Route::put('notifications/reminder-preferences', [NotificationController::class, 'updateReminderPreferences'])->name('notifications.reminder-preferences');
        Route::patch('notifications/{notification}/read', [NotificationController::class, 'markAsRead'])->name('notifications.read');
        Route::post('notifications/mark-all-read', [NotificationController::class, 'markAllAsRead'])->name('notifications.mark-all-read');

        // WhatsApp inbox (Admin / Financial Secretary only — role gate enforced in controller)
        Route::middleware('subscription:'.PlatformPlanCatalog::WhatsappMessaging)->group(function () {
            Route::get('inbox/whatsapp', [WhatsAppInboxController::class, 'index'])->name('inbox.whatsapp.index');
            Route::get('inbox/whatsapp/{phone}', [WhatsAppInboxController::class, 'show'])
                ->where('phone', '[0-9]+')
                ->name('inbox.whatsapp.show');
            Route::post('inbox/whatsapp/{phone}/reply', [WhatsAppInboxController::class, 'reply'])
                ->where('phone', '[0-9]+')
                ->middleware('throttle:30,1')
                ->name('inbox.whatsapp.reply');
        });

        // AI Assistant (gated by subscription plan and Pennant feature flag)
        Route::middleware([
            'subscription:'.PlatformPlanCatalog::AiAssistant,
            EnsureFeaturesAreActive::using(AiAssistant::class),
        ])->group(function () {
            Route::get('ai', [AiChatController::class, 'index'])->name('ai.index');
            Route::post('ai/chat', [AiChatController::class, 'stream'])->name('ai.chat')->middleware('throttle:30,1');
            Route::post('ai/transcribe', [AiChatController::class, 'transcribe'])->name('ai.transcribe')->middleware('throttle:20,1');
            Route::patch('ai/conversations/{conversation}', [AiChatController::class, 'rename'])->name('ai.conversations.rename');
            Route::delete('ai/conversations/{conversation}', [AiChatController::class, 'destroy'])->name('ai.conversations.destroy');
        });

        // Changelog
        Route::get('changelog', ChangelogController::class)->name('changelog');
        Route::post('changelog/seen', ChangelogSeenController::class)->name('changelog.seen');

        // Members (Admin only for management, all can view list)
        Route::resource('members', MemberController::class)->middleware('subscription');
        Route::post('members/{member}/restore', [MemberController::class, 'restore'])->name('members.restore')->middleware('subscription');

        // Contributions
        Route::get('contributions', [ContributionController::class, 'index'])->name('contributions.index');
        Route::get('contributions/my', [ContributionController::class, 'my'])->name('contributions.my');
        Route::get('contributions/my/statement', ReportExportController::class)->name('contributions.my-statement');
        Route::post('contributions/generate', [ContributionController::class, 'generate'])->name('contributions.generate');
        Route::get('contributions/{contribution}', [ContributionController::class, 'show'])->name('contributions.show');
        Route::post('contributions/{contribution}/email-reminder', [ContributionEmailReminderController::class, 'send'])
            ->middleware(['subscription:'.PlatformPlanCatalog::EmailReminders, 'throttle:10,1'])
            ->name('contributions.email-reminder');
        Route::post('contributions/{contribution}/whatsapp-reminder', [ContributionWhatsAppReminderController::class, 'send'])
            ->middleware(['subscription:'.PlatformPlanCatalog::WhatsappReminders, 'throttle:10,1'])
            ->name('contributions.whatsapp-reminder');
        Route::post('contributions/{contribution}/web-push-reminder', [ContributionWebPushReminderController::class, 'send'])
            ->middleware(['subscription:'.PlatformPlanCatalog::WebPushReminders, 'throttle:10,1'])
            ->name('contributions.web-push-reminder');
        Route::post('reminder-deliveries/{delivery}/retry', ContributionReminderDeliveryRetryController::class)
            ->middleware('throttle:10,1')->name('reminder-deliveries.retry');

        // Payments
        Route::get('payments', [PaymentController::class, 'index'])->name('payments.index');
        Route::get('members/{member}/payments/create', [PaymentController::class, 'create'])->name('payments.create');
        Route::post('payments', [PaymentController::class, 'store'])->name('payments.store')
            ->middleware([HandlePrecognitiveRequests::class]);
        Route::post('payments/review', [PaymentController::class, 'review'])->name('payments.review');
        Route::post('payment-batches/{payment_batch}/reverse', PaymentBatchReversalController::class)
            ->name('payment-batches.reverse');
        Route::get('payment-batches/{payment_batch}/receipt', PaymentReceiptController::class)
            ->name('payment-batches.receipt');
        Route::post('payment-receipt-deliveries/{delivery}/retry', PaymentReceiptDeliveryRetryController::class)
            ->middleware('throttle:10,1')->name('payment-receipt-deliveries.retry');

        // Member Self-Pay (Paystack)
        Route::middleware('subscription:'.PlatformPlanCatalog::OnlinePayments)->group(function () {
            Route::get('pay', [MemberPaymentController::class, 'show'])->name('pay.index');
            Route::post('pay/initiate', [MemberPaymentController::class, 'initiate'])->name('pay.initiate');
        });
        Route::get('pay/callback', [MemberPaymentController::class, 'callback'])->name('pay.callback');

        // Paystack Autopay (Growth plan + Pennant feature flag)
        Route::prefix('pay/autopay')->name('pay.autopay.')->middleware([
            'subscription:'.PlatformPlanCatalog::Autopay,
            EnsureFeaturesAreActive::using(PaystackAutopay::class),
        ])->group(function () {
            Route::get('/', [AutopayController::class, 'index'])->name('index');
            Route::post('/', [AutopayController::class, 'store'])->name('store');
            Route::post('{autopay_mandate}/pause', [AutopayController::class, 'pause'])->name('pause');
            Route::post('{autopay_mandate}/resume', [AutopayController::class, 'resume'])->name('resume');
            Route::post('{autopay_mandate}/revoke', [AutopayController::class, 'revoke'])->name('revoke');
            Route::delete('authorizations/{paystack_authorization}', [AutopayController::class, 'revokeAuthorization'])->name('authorizations.revoke');
        });

        // Payment Proofs (Family plan and above)
        Route::prefix('payment-proofs')->name('payment-proofs.')->middleware('subscription:'.PlatformPlanCatalog::PaymentProofs)->group(function () {
            Route::get('/', [PaymentProofController::class, 'index'])->name('index');
            Route::post('/', [PaymentProofController::class, 'store'])->name('store');
            Route::get('{payment_proof}/download', [PaymentProofController::class, 'download'])->name('download');
            Route::post('{payment_proof}/approve', [PaymentProofController::class, 'approve'])->name('approve');
            Route::post('{payment_proof}/reject', [PaymentProofController::class, 'reject'])->name('reject');
        });

        // Member Disputes (Family plan and above)
        Route::prefix('disputes')->name('disputes.')->middleware('subscription:'.PlatformPlanCatalog::Disputes)->group(function () {
            Route::get('/', [PaymentDisputeController::class, 'index'])->name('index');
            Route::post('/', [PaymentDisputeController::class, 'store'])->name('store');
            Route::get('{payment_dispute}', [PaymentDisputeController::class, 'show'])->name('show');
            Route::post('{payment_dispute}/messages', [PaymentDisputeController::class, 'reply'])->name('messages.store');
            Route::post('{payment_dispute}/resolve', [PaymentDisputeController::class, 'resolve'])->name('resolve');
            Route::post('{payment_dispute}/reject', [PaymentDisputeController::class, 'reject'])->name('reject');
        });

        // Subscription Management
        Route::get('subscription', [SubscriptionController::class, 'index'])->name('subscription.index');
        Route::post('subscription/subscribe', [SubscriptionController::class, 'subscribe'])->name('subscription.subscribe');
        Route::get('subscription/callback', [SubscriptionController::class, 'callback'])->name('subscription.callback');
        Route::post('subscription/cancel', [SubscriptionController::class, 'cancel'])->name('subscription.cancel');

        Route::get('expense-budgets', [ExpenseBudgetController::class, 'index'])->name('expense-budgets.index');
        Route::get('expense-budgets/details', [ExpenseBudgetController::class, 'details'])->name('expense-budgets.details');
        Route::get('expense-budgets/preview', [ExpenseBudgetController::class, 'preview'])->name('expense-budgets.preview');
        Route::post('expense-budgets', [ExpenseBudgetController::class, 'store'])->name('expense-budgets.store');
        Route::post('expense-categories', [ExpenseBudgetController::class, 'storeCategory'])->name('expense-categories.store');

        // Expenses
        Route::post('expense-documents', [ExpenseDocumentController::class, 'store'])->name('expense-documents.store');
        Route::get('expense-documents/{expense_document}/download', [ExpenseDocumentController::class, 'download'])->name('expense-documents.download');
        Route::get('expense-requests', [ExpenseRequestController::class, 'index'])->name('expense-requests.index');
        Route::post('expense-requests', [ExpenseRequestController::class, 'store'])->name('expense-requests.store');
        Route::post('expense-requests/{expense_request}/submit', [ExpenseRequestController::class, 'submitDraft'])->name('expense-requests.submit');
        Route::post('expense-requests/{expense_request}/decision', [ExpenseRequestController::class, 'decide'])->name('expense-requests.decide');
        Route::post('expense-requests/{expense_request}/pay', [ExpenseRequestController::class, 'pay'])->name('expense-requests.pay');
        Route::get('expense-templates', [ExpenseTemplateController::class, 'index'])->name('expense-templates.index');
        Route::post('expense-templates', [ExpenseTemplateController::class, 'store'])->name('expense-templates.store');
        Route::post('expense-templates/{expense_template}/pause', [ExpenseTemplateController::class, 'pause'])->name('expense-templates.pause');
        Route::post('expense-templates/{expense_template}/resume', [ExpenseTemplateController::class, 'resume'])->name('expense-templates.resume');
        Route::put('financial-governance', [FinancialGovernanceSettingsController::class, 'update'])->name('financial-governance.update');

        Route::get('expenses', [ExpenseController::class, 'index'])->name('expenses.index');
        Route::get('expenses/create', [ExpenseController::class, 'create'])->name('expenses.create');
        Route::post('expenses', [ExpenseController::class, 'store'])->name('expenses.store')
            ->middleware([HandlePrecognitiveRequests::class]);
        Route::post('expenses/{expense}/reverse', ExpenseReversalController::class)->name('expenses.reverse');

        // Fund Adjustments (Admin only for create/delete)
        Route::get('fund-adjustments', [FundAdjustmentController::class, 'index'])->name('fund-adjustments.index');
        Route::post('fund-adjustments', [FundAdjustmentController::class, 'store'])->name('fund-adjustments.store')
            ->middleware([HandlePrecognitiveRequests::class]);
        Route::post('fund-adjustments/{fund_adjustment}/reverse', FundAdjustmentReversalController::class)
            ->name('fund-adjustments.reverse');

        // Money-in and money-out reconciliation (family officers only)
        Route::prefix('reconciliation')->name('reconciliation.')->middleware([
            'can:reconcile-family-funds',
            'subscription:'.PlatformPlanCatalog::Reconciliation,
        ])->group(function () {
            Route::get('/', [ReconciliationController::class, 'index'])->name('index');
            Route::post('imports', [ReconciliationImportController::class, 'store'])->name('imports.store');
            Route::post('imports/{reconciliation_import}/commit', [ReconciliationImportController::class, 'commit'])
                ->name('imports.commit');
            Route::post('transactions/{bank_transaction}/links', [ReconciliationLinkController::class, 'store'])
                ->name('links.store');
            Route::delete('links/{reconciliation_link}', [ReconciliationLinkController::class, 'destroy'])
                ->name('links.destroy');
            Route::patch('transactions/{bank_transaction}/status', [ReconciliationTransactionStatusController::class, 'update'])
                ->name('transactions.status');
            Route::post('periods', [ReconciliationPeriodController::class, 'store'])->name('periods.store');
            Route::post('periods/{reconciliation_period}/close', [ReconciliationPeriodController::class, 'close'])
                ->name('periods.close');
            Route::post('periods/{reconciliation_period}/reopen', [ReconciliationPeriodController::class, 'reopen'])
                ->name('periods.reopen');
            Route::post('settlements', [ProviderSettlementGroupController::class, 'store'])->name('settlements.store');
        });

        // Reports (Financial Secretary and Admin only)
        Route::prefix('reports')->name('reports.')->middleware(['can:generate-reports', 'subscription:'.PlatformPlanCatalog::Reports])->group(function () {
            Route::get('/', [ReportController::class, 'index'])->name('index');
            Route::get('monthly', [ReportController::class, 'monthly'])->name('monthly');
            Route::get('annual', [ReportController::class, 'annual'])->name('annual');
            Route::get('export', ReportExportController::class)->name('export')
                ->middleware('subscription:'.PlatformPlanCatalog::Exports);
            Route::get('artifacts/{reportArtifact}', [ReportArtifactController::class, 'show'])->name('artifacts.show');
            Route::post('schedules', [ReportScheduleController::class, 'store'])->name('schedules.store');
            Route::delete('schedules/{reportSchedule}', [ReportScheduleController::class, 'destroy'])->name('schedules.destroy');
        });

        // Officer-only advisory predictions (Reports entitlement plus Pennant flag)
        Route::prefix('payment-risk')->name('payment-risk.')->middleware([
            'can:generate-reports',
            'subscription:'.PlatformPlanCatalog::Reports.',strict',
            EnsureFeaturesAreActive::using(PredictiveAnalytics::class),
        ])->group(function () {
            Route::get('/', [PaymentRiskController::class, 'index'])->name('index');
            Route::post('refresh', [PaymentRiskController::class, 'refresh'])->name('refresh');
        });

        // Households
        Route::prefix('households')->name('households.')->group(function () {
            Route::get('/', [HouseholdController::class, 'index'])->name('index');
            Route::post('/', [HouseholdController::class, 'store'])->name('store');
            Route::put('{household}', [HouseholdController::class, 'update'])->name('update');
            Route::put('{household}/members', [HouseholdController::class, 'syncMembers'])->name('members.sync');
            Route::post('{household}/archive', [HouseholdController::class, 'archive'])->name('archive');
        });

        // Organization Branches (Organization plan)
        Route::prefix('branches')->name('branches.')->middleware('subscription:'.PlatformPlanCatalog::Branches)->group(function () {
            Route::get('/', [BranchController::class, 'index'])->name('index');
            Route::post('enable', [BranchController::class, 'enable'])->name('enable');
            Route::post('/', [BranchController::class, 'store'])->name('store');
            Route::put('{branch}', [BranchController::class, 'update'])->name('update');
            Route::post('{branch}/archive', [BranchController::class, 'archive'])->name('archive');
            Route::post('{branch}/members', [BranchController::class, 'syncMembers'])->name('members.sync');
        });

        // Custom Roles & Permissions (Organization plan)
        Route::prefix('roles')->name('roles.')->middleware('subscription:'.PlatformPlanCatalog::CustomRoles)->group(function () {
            Route::get('/', [FamilyRoleController::class, 'index'])->name('index');
            Route::post('/', [FamilyRoleController::class, 'store'])->name('store');
            Route::put('{family_role}', [FamilyRoleController::class, 'update'])->name('update');
            Route::delete('{family_role}', [FamilyRoleController::class, 'destroy'])->name('destroy');
            Route::put('members/{membership}/role', [FamilyRoleController::class, 'assignMember'])->name('members.assign');
        });

        // Campaigns & Special Contributions (Growth and above)
        Route::prefix('campaigns')->name('campaigns.')->middleware('subscription:'.PlatformPlanCatalog::Campaigns)->group(function () {
            Route::get('/', [CampaignController::class, 'index'])->name('index');
            Route::post('/', [CampaignController::class, 'store'])->name('store');
            Route::get('{campaign}', [CampaignController::class, 'show'])->name('show');
            Route::put('{campaign}', [CampaignController::class, 'update'])->name('update');
            Route::post('{campaign}/activate', [CampaignController::class, 'activate'])->name('activate');
            Route::post('{campaign}/close', [CampaignController::class, 'close'])->name('close');
            Route::post('{campaign}/cancel', [CampaignController::class, 'cancel'])->name('cancel');
            Route::post('obligations/{campaign_obligation}/payments', [CampaignPaymentController::class, 'store'])->name('obligations.payments.store');
            Route::post('obligations/{campaign_obligation}/waivers', [CampaignObligationWaiverController::class, 'store'])->name('obligations.waivers.store');
        });

        // Family Settings (Admin only)
        Route::prefix('family')->name('family.')->group(function () {
            Route::get('settings', [FamilySettingsController::class, 'edit'])->name('settings');
            Route::put('settings', [FamilySettingsController::class, 'update'])->name('settings.update');
            Route::put('reminder-settings', [FamilySettingsController::class, 'updateReminderSettings'])->name('reminder-settings.update');
            Route::post('categories', [FamilySettingsController::class, 'storeCategory'])->name('categories.store');
            Route::put('categories/{category}', [FamilySettingsController::class, 'updateCategory'])->name('categories.update');
            Route::delete('categories/{category}', [FamilySettingsController::class, 'destroyCategory'])->name('categories.destroy');
            Route::get('banks', [FamilySettingsController::class, 'banks'])->name('banks');
            Route::get('archive', [FamilyArchiveController::class, 'show'])->name('archive.show');
            Route::post('archive', [FamilyArchiveController::class, 'store'])->name('archive.store');
            Route::post('archive/restore', [FamilyArchiveController::class, 'restore'])->name('archive.restore');
            Route::get('archive/export', [FamilyArchiveController::class, 'export'])->name('archive.export');

            Route::get('invitations', [InvitationController::class, 'index'])->name('invitations');
            Route::post('invitations', [InvitationController::class, 'store'])->name('invitations.store')->middleware('subscription');
            Route::delete('invitations/{invitation}', [InvitationController::class, 'destroy'])->name('invitations.destroy');
        });
    });
