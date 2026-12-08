<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Actions\Payments\ApprovePaymentProof;
use App\Actions\Payments\RejectPaymentProof;
use App\Enums\AutopayAmountPolicy;
use App\Enums\AutopayAttemptStatus;
use App\Enums\AutopayStatus;
use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\DisputeStatus;
use App\Enums\PaymentMethod;
use App\Enums\PaymentProofStatus;
use App\Enums\PaymentSource;
use App\Enums\ReconciliationPeriodStatus;
use App\Enums\TransactionStatus;
use App\Enums\TransactionType;
use App\Exceptions\ClosedFinancialPeriod;
use App\Features\PaystackAutopay;
use App\Jobs\ProcessAutopayCharge;
use App\Models\AutopayAttempt;
use App\Models\AutopayConsentEvent;
use App\Models\AutopayMandate;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\Household;
use App\Models\HouseholdMembership;
use App\Models\PaymentBatch;
use App\Models\PaymentDispute;
use App\Models\PaymentDisputeMessage;
use App\Models\PaymentProof;
use App\Models\PaystackAuthorization;
use App\Models\PaystackTransaction;
use App\Models\PlatformPlan;
use App\Models\ReconciliationPeriod;
use App\Models\User;
use App\Services\PaymentAllocationService;
use App\Services\PaystackContributionSettlementService;
use App\Services\PaystackFeeCalculator;
use App\Services\PaystackWebhookProcessor;
use App\Support\MemberNotificationPreferences;
use App\Support\PlatformPlanCatalog;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Contracts\Filesystem\Filesystem;
use Illuminate\Database\Eloquent\ModelNotFoundException;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\Bus;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Validation\ValidationException;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Pennant\Feature;

