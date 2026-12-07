<?php

declare(strict_types=1);

use App\Enums\AutopayAmountPolicy;
use App\Enums\AutopayAttemptStatus;
use App\Enums\AutopayStatus;
use App\Features\PaystackAutopay;
use App\Jobs\ProcessAutopayCharge;
use App\Models\AutopayAttempt;
use App\Models\AutopayConsentEvent;
use App\Models\AutopayMandate;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\PaymentBatch;
use App\Models\PaystackAuthorization;
use App\Models\PaystackTransaction;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Services\PaystackFeeCalculator;
use App\Services\PaystackWebhookProcessor;
use App\Support\EffectiveLedger;
use App\Support\PlatformPlanCatalog;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\Http;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Pennant\Feature;

beforeEach(function () {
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
});

it('requires a paid plan and active PaystackAutopay Pennant flag', function () {
    $this->seed(PlatformPlanSeeder::class);
    $freePlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Free)->firstOrFail();
    $familyPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Family)->firstOrFail();

    $family = Family::factory()->create([
        'platform_plan_id' => $freePlan->id,
        'subscription_status' => 'free',
        'trial_started_at' => null,
        'trial_ends_at' => null,
    ]);
    $member = User::factory()->member()->create(['family_id' => $family->id]);

    // Blocked when plan is Free (even if Pennant active)
    Feature::for($member)->activate(PaystackAutopay::class);
    $this->actingAs($member)
        ->getJson(route('pay.autopay.index', ['current_family' => $family->slug]))
        ->assertForbidden();

    // Redirected to dashboard when paid Family plan has Pennant flag inactive
    $family->forceFill([
        'platform_plan_id' => $familyPlan->id,
        'subscription_status' => 'active',
        'current_period_end' => now()->addMonth(),
    ])->save();
    Feature::for($member)->deactivate(PaystackAutopay::class);
    $this->actingAs($member)
        ->get(route('pay.autopay.index', ['current_family' => $family->slug]))
        ->assertRedirect(route('dashboard', ['current_family' => $family->slug]));

    // Allowed when both Family plan and Pennant flag are active
    Feature::for($member)->activate(PaystackAutopay::class);
    $this->actingAs($member)
        ->get(route('pay.autopay.index', ['current_family' => $family->slug]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page->component('Pay/Autopay'));
});

