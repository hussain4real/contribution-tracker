<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\DisputeStatus;
use App\Http\Requests\ReplyPaymentDisputeRequest;
use App\Http\Requests\ResolvePaymentDisputeRequest;
use App\Http\Requests\StorePaymentDisputeRequest;
use App\Models\CampaignObligation;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\PaymentBatch;
use App\Models\PaymentDispute;
use App\Models\PaymentDisputeMessage;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Http\RedirectResponse;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;
use Inertia\Response;

class PaymentDisputeController extends Controller
{
    public function index(): Response
    {
        $this->authorize('viewAny', PaymentDispute::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $membership = $user->membershipForFamily($family);
        $canManage = $user->canRecordPayments();

        $disputes = PaymentDispute::query()
            ->where('family_id', $family->id)
            ->when(! $canManage, fn ($query) => $query->where('opened_by', $user->id))
            ->with(['opener:id,name', 'resolver:id,name'])
            ->withCount('messages')
            ->latest('id')
            ->limit(100)
            ->get()
            ->map(function (PaymentDispute $dispute): array {
                $rawMessagesCount = $dispute->getAttribute('messages_count');

                return [
                    'id' => $dispute->id,
                    'subject' => $dispute->subject,
                    'disputable_type' => $dispute->disputable_type,
                    'disputable_id' => $dispute->disputable_id,
                    'status' => $dispute->status->value,
                    'status_label' => $dispute->status->label(),
                    'opened_by_name' => $dispute->opener->name ?? 'Member',
                    'messages_count' => is_numeric($rawMessagesCount) ? (int) $rawMessagesCount : 0,
                    'created_at' => $dispute->created_at?->toDateString(),
                ];
            })
            ->values()
            ->all();

        $contributionOptions = Contribution::query()
            ->where('family_id', $family->id)
            ->where('user_id', $user->id)
            ->orderByDesc('year')
            ->orderByDesc('month')
            ->limit(24)
            ->get()
            ->map(fn (Contribution $contribution): array => [
                'id' => $contribution->id,
                'label' => "{$contribution->period_label} (Expected {$contribution->expected_amount})",
            ])
            ->values()
            ->all();

        $paymentOptions = $membership instanceof FamilyMembership
            ? PaymentBatch::query()
                ->where('family_id', $family->id)
                ->where('family_membership_id', $membership->id)
                ->latest('paid_at')
                ->limit(24)
                ->get()
                ->map(fn (PaymentBatch $batch): array => [
                    'id' => $batch->id,
                    'label' => "Receipt #{$batch->receipt_number} — {$batch->total_amount} ({$batch->paid_at->toDateString()})",
                ])
                ->values()
                ->all()
            : [];

        $householdId = $membership?->householdMembership?->household_id;
        $campaignOptions = $membership instanceof FamilyMembership
            ? CampaignObligation::query()
                ->where('family_id', $family->id)
                ->where(function ($query) use ($membership, $householdId): void {
                    $query->where('family_membership_id', $membership->id);
                    if ($householdId !== null) {
                        $query->orWhere('household_id', $householdId);
                    }
                })
                ->with('campaign:id,name')
                ->latest('id')
                ->limit(24)
                ->get()
                ->map(fn (CampaignObligation $obligation): array => [
                    'id' => $obligation->id,
                    'label' => "{$obligation->campaign->name} (#{$obligation->installment_number} — {$obligation->expected_amount})",
                ])
                ->values()
                ->all()
            : [];

        return Inertia::render('Disputes/Index', [
            'disputes' => $disputes,
            'can_manage' => $canManage,
            'disputable_options' => [
                'contribution' => $contributionOptions,
                'payment_batch' => $paymentOptions,
                'campaign_obligation' => $campaignOptions,
            ],
        ]);
    }

    public function store(StorePaymentDisputeRequest $request, AuditEventRecorder $audit): RedirectResponse
    {
        $this->authorize('create', PaymentDispute::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $membership = $user->membershipForFamily($family);
        abort_unless($membership instanceof FamilyMembership, 403);

        $type = $request->string('disputable_type')->toString();
        $id = $request->integer('disputable_id');

        $this->assertMemberOwnsDisputable($user, $family, $membership, $type, $id);

        $dispute = DB::transaction(function () use ($request, $user, $family, $membership, $type, $id, $audit): PaymentDispute {
            $dispute = PaymentDispute::query()->create([
                'family_id' => $family->id,
                'family_membership_id' => $membership->id,
                'opened_by' => $user->id,
                'disputable_type' => $type,
                'disputable_id' => $id,
                'subject' => trim($request->string('subject')->toString()),
                'description' => trim($request->string('description')->toString()),
                'status' => DisputeStatus::Open,
            ]);

            $audit->record(
                $dispute,
                'payment_dispute.opened',
                $family->id,
                $user->id,
                after: ['disputable_type' => $type, 'disputable_id' => $id],
            );

            return $dispute;
        }, 5);

        return redirect()->route('disputes.show', ['payment_dispute' => $dispute->id])
            ->with('success', 'Dispute opened.');
    }

    public function show(PaymentDispute $paymentDispute): Response
    {
        $this->authorize('view', $paymentDispute);

        $user = $this->authUser();
        $paymentDispute->load(['opener:id,name', 'resolver:id,name']);

        $messages = $paymentDispute->messages()
            ->with(['author.families'])
            ->orderBy('id')
            ->get()
            ->map(function (PaymentDisputeMessage $message) use ($paymentDispute): array {
                $author = $message->author;
                $membership = $author?->membershipForFamilyId($paymentDispute->family_id);

                return [
                    'id' => $message->id,
                    'author_name' => $author->name ?? 'User',
                    'is_officer' => $membership?->role->canRecordPayments() ?? false,
                    'body' => $message->body,
                    'created_at' => $message->created_at?->toDateTimeString(),
                ];
            })
            ->values()
            ->all();

        return Inertia::render('Disputes/Show', [
            'dispute' => [
                'id' => $paymentDispute->id,
                'subject' => $paymentDispute->subject,
                'description' => $paymentDispute->description,
                'disputable_type' => $paymentDispute->disputable_type,
                'disputable_id' => $paymentDispute->disputable_id,
                'status' => $paymentDispute->status->value,
                'status_label' => $paymentDispute->status->label(),
                'is_closed' => $paymentDispute->status->isClosed(),
                'opened_by_name' => $paymentDispute->opener->name ?? 'Member',
                'resolution_note' => $paymentDispute->resolution_note,
                'resolved_by_name' => $paymentDispute->resolver?->name,
                'resolved_at' => $paymentDispute->resolved_at?->toDateString(),
                'created_at' => $paymentDispute->created_at?->toDateString(),
            ],
            'messages' => $messages,
            'can' => [
                'reply' => $user->can('reply', $paymentDispute),
                'resolve' => $user->can('resolve', $paymentDispute),
            ],
        ]);
    }

    public function reply(
        ReplyPaymentDisputeRequest $request,
        PaymentDispute $paymentDispute,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        $this->authorize('reply', $paymentDispute);

        $user = $this->authUser();

        DB::transaction(function () use ($request, $paymentDispute, $user, $audit): void {
            $locked = PaymentDispute::query()->lockForUpdate()->findOrFail($paymentDispute->id);
            abort_if($locked->status->isClosed(), 422);

            PaymentDisputeMessage::query()->create([
                'payment_dispute_id' => $locked->id,
                'family_id' => $locked->family_id,
                'author_id' => $user->id,
                'body' => trim($request->string('body')->toString()),
            ]);

            if ($user->canRecordPayments() && $locked->status === DisputeStatus::Open) {
                $locked->forceFill(['status' => DisputeStatus::Responded])->save();
            }

            $audit->record($locked, 'payment_dispute.replied', $locked->family_id, $user->id);
        }, 5);

        return back()->with('success', 'Reply added to dispute.');
    }

    public function resolve(
        ResolvePaymentDisputeRequest $request,
        PaymentDispute $paymentDispute,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        return $this->closeDispute($request, $paymentDispute, DisputeStatus::Resolved, $audit);
    }

    public function reject(
        ResolvePaymentDisputeRequest $request,
        PaymentDispute $paymentDispute,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        return $this->closeDispute($request, $paymentDispute, DisputeStatus::Rejected, $audit);
    }

    private function closeDispute(
        ResolvePaymentDisputeRequest $request,
        PaymentDispute $paymentDispute,
        DisputeStatus $targetStatus,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        $this->authorize('resolve', $paymentDispute);

        $user = $this->authUser();
        $note = trim($request->string('resolution_note')->toString());

        DB::transaction(function () use ($paymentDispute, $user, $targetStatus, $note, $audit): void {
            $locked = PaymentDispute::query()->lockForUpdate()->findOrFail($paymentDispute->id);
            abort_if($locked->status->isClosed(), 422);

            $beforeStatus = $locked->status->value;
            $locked->forceFill([
                'status' => $targetStatus,
                'resolution_note' => $note,
                'resolved_by' => $user->id,
                'resolved_at' => now(),
            ])->save();

            $audit->record(
                $locked,
                $targetStatus === DisputeStatus::Resolved ? 'payment_dispute.resolved' : 'payment_dispute.rejected',
                $locked->family_id,
                $user->id,
                before: ['status' => $beforeStatus],
                after: ['status' => $targetStatus->value, 'resolution_note' => $note],
            );
        }, 5);

        return back()->with('success', $targetStatus === DisputeStatus::Resolved ? 'Dispute resolved.' : 'Dispute rejected.');
    }

    private function assertMemberOwnsDisputable(
        User $user,
        Family $family,
        FamilyMembership $membership,
        string $type,
        int $id,
    ): void {
        if ($type === 'contribution') {
            $exists = Contribution::query()
                ->where('family_id', $family->id)
                ->where('user_id', $user->id)
                ->whereKey($id)
                ->exists();
            abort_unless($exists, 403);

            return;
        }

        if ($type === 'payment_batch') {
            $exists = PaymentBatch::query()
                ->where('family_id', $family->id)
                ->where('family_membership_id', $membership->id)
                ->whereKey($id)
                ->exists();
            abort_unless($exists, 403);

            return;
        }

        $householdId = $membership->householdMembership?->household_id;
        $exists = CampaignObligation::query()
            ->where('family_id', $family->id)
            ->whereKey($id)
            ->where(function ($query) use ($membership, $householdId): void {
                $query->where('family_membership_id', $membership->id);
                if ($householdId !== null) {
                    $query->orWhere('household_id', $householdId);
                }
            })
            ->exists();
        abort_unless($exists, 403);
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }
}
