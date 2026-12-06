<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Actions\ReversePaymentBatch;
use App\Enums\CampaignAssignmentScope;
use App\Enums\PaymentMethod;
use App\Enums\ReconciliationPeriodStatus;
use App\Models\AuditEvent;
use App\Models\Campaign;
use App\Models\CampaignObligationWaiver;
use App\Models\CampaignPaymentAllocation;
use App\Models\Family;
use App\Models\PaymentBatch;
use App\Models\ReconciliationPeriod;
use App\Models\User;
use App\Services\ReportArtifactService;
use App\Support\EffectiveLedger;
use Illuminate\Support\Facades\Storage;

it('records campaign payments into canonical payment batches, reconciles EffectiveLedger, and handles reversals and waivers', function () {
    Storage::fake('local');

    $family = Family::factory()->create(['currency' => 'NGN']);
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $member = User::factory()->member()->create(['family_id' => $family->id, 'name' => 'Sani']);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'name' => 'Eid Feast',
        'amount_per_obligation' => 10000,
        'assignment_scope' => CampaignAssignmentScope::AllMembers,
    ]);

    app(ActivateCampaign::class)->handle($campaign, $admin);
    $obligation = $campaign->obligations()->whereHas('membership', fn ($q) => $q->where('user_id', $member->id))->firstOrFail();

    $idempotencyKey = 'campaign-pay-key-1';
    $this->actingAs($admin)
        ->post(route('campaigns.obligations.payments.store', ['current_family' => $family->slug, 'campaign_obligation' => $obligation->id]), [
            'amount' => 6000,
            'paid_at' => '2026-12-01',
            'method' => PaymentMethod::BankTransfer->value,
            'reference' => 'CMP-100',
            'idempotency_key' => $idempotencyKey,
        ])
        ->assertRedirect();

    // Replay same idempotency_key must not create a second PaymentBatch
    $this->post(route('campaigns.obligations.payments.store', ['current_family' => $family->slug, 'campaign_obligation' => $obligation->id]), [
        'amount' => 6000,
        'paid_at' => '2026-12-01',
        'method' => PaymentMethod::BankTransfer->value,
        'reference' => 'CMP-100',
        'idempotency_key' => $idempotencyKey,
    ])->assertRedirect();

    expect(PaymentBatch::query()->where('family_id', $family->id)->count())->toBe(1)
        ->and(CampaignPaymentAllocation::query()->where('campaign_obligation_id', $obligation->id)->count())->toBe(1)
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(6000)
        ->and($obligation->remainingAmount())->toBe(4000);

    $batch = PaymentBatch::query()->where('family_id', $family->id)->firstOrFail();
    $receipt = app(ReportArtifactService::class)->receipt($family, $batch, $admin);
    expect(Storage::disk('local')->get($receipt->path))->toStartWith('%PDF-');

    // Waive remaining 4,000
    $this->post(route('campaigns.obligations.waivers.store', ['current_family' => $family->slug, 'campaign_obligation' => $obligation->id]), [
        'amount' => 4000,
        'reason' => 'Hardship relief approved',
    ])->assertRedirect();

    expect($obligation->remainingAmount())->toBe(0)
        ->and(CampaignObligationWaiver::query()->where('campaign_obligation_id', $obligation->id)->count())->toBe(1)
        ->and(AuditEvent::query()->where('action', 'campaign_obligation.waived')->exists())->toBeTrue();

    // Reversing the PaymentBatch restores remaining balance and removes from EffectiveLedger
    app(ReversePaymentBatch::class)->handle($batch, $admin, 'Entered against wrong account');

    expect(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(0)
        ->and($obligation->remainingAmount())->toBe(6000);
});

it('blocks campaign payment recording inside a closed reconciliation period', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    ReconciliationPeriod::factory()->create([
        'family_id' => $family->id,
        'starts_at' => '2026-11-01',
        'ends_at' => '2026-11-30',
        'status' => ReconciliationPeriodStatus::Closed,
        'closed_by' => $admin->id,
    ]);

    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'amount_per_obligation' => 5000,
        'assignment_scope' => CampaignAssignmentScope::AllMembers,
    ]);
    app(ActivateCampaign::class)->handle($campaign, $admin);
    $obligation = $campaign->obligations()->firstOrFail();

    $this->actingAs($admin)
        ->post(route('campaigns.obligations.payments.store', ['current_family' => $family->slug, 'campaign_obligation' => $obligation->id]), [
            'amount' => 2000,
            'paid_at' => '2026-11-15',
            'method' => PaymentMethod::Cash->value,
        ])
        ->assertRedirect()
        ->assertSessionHas('error');

    expect(PaymentBatch::query()->count())->toBe(0)
        ->and(CampaignPaymentAllocation::query()->count())->toBe(0);
});
