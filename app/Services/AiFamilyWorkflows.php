<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\Role;
use App\Models\Family;
use App\Models\User;
use App\Support\PlatformPlanCatalog;
use Illuminate\Auth\Access\AuthorizationException;
use Illuminate\Foundation\Http\Middleware\ConvertEmptyStringsToNull;
use Illuminate\Foundation\Http\Middleware\TrimStrings;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Pipeline\Pipeline;
use Illuminate\Routing\Middleware\SubstituteBindings;
use Illuminate\Routing\Router;
use Illuminate\Support\Arr;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Crypt;
use Illuminate\Support\Facades\Facade;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use Symfony\Component\HttpFoundation\Response;

class AiFamilyWorkflows
{
    /** @var array<string, array{string, list<string>, list<string>, string}> */
    private const array Reads = [
        'activity' => ['family.activity', ['period', 'start_date', 'end_date', 'type', 'search', 'page'], ['overview', 'rangeSummary', 'entries', 'filters'], 'member'],
        'onboarding' => ['family.onboarding', [], ['guide'], 'admin'],
        'members' => ['members.index', [], ['members', 'archivedMembers'], 'member'],
        'member' => ['members.show', ['member'], ['member', 'contributions', 'payments'], 'member'],
        'contributions' => ['contributions.index', ['date_from', 'date_to', 'status', 'member_id', 'category', 'min_outstanding', 'search', 'page'], ['contributions', 'filters'], 'officer'],
        'my_contributions' => ['contributions.my', ['receipts_page'], ['contributions', 'next_contribution', 'latest_payment', 'receipts', 'personal_stats'], 'member'],
        'contribution' => ['contributions.show', ['contribution'], ['contribution', 'reminder_deliveries'], 'member'],
        'expenses' => ['expenses.index', ['page', 'entry'], ['expenses'], 'member'],
        'fund_adjustments' => ['fund-adjustments.index', ['page'], ['adjustments'], 'member'],
        'invitations' => ['family.invitations', [], ['invitations', 'categories', 'roles'], 'officer'],
        'categories' => ['family.settings', [], ['categories', 'reminderSettings'], 'admin'],
        'goals' => ['family.goals.index', ['archived', 'page'], ['goals'], 'member'],
        'payments' => ['payments.index', ['receipt'], ['members', 'receipts'], 'officer'],
        'budgets' => ['expense-budgets.index', ['month'], ['month', 'rows'], 'officer'],
        'expense_requests' => ['expense-requests.index', ['page'], ['requests', 'categories'], 'officer'],
        'expense_templates' => ['expense-templates.index', ['page'], ['templates', 'categories'], 'admin'],
        'monthly_report' => ['reports.monthly', ['year', 'month', 'page'], ['year', 'month', 'summary', 'by_category', 'members'], 'officer'],
        'annual_report' => ['reports.annual', ['year'], ['year', 'monthly_breakdown', 'total'], 'officer'],
        'report_schedules' => ['reports.index', [], ['schedules', 'report_types', 'formats', 'frequencies'], 'officer'],
        'reconciliation' => ['reconciliation.index', ['status', 'direction', 'search', 'page'], ['transactions', 'periods', 'summary', 'imports', 'settlements'], 'officer'],
        'whatsapp_inbox' => ['inbox.whatsapp.index', [], ['threads'], 'officer'],
        'whatsapp_thread' => ['inbox.whatsapp.show', ['phone'], ['phone', 'messages', 'canReply'], 'officer'],
        'subscription' => ['subscription.index', [], ['trial', 'current_plan', 'subscription_status'], 'member'],
    ];

