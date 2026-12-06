<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Actions\Campaigns\ActivateCampaign;
use App\Actions\Campaigns\CancelCampaign;
use App\Actions\Campaigns\CloseCampaign;
use App\Actions\Campaigns\UpdateActiveCampaignSchedule;
use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use App\Enums\PaymentMethod;
use App\Http\Requests\CancelCampaignRequest;
use App\Http\Requests\StoreCampaignRequest;
use App\Http\Requests\UpdateCampaignRequest;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\CampaignPaymentAllocation;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Services\BranchScope;
use App\Services\CampaignReportService;
use App\Support\AuditEventRecorder;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Inertia\Inertia;
use Inertia\Response;

class CampaignController extends Controller
{
    public function __construct(
        private readonly AuditEventRecorder $audit,
        private readonly BranchScope $branchScope,
    ) {}

    public function index(Request $request): Response
    {
        $this->authorize('viewAny', Campaign::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $requestedBranchId = $request->filled('branch_id') ? $request->integer('branch_id') : null;
        $branchIds = $this->branchScope->resolveForRequest($user, $family, $requestedBranchId);

        $campaigns = Campaign::query()
            ->where('family_id', $family->id)
            ->when(
                $branchIds !== null,
                fn (Builder $query): Builder => $query->whereIntegerInRaw('branch_id', $branchIds ?? []),
            )
            ->withCount('obligations')
            ->withSum('obligations as expected_total', 'expected_amount')
            ->withSum([
                'allocations as collected_total' => function (Builder $query): void {
                    CampaignPaymentAllocation::applyEffectiveConstraint($query);
                },
            ], 'amount')
            ->latest('id')
            ->get()
            ->map(function (Campaign $campaign): array {
                $expected = $this->intValue($campaign->getAttribute('expected_total'));
                $collected = $this->intValue($campaign->getAttribute('collected_total'));

                return [
                    'id' => $campaign->id,
                    'name' => $campaign->name,
                    'description' => $campaign->description,
                    'status' => $campaign->status->value,
                    'status_label' => $campaign->status->label(),
                    'schedule_type' => $campaign->schedule_type->value,
                    'schedule_label' => $campaign->schedule_type->label(),
                    'assignment_scope' => $campaign->assignment_scope->value,
                    'assignment_label' => $campaign->assignment_scope->label(),
                    'target_amount' => $campaign->target_amount,
                    'amount_per_obligation' => $campaign->amount_per_obligation,
                    'installment_count' => $campaign->installment_count,
                    'starts_on' => $campaign->starts_on->toDateString(),
                    'due_date' => $campaign->due_date->toDateString(),
                    'obligations_count' => $this->intValue($campaign->getAttribute('obligations_count')),
                    'expected_total' => $expected,
                    'collected_total' => $collected,
                    'completion_rate' => $expected > 0 ? round(($collected / $expected) * 100, 1) : 0.0,
                ];
            })
            ->values()
            ->all();

        $canManage = $user->can('create', Campaign::class);

        return Inertia::render('Campaigns/Index', [
            'campaigns' => $campaigns,
            'can_manage' => $canManage,
            'categories' => $canManage
                ? $family->categories()->orderBy('sort_order')->orderBy('name')->get(['id', 'name'])
                : [],
            'memberships' => $canManage
                ? $family->memberships()->active()->with('user:id,name')->get()->map(fn (FamilyMembership $m): array => [
                    'id' => $m->id,
                    'name' => $m->displayName(),
                ])->values()->all()
                : [],
            'households' => $canManage
                ? $family->households()->active()->orderBy('name')->get(['id', 'name'])
                : [],
            'scopes' => array_map(fn (CampaignAssignmentScope $scope): array => [
                'value' => $scope->value,
                'label' => $scope->label(),
            ], CampaignAssignmentScope::cases()),
            'schedule_types' => array_map(fn (CampaignScheduleType $type): array => [
                'value' => $type->value,
                'label' => $type->label(),
            ], CampaignScheduleType::cases()),
            'idempotencyKey' => (string) Str::uuid(),
        ]);
    }

    public function store(StoreCampaignRequest $request): RedirectResponse
    {
        $this->authorize('create', Campaign::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $branchId = $this->branchScope->resolveWriteBranchId(
            $user,
            $family,
            $request->filled('branch_id') ? $request->integer('branch_id') : null,
        );
        $idempotencyKey = $request->string('idempotency_key')->toString() ?: (string) Str::uuid();
        $scheduleType = CampaignScheduleType::from($request->string('schedule_type')->toString());
        $assignmentScope = CampaignAssignmentScope::from($request->string('assignment_scope')->toString());

        $config = array_filter([
            'category_ids' => $assignmentScope === CampaignAssignmentScope::SelectedCategories
                ? $this->intList($request->input('category_ids'))
                : null,
            'membership_ids' => $assignmentScope === CampaignAssignmentScope::SelectedMembers
                ? $this->intList($request->input('membership_ids'))
                : null,
            'household_ids' => $assignmentScope === CampaignAssignmentScope::Households
                ? $this->intList($request->input('household_ids'))
                : null,
        ], fn (mixed $value): bool => is_array($value) && $value !== []);

        $campaign = DB::transaction(function () use ($family, $user, $request, $scheduleType, $assignmentScope, $config, $idempotencyKey, $branchId): Campaign {
            Family::query()->lockForUpdate()->findOrFail($family->id);

            $existing = Campaign::query()
                ->where('family_id', $family->id)
                ->where('idempotency_key', $idempotencyKey)
                ->first();

            if ($existing instanceof Campaign) {
                return $existing;
            }

            $created = Campaign::query()->create([
                'family_id' => $family->id,
                'branch_id' => $branchId,
                'created_by' => $user->id,
                'name' => trim($request->string('name')->toString()),
                'description' => $request->filled('description') ? $request->string('description')->toString() : null,
                'status' => CampaignStatus::Draft,
                'schedule_type' => $scheduleType,
                'target_amount' => $request->filled('target_amount') ? $request->integer('target_amount') : null,
                'amount_per_obligation' => $request->integer('amount_per_obligation'),
                'installment_count' => $scheduleType === CampaignScheduleType::Installment
                    ? max(1, $request->integer('installment_count', 1))
                    : 1,
                'installment_interval' => $scheduleType === CampaignScheduleType::Installment
                    ? ($request->string('installment_interval')->toString() ?: 'monthly')
                    : null,
                'starts_on' => $request->string('starts_on')->toString(),
                'due_date' => $request->string('due_date')->toString(),
                'assignment_scope' => $assignmentScope,
                'assignment_config' => $config !== [] ? $config : null,
                'idempotency_key' => $idempotencyKey,
            ]);

            $this->audit->record($created, 'campaign.created', $family->id, actorId: $user->id, after: [
                'name' => $created->name,
                'assignment_scope' => $created->assignment_scope->value,
                'amount_per_obligation' => $created->amount_per_obligation,
            ]);

            return $created;
        });

        return to_route('campaigns.show', [
            'current_family' => $family->slug,
            'campaign' => $campaign->id,
        ])->with('success', 'Campaign draft created. Review details and activate when ready.');
    }

    public function show(Campaign $campaign, CampaignReportService $reports): Response
    {
        $this->authorize('view', $campaign);

        $user = $this->authUser();
        $family = $this->currentFamily();
        if ($campaign->branch_id !== null) {
            $this->branchScope->ensureBranchAccessible($user, $family, $campaign->branch_id);
        }
        $membership = $user->membershipForFamily($family);
        $isOfficer = $user->canRecordPayments();
        $householdId = $membership?->householdMembership?->household_id;

        $obligationsQuery = $campaign->obligations()
            ->withSum([
                'allocations as paid_total' => function (Builder $query): void {
                    CampaignPaymentAllocation::applyEffectiveConstraint($query);
                },
            ], 'amount')
            ->withSum('waivers as waived_total', 'amount')
            ->orderBy('installment_number')
            ->orderBy('due_date')
            ->orderBy('subject_name');

        if (! $isOfficer && $membership instanceof FamilyMembership) {
            $obligationsQuery->where(function ($query) use ($membership, $householdId): void {
                $query->where('family_membership_id', $membership->id);
                if ($householdId !== null) {
                    $query->orWhere('household_id', $householdId);
                }
            });
        }

        $today = now()->toDateString();
        $obligations = $obligationsQuery->get()->map(function (CampaignObligation $obligation) use ($today): array {
            $paid = $this->intValue($obligation->getAttribute('paid_total'));
            $waived = $this->intValue($obligation->getAttribute('waived_total'));
            $remaining = max(0, $obligation->expected_amount - $paid - $waived);
            $status = $remaining === 0
                ? ($waived > 0 && $paid === 0 ? 'waived' : 'settled')
                : ($obligation->due_date->toDateString() < $today ? 'overdue' : ($paid > 0 || $waived > 0 ? 'partial' : 'pending'));

            return [
                'id' => $obligation->id,
                'installment_number' => $obligation->installment_number,
                'subject_type' => $obligation->subject_type,
                'subject_name' => $obligation->subject_name,
                'expected_amount' => $obligation->expected_amount,
                'paid_amount' => $paid,
                'waived_amount' => $waived,
                'remaining_amount' => $remaining,
                'due_date' => $obligation->due_date->toDateString(),
                'status' => $status,
            ];
        })->values()->all();

        $allocationsQuery = CampaignPaymentAllocation::query()
            ->where('campaign_id', $campaign->id)
            ->with(['batch.reversal', 'obligation:id,subject_name,installment_number', 'recorder:id,name'])
            ->latest('paid_at')
            ->latest('id');

        if (! $isOfficer && $membership instanceof FamilyMembership) {
            $obligationIds = array_column($obligations, 'id');
            $allocationsQuery->whereIn('campaign_obligation_id', $obligationIds !== [] ? $obligationIds : [-1]);
        }

        $allocations = $allocationsQuery->limit(50)->get()->map(fn (CampaignPaymentAllocation $allocation): array => [
            'id' => $allocation->id,
            'payment_batch_id' => $allocation->payment_batch_id,
            'receipt_number' => $allocation->batch->receipt_number,
            'subject_name' => $allocation->obligation->subject_name,
            'installment_number' => $allocation->obligation->installment_number,
            'amount' => $allocation->amount,
            'paid_at' => $allocation->paid_at->toDateString(),
            'method_label' => $allocation->batch->method->label(),
            'recorded_by' => $allocation->recorder?->name,
            'is_reversed' => $allocation->batch->isReversed(),
        ])->values()->all();

        return Inertia::render('Campaigns/Show', [
            'campaign' => [
                'id' => $campaign->id,
                'name' => $campaign->name,
                'description' => $campaign->description,
                'status' => $campaign->status->value,
                'status_label' => $campaign->status->label(),
                'schedule_type' => $campaign->schedule_type->value,
                'schedule_label' => $campaign->schedule_type->label(),
                'assignment_scope' => $campaign->assignment_scope->value,
                'assignment_label' => $campaign->assignment_scope->label(),
                'target_amount' => $campaign->target_amount,
                'amount_per_obligation' => $campaign->amount_per_obligation,
                'installment_count' => $campaign->installment_count,
                'installment_interval' => $campaign->installment_interval,
                'starts_on' => $campaign->starts_on->toDateString(),
                'due_date' => $campaign->due_date->toDateString(),
                'activated_at' => $campaign->activated_at?->toDateString(),
                'closed_at' => $campaign->closed_at?->toDateString(),
                'cancelled_at' => $campaign->cancelled_at?->toDateString(),
                'cancellation_reason' => $campaign->cancellation_reason,
            ],
            'obligations' => $obligations,
            'allocations' => $allocations,
            'report' => $isOfficer ? $reports->summary($campaign) : null,
            'can' => [
                'update' => $user->can('update', $campaign)
                    && in_array($campaign->status, [CampaignStatus::Draft, CampaignStatus::Active], true),
                'activate' => $user->can('activate', $campaign)
                    && $campaign->status === CampaignStatus::Draft,
                'record_payment' => $user->can('recordPayment', $campaign)
                    && $campaign->status === CampaignStatus::Active,
                'waive' => $user->can('waive', $campaign)
                    && $campaign->status === CampaignStatus::Active,
                'close' => $user->can('close', $campaign)
                    && $campaign->status === CampaignStatus::Active,
                'cancel' => $user->can('cancel', $campaign)
                    && in_array($campaign->status, [CampaignStatus::Draft, CampaignStatus::Active], true),
            ],
            'payment_methods' => array_map(fn (PaymentMethod $method): array => [
                'value' => $method->value,
                'label' => $method->label(),
            ], PaymentMethod::cases()),
            'idempotencyKey' => (string) Str::uuid(),
        ]);
    }

    public function update(UpdateCampaignRequest $request, Campaign $campaign, UpdateActiveCampaignSchedule $updater): RedirectResponse
    {
        $this->authorize('update', $campaign);

        $updater->handle($campaign, $this->authUser(), [
            'name' => trim($request->string('name')->toString()),
            'description' => $request->filled('description') ? $request->string('description')->toString() : null,
            'target_amount' => $request->filled('target_amount') ? $request->integer('target_amount') : null,
            'amount_per_obligation' => $request->integer('amount_per_obligation'),
            'due_date' => $request->string('due_date')->toString(),
        ]);

        return back()->with('success', 'Campaign updated. Past and settled obligations remain unchanged.');
    }

    public function activate(Campaign $campaign, ActivateCampaign $activator): RedirectResponse
    {
        $this->authorize('activate', $campaign);
        $activator->handle($campaign, $this->authUser());

        return back()->with('success', 'Campaign activated and obligations materialized.');
    }

    public function close(Campaign $campaign, CloseCampaign $closer): RedirectResponse
    {
        $this->authorize('close', $campaign);
        $closer->handle($campaign, $this->authUser());

        return back()->with('success', 'Campaign closed.');
    }

    public function cancel(CancelCampaignRequest $request, Campaign $campaign, CancelCampaign $canceller): RedirectResponse
    {
        $this->authorize('cancel', $campaign);
        $canceller->handle($campaign, $this->authUser(), $request->string('reason')->toString());

        return back()->with('success', 'Campaign cancelled. Existing payments and obligations remain preserved.');
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }

    private function intValue(mixed $value): int
    {
        return is_numeric($value) ? (int) $value : 0;
    }

    /**
     * @return list<int>
     */
    private function intList(mixed $raw): array
    {
        if (! is_array($raw)) {
            return [];
        }

        $ids = [];
        foreach ($raw as $value) {
            if (is_numeric($value) && (int) $value > 0) {
                $ids[] = (int) $value;
            }
        }

        return array_values(array_unique($ids));
    }
}