it('captures encrypted reusable authorization without client leakage and enforces immediate revocation, challenge non-allocation, bounded retries, and webhook-only settlement', function () {
    $this->seed(PlatformPlanSeeder::class);
    $growthPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->firstOrFail();

    $family = Family::factory()->create([
        'platform_plan_id' => $growthPlan->id,
        'subscription_status' => 'active',
        'current_period_end' => now()->addMonth(),
        'bank_name' => 'Kuda Bank',
        'bank_code' => '090267',
        'account_number' => '1234567890',
    ]);
    $category = FamilyCategory::factory()->create(['family_id' => $family->id, 'monthly_amount' => 5000]);
    $member = User::factory()->member()->create([
        'family_id' => $family->id,
        'family_category_id' => $category->id,
        'email' => 'payer@example.com',
    ]);
    $membership = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $member->id)->firstOrFail();
    Feature::for($member)->activate(PaystackAutopay::class);

    $contrib = Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $member->id,
        'family_category_id' => $category->id,
        'year' => (int) now('UTC')->year,
        'month' => (int) now('UTC')->month,
        'expected_amount' => 5000,
    ]);

    // 1. Capture reusable authorization during initial checkout settlement
    $initEstimate = app(PaystackFeeCalculator::class)->estimateForContributionAmount(2000);
    PaystackTransaction::query()->create([
        'reference' => 'TXN_SAVE_AUTH_1',
        'user_id' => $member->id,
        'family_id' => $family->id,
        'type' => 'contribution',
        'amount' => 2000,
        'gross_amount_kobo' => $initEstimate['gross_amount_kobo'],
        'estimated_fee_kobo' => $initEstimate['estimated_fee_kobo'],
        'settled_amount_kobo' => $initEstimate['settled_amount_kobo'],
        'fee_policy' => $initEstimate['fee_policy'],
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
            'reference' => 'TXN_SAVE_AUTH_1',
            'status' => 'success',
            'amount' => $initEstimate['gross_amount_kobo'],
            'fees' => $initEstimate['estimated_fee_kobo'],
            'paid_at' => now('UTC')->toIso8601String(),
            'customer' => ['email' => 'cardholder@example.com'],
            'authorization' => [
                'authorization_code' => 'AUTH_SECRET_999',
                'signature' => 'SIG_CARD_999',
                'card_type' => 'visa',
                'last4' => '4081',
                'exp_month' => '12',
                'exp_year' => '2030',
                'bank' => 'Guaranty Trust Bank',
                'channel' => 'card',
                'reusable' => true,
            ],
        ],
    ]);

    $auth = PaystackAuthorization::query()->where('family_membership_id', $membership->id)->firstOrFail();
    expect($auth->authorization_code_encrypted)->toBe('AUTH_SECRET_999')
        ->and($auth->getRawOriginal('authorization_code_encrypted'))->not->toBe('AUTH_SECRET_999')
        ->and(array_key_exists('authorization_code_encrypted', $auth->toArray()))->toBeFalse();

    // 2. Opt in to Autopay and confirm Inertia props never expose secret authorization code
    $this->actingAs($member)
        ->post(route('pay.autopay.store', ['current_family' => $family->slug]), [
            'paystack_authorization_id' => $auth->id,
            'amount_policy' => AutopayAmountPolicy::MonthlyDue->value,
            'max_charge_amount' => 5000,
            'charge_day_of_month' => 1,
            'consent_accepted' => true,
        ])
        ->assertRedirect();

    $mandate = AutopayMandate::query()->where('family_membership_id', $membership->id)->firstOrFail();
    expect($mandate->status)->toBe(AutopayStatus::Active)
        ->and(AutopayConsentEvent::query()->where('autopay_mandate_id', $mandate->id)->where('event_type', 'opted_in')->count())->toBe(1);

    $this->actingAs($member)
        ->get(route('pay.autopay.index', ['current_family' => $family->slug]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Pay/Autopay')
            ->has('authorizations', 1)
            ->missing('authorizations.0.authorization_code_encrypted')
            ->missing('authorizations.0.authorization_code')
        );

    // 3. Challenge/redirect response marks ChallengeRequired without altering contribution balance
    Http::fake([
        'https://api.paystack.co/transaction/charge_authorization' => Http::response([
            'status' => true,
            'data' => [
                'status' => 'send_otp',
                'url' => 'https://paystack.com/challenge/abc',
            ],
        ]),
    ]);

    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);

    $challengeAttempt = AutopayAttempt::query()->where('autopay_mandate_id', $mandate->id)->latest('id')->firstOrFail();
    expect($challengeAttempt->status)->toBe(AutopayAttemptStatus::ChallengeRequired)
        ->and($challengeAttempt->challenge_url)->toBe('https://paystack.com/challenge/abc')
        ->and($contrib->refresh()->total_paid)->toBe(2000)
        ->and(PaymentBatch::query()->count())->toBe(1);

    // Clear challenge attempt to test HTTP success waiting strictly on webhook
    $challengeAttempt->delete();

    // 4. Successful charge_authorization waits for charge.success webhook before allocating (and webhook replay is idempotent)
    Http::fake([
        'https://api.paystack.co/transaction/charge_authorization' => Http::response([
            'status' => true,
            'data' => [
                'status' => 'success',
            ],
        ]),
    ]);

    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);
    $autoAttempt = AutopayAttempt::query()->where('autopay_mandate_id', $mandate->id)->latest('id')->firstOrFail();

    // Before webhook arrives, contribution balance must remain unchanged
    expect($autoAttempt->amount)->toBe(3000)
        ->and($contrib->refresh()->total_paid)->toBe(2000)
        ->and(PaymentBatch::query()->count())->toBe(1);

    $autoEstimate = app(PaystackFeeCalculator::class)->estimateForContributionAmount(3000);
    $webhookPayload = [
        'event' => 'charge.success',
        'data' => [
            'reference' => $autoAttempt->reference,
            'status' => 'success',
            'amount' => $autoEstimate['gross_amount_kobo'],
            'fees' => $autoEstimate['estimated_fee_kobo'],
            'paid_at' => now('UTC')->toIso8601String(),
        ],
    ];

    app(PaystackWebhookProcessor::class)->process($webhookPayload);
    app(PaystackWebhookProcessor::class)->process($webhookPayload);

    expect($autoAttempt->refresh()->status)->toBe(AutopayAttemptStatus::Succeeded)
        ->and($contrib->refresh()->total_paid)->toBe(5000)
        ->and(PaymentBatch::query()->count())->toBe(2)
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(5000);

    // 5. Immediate consent revocation stops any queued job without hitting Paystack
    $this->actingAs($member)
        ->post(route('pay.autopay.revoke', ['current_family' => $family->slug, 'autopay_mandate' => $mandate->id]))
        ->assertRedirect();

    expect($mandate->refresh()->status)->toBe(AutopayStatus::Cancelled)
        ->and(AutopayConsentEvent::query()->where('autopay_mandate_id', $mandate->id)->where('event_type', 'revoked')->count())->toBe(1);

    Http::fake();
    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);
    Http::assertNothingSent();
});