    /** @var array<string, array{string, list<string>, string, string}> */
    private const array Changes = [
        'review_onboarding_step' => ['family.onboarding.review', ['step'], 'admin', 'family.onboarding'],
        'cancel_invitation' => ['family.invitations.destroy', ['invitation'], 'officer', 'family.invitations'],
        'update_member' => ['members.update', ['member', 'display_name', 'role', 'family_category_id', 'effective_immediately'], 'admin', 'members.index'],
        'archive_member' => ['members.destroy', ['member', 'reason'], 'admin', 'members.index'],
        'restore_member' => ['members.restore', ['member'], 'admin', 'members.index'],
        'update_family_details' => ['family.settings.update', ['name', 'currency', 'due_day'], 'admin', 'family.settings'],
        'create_category' => ['family.categories.store', ['name', 'monthly_amount'], 'admin', 'family.settings'],
        'update_category' => ['family.categories.update', ['category', 'name', 'monthly_amount'], 'admin', 'family.settings'],
        'delete_category' => ['family.categories.destroy', ['category'], 'admin', 'family.settings'],
        'create_goal' => ['family.goals.store', ['name', 'measure', 'target_amount', 'starts_on', 'deadline'], 'admin', 'family.goals.index'],
        'update_goal' => ['family.goals.update', ['family_goal', 'name', 'measure', 'target_amount', 'starts_on', 'deadline'], 'admin', 'family.goals.index'],
        'change_goal_visibility' => ['family.goals.archive', ['family_goal', 'archived'], 'admin', 'family.goals.index'],
        'update_reminder_preferences' => ['notifications.reminder-preferences', ['channels'], 'member', 'notifications.index'],
        'update_reminder_schedule' => ['family.reminder-settings.update', ['reminder_day', 'follow_up_day', 'time', 'channels'], 'admin', 'family.settings'],
        'send_email_reminder' => ['contributions.email-reminder', ['contribution'], 'officer', 'contributions.index'],
        'send_whatsapp_reminder' => ['contributions.whatsapp-reminder', ['contribution'], 'officer', 'contributions.index'],
        'send_push_reminder' => ['contributions.web-push-reminder', ['contribution'], 'officer', 'contributions.index'],
        'retry_reminder' => ['reminder-deliveries.retry', ['delivery'], 'officer', 'contributions.index'],
        'retry_receipt' => ['payment-receipt-deliveries.retry', ['delivery'], 'officer', 'payments.index'],
        'create_report_schedule' => ['reports.schedules.store', ['name', 'report_type', 'format', 'filters', 'channels', 'recipients', 'frequency', 'timezone', 'next_run_at'], 'officer', 'reports.index'],
        'delete_report_schedule' => ['reports.schedules.destroy', ['reportSchedule'], 'officer', 'reports.index'],
        'reply_to_whatsapp' => ['inbox.whatsapp.reply', ['phone', 'body'], 'officer', 'inbox.whatsapp.index'],
    ];

    /** @var array<string, array{string, list<string>, string, string}> */
    private const array Reviews = [
        'reverse_payment' => ['payment-batches.reverse', ['payment_batch', 'reason'], 'officer', 'payments.index'],
        'reverse_expense' => ['expenses.reverse', ['expense', 'reason'], 'admin', 'expenses.index'],
        'reverse_adjustment' => ['fund-adjustments.reverse', ['fund_adjustment', 'reason'], 'officer', 'fund-adjustments.index'],
        'set_expense_budget' => ['expense-budgets.store', ['month', 'expense_category_id', 'amount'], 'admin', 'expense-budgets.index'],
        'create_expense_category' => ['expense-categories.store', ['name'], 'admin', 'expense-budgets.index'],
        'create_expense_request' => ['expense-requests.store', ['amount', 'description', 'expense_category_id', 'spent_at', 'document_ids'], 'officer', 'expense-requests.index'],
        'submit_expense_request' => ['expense-requests.submit', ['expense_request'], 'officer', 'expense-requests.index'],
        'decide_expense_request' => ['expense-requests.decide', ['expense_request', 'decision', 'reason'], 'officer', 'expense-requests.index'],
        'pay_expense_request' => ['expense-requests.pay', ['expense_request'], 'officer', 'expense-requests.index'],
        'create_recurring_expense' => ['expense-templates.store', ['description', 'amount', 'expense_category_id', 'day_of_month'], 'admin', 'expense-templates.index'],
        'pause_recurring_expense' => ['expense-templates.pause', ['expense_template'], 'admin', 'expense-templates.index'],
        'resume_recurring_expense' => ['expense-templates.resume', ['expense_template'], 'admin', 'expense-templates.index'],
        'update_financial_governance' => ['financial-governance.update', ['member_financial_visibility', 'enabled', 'threshold', 'approvers'], 'admin', 'family.settings'],
        'commit_bank_import' => ['reconciliation.imports.commit', ['reconciliation_import', 'mapping'], 'officer', 'reconciliation.index'],
        'link_bank_transaction' => ['reconciliation.links.store', ['bank_transaction', 'target_type', 'target_id', 'amount', 'notes'], 'officer', 'reconciliation.index'],
        'unlink_bank_transaction' => ['reconciliation.links.destroy', ['reconciliation_link'], 'officer', 'reconciliation.index'],
        'update_bank_transaction_status' => ['reconciliation.transactions.status', ['bank_transaction', 'status', 'reason'], 'officer', 'reconciliation.index'],
        'create_reconciliation_period' => ['reconciliation.periods.store', ['starts_at', 'ends_at'], 'officer', 'reconciliation.index'],
        'close_reconciliation_period' => ['reconciliation.periods.close', ['reconciliation_period'], 'officer', 'reconciliation.index'],
        'reopen_reconciliation_period' => ['reconciliation.periods.reopen', ['reconciliation_period', 'reason'], 'officer', 'reconciliation.index'],
        'group_provider_settlements' => ['reconciliation.settlements.store', ['reference', 'settled_at', 'paystack_transaction_ids', 'bank_transaction_id', 'notes'], 'officer', 'reconciliation.index'],
    ];

