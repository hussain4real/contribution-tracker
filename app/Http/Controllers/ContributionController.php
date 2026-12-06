<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Channels\WhatsAppChannel;
use App\Enums\AiActionKind;
use App\Enums\PaymentStatus;
use App\Http\Requests\ContributionRegisterRequest;
use App\Models\Contribution;
use App\Models\ContributionReminderDelivery;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\Payment;
use App\Models\PaymentBatch;
use App\Models\User;
use App\Notifications\ContributionReminderNotification;
use App\Services\AiActionDrafts;
use App\Services\BranchScope;
use App\Services\FamilyContributionReviewService;
use App\Services\FamilyEntitlements;
use App\Services\FamilyFinancialVisibility;
use App\Services\PaystackService;
use App\Support\PlatformPlanCatalog;
use Carbon\Carbon;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Artisan;
use Inertia\Inertia;
use Inertia\Response;
use NotificationChannels\WebPush\WebPushChannel;
use UnexpectedValueException;

class ContributionController extends Controller
{
    /**
     * Display a listing of all contributions (for admins).
     */
    public function index(
        ContributionRegisterRequest $request,
        FamilyContributionReviewService $reviewService,
        BranchScope $branchScope,
    ): Response {
        $user = $this->user($request);
        $family = $user->currentFamily ?? $user->family;

        abort_unless($family instanceof Family, 403);

        $filters = $request->filters();
        $requestedBranchId = is_numeric($filters['branch_id'] ?? null) ? (int) $filters['branch_id'] : null;
        $branchIds = $branchScope->resolveForRequest($user, $family, $requestedBranchId);

        if ($branchIds !== null) {
            $filters['branch_ids'] = $branchIds;
        }

        $draft = app(AiActionDrafts::class)->read($request, $user, $family, AiActionKind::Contributions);

        return Inertia::render('Contributions/Index', [
            'aiDraft' => $draft['values'] ?? null,
            'contributions' => $reviewService->register($family, $filters),
            'filters' => $filters,
            'summary' => Inertia::defer(fn (): array => $reviewService->registerSummary($family, $filters)),
            'members' => $family->memberships()
                ->active()
                ->when($branchIds !== null, fn ($query) => $query->whereIntegerInRaw('primary_branch_id', $branchIds ?? []))
                ->with('user:id,name')->get()
                ->map(fn (FamilyMembership $membership): array => [
                    'id' => $membership->user_id,
                    'name' => $membership->displayName(),
                ])->sortBy('name')->values(),
            'categories' => $family->categories()->orderBy('name')->get(['slug', 'name']),
            'statuses' => collect(PaymentStatus::cases())->map(fn (PaymentStatus $status): array => [
                'value' => $status->value,
                'label' => $status->label(),
            ]),
        ]);
    }

    /**
     * Display the authenticated user's own contributions (FR-015).
     * Shows personal contribution history with family aggregate stats when allowed.
     * Does NOT show other members' individual details (FR-016).
     */
    public function my(PaystackService $paystack): Response
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;

        abort_unless($family instanceof Family, 403);

        $contributionModels = Contribution::query()
            ->where('user_id', $user->id)
            ->where('family_id', $family->id)
            ->with(['payments.recorder'])
            ->orderByDesc('year')
            ->orderByDesc('month')
            ->get();

        $contributions = $contributionModels
            ->map(fn (Contribution $contribution) => [
                'id' => $contribution->id,
                'year' => $contribution->year,
                'month' => $contribution->month,
                'expected_amount' => $contribution->expected_amount,
                'total_paid' => $contribution->total_paid,
                'balance' => $contribution->balance,
                'status' => $contribution->status->value,
                'period_label' => $contribution->period_label,
                'due_date' => $contribution->due_date->toDateString(),
                'payments' => $contribution->payments->map(fn (Payment $payment): array => $this->paymentPayload($payment)),
            ]);

        $payments = $contributionModels->flatMap(fn (Contribution $contribution): array => $contribution->payments->all());
        $latestPayment = $payments->sortBy([['paid_at', 'desc'], ['id', 'desc']])->first();

        $personalTotalExpected = (int) $contributionModels->sum(fn (Contribution $contribution): int => $contribution->expected_amount);
        $personalTotalPaid = (int) $contributionModels->sum(fn (Contribution $contribution): int => $contribution->total_paid);
        $personalTotalOutstanding = (int) $contributionModels->sum(fn (Contribution $contribution): int => $contribution->balance);
        $personalPaymentRate = $personalTotalExpected > 0
            ? round(($personalTotalPaid / $personalTotalExpected) * 100, 1)
            : 0;

