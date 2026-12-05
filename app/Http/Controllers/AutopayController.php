<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\AutopayAmountPolicy;
use App\Enums\AutopayStatus;
use App\Http\Requests\EnrollAutopayRequest;
use App\Models\AutopayAttempt;
use App\Models\AutopayConsentEvent;
use App\Models\AutopayMandate;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\PaystackAuthorization;
use App\Services\AutopayChargeCalculator;
use App\Support\AuditEventRecorder;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;
use Inertia\Response;

class AutopayController extends Controller
{
    public function index(): Response
    {
        $this->authorize('viewAny', AutopayMandate::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $membership = $user->membershipForFamily($family);
        abort_unless($membership instanceof FamilyMembership, 403);

        $authorizations = PaystackAuthorization::query()
            ->where('family_id', $family->id)
            ->where('family_membership_id', $membership->id)
            ->active()
            ->latest('id')
            ->get()
            ->map(fn (PaystackAuthorization $auth): array => [
                'id' => $auth->id,
                'card_type' => $auth->card_type,
                'last4' => $auth->last4,
                'exp_month' => $auth->exp_month,
                'exp_year' => $auth->exp_year,
                'bank' => $auth->bank,
                'authorization_email' => $auth->authorization_email,
                'last_used_at' => $auth->last_used_at?->toDateString(),
            ])
            ->values()
            ->all();

        $mandate = AutopayMandate::query()
            ->where('family_id', $family->id)
            ->where('family_membership_id', $membership->id)
            ->whereIn('status', [AutopayStatus::Active->value, AutopayStatus::Paused->value])
            ->latest('id')
            ->first();

        $attempts = AutopayAttempt::query()
            ->where('family_id', $family->id)
            ->whereHas('mandate', fn ($q) => $q->where('family_membership_id', $membership->id))
            ->latest('id')
            ->limit(20)
            ->get()
            ->map(fn (AutopayAttempt $attempt): array => [
                'id' => $attempt->id,
                'billing_period' => $attempt->billing_period,
                'attempt_number' => $attempt->attempt_number,
                'reference' => $attempt->reference,
                'amount' => $attempt->amount,
                'status' => $attempt->status->value,
                'status_label' => $attempt->status->label(),
                'challenge_url' => $attempt->challenge_url,
                'failure_reason' => $attempt->failure_reason,
                'attempted_at' => $attempt->attempted_at?->toDateTimeString(),
            ])
            ->values()
            ->all();

        $consentEvents = AutopayConsentEvent::query()
            ->where('family_id', $family->id)
            ->whereHas('mandate', fn ($q) => $q->where('family_membership_id', $membership->id))
            ->latest('id')
            ->limit(20)
            ->get()
            ->map(fn (AutopayConsentEvent $event): array => [
                'id' => $event->id,
                'event_type' => $event->event_type,
                'metadata' => $event->metadata,
                'created_at' => $event->created_at?->toDateTimeString(),
            ])
            ->values()
            ->all();

        return Inertia::render('Pay/Autopay', [
            'authorizations' => $authorizations,
            'mandate' => $mandate instanceof AutopayMandate ? [
                'id' => $mandate->id,
                'paystack_authorization_id' => $mandate->paystack_authorization_id,
                'status' => $mandate->status->value,
                'status_label' => $mandate->status->label(),
                'amount_policy' => $mandate->amount_policy->value,
                'amount_policy_label' => $mandate->amount_policy->label(),
                'fixed_amount' => $mandate->fixed_amount,
                'max_charge_amount' => $mandate->max_charge_amount,
                'charge_day_of_month' => $mandate->charge_day_of_month,
                'next_attempt_at' => $mandate->next_attempt_at?->toDateString(),
                'consecutive_failures' => $mandate->consecutive_failures,
                'consented_at' => $mandate->consented_at->toDateTimeString(),
            ] : null,
            'attempts' => $attempts,
            'consent_events' => $consentEvents,
            'policies' => array_map(fn (AutopayAmountPolicy $policy): array => [
                'value' => $policy->value,
                'label' => $policy->label(),
            ], AutopayAmountPolicy::cases()),
            'monthly_amount' => $membership->monthlyAmount() ?? 0,
        ]);
    }

    public function store(
        EnrollAutopayRequest $request,
        AutopayChargeCalculator $calculator,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        $this->authorize('viewAny', AutopayMandate::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $membership = $user->membershipForFamily($family);
        abort_unless($membership instanceof FamilyMembership, 403);

        $authorization = PaystackAuthorization::query()
            ->where('family_id', $family->id)
            ->where('family_membership_id', $membership->id)
            ->active()
            ->find($request->integer('paystack_authorization_id'));

        abort_unless($authorization instanceof PaystackAuthorization, 422);

        $policy = AutopayAmountPolicy::from($request->string('amount_policy')->toString());
        $chargeDay = $request->integer('charge_day_of_month');
        $now = now('UTC');

        $currentDay = (int) $now->day;
        $targetDayThisMonth = min($chargeDay, (int) $now->daysInMonth);
        $nextAttempt = $targetDayThisMonth >= $currentDay
            ? $now->copy()->day($targetDayThisMonth)->setTime(8, 0, 0)
            : $calculator->nextMonthlyAttemptAt($chargeDay, $now);

        DB::transaction(function () use (
            $request,
            $user,
            $family,
            $membership,
            $authorization,
            $policy,
            $chargeDay,
            $nextAttempt,
            $now,
            $audit,
        ): void {
            AutopayMandate::query()
                ->where('family_id', $family->id)
                ->where('family_membership_id', $membership->id)
                ->whereIn('status', [AutopayStatus::Active->value, AutopayStatus::Paused->value])
                ->update([
                    'status' => AutopayStatus::Cancelled->value,
                    'cancelled_at' => $now,
                ]);

            $mandate = AutopayMandate::query()->create([
                'family_id' => $family->id,
                'family_membership_id' => $membership->id,
                'user_id' => $user->id,
                'paystack_authorization_id' => $authorization->id,
                'status' => AutopayStatus::Active,
                'amount_policy' => $policy,
                'fixed_amount' => $policy === AutopayAmountPolicy::FixedAmount ? $request->integer('fixed_amount') : null,
                'max_charge_amount' => $request->integer('max_charge_amount'),
                'charge_day_of_month' => $chargeDay,
                'next_attempt_at' => $nextAttempt,
                'consecutive_failures' => 0,
                'consent_version' => 'v1',
                'consented_at' => $now,
                'consent_ip' => $request->ip(),
                'consent_user_agent' => mb_substr((string) $request->userAgent(), 0, 500),
            ]);

            AutopayConsentEvent::query()->create([
                'autopay_mandate_id' => $mandate->id,
                'family_id' => $family->id,
                'actor_id' => $user->id,
                'event_type' => 'opted_in',
                'metadata' => [
                    'amount_policy' => $policy->value,
                    'max_charge_amount' => $mandate->max_charge_amount,
                    'charge_day_of_month' => $chargeDay,
                    'consent_version' => 'v1',
                ],
                'ip_address' => $request->ip(),
                'user_agent' => mb_substr((string) $request->userAgent(), 0, 500),
            ]);

            $audit->record($mandate, 'autopay_mandate.opted_in', $family->id, $user->id);
        }, 5);

        return back()->with('success', 'Paystack Autopay enabled.');
    }

    public function pause(Request $request, AutopayMandate $autopayMandate, AuditEventRecorder $audit): RedirectResponse
    {
        $this->authorize('manage', $autopayMandate);

        $user = $this->authUser();

        DB::transaction(function () use ($request, $autopayMandate, $user, $audit): void {
            $locked = AutopayMandate::query()->lockForUpdate()->findOrFail($autopayMandate->id);
            if ($locked->status === AutopayStatus::Cancelled) {
                return;
            }

            $locked->forceFill([
                'status' => AutopayStatus::Paused,
                'paused_at' => now('UTC'),
            ])->save();

            AutopayConsentEvent::query()->create([
                'autopay_mandate_id' => $locked->id,
                'family_id' => $locked->family_id,
                'actor_id' => $user->id,
                'event_type' => 'paused',
                'ip_address' => $request->ip(),
                'user_agent' => mb_substr((string) $request->userAgent(), 0, 500),
            ]);

            $audit->record($locked, 'autopay_mandate.paused', $locked->family_id, $user->id);
        }, 5);

        return back()->with('success', 'Autopay paused.');
    }

    public function resume(
        Request $request,
        AutopayMandate $autopayMandate,
        AutopayChargeCalculator $calculator,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        $this->authorize('manage', $autopayMandate);

        $user = $this->authUser();

        DB::transaction(function () use ($request, $autopayMandate, $user, $calculator, $audit): void {
            $locked = AutopayMandate::query()->lockForUpdate()->findOrFail($autopayMandate->id);
            if ($locked->status === AutopayStatus::Cancelled) {
                return;
            }

            $locked->forceFill([
                'status' => AutopayStatus::Active,
                'paused_at' => null,
                'next_attempt_at' => $calculator->nextMonthlyAttemptAt($locked->charge_day_of_month),
            ])->save();

            AutopayConsentEvent::query()->create([
                'autopay_mandate_id' => $locked->id,
                'family_id' => $locked->family_id,
                'actor_id' => $user->id,
                'event_type' => 'resumed',
                'ip_address' => $request->ip(),
                'user_agent' => mb_substr((string) $request->userAgent(), 0, 500),
            ]);

            $audit->record($locked, 'autopay_mandate.resumed', $locked->family_id, $user->id);
        }, 5);

        return back()->with('success', 'Autopay resumed.');
    }

    public function revoke(Request $request, AutopayMandate $autopayMandate, AuditEventRecorder $audit): RedirectResponse
    {
        $this->authorize('manage', $autopayMandate);

        $user = $this->authUser();

        DB::transaction(function () use ($request, $autopayMandate, $user, $audit): void {
            $locked = AutopayMandate::query()->lockForUpdate()->findOrFail($autopayMandate->id);
            if ($locked->status === AutopayStatus::Cancelled) {
                return;
            }

            $locked->forceFill([
                'status' => AutopayStatus::Cancelled,
                'cancelled_at' => now('UTC'),
            ])->save();

            AutopayConsentEvent::query()->create([
                'autopay_mandate_id' => $locked->id,
                'family_id' => $locked->family_id,
                'actor_id' => $user->id,
                'event_type' => 'revoked',
                'ip_address' => $request->ip(),
                'user_agent' => mb_substr((string) $request->userAgent(), 0, 500),
            ]);

            $audit->record($locked, 'autopay_mandate.revoked', $locked->family_id, $user->id);
        }, 5);

        return back()->with('success', 'Autopay consent revoked immediately.');
    }

    public function revokeAuthorization(
        Request $request,
        PaystackAuthorization $paystackAuthorization,
        AuditEventRecorder $audit,
    ): RedirectResponse {
        $this->authorize('delete', $paystackAuthorization);

        $user = $this->authUser();
        $now = now('UTC');

        DB::transaction(function () use ($request, $paystackAuthorization, $user, $now, $audit): void {
            $lockedAuth = PaystackAuthorization::query()->lockForUpdate()->findOrFail($paystackAuthorization->id);
            $lockedAuth->forceFill([
                'revoked_at' => $now,
                'reusable' => false,
            ])->save();

            $mandates = AutopayMandate::query()
                ->where('paystack_authorization_id', $lockedAuth->id)
                ->whereIn('status', [AutopayStatus::Active->value, AutopayStatus::Paused->value])
                ->lockForUpdate()
                ->get();

            foreach ($mandates as $mandate) {
                $mandate->forceFill([
                    'status' => AutopayStatus::Cancelled,
                    'cancelled_at' => $now,
                ])->save();

                AutopayConsentEvent::query()->create([
                    'autopay_mandate_id' => $mandate->id,
                    'family_id' => $mandate->family_id,
                    'actor_id' => $user->id,
                    'event_type' => 'authorization_revoked',
                    'ip_address' => $request->ip(),
                    'user_agent' => mb_substr((string) $request->userAgent(), 0, 500),
                ]);

                $audit->record($mandate, 'autopay_mandate.authorization_revoked', $mandate->family_id, $user->id);
            }
        }, 5);

        return back()->with('success', 'Saved card removed and linked autopay cancelled.');
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }
}