    /** @var array<string, string> */
    private const array Guides = [
        'billing' => 'subscription.index',
        'archive_workspace' => 'family.archive.show',
        'managed_member' => 'members.create',
        'online_payment' => 'pay.index',
        'import_bank_statement' => 'reconciliation.index',
        'upload_expense_document' => 'expenses.create',
        'bank_details' => 'family.settings',
        'family_report_export' => 'reports.index',
        'account_security' => 'security.edit',
    ];

    public function __construct(private Router $router, private FamilyEntitlements $entitlements) {}

    /** @param 'read'|'change'|'review' $mode
     * @return array<string, list<string>>
     */
    public function available(User $actor, Family $family, string $mode): array
    {
        $definitions = match ($mode) {
            'read' => self::Reads,
            'change' => self::Changes,
            'review' => self::Reviews,
        };
        $membership = $actor->membershipForFamily($family);
        if ($membership === null || $family->isArchived() || $family->isSuspended()) {
            return [];
        }

        $access = $this->entitlements->forFamily($family);
        $result = [];
        foreach ($definitions as $operation => [$route, $fields, $third, $fourth]) {
            $role = $mode === 'read' ? $fourth : $third;
            if (is_string($role) && $this->allowsRole($membership->role, $role) && $this->allowsFeature($route, $access)) {
                $normalizedFields = [];
                foreach ($fields as $field) {
                    $normalizedFields[] = $field;
                }
                $result[$operation] = $normalizedFields;
            }
        }

        return $result;
    }

    /** @return array<string, mixed> */
    public function read(User $actor, Family $family, string $operation, string $json): array
    {
        if (isset(self::Guides[$operation])) {
            $route = self::Guides[$operation];
            $permissions = match ($operation) {
                'archive_workspace', 'bank_details' => 'admin',
                'managed_member', 'import_bank_statement', 'family_report_export', 'upload_expense_document' => 'officer',
                default => 'member',
            };
            abort_unless($this->permitted($actor, $family, $route, $permissions), 403);

            return ['source_url' => route($route, $operation === 'account_security' ? [] : ['current_family' => $family->slug]), 'message' => 'Continue on this FamilyFunds screen.'];
        }

        [$route, $fields, $props, $role] = self::Reads[$operation] ?? throw $this->invalidOperation();
        abort_unless($this->permitted($actor, $family, $route, $role), 403);
        [$url, , $input] = $this->requestData($family, $route, $fields, $json);
        $response = $this->runRoute($actor, $route, Request::create($url, 'GET', $input, server: ['HTTP_X_INERTIA' => 'true']));
        abort_unless($response instanceof JsonResponse && $response->isSuccessful(), 403);
        $page = $response->getData(true);
        $data = is_array($page) ? ($page['props'] ?? []) : [];
        $selected = array_intersect_key(is_array($data) ? $data : [], array_flip($props));
        foreach ($selected as $key => $value) {
            if (! is_array($value)) {
                continue;
            }
            if (isset($value['data']) && is_array($value['data'])) {
                $selected[$key] = Arr::only($value, ['data', 'total', 'current_page', 'last_page']);
            } elseif (array_is_list($value)) {
                $offset = $operation === 'whatsapp_thread' && $key === 'messages' ? -20 : 0;
                $selected[$key] = array_slice($value, $offset, 20);
            }
        }
        $sourceUrl = $input === [] ? $url : $url.'?'.http_build_query($input);

        return ['data' => $selected, 'source_url' => $sourceUrl, 'currency' => $family->currency, 'as_of' => now()->toIso8601String()];
    }