        $membership = $user->membershipForFamily($family);
        abort_unless($membership instanceof FamilyMembership, 403);
        $nextContribution = $contributionModels->filter(fn (Contribution $contribution): bool => $contribution->balance > 0)
            ->sortBy([['year', 'asc'], ['month', 'asc']])->first();
        $receipts = PaymentBatch::query()
            ->where('family_id', $family->id)
            ->where('family_membership_id', $membership->id)
            ->with(['allocations.contribution', 'reversal'])
            ->orderByDesc('paid_at')->orderByDesc('id')
            ->paginate(20, ['*'], 'receipts_page')
            ->through(fn (PaymentBatch $batch): array => [
                'id' => $batch->id,
                'receipt_number' => $batch->receipt_number,
                'amount' => $batch->total_amount,
                'paid_at' => $batch->paid_at->toDateString(),
                'is_reversed' => $batch->isReversed(),
                'periods' => $batch->allocations->map(fn (Payment $payment): ?string => $payment->contribution?->period_label)
                    ->filter()->unique()->values()->all(),
            ]);
        $onlinePaymentsAvailable = app(FamilyEntitlements::class)->allows($family, PlatformPlanCatalog::OnlinePayments)
            && $family->hasBankDetails() && $paystack->isConfigured();

        $nextContributionDetails = null;
        if ($nextContribution !== null) {
            $maximumAdvanceDate = now()->startOfMonth()->addMonths(6);
            $nextContributionDetails = [
                'period_label' => $nextContribution->period_label,
                'due_date' => $nextContribution->due_date->toDateString(),
                'balance' => $nextContribution->balance,
                'can_pay_online' => ($nextContribution->year * 12) + $nextContribution->month <= ($maximumAdvanceDate->year * 12) + $maximumAdvanceDate->month,
            ];
        }

        $props = [
            'member_id' => $user->id,
            'next_contribution' => $nextContributionDetails,
            'latest_payment' => $latestPayment === null ? null : [
                'paid_at' => $latestPayment->paid_at->toDateString(),
                'amount' => $latestPayment->payment_batch_id === null
                    ? $latestPayment->amount
                    : $payments->where('payment_batch_id', $latestPayment->payment_batch_id)->sum(fn (Payment $payment): int => $payment->amount),
            ],
            'receipts' => $receipts,
            'online_payments_available' => $onlinePaymentsAvailable,
            'statement_period' => [
                'date_from' => now()->startOfYear()->toDateString(),
                'date_to' => now()->endOfYear()->toDateString(),
            ],
            'contributions' => $contributions,
            'personal_stats' => [
                'total_expected' => $personalTotalExpected,
                'total_paid' => $personalTotalPaid,
                'total_outstanding' => $personalTotalOutstanding,
                'payment_rate' => $personalPaymentRate,
                'contribution_count' => $contributions->count(),
            ],
        ];
        if (app(FamilyFinancialVisibility::class)->totals($user, $family)) {
            $props['family_aggregate'] = $this->familyContributionAggregate($family);
        }