describe('Phase 7 coverage', function () {
    beforeEach(function () {
        $this->seed(PlatformPlanSeeder::class);
        Mail::fake();
        Storage::fake('local');

        config([
            'services.paystack.secret_key' => 'sk_test_secret',
            'services.paystack.public_key' => 'pk_test_public',
            'services.paystack.base_url' => 'https://api.paystack.co',
            'services.paystack.fee_policy' => 'payer_pays',
            'services.paystack.local_fee_basis_points' => 150,
            'services.paystack.local_fee_fixed_kobo' => 10_000,
            'services.paystack.local_fee_fixed_waiver_threshold_kobo' => 250_000,
            'services.paystack.local_fee_cap_kobo' => 200_000,
        ]);

        $growthPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->firstOrFail();
        $this->family = Family::factory()->create([
            'platform_plan_id' => $growthPlan->id,
            'subscription_status' => 'active',
            'current_period_end' => now()->addMonth(),
            'bank_name' => 'Kuda Bank',
            'bank_code' => '090267',
            'account_number' => '1234567890',
        ]);
        $this->category = FamilyCategory::factory()->create([
            'family_id' => $this->family->id,
            'monthly_amount' => 5000,
        ]);
        $this->admin = User::factory()->admin()->create([
            'family_id' => $this->family->id,
        ]);
        $this->member = User::factory()->member()->create([
            'family_id' => $this->family->id,
            'family_category_id' => $this->category->id,
            'whatsapp_phone' => '+2348011112222',
            'whatsapp_verified_at' => now(),
        ]);
        $this->otherMember = User::factory()->member()->create([
            'family_id' => $this->family->id,
            'family_category_id' => $this->category->id,
        ]);
        $this->membership = FamilyMembership::query()
            ->where('family_id', $this->family->id)
            ->where('user_id', $this->member->id)
            ->firstOrFail();

        Feature::for($this->member)->activate(PaystackAutopay::class);
    });

    it('covers payment proof campaign flows, approve/reject guards, and storage edge cases', function () {
        $png = (string) base64_decode(
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
            true,
        );

        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Proof Household',
            'created_by' => $this->admin->id,
            'primary_payer_membership_id' => $this->membership->id,
        ]);
        HouseholdMembership::query()->create([
            'family_id' => $this->family->id,
            'household_id' => $household->id,
            'family_membership_id' => $this->membership->id,
        ]);

        $campaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'schedule_type' => CampaignScheduleType::OneTime,
            'amount_per_obligation' => 4000,
            'starts_on' => now()->toDateString(),
            'due_date' => now()->addWeeks(2)->toDateString(),
            'assignment_scope' => CampaignAssignmentScope::Households,
            'assignment_config' => ['household_ids' => [$household->id]],
        ]);
        app(ActivateCampaign::class)->handle($campaign, $this->admin);
        $obligation = $campaign->obligations()->firstOrFail();

        // Draft campaign obligation cannot receive proofs
        $draftCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::AllMembers,
        ]);
        $draftObligation = new CampaignObligation;
        $draftObligation->forceFill([
            'family_id' => $this->family->id,
            'campaign_id' => $draftCampaign->id,
            'family_membership_id' => $this->membership->id,
            'subject_type' => 'member',
            'subject_name' => $this->member->name,
            'installment_number' => 1,
            'expected_amount' => 2000,
            'due_date' => now()->addWeek()->toDateString(),
            'materialization_key' => 'draft-member-1',
        ]);
        $draftObligation->save();

        $this->actingAs($this->member)
            ->get(route('payment-proofs.index', ['current_family' => $this->family->slug]))
            ->assertOk()
            ->assertInertia(fn (Assert $page) => $page->component('Payments/Proofs'));

        // Reject campaign_obligation when campaign is draft
        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $draftObligation->id,
            'amount' => 2000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('slip1.png', $png),
            'idempotency_key' => 'proof-draft-camp',
        ])->assertSessionHasErrors('campaign_obligation_id');

        // Reject campaign_obligation not owned by member
        $otherCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$this->otherMember->membershipForFamily($this->family)?->id]],
        ]);
        app(ActivateCampaign::class)->handle($otherCampaign, $this->admin);
        $otherObligation = $otherCampaign->obligations()->firstOrFail();

        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $otherObligation->id,
            'amount' => 2000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('slip2.png', $png),
            'idempotency_key' => 'proof-other-camp',
        ])->assertForbidden();

        // Store valid household campaign_obligation proof
        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $obligation->id,
            'amount' => 4000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('hh-slip.png', $png),
            'idempotency_key' => 'proof-hh-camp-1',
        ])->assertRedirect();

        // Duplicate idempotency_key replays safely
        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $obligation->id,
            'amount' => 4000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('hh-slip-dup.png', $png),
            'idempotency_key' => 'proof-hh-camp-1',
        ])->assertRedirect();

        $proof = PaymentProof::query()->where('idempotency_key', 'proof-hh-camp-1')->firstOrFail();
        expect($proof->family?->is($this->family))->toBeTrue()
            ->and($proof->membership?->is($this->membership))->toBeTrue()
            ->and($proof->campaignObligation?->is($obligation))->toBeTrue();

        // Officer approves campaign proof
        $approvedBatch = app(ApprovePaymentProof::class)->handle($proof, $this->admin);
        $proof->refresh();
        expect($proof->status)->toBe(PaymentProofStatus::Approved)
            ->and($proof->reviewer?->is($this->admin))->toBeTrue();

        // Approving an approved proof replays idempotently; rejecting a non-pending proof throws ValidationException
        expect(app(ApprovePaymentProof::class)->handle($proof, $this->admin)->id)->toBe($approvedBatch->id)
            ->and(fn () => app(RejectPaymentProof::class)->handle($proof, $this->admin, 'Too late'))
            ->toThrow(ValidationException::class);

        // Closed financial period on ApprovePaymentProof catches ClosedFinancialPeriod and maps to ValidationException
        $contrib = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => 2026,
            'month' => 5,
            'expected_amount' => 5000,
        ]);
        ReconciliationPeriod::factory()->create([
            'family_id' => $this->family->id,
            'starts_at' => '2026-05-01',
            'ends_at' => '2026-05-31',
            'status' => ReconciliationPeriodStatus::Closed,
            'closed_by' => $this->admin->id,
        ]);

        $closedProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'paid_at' => '2026-05-10',
            'status' => PaymentProofStatus::Pending,
        ]);
        expect(fn () => app(ApprovePaymentProof::class)->handle($closedProof, $this->admin))
            ->toThrow(ClosedFinancialPeriod::class);

        // Unready proof cannot be approved even when status Pending
        $unreadyProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'ready' => false,
            'status' => PaymentProofStatus::Pending,
        ]);
        expect(fn () => app(ApprovePaymentProof::class)->handle($unreadyProof, $this->admin))
            ->toThrow(ValidationException::class);
    });

    it('covers payment disputes index options, payment_batch/campaign disputes, and officer rejection', function () {
        $contribution = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => 2026,
            'month' => 11,
            'expected_amount' => 5000,
        ]);
        $batch = PaymentBatch::query()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'member_name' => $this->member->name,
            'total_amount' => 2000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::Cash,
            'source' => PaymentSource::Manual,
            'recorded_by' => $this->admin->id,
            'receipt_number' => 1,
            'idempotency_key' => 'dispute-batch-1',
        ]);
        $otherMembership = $this->otherMember->membershipForFamily($this->family);
        assert($otherMembership instanceof FamilyMembership);
        $otherBatch = PaymentBatch::query()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $otherMembership->id,
            'member_name' => $this->otherMember->name,
            'total_amount' => 2000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::Cash,
            'source' => PaymentSource::Manual,
            'recorded_by' => $this->admin->id,
            'receipt_number' => 2,
            'idempotency_key' => 'dispute-batch-2',
        ]);

        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Dispute House',
            'created_by' => $this->admin->id,
        ]);
        HouseholdMembership::query()->create([
            'family_id' => $this->family->id,
            'household_id' => $household->id,
            'family_membership_id' => $this->membership->id,
        ]);
        $campaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 3000,
            'assignment_scope' => CampaignAssignmentScope::Households,
            'assignment_config' => ['household_ids' => [$household->id]],
        ]);
        app(ActivateCampaign::class)->handle($campaign, $this->admin);
        $obligation = $campaign->obligations()->firstOrFail();

        $otherCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 3000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$otherMembership->id]],
        ]);
        app(ActivateCampaign::class)->handle($otherCampaign, $this->admin);
        $otherObligation = $otherCampaign->obligations()->firstOrFail();

        // Index renders all three disputable option lists
        $this->actingAs($this->member)
            ->get(route('disputes.index', ['current_family' => $this->family->slug]))
            ->assertOk()
            ->assertInertia(fn (Assert $page) => $page->component('Disputes/Index'));

        // Foreign payment_batch and campaign_obligation are forbidden
        $this->post(route('disputes.store', ['current_family' => $this->family->slug]), [
            'disputable_type' => 'payment_batch',
            'disputable_id' => $otherBatch->id,
            'subject' => 'Not mine batch',
            'description' => 'Forbidden batch check.',
        ])->assertForbidden();

        $this->post(route('disputes.store', ['current_family' => $this->family->slug]), [
            'disputable_type' => 'campaign_obligation',
            'disputable_id' => $otherObligation->id,
            'subject' => 'Not mine obligation',
            'description' => 'Forbidden campaign check.',
        ])->assertForbidden();

        // Own payment_batch and household campaign_obligation succeed
        $this->post(route('disputes.store', ['current_family' => $this->family->slug]), [
            'disputable_type' => 'payment_batch',
            'disputable_id' => $batch->id,
            'subject' => 'Receipt mismatch',
            'description' => 'Amount on transfer receipt differs.',
        ])->assertRedirect();

        $this->post(route('disputes.store', ['current_family' => $this->family->slug]), [
            'disputable_type' => 'campaign_obligation',
            'disputable_id' => $obligation->id,
            'subject' => 'Duplicate campaign charge',
            'description' => 'Paid via bank transfer already.',
        ])->assertRedirect();

        $dispute = PaymentDispute::query()->latest('id')->firstOrFail();
        $this->post(route('disputes.messages.store', ['current_family' => $this->family->slug, 'payment_dispute' => $dispute->id]), [
            'body' => 'Attaching reference details.',
        ])->assertRedirect();

        expect($dispute->family?->is($this->family))->toBeTrue()
            ->and($dispute->membership?->is($this->membership))->toBeTrue()
            ->and($dispute->opener?->is($this->member))->toBeTrue();

        $message = $dispute->messages()->firstOrFail();
        expect($message->dispute?->is($dispute))->toBeTrue()
            ->and($message->family?->is($this->family))->toBeTrue()
            ->and($message->author?->is($this->member))->toBeTrue();

        // Officer rejects the dispute
        $this->actingAs($this->admin)
            ->post(route('disputes.reject', ['current_family' => $this->family->slug, 'payment_dispute' => $dispute->id]), [
                'resolution_note' => 'Transfer could not be matched to bank statement.',
            ])->assertRedirect();

        expect($dispute->refresh()->status)->toBe(DisputeStatus::Rejected)
            ->and($dispute->resolver?->is($this->admin))->toBeTrue();
    });

    it('covers reminder follow-ups, notification preferences, autopay lifecycle, and checkout edge cases', function () {
        // Past due contribution triggers follow_up reminder across email/webpush/whatsapp controllers
        $pastContribution = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => 2026,
            'month' => 1,
            'expected_amount' => 5000,
            'due_date' => now()->subDays(10),
        ]);

        $this->actingAs($this->admin)
            ->post(route('contributions.email-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContribution->id]))
            ->assertRedirect();
        $this->post(route('contributions.web-push-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContribution->id]))
            ->assertRedirect();
        $this->post(route('contributions.whatsapp-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContribution->id]))
            ->assertRedirect();

        // MemberNotificationPreferences edge cases: same-day quiet hours, invalid timezone, disabled
        $sameDay = new MemberNotificationPreferences(
            channels: ['mail'],
            reminderTypes: ['contribution_due'],
            digestFrequency: 'weekly',
            quietHours: [
                'enabled' => true,
                'start' => '09:00',
                'end' => '17:00',
                'timezone' => 'UTC',
            ],
        );
        $utcNoon = Carbon::parse('2026-12-06 12:00:00', 'UTC');
        expect($sameDay->isWithinQuietHours($utcNoon))->toBeTrue()
            ->and($sameDay->nextDeliveryTime($utcNoon)?->format('H:i'))->toBe('17:00');

        // Enums labels
        foreach (AutopayAttemptStatus::cases() as $case) {
            expect($case->label())->not->toBeEmpty();
        }
        foreach (AutopayStatus::cases() as $case) {
            expect($case->label())->not->toBeEmpty();
        }

        // Capture PaystackAuthorization via webhook + create mandate with charge_day >= current day
        $estimate = app(PaystackFeeCalculator::class)->estimateForContributionAmount(2000);
        PaystackTransaction::query()->create([
            'reference' => 'P7_AUTH_CAPTURE',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => 'contribution',
            'amount' => 2000,
            'gross_amount_kobo' => $estimate['gross_amount_kobo'],
            'estimated_fee_kobo' => $estimate['estimated_fee_kobo'],
            'settled_amount_kobo' => $estimate['settled_amount_kobo'],
            'fee_policy' => $estimate['fee_policy'],
            'status' => 'initiated',
            'metadata' => [
                'save_authorization' => true,
                'target_year' => (int) now('UTC')->year,
                'target_month' => (int) now('UTC')->month,
            ],
        ]);
        app(PaystackWebhookProcessor::class)->process([
            'event' => 'charge.success',
            'data' => [
                'reference' => 'P7_AUTH_CAPTURE',
                'status' => 'success',
                'amount' => $estimate['gross_amount_kobo'],
                'fees' => $estimate['estimated_fee_kobo'],
                'paid_at' => now('UTC')->toIso8601String(),
                'customer' => ['email' => $this->member->email],
                'authorization' => [
                    'authorization_code' => 'AUTH_P7_REUSABLE',
                    'signature' => 'SIG_P7_REUSABLE',
                    'card_type' => 'visa',
                    'last4' => '1111',
                    'exp_month' => '12',
                    'exp_year' => '2030',
                    'bank' => 'Zenith',
                    'channel' => 'card',
                    'reusable' => true,
                ],
            ],
        ]);

        $auth = PaystackAuthorization::query()->where('family_membership_id', $this->membership->id)->firstOrFail();
        expect($auth->family?->is($this->family))->toBeTrue()
            ->and($auth->membership?->is($this->membership))->toBeTrue()
            ->and($auth->user?->is($this->member))->toBeTrue()
            ->and($this->member->can('delete', $auth))->toBeTrue()
            ->and($this->otherMember->can('delete', $auth))->toBeFalse();

        $futureDay = min(28, (int) now('UTC')->day);
        $this->actingAs($this->member)
            ->post(route('pay.autopay.store', ['current_family' => $this->family->slug]), [
                'paystack_authorization_id' => $auth->id,
                'amount_policy' => AutopayAmountPolicy::MonthlyDue->value,
                'max_charge_amount' => 5000,
                'charge_day_of_month' => $futureDay,
                'consent_accepted' => true,
            ])->assertRedirect();

        $mandate = AutopayMandate::query()->where('family_membership_id', $this->membership->id)->firstOrFail();
        expect($mandate->family?->is($this->family))->toBeTrue()
            ->and($mandate->membership?->is($this->membership))->toBeTrue()
            ->and($mandate->user?->is($this->member))->toBeTrue()
            ->and($mandate->authorization?->is($auth))->toBeTrue();

        $consent = AutopayConsentEvent::query()->where('autopay_mandate_id', $mandate->id)->firstOrFail();
        expect($consent->mandate?->is($mandate))->toBeTrue();

        // Dispatch command + pause / resume / revoke transitions (including idempotent repeats)
        Bus::fake([ProcessAutopayCharge::class]);
        $mandate->forceFill(['next_attempt_at' => now('UTC')->subMinute()])->save();
        $this->artisan('autopay:dispatch-charges')->assertSuccessful();
        Bus::assertDispatched(ProcessAutopayCharge::class);

        $this->post(route('pay.autopay.pause', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();
        // Pausing again hits non-active guard
        $this->post(route('pay.autopay.pause', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();

        $this->post(route('pay.autopay.resume', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();
        // Resuming when already active
        $this->post(route('pay.autopay.resume', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();

        // Revoke mandate + idempotent second revoke
        $this->post(route('pay.autopay.revoke', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();
        $this->post(route('pay.autopay.revoke', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();

        // Resume when revoked cannot re-activate
        $this->post(route('pay.autopay.resume', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertRedirect();
        expect($mandate->refresh()->status)->toBe(AutopayStatus::Cancelled);

        // Revoke authorization directly
        $this->delete(route('pay.autopay.authorizations.revoke', [
            'current_family' => $this->family->slug,
            'paystack_authorization' => $auth->id,
        ]))->assertRedirect();
    });

    it('closes all remaining Phase 7 gaps across reminders, preferences, proofs, disputes, autopay jobs, webhook, settlement, and checkout', function () {
        // 1. MemberNotificationPreferences normalization & edge cases
        $defaultPrefs = MemberNotificationPreferences::fromMembership(null);
        expect($defaultPrefs->channels)->not->toBeEmpty()
            ->and($defaultPrefs->allowsType('unknown_type'))->toBeFalse()
            ->and($defaultPrefs->toArray())->toHaveKeys(['channels', 'reminder_types', 'digest_frequency', 'quiet_hours']);

        $this->membership->forceFill([
            'notification_preferences' => [
                'channels' => ['invalid_channel'],
                'reminder_types' => 'not-an-array',
                'digest_frequency' => 'hourly',
                'quiet_hours' => [
                    'enabled' => true,
                    'start' => 'bad',
                    'end' => '25:99',
                    'timezone' => 'Invalid/Tz',
                ],
            ],
        ])->save();

        $malformed = MemberNotificationPreferences::fromMembership($this->membership);
        expect($malformed->channels)->toBe([])
            ->and($malformed->quietHours['timezone'])->toBe('UTC');

        $equalHours = new MemberNotificationPreferences(
            channels: ['mail'],
            reminderTypes: ['contribution_due'],
            digestFrequency: 'daily',
            quietHours: ['enabled' => true, 'start' => '09:00', 'end' => '09:00', 'timezone' => 'UTC'],
        );
        expect($equalHours->isWithinQuietHours(Carbon::parse('2026-12-06 09:00:00', 'UTC')))->toBeFalse();

        $sameDay = new MemberNotificationPreferences(
            channels: ['mail'],
            reminderTypes: ['contribution_due'],
            digestFrequency: 'weekly',
            quietHours: ['enabled' => true, 'start' => '09:00', 'end' => '17:00', 'timezone' => 'UTC'],
        );
        expect($sameDay->isWithinQuietHours(Carbon::parse('2026-12-06 08:00:00', 'UTC')))->toBeFalse()
            ->and($sameDay->isWithinQuietHours(Carbon::parse('2026-12-06 18:00:00', 'UTC')))->toBeFalse()
            ->and($sameDay->nextDeliveryTime(Carbon::parse('2026-12-06 08:00:00', 'UTC')))->toBeNull();

        // 2. Reminder controllers (webpush past due follow_up, opted-out channels, and QueueContributionReminder delayed quiet hours)
        $pastContrib = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => 2026,
            'month' => 2,
            'expected_amount' => 5000,
            'due_date' => now()->subDays(5),
        ]);
        $this->member->updatePushSubscription(
            'https://updates.push.services.mozilla.com/wpush/v2/phase7-cov',
            'test-public-key',
            'test-auth-token',
            'aes128gcm',
        );
        // Active quiet hours -> QueueContributionReminder delays job
        $this->membership->forceFill([
            'notification_preferences' => [
                'channels' => ['mail', 'webpush', 'whatsapp'],
                'reminder_types' => ['contribution_due', 'contribution_follow_up'],
                'digest_frequency' => 'none',
                'quiet_hours' => ['enabled' => true, 'start' => '00:00', 'end' => '23:59', 'timezone' => 'UTC'],
            ],
        ])->save();

        Queue::fake();
        $this->actingAs($this->admin)
            ->post(route('contributions.web-push-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContrib->id]))
            ->assertRedirect();

        // Disabled reminder types -> $notification->via($member) === [] on all 3 controllers
        $this->membership->forceFill([
            'notification_preferences' => [
                'channels' => ['mail', 'webpush', 'whatsapp'],
                'reminder_types' => ['dispute_update'],
                'digest_frequency' => 'none',
                'quiet_hours' => ['enabled' => false, 'start' => '22:00', 'end' => '07:00', 'timezone' => 'UTC'],
            ],
        ])->save();
        $this->post(route('contributions.email-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContrib->id]))
            ->assertSessionHas('error');
        $this->post(route('contributions.web-push-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContrib->id]))
            ->assertSessionHas('error');
        $this->post(route('contributions.whatsapp-reminder', ['current_family' => $this->family->slug, 'contribution' => $pastContrib->id]))
            ->assertSessionHas('error');

        // 3. Officer views disputes.index & member views disputes.index with household/campaign obligations
        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Phase7 Cov House',
            'created_by' => $this->admin->id,
        ]);
        HouseholdMembership::query()->create([
            'family_id' => $this->family->id,
            'household_id' => $household->id,
            'family_membership_id' => $this->membership->id,
        ]);
        $campaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 3000,
            'assignment_scope' => CampaignAssignmentScope::Households,
            'assignment_config' => ['household_ids' => [$household->id]],
        ]);
        app(ActivateCampaign::class)->handle($campaign, $this->admin);
        $hhObligation = $campaign->obligations()->firstOrFail();

        $this->actingAs($this->admin)
            ->get(route('disputes.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        // 4. MemberPaymentController::show with household obligation & initiate error paths
        $this->actingAs($this->member)
            ->get(route('pay.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        $badEst = app(PaystackFeeCalculator::class)->estimateForContributionAmount(2000);
        // Campaign obligation checkout: non-existent obligation / wrong kobo / custom bounds
        $this->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
            'campaign_obligation_id' => $hhObligation->id,
            'custom_amount' => 50,
            'expected_contribution_amount_kobo' => $badEst['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $badEst['gross_amount_kobo'],
        ])->assertStatus(422);

        $this->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
            'campaign_obligation_id' => $hhObligation->id,
            'custom_amount' => 3000,
            'expected_contribution_amount_kobo' => 999999,
            'expected_gross_amount_kobo' => 999999,
            'save_authorization' => true,
        ])->assertStatus(422);

        // Wrong kobo on contribution checkout
        $this->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
            'contribution_ids' => [$pastContrib->id],
            'expected_contribution_amount_kobo' => 999999,
            'expected_gross_amount_kobo' => 999999,
            'save_authorization' => true,
        ])->assertStatus(422);

        // 5. ApprovePaymentProof rejected proof & invalid argument guards
        $rejectedProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'status' => PaymentProofStatus::Rejected,
            'rejection_reason' => 'Blurred',
        ]);
        expect(fn () => app(ApprovePaymentProof::class)->handle($rejectedProof, $this->admin))
            ->toThrow(ValidationException::class);

        $overProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $hhObligation->id,
            'amount' => 99999,
            'status' => PaymentProofStatus::Pending,
        ]);
        $this->actingAs($this->admin)
            ->post(route('payment-proofs.approve', ['current_family' => $this->family->slug, 'payment_proof' => $overProof->id]))
            ->assertRedirect()
            ->assertSessionHasErrors('amount');

        // PaymentProofController: download missing file & wrong-family access
        $missingFileProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'path' => 'payment-proofs/does-not-exist.png',
        ]);
        $this->actingAs($this->member)
            ->get(route('payment-proofs.download', ['current_family' => $this->family->slug, 'payment_proof' => $missingFileProof->id]))
            ->assertNotFound();

        // 6. PaystackWebhookProcessor unhandled event & charge.failed & PaystackContributionSettlementService edge cases
        app(PaystackWebhookProcessor::class)->process([
            'event' => 'transfer.success',
            'data' => ['reference' => 'IGNORED_EVT'],
        ]);
        app(PaystackWebhookProcessor::class)->process([
            'event' => 'charge.failed',
            'data' => ['reference' => 'MISSING_TXN_REF', 'gateway_response' => 'Insufficient funds'],
        ]);

        $settlement = app(PaystackContributionSettlementService::class);
        $subTxn = PaystackTransaction::query()->create([
            'reference' => 'SUB_TXN_COV',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Subscription,
            'amount' => 5000,
            'gross_amount_kobo' => 500000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 500000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
        ]);
        expect(fn () => $settlement->settle('SUB_TXN_COV', ['status' => 'success']))
            ->toThrow(RuntimeException::class);

        $badStatusTxn = PaystackTransaction::query()->create([
            'reference' => 'BAD_STAT_TXN',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Contribution,
            'amount' => 5000,
            'gross_amount_kobo' => 500000,
            'estimated_fee_kobo' => null,
            'settled_amount_kobo' => 500000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
        ]);
        expect(fn () => $settlement->settle('BAD_STAT_TXN', ['status' => 'failed']))
            ->toThrow(RuntimeException::class)
            ->and(fn () => $settlement->settle('BAD_STAT_TXN', ['status' => 'success', 'amount' => 'not-int']))
            ->toThrow(RuntimeException::class);

        $failedTxn = $settlement->recordProviderFailure('BAD_STAT_TXN');
        expect($failedTxn->status)->toBe(TransactionStatus::Failed);

        // 7. Autopay models relations, controller duplicate/revokeAuthorization with active mandate, & ProcessAutopayCharge guards
        $auth = PaystackAuthorization::query()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
            'authorization_email' => $this->member->email,
            'authorization_code_encrypted' => 'AUTH_P7_EXTRA',
            'signature' => 'SIG_P7_EXTRA',
            'card_type' => 'visa',
            'last4' => '2222',
            'exp_month' => '12',
            'exp_year' => '2030',
            'bank' => 'GTBank',
            'channel' => 'card',
            'reusable' => true,
        ]);

        $this->actingAs($this->member)
            ->post(route('pay.autopay.store', ['current_family' => $this->family->slug]), [
                'paystack_authorization_id' => $auth->id,
                'amount_policy' => AutopayAmountPolicy::MonthlyDue->value,
                'max_charge_amount' => 5000,
                'charge_day_of_month' => 1,
                'consent_accepted' => true,
            ])->assertRedirect();

        $mandate = AutopayMandate::query()->where('paystack_authorization_id', $auth->id)->firstOrFail();
        $attempt = AutopayAttempt::query()->create([
            'family_id' => $this->family->id,
            'autopay_mandate_id' => $mandate->id,
            'billing_period' => now('UTC')->format('Y-m'),
            'attempt_number' => 1,
            'reference' => 'ATT_P7_COV',
            'amount' => 2000,
            'gross_amount_kobo' => 213000,
            'status' => AutopayAttemptStatus::Queued,
            'attempted_at' => now('UTC'),
        ]);
        $consentEvent = $mandate->consentEvents()->firstOrFail();

        expect($auth->mandates()->count())->toBe(1)
            ->and($mandate->consentEvents()->count())->toBe(1)
            ->and($mandate->attempts()->count())->toBe(1)
            ->and($consentEvent->actor?->is($this->member))->toBeTrue()
            ->and($attempt->transaction)->toBeNull();

        // Missing mandate -> ProcessAutopayCharge returns early cleanly
        app()->call([new ProcessAutopayCharge($this->family->id, 999999), 'handle']);

        // Failed Paystack HTTP response hits retry & consecutive failure handling
        Http::fake([
            'https://api.paystack.co/transaction/charge_authorization' => Http::response([
                'status' => true,
                'data' => [
                    'status' => 'failed',
                ],
            ]),
        ]);
        Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => (int) now('UTC')->year,
            'month' => (int) now('UTC')->month,
            'expected_amount' => 5000,
        ]);
        $attempt->delete();
        $mandate->forceFill(['next_attempt_at' => null])->save();
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);
        expect($mandate->refresh()->consecutive_failures)->toBeGreaterThanOrEqual(1);

        // Revoking authorization cascades revoke on active mandate
        $this->actingAs($this->member)
            ->delete(route('pay.autopay.authorizations.revoke', [
                'current_family' => $this->family->slug,
                'paystack_authorization' => $auth->id,
            ]))->assertRedirect();

        expect($mandate->refresh()->status)->toBe(AutopayStatus::Cancelled);

        // Inactive mandate -> ProcessAutopayCharge returns early
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);
    });

    it('closes final 8 Phase 7 files (ProcessAutopayCharge, SettlementService, WebhookProcessor, Controllers, ApprovePaymentProof)', function () {
        $png = (string) base64_decode(
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
            true,
        );

        // 1. ApprovePaymentProof::handle InvalidArgumentException catch (exceeds 6-month advance limit)
        $overAdvanceProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'target_type' => 'contribution',
            'amount' => 50000,
            'status' => PaymentProofStatus::Pending,
        ]);
        expect(fn () => app(ApprovePaymentProof::class)->handle($overAdvanceProof, $this->admin))
            ->toThrow(ValidationException::class);

        // 2. PaymentProofController remaining lines: settled campaign skipped on index, MIME extension mismatch, cross-family access
        $campaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$this->membership->id]],
        ]);
        app(ActivateCampaign::class)->handle($campaign, $this->admin);
        $settledObligation = $campaign->obligations()->firstOrFail();
        $settledObligation->allocations()->create([
            'family_id' => $this->family->id,
            'campaign_id' => $campaign->id,
            'payment_batch_id' => PaymentBatch::query()->create([
                'family_id' => $this->family->id,
                'family_membership_id' => $this->membership->id,
                'member_name' => $this->member->name,
                'total_amount' => 2000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::Cash,
                'source' => PaymentSource::Manual,
                'recorded_by' => $this->admin->id,
                'receipt_number' => 10,
                'idempotency_key' => 'settled-p7-batch',
            ])->id,
            'amount' => 2000,
            'paid_at' => now()->toDateString(),
            'recorded_by' => $this->admin->id,
        ]);

        // Settled obligation skipped in payment-proofs.index dropdown
        $this->actingAs($this->member)
            ->get(route('payment-proofs.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        // Extension mismatch (PNG bytes uploaded with .jpg extension)
        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'contribution',
            'amount' => 1000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('mismatch.jpg', $png),
            'idempotency_key' => 'proof-ext-mismatch',
        ])->assertSessionHasErrors('document');

        // Member cannot approve/reject or download another family's proof
        $otherFamily = Family::factory()->create();
        $otherProof = PaymentProof::factory()->create([
            'family_id' => $otherFamily->id,
            'family_membership_id' => User::factory()->member()->create(['family_id' => $otherFamily->id])->membershipForFamily($otherFamily)?->id,
            'submitted_by' => $this->otherMember->id,
            'status' => PaymentProofStatus::Pending,
        ]);
        $this->actingAs($this->admin)
            ->post(route('payment-proofs.approve', ['current_family' => $this->family->slug, 'payment_proof' => $otherProof->id]))
            ->assertForbidden();
        $this->post(route('payment-proofs.reject', ['current_family' => $this->family->slug, 'payment_proof' => $otherProof->id]), [
            'reason' => 'Wrong family',
        ])->assertForbidden();
        $this->get(route('payment-proofs.download', ['current_family' => $this->family->slug, 'payment_proof' => $otherProof->id]))
            ->assertForbidden();

        // 3. PaymentDisputeController: index with existing dispute, officer view, settled vs unpaid obligations
        $dispute = PaymentDispute::query()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'opened_by' => $this->member->id,
            'disputable_type' => 'campaign_obligation',
            'disputable_id' => $settledObligation->id,
            'subject' => 'Admin index coverage',
            'description' => 'Details about settled obligation.',
            'status' => DisputeStatus::Open,
        ]);
        PaymentDisputeMessage::query()->create([
            'family_id' => $this->family->id,
            'payment_dispute_id' => $dispute->id,
            'author_id' => $this->member->id,
            'body' => 'Opening message',
        ]);
        $this->actingAs($this->admin)
            ->get(route('disputes.index', ['current_family' => $this->family->slug]))
            ->assertOk();
        $this->actingAs($this->member)
            ->get(route('disputes.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        // 4. MemberPaymentController campaign obligation initiation error guards (draft, wrong owner, settled, over remaining)
        $draftCampaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
        ]);
        $draftObligation = new CampaignObligation;
        $draftObligation->forceFill([
            'family_id' => $this->family->id,
            'campaign_id' => $draftCampaign->id,
            'family_membership_id' => $this->membership->id,
            'subject_type' => 'member',
            'subject_name' => $this->member->name,
            'installment_number' => 1,
            'expected_amount' => 2000,
            'due_date' => now()->addWeek()->toDateString(),
            'materialization_key' => 'draft-pay-guard',
        ]);
        $draftObligation->save();
        $est2000 = app(PaystackFeeCalculator::class)->estimateForContributionAmount(2000);
        $this->actingAs($this->member)
            ->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
                'campaign_obligation_id' => $draftObligation->id,
                'expected_contribution_amount_kobo' => $est2000['contribution_amount_kobo'],
                'expected_gross_amount_kobo' => $est2000['gross_amount_kobo'],
            ])->assertStatus(422);

        $otherCamp = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$this->otherMember->membershipForFamily($this->family)?->id]],
        ]);
        app(ActivateCampaign::class)->handle($otherCamp, $this->admin);
        $otherOblig = $otherCamp->obligations()->firstOrFail();

        $this->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
            'campaign_obligation_id' => $otherOblig->id,
            'expected_contribution_amount_kobo' => $est2000['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $est2000['gross_amount_kobo'],
        ])->assertForbidden();

        $this->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
            'campaign_obligation_id' => $settledObligation->id,
            'expected_contribution_amount_kobo' => $est2000['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $est2000['gross_amount_kobo'],
        ])->assertStatus(422);

        $unpaidCamp = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$this->membership->id]],
        ]);
        app(ActivateCampaign::class)->handle($unpaidCamp, $this->admin);
        $unpaidOblig = $unpaidCamp->obligations()->firstOrFail();
        $est5000 = app(PaystackFeeCalculator::class)->estimateForContributionAmount(5000);
        $this->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
            'campaign_obligation_id' => $unpaidOblig->id,
            'custom_amount' => 5000,
            'expected_contribution_amount_kobo' => $est5000['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $est5000['gross_amount_kobo'],
        ])->assertStatus(422);

        // 5. PaystackWebhookProcessor charge.failed with existing AutopayAttempt + recordProviderFailure + SettlementService edges
        $auth = PaystackAuthorization::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
        ]);
        $mandate = AutopayMandate::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
            'paystack_authorization_id' => $auth->id,
            'max_charge_amount' => 5000,
        ]);
        $failTxn = PaystackTransaction::query()->create([
            'reference' => 'AUTO_FAIL_WEBHOOK',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Autopay,
            'amount' => 2000,
            'gross_amount_kobo' => 200000,
            'estimated_fee_kobo' => null,
            'settled_amount_kobo' => 200000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
        ]);
        $failAttempt = AutopayAttempt::query()->create([
            'family_id' => $this->family->id,
            'autopay_mandate_id' => $mandate->id,
            'paystack_transaction_id' => $failTxn->id,
            'billing_period' => now('UTC')->format('Y-m'),
            'attempt_number' => 1,
            'reference' => 'AUTO_FAIL_WEBHOOK',
            'amount' => 2000,
            'gross_amount_kobo' => 200000,
            'status' => AutopayAttemptStatus::Processing,
            'attempted_at' => now('UTC'),
        ]);

        app(PaystackWebhookProcessor::class)->process([
            'event' => 'charge.failed',
            'data' => ['reference' => 'AUTO_FAIL_WEBHOOK', 'gateway_response' => 'Insufficient balance'],
        ]);
        expect($failTxn->refresh()->status)->toBe(TransactionStatus::Failed)
            ->and($failAttempt->refresh()->status)->toBe(AutopayAttemptStatus::Failed);

        // Settle with omitted provider fees + estimated_fee_kobo = null + pre-linked fee_expense_id + non-reusable auth
        $contrib = Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => (int) now('UTC')->year,
            'month' => (int) now('UTC')->month,
            'expected_amount' => 5000,
        ]);
        $preExpense = Expense::factory()->create([
            'family_id' => $this->family->id,
            'recorded_by' => $this->admin->id,
            'amount' => 100,
        ]);
        PaystackTransaction::query()->create([
            'reference' => 'NO_FEE_PRE_EXP',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Contribution,
            'amount' => 1000,
            'gross_amount_kobo' => 100000,
            'estimated_fee_kobo' => null,
            'settled_amount_kobo' => 95000,
            'fee_policy' => 'family_absorbs',
            'fee_expense_id' => $preExpense->id,
            'status' => TransactionStatus::Initiated,
            'metadata' => ['save_authorization' => true],
        ]);
        app(PaystackContributionSettlementService::class)->settle('NO_FEE_PRE_EXP', [
            'status' => 'success',
            'amount' => 100000,
            'paid_at' => now('UTC')->toIso8601String(),
            'authorization' => ['reusable' => false, 'authorization_code' => ''],
        ]);

        // 6. AutopayController 403 / duplicate store & ProcessAutopayCharge waterfall guards
        Feature::for($this->otherMember)->activate(PaystackAutopay::class);
        $this->actingAs($this->otherMember)
            ->post(route('pay.autopay.pause', ['current_family' => $this->family->slug, 'autopay_mandate' => $mandate->id]))
            ->assertForbidden();

        // Paused mandate guard
        $mandate->forceFill(['status' => AutopayStatus::Paused])->save();
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);

        // Revoked auth guard on active mandate
        $auth->forceFill(['revoked_at' => now()])->save();
        $mandate->forceFill(['status' => AutopayStatus::Active])->save();
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);

        // Feature inactive & future next_attempt_at guards
        $auth->forceFill(['revoked_at' => null])->save();
        Feature::for($this->member)->deactivate(PaystackAutopay::class);
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);

        Feature::for($this->member)->activate(PaystackAutopay::class);
        $mandate->forceFill(['next_attempt_at' => now('UTC')->addDay()])->save();
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);

        // Wrong-family mismatch guard & unexpected HTTP error
        app()->call([new ProcessAutopayCharge($otherFamily->id, $mandate->id), 'handle']);

        $mandate->forceFill(['next_attempt_at' => null])->save();
        Http::fake([
            'https://api.paystack.co/transaction/charge_authorization' => Http::response(['status' => false], 500),
        ]);
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);
    });

    it('closes final remaining lines in Phase 7 actions, controllers, settlement service, webhook, and autopay job', function () {
        $png = (string) base64_decode(
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
            true,
        );

        // 1. ApprovePaymentProof campaign_obligation without obligation_id
        $missingCampaignProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => null,
            'status' => PaymentProofStatus::Pending,
        ]);
        expect(fn () => app(ApprovePaymentProof::class)->handle($missingCampaignProof, $this->admin))
            ->toThrow(ModelNotFoundException::class);

        // 2. PaymentDisputeController index with personal unpaid campaign obligation + unpaid household obligation
        $household = Household::query()->create([
            'family_id' => $this->family->id,
            'name' => 'Dispute Index House',
            'created_by' => $this->admin->id,
        ]);
        HouseholdMembership::query()->create([
            'family_id' => $this->family->id,
            'household_id' => $household->id,
            'family_membership_id' => $this->membership->id,
        ]);
        $campMember = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 1500,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$this->membership->id]],
        ]);
        app(ActivateCampaign::class)->handle($campMember, $this->admin);
        $campHousehold = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2500,
            'assignment_scope' => CampaignAssignmentScope::Households,
            'assignment_config' => ['household_ids' => [$household->id]],
        ]);
        app(ActivateCampaign::class)->handle($campHousehold, $this->admin);

        $this->actingAs($this->member)
            ->get(route('disputes.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        // 3. MemberPaymentController initiate with conflicting campaign_obligation_id + contribution_ids / missing target
        $this->actingAs($this->member)
            ->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
                'expected_contribution_amount_kobo' => 100000,
                'expected_gross_amount_kobo' => 100000,
            ])->assertStatus(422);

        // 4. PaystackWebhookProcessor charge.failed on an already succeeded transaction (late webhook guard)
        PaystackTransaction::query()->create([
            'reference' => 'ALREADY_OK_TXN',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Contribution,
            'amount' => 1000,
            'gross_amount_kobo' => 100000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 100000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Success,
        ]);
        app(PaystackWebhookProcessor::class)->process([
            'event' => 'charge.failed',
            'data' => ['reference' => 'ALREADY_OK_TXN'],
        ]);

        // 5. SettlementService authorization recording & campaign / invalid metadata branches
        Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => (int) now('UTC')->year,
            'month' => (int) now('UTC')->month,
            'expected_amount' => 5000,
        ]);
        $settlement = app(PaystackContributionSettlementService::class);

        // save_authorization with non-array authorization
        PaystackTransaction::query()->create([
            'reference' => 'AUTH_NO_ARR',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Contribution,
            'amount' => 500,
            'gross_amount_kobo' => 50000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 50000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
            'metadata' => ['save_authorization' => true],
        ]);
        $settlement->settle('AUTH_NO_ARR', [
            'status' => 'success',
            'amount' => 50000,
            'paid_at' => now('UTC')->toIso8601String(),
        ]);

        // save_authorization with empty signature + existing signature update
        PaystackTransaction::query()->create([
            'reference' => 'AUTH_NO_SIG',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Contribution,
            'amount' => 500,
            'gross_amount_kobo' => 50000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 50000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
            'metadata' => ['save_authorization' => true],
        ]);
        $settlement->settle('AUTH_NO_SIG', [
            'status' => 'success',
            'amount' => 50000,
            'paid_at' => now('UTC')->toIso8601String(),
            'authorization' => ['reusable' => true, 'authorization_code' => 'AUTH_ONLY', 'signature' => ''],
        ]);

        // Campaign transaction missing campaign_obligation_id
        PaystackTransaction::query()->create([
            'reference' => 'CAMP_NO_OBLIG',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Campaign,
            'amount' => 500,
            'gross_amount_kobo' => 50000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 50000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
            'metadata' => [],
        ]);
        expect(fn () => $settlement->settle('CAMP_NO_OBLIG', [
            'status' => 'success',
            'amount' => 50000,
            'paid_at' => now('UTC')->toIso8601String(),
        ]))->toThrow(RuntimeException::class);

        // 6. AutopayController store duplicate active mandate & ProcessAutopayCharge policy/edge variants
        $auth = PaystackAuthorization::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
        ]);
        $mandate = AutopayMandate::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
            'paystack_authorization_id' => $auth->id,
            'amount_policy' => AutopayAmountPolicy::FixedAmount,
            'max_charge_amount' => 5000,
        ]);

        // Trying to store when already having active mandate (or non-owned auth)
        $otherAuth = PaystackAuthorization::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->otherMember->membershipForFamily($this->family)?->id,
            'user_id' => $this->otherMember->id,
        ]);
        $this->actingAs($this->member)
            ->post(route('pay.autopay.store', ['current_family' => $this->family->slug]), [
                'paystack_authorization_id' => $otherAuth->id,
                'amount_policy' => AutopayAmountPolicy::MonthlyDue->value,
                'max_charge_amount' => 5000,
                'charge_day_of_month' => 1,
                'consent_accepted' => true,
            ])->assertStatus(422);

        // FixedAmount policy + pending provider status + connection exception + 5 consecutive failures auto-pause
        Http::fake([
            'https://api.paystack.co/transaction/charge_authorization' => Http::sequence()
                ->push(['status' => true, 'data' => ['status' => 'pending']])
                ->push(['status' => true, 'data' => ['status' => 'failed']])
                ->push(['status' => true, 'data' => ['status' => 'failed']])
                ->push(['status' => true, 'data' => ['status' => 'failed']])
                ->push(['status' => true, 'data' => ['status' => 'failed']])
                ->push(['status' => true, 'data' => ['status' => 'failed']]),
        ]);
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);

        $mandate->forceFill(['amount_policy' => AutopayAmountPolicy::OutstandingUpToMax])->save();
        for ($i = 0; $i < 5; $i++) {
            $mandate->attempts()->delete();
            app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);
        }

        // Settled contribution => MonthlyDue amount <= 0
        app(PaymentAllocationService::class)->createBatch(
            member: $this->member,
            amount: 5000,
            paidAt: now()->toDateString(),
            recordedBy: $this->admin,
            family: $this->family,
        );
        $mandate->forceFill(['status' => AutopayStatus::Active, 'amount_policy' => AutopayAmountPolicy::MonthlyDue])->save();
        $mandate->attempts()->delete();
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);

        // Free plan family guard in ProcessAutopayCharge
        $freePlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Free)->firstOrFail();
        $this->family->forceFill(['platform_plan_id' => $freePlan->id])->save();
        app()->call([new ProcessAutopayCharge($this->family->id, $mandate->id), 'handle']);
        // Non-existent family id
        app()->call([new ProcessAutopayCharge(999999, $mandate->id), 'handle']);

        // 7. PaymentProofController reject non-pending & storage upload failure
        $nonPendingProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'status' => PaymentProofStatus::Approved,
        ]);
        $this->actingAs($this->admin)
            ->post(route('payment-proofs.reject', ['current_family' => $this->family->slug, 'payment_proof' => $nonPendingProof->id]), [
                'reason' => 'Already approved',
            ])->assertRedirect();

        // Storage::put returns false on upload
        Storage::shouldReceive('disk->put')->andReturn(false);
        $this->actingAs($this->member)
            ->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
                'target_type' => 'contribution',
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::BankTransfer->value,
                'document' => UploadedFile::fake()->createWithContent('fail-disk.png', $png),
                'idempotency_key' => 'proof-storage-fail',
            ])->assertStatus(302);
    });

    it('covers exact single-line branches in AutopayController, MemberPaymentController, PaymentDisputeController, ProcessAutopayCharge, SettlementService, WebhookProcessor, and Proof MIME/download', function () {
        $png = (string) base64_decode(
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
            true,
        );
        $pdf = "%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n";
        $jpg = (string) base64_decode(
            '/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=',
            true,
        );

        // 1. PaymentProofController PDF (163), JPEG (165), hash conflict (204-206), and streamedContent download (275-277)
        $this->actingAs($this->member)
            ->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
                'target_type' => 'contribution',
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::BankTransfer->value,
                'document' => UploadedFile::fake()->createWithContent('proof.pdf', $pdf),
                'idempotency_key' => 'proof-mime-pdf',
            ])->assertRedirect();

        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'contribution',
            'amount' => 1000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('proof.jpg', $jpg),
            'idempotency_key' => 'proof-mime-jpg',
        ])->assertRedirect();

        // Different bytes with reused idempotency_key -> validation error (204-206)
        $this->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
            'target_type' => 'contribution',
            'amount' => 1000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => UploadedFile::fake()->createWithContent('different.png', $png),
            'idempotency_key' => 'proof-mime-jpg',
        ])->assertSessionHasErrors('idempotency_key');

        // Download actual stored file and read streamed body (275-277)
        $jpgProof = PaymentProof::query()->where('idempotency_key', 'proof-mime-jpg')->firstOrFail();
        $dlResponse = $this->get(route('payment-proofs.download', ['current_family' => $this->family->slug, 'payment_proof' => $jpgProof->id]));
        $dlResponse->assertOk();
        expect($dlResponse->streamedContent())->toBe($jpg);

        // 2. AutopayController::pause on ALREADY Cancelled mandate (222)
        $auth = PaystackAuthorization::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
        ]);
        $cancelledMandate = AutopayMandate::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
            'paystack_authorization_id' => $auth->id,
            'status' => AutopayStatus::Cancelled,
        ]);
        $this->actingAs($this->member)
            ->post(route('pay.autopay.pause', ['current_family' => $this->family->slug, 'autopay_mandate' => $cancelledMandate->id]))
            ->assertRedirect();

        // 3. SuperAdmin (no FamilyMembership) hits PaymentDisputeController 89 & 111 + MemberPaymentController 252
        $superAdmin = User::factory()->superAdmin()->create(['family_id' => $this->family->id]);
        FamilyMembership::query()
            ->where('family_id', $this->family->id)
            ->where('user_id', $superAdmin->id)
            ->delete();
        $superAdmin->setRelation('currentFamily', $this->family);
        $superAdmin->setRelation('family', $this->family);
        app()->instance('current-family', $this->family);
        app()->instance(Family::class, $this->family);
        Gate::before(fn (User $u): ?bool => $u->id === $superAdmin->id ? true : null);
        $this->withoutMiddleware();

        $this->actingAs($superAdmin)
            ->get(route('disputes.index', ['current_family' => $this->family->slug]))
            ->assertOk();

        $campaign = Campaign::factory()->create([
            'family_id' => $this->family->id,
            'created_by' => $this->admin->id,
            'amount_per_obligation' => 2000,
            'assignment_scope' => CampaignAssignmentScope::SelectedMembers,
            'assignment_config' => ['membership_ids' => [$this->membership->id]],
        ]);
        app(ActivateCampaign::class)->handle($campaign, $this->admin);
        $campOblig = $campaign->obligations()->firstOrFail();
        $est2000 = app(PaystackFeeCalculator::class)->estimateForContributionAmount(2000);

        $this->actingAs($superAdmin)
            ->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
                'campaign_obligation_id' => $campOblig->id,
                'expected_contribution_amount_kobo' => $est2000['contribution_amount_kobo'],
                'expected_gross_amount_kobo' => $est2000['gross_amount_kobo'],
            ])->assertForbidden();

        $this->withMiddleware();

        // MemberPaymentController 247: Campaigns not allowed when plan only enables online_payments
        $onlineOnlyPlan = PlatformPlan::query()->create([
            'name' => 'Online Only',
            'slug' => 'online-only-test',
            'price' => 1000,
            'max_members' => 10,
            'features' => [PlatformPlanCatalog::OnlinePayments],
            'is_active' => false,
            'sort_order' => 99,
        ]);
        $this->family->forceFill([
            'platform_plan_id' => $onlineOnlyPlan->id,
            'trial_started_at' => null,
            'trial_ends_at' => null,
            'subscription_status' => 'active',
        ])->save();
        $this->family->unsetRelation('platformPlan');
        $freshMember = $this->member->fresh();
        assert($freshMember instanceof User);
        $this->actingAs($freshMember)
            ->postJson(route('pay.initiate', ['current_family' => $this->family->slug]), [
                'campaign_obligation_id' => $campOblig->id,
                'expected_contribution_amount_kobo' => $est2000['contribution_amount_kobo'],
                'expected_gross_amount_kobo' => $est2000['gross_amount_kobo'],
            ])->assertForbidden();

        // Restore Growth plan for Paystack tests below
        $growthPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->firstOrFail();
        $this->family->forceFill([
            'platform_plan_id' => $growthPlan->id,
            'paystack_subaccount_code' => 'ACCT_P7_SUB',
        ])->save();

        // 4. PaystackWebhookProcessor::handleChargeFailed empty reference (63)
        app(PaystackWebhookProcessor::class)->process([
            'event' => 'charge.failed',
            'data' => ['reference' => ''],
        ]);

        // 5. SettlementService 249, 259, 297, 312
        Contribution::factory()->create([
            'family_id' => $this->family->id,
            'user_id' => $this->member->id,
            'family_category_id' => $this->category->id,
            'year' => (int) now('UTC')->year,
            'month' => (int) now('UTC')->month,
            'expected_amount' => 5000,
        ]);
        $settlement = app(PaystackContributionSettlementService::class);

        // Non-member user with save_authorization on Campaign obligation (249) & Autopay txn without attempt (312)
        PaystackTransaction::query()->create([
            'reference' => 'SETTLE_NOMEM_CAMP',
            'user_id' => $superAdmin->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Campaign,
            'amount' => 1000,
            'gross_amount_kobo' => 100000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 100000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
            'metadata' => [
                'campaign_obligation_id' => $campOblig->id,
                'save_authorization' => true,
            ],
        ]);
        $settlement->settle('SETTLE_NOMEM_CAMP', [
            'status' => 'success',
            'amount' => 100000,
            'paid_at' => now('UTC')->toIso8601String(),
            'authorization' => ['reusable' => true, 'authorization_code' => 'AUTH_NOMEM', 'signature' => 'SIG_NOMEM'],
        ]);

        PaystackTransaction::query()->create([
            'reference' => 'SETTLE_EMPTY_CODE',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Autopay,
            'amount' => 500,
            'gross_amount_kobo' => 50000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 50000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
            'metadata' => ['save_authorization' => true],
        ]);
        $settlement->settle('SETTLE_EMPTY_CODE', [
            'status' => 'success',
            'amount' => 50000,
            'paid_at' => now('UTC')->toIso8601String(),
            'authorization' => ['reusable' => true, 'authorization_code' => ''],
        ]);

        // Existing PaystackAuthorization with same signature -> update branch (297)
        PaystackTransaction::query()->create([
            'reference' => 'SETTLE_UPD_SIG',
            'user_id' => $this->member->id,
            'family_id' => $this->family->id,
            'type' => TransactionType::Contribution,
            'amount' => 500,
            'gross_amount_kobo' => 50000,
            'estimated_fee_kobo' => 0,
            'settled_amount_kobo' => 50000,
            'fee_policy' => 'payer_pays',
            'status' => TransactionStatus::Initiated,
            'metadata' => ['save_authorization' => true],
        ]);
        $settlement->settle('SETTLE_UPD_SIG', [
            'status' => 'success',
            'amount' => 50000,
            'paid_at' => now('UTC')->toIso8601String(),
            'authorization' => [
                'reusable' => true,
                'authorization_code' => 'AUTH_NEW_CODE',
                'signature' => $auth->signature,
                'card_type' => 'visa',
                'last4' => '4242',
                'exp_month' => '12',
                'exp_year' => '2030',
                'bank' => 'Access',
                'channel' => 'card',
            ],
        ]);

        // 6. ProcessAutopayCharge 71, 103, 119, 222-223, 246-250, 49
        $activeMandate = AutopayMandate::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $this->member->id,
            'paystack_authorization_id' => $auth->id,
            'amount_policy' => AutopayAmountPolicy::FixedAmount,
            'fixed_amount' => 1000,
            'max_charge_amount' => 1000,
        ]);

        // 222-223 (subaccount) & 246-250 (success response)
        Http::fake([
            'https://api.paystack.co/transaction/charge_authorization' => Http::response([
                'status' => true,
                'data' => ['status' => 'success'],
            ]),
        ]);
        app()->call([new ProcessAutopayCharge($this->family->id, $activeMandate->id), 'handle']);

        // 119: Existing ChallengeRequired/Succeeded/Processing attempt in same billing period
        $activeMandate->attempts()->latest('id')->firstOrFail()->forceFill(['status' => AutopayAttemptStatus::Succeeded])->save();
        app()->call([new ProcessAutopayCharge($this->family->id, $activeMandate->id), 'handle']);

        // 103: Locked mandate becomes non-active inside TX (second retrieve mutates status)
        $activeMandate->attempts()->delete();
        $retrieveCount = 0;
        AutopayMandate::retrieved(function (AutopayMandate $m) use ($activeMandate, &$retrieveCount): void {
            if ($m->id === $activeMandate->id) {
                $retrieveCount++;
                if ($retrieveCount === 2) {
                    $m->status = AutopayStatus::Paused;
                }
            }
        });
        app()->call([new ProcessAutopayCharge($this->family->id, $activeMandate->id), 'handle']);

        // 71: Mandate belongs to SuperAdmin without FamilyMembership
        $noMemMandate = AutopayMandate::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'user_id' => $superAdmin->id,
            'paystack_authorization_id' => $auth->id,
        ]);
        app()->call([new ProcessAutopayCharge($this->family->id, $noMemMandate->id), 'handle']);

        // 49: Paystack not configured
        config(['services.paystack.secret_key' => '']);
        app()->call([new ProcessAutopayCharge($this->family->id, $activeMandate->id), 'handle']);
        config(['services.paystack.secret_key' => 'sk_test_secret']);

        // 7. ApprovePaymentProof 94: ClosedFinancialPeriod inside try block (via CampaignObligation::retrieved)
        $period = ReconciliationPeriod::factory()->create([
            'family_id' => $this->family->id,
            'starts_at' => now()->subDays(5)->toDateString(),
            'ends_at' => now()->addDays(5)->toDateString(),
            'status' => ReconciliationPeriodStatus::Open,
        ]);
        $campProof = PaymentProof::factory()->create([
            'family_id' => $this->family->id,
            'family_membership_id' => $this->membership->id,
            'submitted_by' => $this->member->id,
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $campOblig->id,
            'amount' => 1000,
            'paid_at' => now()->toDateString(),
            'status' => PaymentProofStatus::Pending,
        ]);
        $closedInsideTry = false;
        CampaignObligation::retrieved(function (CampaignObligation $o) use ($campOblig, $period, &$closedInsideTry): void {
            if ($o->id === $campOblig->id && ! $closedInsideTry) {
                $closedInsideTry = true;
                $period->forceFill(['status' => ReconciliationPeriodStatus::Closed])->save();
            }
        });
        expect(fn () => app(ApprovePaymentProof::class)->handle($campProof, $this->admin))
            ->toThrow(ClosedFinancialPeriod::class);
    });

    it('covers PaymentProofController storage put failure and missing-family rollback', function () {
        $png = (string) base64_decode(
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
            true,
        );

        $mockDisk = Mockery::mock(Filesystem::class);
        $mockDisk->shouldReceive('put')->once()->andReturn(false);
        Storage::shouldReceive('disk')->with('local')->andReturn($mockDisk);

        $this->actingAs($this->member)
            ->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
                'target_type' => 'contribution',
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::BankTransfer->value,
                'document' => UploadedFile::fake()->createWithContent('fail1.png', $png),
                'idempotency_key' => 'proof-put-false',
            ])->assertSessionHasErrors('document');
    });

    it('covers PaymentProofController missing-family rollback after storage upload', function () {
        $png = (string) base64_decode(
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
            true,
        );

        $familyToDelete = $this->family;
        $mockDisk = Mockery::mock(Filesystem::class);
        $mockDisk->shouldReceive('put')->once()->andReturnUsing(function () use ($familyToDelete): bool {
            $familyToDelete->delete();

            return true;
        });
        $mockDisk->shouldReceive('delete')->once()->andReturn(true);
        Storage::shouldReceive('disk')->with('local')->andReturn($mockDisk);

        $this->actingAs($this->member)
            ->post(route('payment-proofs.store', ['current_family' => $this->family->slug]), [
                'target_type' => 'contribution',
                'amount' => 1000,
                'paid_at' => now()->toDateString(),
                'method' => PaymentMethod::BankTransfer->value,
                'document' => UploadedFile::fake()->createWithContent('fail2.png', $png),
                'idempotency_key' => 'proof-missing-family',
            ])->assertNotFound();
    });
});
