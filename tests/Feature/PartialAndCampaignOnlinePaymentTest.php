<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Enums\CampaignAssignmentScope;
use App\Enums\PaymentStatus;
use App\Enums\ReconciliationPeriodStatus;
use App\Enums\TransactionStatus;
use App\Enums\TransactionType;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\CampaignPaymentAllocation;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\PaymentBatch;
use App\Models\PaystackTransaction;
use App\Models\PlatformPlan;
use App\Models\ReconciliationPeriod;
use App\Models\User;
use App\Services\PaystackFeeCalculator;
use App\Services\PaystackWebhookProcessor;
use App\Support\EffectiveLedger;
use Illuminate\Support\Facades\Http;
use Inertia\Testing\AssertableInertia as Assert;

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

    PlatformPlan::create([
        'name' => 'Free',
        'slug' => 'free',
        'price' => 0,
        'max_members' => 25,
        'features' => ['basic_contributions', 'manual_payments', 'online_payments', 'campaigns'],
        'is_active' => true,
        'sort_order' => 0,
    ]);
});

it('initiates and settles a partial online contribution payment while rejecting below-minimum partial amounts', function () {
    $family = Family::factory()->create([
        'bank_name' => 'Kuda Bank',
        'bank_code' => '090267',
        'account_number' => '1234567890',
    ]);
    $category = FamilyCategory::factory()->create(['family_id' => $family->id, 'monthly_amount' => 5000]);
    $member = User::factory()->member()->create([
        'family_id' => $family->id,
        'family_category_id' => $category->id,
    ]);

    $contribution = Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $member->id,
        'family_category_id' => $category->id,
        'year' => (int) now()->year,
        'month' => (int) now()->month,
        'expected_amount' => 5000,
    ]);

    $tooLowEstimate = app(PaystackFeeCalculator::class)->estimateForContributionAmount(50);

    $this->actingAs($member)
        ->postJson(route('pay.initiate', ['current_family' => $family->slug]), [
            'contribution_ids' => [$contribution->id],
            'custom_amount' => 50,
            'expected_contribution_amount_kobo' => $tooLowEstimate['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $tooLowEstimate['gross_amount_kobo'],
        ])
        ->assertStatus(422);

    $partialAmount = 2000;
    $estimate = app(PaystackFeeCalculator::class)->estimateForContributionAmount($partialAmount);

    Http::fake([
        'https://api.paystack.co/transaction/initialize' => Http::response([
            'status' => true,
            'data' => [
                'access_code' => 'AC_PARTIAL_1',
                'authorization_url' => 'https://checkout.paystack.com/AC_PARTIAL_1',
            ],
        ]),
    ]);

    $response = $this->actingAs($member)
        ->postJson(route('pay.initiate', ['current_family' => $family->slug]), [
            'contribution_ids' => [$contribution->id],
            'custom_amount' => $partialAmount,
            'expected_contribution_amount_kobo' => $estimate['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $estimate['gross_amount_kobo'],
        ])
        ->assertOk();

    $rawReference = $response->json('reference');
    $reference = is_string($rawReference) ? $rawReference : '';

    $transaction = PaystackTransaction::query()->where('reference', $reference)->firstOrFail();
    expect($transaction->type)->toBe(TransactionType::Contribution)
        ->and($transaction->amount)->toBe($partialAmount);

    app(PaystackWebhookProcessor::class)->process([
        'event' => 'charge.success',
        'data' => [
            'reference' => $reference,
            'status' => 'success',
            'amount' => $estimate['gross_amount_kobo'],
            'fees' => $estimate['estimated_fee_kobo'],
            'paid_at' => now()->toIso8601String(),
        ],
    ]);

    expect($transaction->refresh()->status)->toBe(TransactionStatus::Allocated)
        ->and($contribution->refresh()->total_paid)->toBe(2000)
        ->and($contribution->status)->toBe(PaymentStatus::Partial);
});

it('lists active campaign obligations on the pay page and settles campaign online payments idempotently', function () {
    $family = Family::factory()->create([
        'bank_name' => 'Kuda Bank',
        'bank_code' => '090267',
        'account_number' => '1234567890',
    ]);
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $member = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Amina']);
    $otherMember = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Musa']);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'name' => 'Reunion Levy',
        'amount_per_obligation' => 6000,
        'assignment_scope' => CampaignAssignmentScope::AllMembers,
    ]);
    app(ActivateCampaign::class)->handle($campaign, $admin);

    $membership = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $member->id)->firstOrFail();
    $otherMembership = FamilyMembership::query()->where('family_id', $family->id)->where('user_id', $otherMember->id)->firstOrFail();

    $obligation = CampaignObligation::query()
        ->where('campaign_id', $campaign->id)
        ->where('family_membership_id', $membership->id)
        ->firstOrFail();
    $otherObligation = CampaignObligation::query()
        ->where('campaign_id', $campaign->id)
        ->where('family_membership_id', $otherMembership->id)
        ->firstOrFail();

    $this->actingAs($member)
        ->get(route('pay.index', ['current_family' => $family->slug]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Pay/Index')
            ->has('pending_campaign_obligations', 1)
            ->where('pending_campaign_obligations.0.id', $obligation->id)
        );

    $payAmount = 3500;
    $estimate = app(PaystackFeeCalculator::class)->estimateForContributionAmount($payAmount);

    $this->actingAs($member)
        ->postJson(route('pay.initiate', ['current_family' => $family->slug]), [
            'campaign_obligation_id' => $otherObligation->id,
            'custom_amount' => $payAmount,
            'expected_contribution_amount_kobo' => $estimate['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $estimate['gross_amount_kobo'],
        ])
        ->assertForbidden();

    Http::fake([
        'https://api.paystack.co/transaction/initialize' => Http::response([
            'status' => true,
            'data' => [
                'access_code' => 'AC_CAMP_1',
                'authorization_url' => 'https://checkout.paystack.com/AC_CAMP_1',
            ],
        ]),
    ]);

    $init = $this->actingAs($member)
        ->postJson(route('pay.initiate', ['current_family' => $family->slug]), [
            'campaign_obligation_id' => $obligation->id,
            'custom_amount' => $payAmount,
            'expected_contribution_amount_kobo' => $estimate['contribution_amount_kobo'],
            'expected_gross_amount_kobo' => $estimate['gross_amount_kobo'],
        ])
        ->assertOk();

    $rawReference = $init->json('reference');
    $reference = is_string($rawReference) ? $rawReference : '';
    $tx = PaystackTransaction::query()->where('reference', $reference)->firstOrFail();
    expect($tx->type)->toBe(TransactionType::Campaign);

    $webhookPayload = [
        'event' => 'charge.success',
        'data' => [
            'reference' => $reference,
            'status' => 'success',
            'amount' => $estimate['gross_amount_kobo'],
            'fees' => $estimate['estimated_fee_kobo'],
            'paid_at' => '2026-12-05T12:00:00Z',
        ],
    ];

    app(PaystackWebhookProcessor::class)->process($webhookPayload);
    app(PaystackWebhookProcessor::class)->process($webhookPayload);

    expect(PaymentBatch::query()->count())->toBe(1)
        ->and(CampaignPaymentAllocation::query()->count())->toBe(1)
        ->and($obligation->refresh()->remainingAmount())->toBe(2500)
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(3500);

    // Closed reconciliation period does not break enum constant usage
    expect(ReconciliationPeriod::query()->where('status', ReconciliationPeriodStatus::Closed)->count())->toBe(0);
});