        return Inertia::render('Contributions/My', $props);
    }

    /** @return array{total_expected: int, total_collected: int, total_outstanding: int, collection_rate: float|int, period_label: string} */
    private function familyContributionAggregate(Family $family): array
    {
        $period = now();
        $contributions = Contribution::query()
            ->where('family_id', $family->id)
            ->where('year', $period->year)
            ->where('month', $period->month)
            ->withSum('payments as paid_amount', 'amount')
            ->withCasts(['paid_amount' => 'integer'])
            ->get();

        $totalExpected = (int) $contributions->sum(fn (Contribution $contribution): int => $contribution->expected_amount);
        $totalCollected = (int) $contributions->sum(fn (Contribution $contribution): int => $contribution->paid_amount ?? 0);

        return [
            'total_expected' => $totalExpected,
            'total_collected' => $totalCollected,
            'total_outstanding' => $totalExpected - $totalCollected,
            'collection_rate' => $totalExpected > 0 ? round(($totalCollected / $totalExpected) * 100, 1) : 0,
            'period_label' => $period->format('F Y'),
        ];
    }

    /**
     * Display the specified contribution with payment details.
     */
    public function show(Request $request, Contribution $contribution, BranchScope $branchScope): Response
    {
        $this->authorize('view', $contribution);

        $actor = $this->user($request);
        $contributionFamily = $contribution->family;

        if ($contributionFamily instanceof Family && $actor->id !== $contribution->user_id) {
            $branchScope->ensureBranchAccessible($actor, $contributionFamily, $contribution->branch_id);
        }

        $contribution->load(['user.familyMemberships.familyCategory:id,name,monthly_amount', 'payments.recorder']);
        $contributionUser = $contribution->user;
        $membership = $contributionUser?->membershipForFamilyId($contribution->family_id);
        $canRecord = $this->user($request)->canRecordPayments();
        $family = $contribution->family;
        $entitlements = app(FamilyEntitlements::class);
        $canSendEmailReminder = $canRecord
            && $family instanceof Family
            && $entitlements->allows($family, PlatformPlanCatalog::EmailReminders);
        $canSendWhatsAppReminder = $canRecord
            && $family instanceof Family
            && $entitlements->allows($family, PlatformPlanCatalog::WhatsappReminders);
        $canSendWebPushReminder = $canRecord
            && $family instanceof Family
            && $entitlements->allows($family, PlatformPlanCatalog::WebPushReminders);

        $reminderDeliveries = collect();
        if ($canRecord) {
            $deliveries = ContributionReminderDelivery::query()->where('contribution_id', $contribution->id)
                ->with('whatsappMessage')->latest('id')->limit(30)->get();
            $retryChannels = [];
            if ($deliveries->isNotEmpty() && $contributionUser instanceof User && $family instanceof Family && ! $family->isArchived()) {
                try {
                    $retryChannels = array_map(fn (string $channel): string => match ($channel) {
                        WhatsAppChannel::class => 'whatsapp',
                        WebPushChannel::class => 'webpush',
                        default => $channel,
                    }, (new ContributionReminderNotification($contribution))->via($contributionUser));
                } catch (UnexpectedValueException $exception) {
                    report($exception);
                }
            }
            $reminderDeliveries = $deliveries->map(fn (ContributionReminderDelivery $delivery): array => [
                'id' => $delivery->id, 'type' => $delivery->reminder_type, 'channel' => $delivery->channel,
                'status' => $delivery->displayStatus(), 'created_at' => $delivery->created_at?->toIso8601String(),
                'failure_reason' => $delivery->failureReason(),
                'can_retry' => $contribution->balance > 0 && in_array($delivery->channel, ['mail', 'whatsapp', 'webpush'], true)
                    && in_array($delivery->reminder_type, ['reminder', 'follow_up'], true)
                    && in_array($delivery->channel, $retryChannels, true)
                    && in_array($delivery->displayStatus(), ['failed', 'unconfirmed'], true),
            ]);
        }

        return Inertia::render('Contributions/Show', [
            'contribution' => [
                'id' => $contribution->id,
                'year' => $contribution->year,
                'month' => $contribution->month,
                'expected_amount' => $contribution->expected_amount,
                'total_paid' => $contribution->total_paid,
                'balance' => $contribution->balance,
                'status' => $contribution->status->value,
                'period_label' => $contribution->period_label,
                'due_date' => $contribution->due_date->toDateString(),
                'payments' => $contribution->payments->map(fn (Payment $payment): array => $this->paymentPayload($payment)),
                'user' => [
                    'id' => $contributionUser?->id,
                    'name' => $contributionUser?->name,
                    'email' => $contributionUser?->email,
                    'category' => $membership?->categoryLabel(),
                    'whatsapp_verified' => $contributionUser?->whatsapp_verified_at !== null,
                    'web_push_subscribed' => $contributionUser?->pushSubscriptions()->exists() ?? false,
                ],
            ],
            'can_record_payment' => $canRecord,
            'can_send_email_reminder' => $canSendEmailReminder,
            'can_send_whatsapp_reminder' => $canSendWhatsAppReminder,
            'can_send_web_push_reminder' => $canSendWebPushReminder,
            'reminder_deliveries' => $reminderDeliveries,
        ]);
    }

    /**
     * Generate monthly contributions for the current family.
     */
    public function generate(Request $request): RedirectResponse
    {
        $user = $this->user($request);
        $family = $user->currentFamily ?? $user->family;

        $this->authorize('create', Contribution::class);
        abort_unless($family instanceof Family, 403);

        $year = $this->integerInput($request->input('year'), now()->year);
        $month = $this->integerInput($request->input('month'), now()->month);

        Artisan::call('contributions:generate', [
            '--year' => $year,
            '--month' => $month,
            '--family' => $family->id,
        ]);

        $periodLabel = Carbon::createFromDate($year, $month, 1)->format('F Y');

        return back()->with('success', "Contributions generated for {$periodLabel}.");
    }

    /**
     * @return array{id: int, amount: int, paid_at: string, notes: string|null, recorder: array{id: int|null, name: string|null}, created_at: string|null}
     */
    private function paymentPayload(Payment $payment): array
    {
        $recorder = $payment->recorder;

        return [
            'id' => $payment->id,
            'amount' => $payment->amount,
            'paid_at' => $payment->paid_at->toDateString(),
            'notes' => $payment->notes,
            'recorder' => [
                'id' => $recorder?->id,
                'name' => $recorder?->name,
            ],
            'created_at' => $payment->created_at?->toIso8601String(),
        ];
    }

    private function integerInput(mixed $value, int $default): int
    {
        return is_numeric($value) ? (int) $value : $default;
    }
}