it('caps autopay retries at three failed attempts per billing period without touching balances', function () {
    $this->seed(PlatformPlanSeeder::class);
    $growthPlan = PlatformPlan::query()->where('slug', PlatformPlanCatalog::Growth)->firstOrFail();

    $family = Family::factory()->create([
        'platform_plan_id' => $growthPlan->id,
        'subscription_status' => 'active',
        'current_period_end' => now()->addMonth(),
        'bank_name' => 'Kuda Bank',
        'bank_code' => '090267',
        'account_number' => '1234567890',
    ]);
    $category = FamilyCategory::factory()->create(['family_id' => $family->id, 'monthly_amount' => 5000]);
    $member = User::factory()->member()->create([
        'family_id' => $family->id,
        'family_category_id' => $category->id,
    ]);
    $membership = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $member->id)->firstOrFail();
    Feature::for($member)->activate(PaystackAutopay::class);

    Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $member->id,
        'family_category_id' => $category->id,
        'year' => (int) now('UTC')->year,
        'month' => (int) now('UTC')->month,
        'expected_amount' => 5000,
    ]);

    $auth = PaystackAuthorization::factory()->create([
        'family_id' => $family->id,
        'family_membership_id' => $membership->id,
        'user_id' => $member->id,
    ]);
    $mandate = AutopayMandate::factory()->create([
        'family_id' => $family->id,
        'family_membership_id' => $membership->id,
        'user_id' => $member->id,
        'paystack_authorization_id' => $auth->id,
        'max_charge_amount' => 5000,
    ]);

    Http::fake([
        'https://api.paystack.co/transaction/charge_authorization' => Http::response([
            'status' => true,
            'data' => [
                'status' => 'failed',
            ],
        ]),
    ]);

    // 4 dispatches should result in at most 3 attempts recorded for the month
    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);
    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);
    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);
    ProcessAutopayCharge::dispatchSync($family->id, $mandate->id);

    expect(AutopayAttempt::query()->where('autopay_mandate_id', $mandate->id)->count())->toBe(3)
        ->and($mandate->refresh()->consecutive_failures)->toBe(3)
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(0);
});