    /** @return array{string, string, array<string,mixed>, string} */
    public function changeData(User $actor, Family $family, string $operation, string $json): array
    {
        [$route, $fields, $role, $destination] = self::Changes[$operation] ?? throw $this->invalidOperation();
        abort_unless($this->permitted($actor, $family, $route, $role), 403);
        [$url, $method, $input] = $this->requestData($family, $route, $fields, $json);

        return [$url, $method, $input, route($destination, ['current_family' => $family->slug])];
    }

    /** @return array<string, string> */
    public function apply(User $actor, Family $family, string $operation, string $json): array
    {
        [$url, $method, $input, $destination] = $this->changeData($actor, $family, $operation, $json);
        if ($operation === 'update_family_details') {
            $input += $family->only(['bank_name', 'account_name', 'account_number', 'bank_code']);
        }
        if ($operation === 'create_goal') {
            $input['idempotency_key'] = (string) Str::uuid();
        }

        $session = request()->session();
        $state = $session->all();
        try {
            $session->forget(['success', 'error', 'warning']);
            $response = $this->runRoute($actor, self::Changes[$operation][0], Request::create($url, $method, $input));
            $error = $session->get('error');
            $success = $session->get('success');
            $warning = $session->get('warning');
        } finally {
            $session->replace($state);
        }

        if (is_string($error) || $response->isClientError() || $response->isServerError()) {
            return ['error' => is_string($error) ? $error : 'The action could not be completed.'];
        }
        if (! is_string($success)) {
            return ['error' => is_string($warning) ? $warning : 'Check the FamilyFunds screen for the result.', 'source_url' => $destination];
        }

        return ['status' => 'success', 'message' => $success, 'source_url' => $destination]
            + (is_string($warning) ? ['warning' => $warning] : []);
    }

    /** @return array<string, string> */
    public function prepareReview(User $actor, Family $family, string $operation, string $json): array
    {
        [$route, $fields, $role, $destination] = self::Reviews[$operation] ?? throw $this->invalidOperation();
        abort_unless($this->permitted($actor, $family, $route, $role), 403);
        $this->requestData($family, $route, $fields, $json);
        $key = (string) Str::uuid();
        $expiry = now()->addMinutes(10);
        Cache::put('ai-workflow-review:'.$key, Crypt::encryptString(json_encode([
            'user' => $actor->id, 'family' => $family->id, 'operation' => $operation, 'input' => $json,
        ], JSON_THROW_ON_ERROR)), $expiry);

        return [
            'status' => 'confirmation_required',
            'message' => 'Review this proposal in FamilyFunds before submitting.',
            'review_url' => route($destination, ['current_family' => $family->slug, 'ai_review' => $key]),
            'expires_at' => $expiry->toIso8601String(),
        ];
    }

    /** @return array{title: string, url: string, method: string, input: array<string, mixed>, targets: array<string, mixed>}|array{problem: string}|null */
    public function review(User $actor, Family $family, Request $request): ?array
    {
        $key = $request->query('ai_review');
        if ($key === null) {
            return null;
        }

        if (! is_string($key) || ! Str::isUuid($key)) {
            return ['problem' => 'This proposal is unavailable.'];
        }
        $token = Cache::get('ai-workflow-review:'.$key);
        if (! is_string($token)) {
            return ['problem' => 'This proposal expired. Ask the assistant for a new one.'];
        }
        $draft = json_decode(Crypt::decryptString($token), true, flags: JSON_THROW_ON_ERROR);
        if (! is_array($draft) || ($draft['user'] ?? null) !== $actor->id || ($draft['family'] ?? null) !== $family->id
            || ! is_string($draft['operation'] ?? null) || ! is_string($draft['input'] ?? null)) {
            return null;
        }
        $operation = $draft['operation'];
        [$route, $fields, $role, $destination] = self::Reviews[$operation] ?? throw $this->invalidOperation();
        if (! $request->routeIs($destination) || ! $this->permitted($actor, $family, $route, $role)) {
            return null;
        }
        [$url, $method, $input, $targets] = $this->requestData($family, $route, $fields, $draft['input']);
        if (in_array($operation, ['create_expense_request', 'create_recurring_expense'], true)) {
            $input['idempotency_key'] = $key;
        }

        return [
            'title' => str($operation)->headline()->toString(),
            'url' => $url,
            'method' => strtolower($method),
            'input' => $input,
            'targets' => $targets,
        ];
    }

    private function permitted(User $actor, Family $family, string $route, string $role): bool
    {
        $membership = $actor->membershipForFamily($family);

        return $membership !== null && ! $family->isArchived() && ! $family->isSuspended()
            && $this->allowsRole($membership->role, $role)
            && $this->allowsFeature($route, $this->entitlements->forFamily($family));
    }

    private function allowsRole(Role $role, string $permission): bool
    {
        return $permission === 'member'
            || ($permission === 'officer' && $role->canRecordPayments())
            || ($permission === 'admin' && $role === Role::Admin);
    }

    /** @param array{features: list<string>, configured: bool, inactive: bool} $access */
    private function allowsFeature(string $route, array $access): bool
    {
        $feature = match (true) {
            str_starts_with($route, 'reconciliation.') => PlatformPlanCatalog::Reconciliation,
            $route === 'reports.export' => PlatformPlanCatalog::Exports,
            str_starts_with($route, 'reports.') => PlatformPlanCatalog::Reports,
            str_starts_with($route, 'inbox.whatsapp.') => PlatformPlanCatalog::WhatsappMessaging,
            $route === 'contributions.email-reminder' => PlatformPlanCatalog::EmailReminders,
            $route === 'contributions.whatsapp-reminder' => PlatformPlanCatalog::WhatsappReminders,
            $route === 'contributions.web-push-reminder' => PlatformPlanCatalog::WebPushReminders,
            str_starts_with($route, 'pay.') => PlatformPlanCatalog::OnlinePayments,
            default => null,
        };

        return $feature === null || ! $access['configured'] || (! $access['inactive'] && in_array($feature, $access['features'], true));
    }

    /** @param list<string> $fields
     * @return array{string, string, array<string, mixed>, array<string, int|string>}
     */
    private function requestData(Family $family, string $name, array $fields, string $json): array
    {
        $data = json_decode($json, true);
        if (strlen($json) > 5000 || ! is_array($data)) {
            throw ValidationException::withMessages(['input' => 'Use only the fields listed for this action.']);
        }

        $input = [];
        foreach ($data as $field => $value) {
            if (! is_string($field) || ! in_array($field, $fields, true)) {
                throw ValidationException::withMessages(['input' => 'Use only the fields listed for this action.']);
            }
            $input[$field] = $value;
        }

        $route = $this->router->getRoutes()->getByName($name);
        abort_unless($route !== null, 404);
        $targets = [];
        foreach ($route->parameterNames() as $field) {
            if (! is_string($field) || $field === 'current_family') {
                continue;
            }
            $identifier = $input[$field] ?? null;
            if ((! is_string($identifier) && ! is_int($identifier)) || ! preg_match('/^[0-9]{1,20}$/D', (string) $identifier)) {
                throw ValidationException::withMessages([$field => "Provide the exact {$field} identifier."]);
            }
            $targets[$field] = $identifier;
            unset($input[$field]);
        }

        $method = $route->methods()[0] ?? null;
        abort_unless(is_string($method), 404);

        return [route($name, ['current_family' => $family->slug, ...$targets]), $method, $input, $targets];
    }

    private function runRoute(User $actor, string $expectedRoute, Request $request): Response
    {
        $parent = request();
        abort_unless($parent->user() instanceof User && $parent->user()->is($actor), 403);
        $request->setLaravelSession($parent->session());
        $request->setUserResolver($parent->getUserResolver());
        $route = clone $this->router->getRoutes()->match($request);
        abort_unless($route->getName() === $expectedRoute, 404);
        $route->setContainer(app());
        $request->setRouteResolver(fn () => $route);
        $middleware = $this->router->resolveMiddleware([
            TrimStrings::class,
            ConvertEmptyStringsToNull::class,
            SubstituteBindings::class,
            ...array_filter($route->gatherMiddleware(), fn (mixed $middleware): bool => $middleware !== 'web'),
        ], $route->excludedMiddleware());

        try {
            app()->instance('request', $request);
            Facade::clearResolvedInstance('request');

            $response = (new Pipeline(app()))->send($request)->through($middleware)
                ->then(fn (Request $request): Response => $this->router->prepareResponse($request, $route->run()));
            abort_unless($response instanceof Response, 500);

            return $response;
        } catch (AuthorizationException $exception) {
            abort(403, $exception->getMessage());
        } finally {
            app()->instance('request', $parent);
            Facade::clearResolvedInstance('request');
        }
    }

    private function invalidOperation(): ValidationException
    {
        return ValidationException::withMessages(['operation' => 'Choose an available FamilyFunds action.']);
    }
}
