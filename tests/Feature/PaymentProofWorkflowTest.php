<?php

declare(strict_types=1);

use App\Actions\Campaigns\ActivateCampaign;
use App\Enums\CampaignAssignmentScope;
use App\Enums\PaymentMethod;
use App\Enums\PaymentProofStatus;
use App\Enums\ReconciliationPeriodStatus;
use App\Models\AuditEvent;
use App\Models\Campaign;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\PaymentBatch;
use App\Models\PaymentProof;
use App\Models\ReconciliationPeriod;
use App\Models\User;
use App\Support\EffectiveLedger;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Storage;
use Inertia\Testing\AssertableInertia as Assert;

function validPngUpload(string $name = 'receipt.png'): UploadedFile
{
    $png = base64_decode(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
        true,
    );

    return UploadedFile::fake()->createWithContent($name, (string) $png);
}

it('validates uploads, isolates private files cross-family, and approves or rejects payment proofs into canonical batches', function () {
    Storage::fake('local');

    $family = Family::factory()->create();
    $otherFamily = Family::factory()->create();
    $category = FamilyCategory::factory()->create(['family_id' => $family->id, 'monthly_amount' => 5000]);

    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $member = User::factory()->member()->create([
        'family_id' => $family->id,
        'family_category_id' => $category->id,
        'name' => 'Zainab',
    ]);
    $otherMember = User::factory()->member()->create([
        'family_id' => $otherFamily->id,
    ]);

    $contribution = Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $member->id,
        'family_category_id' => $category->id,
        'year' => 2026,
        'month' => 11,
        'expected_amount' => 5000,
    ]);

    // Reject spoofed extension/MIME content
    $spoofedFile = UploadedFile::fake()->createWithContent('fake.png', 'plain text not a png');
    $this->actingAs($member)
        ->post(route('payment-proofs.store', ['current_family' => $family->slug]), [
            'target_type' => 'contribution',
            'amount' => 3000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'document' => $spoofedFile,
            'idempotency_key' => 'proof-spoof-1',
        ])
        ->assertSessionHasErrors('document');

    $idempotencyKey = 'proof-upload-key-1';
    $file = validPngUpload('bank-slip.png');

    $this->actingAs($member)
        ->post(route('payment-proofs.store', ['current_family' => $family->slug]), [
            'target_type' => 'contribution',
            'amount' => 3000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer->value,
            'reference' => 'NIP-9988',
            'notes' => 'Transferred from GTB',
            'document' => $file,
            'idempotency_key' => $idempotencyKey,
        ])
        ->assertRedirect();

    $proof = PaymentProof::query()->where('family_id', $family->id)->firstOrFail();
    expect($proof->status)->toBe(PaymentProofStatus::Pending)
        ->and($proof->ready)->toBeTrue()
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(0);

    // Cross-family download is forbidden
    $this->actingAs($otherMember)
        ->get(route('payment-proofs.download', ['current_family' => $otherFamily->slug, 'payment_proof' => $proof->id]))
        ->assertForbidden();

    // Member cannot approve their own proof
    $this->actingAs($member)
        ->post(route('payment-proofs.approve', ['current_family' => $family->slug, 'payment_proof' => $proof->id]))
        ->assertForbidden();

    // Officer download + approve (idempotent)
    $this->actingAs($admin)
        ->get(route('payment-proofs.download', ['current_family' => $family->slug, 'payment_proof' => $proof->id]))
        ->assertOk()
        ->assertHeader('X-Content-Type-Options', 'nosniff');

    $this->actingAs($admin)
        ->post(route('payment-proofs.approve', ['current_family' => $family->slug, 'payment_proof' => $proof->id]))
        ->assertRedirect();

    $this->actingAs($admin)
        ->post(route('payment-proofs.approve', ['current_family' => $family->slug, 'payment_proof' => $proof->id]))
        ->assertRedirect();

    expect($proof->refresh()->status)->toBe(PaymentProofStatus::Approved)
        ->and($proof->payment_batch_id)->not->toBeNull()
        ->and(PaymentBatch::query()->where('family_id', $family->id)->count())->toBe(1)
        ->and($contribution->refresh()->total_paid)->toBe(3000)
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(3000)
        ->and(AuditEvent::query()->where('action', 'payment_proof.approved')->count())->toBe(1);

    // Submit and reject a second proof for a campaign obligation
    $campaign = Campaign::factory()->create([
        'family_id' => $family->id,
        'created_by' => $admin->id,
        'amount_per_obligation' => 4000,
        'assignment_scope' => CampaignAssignmentScope::AllMembers,
    ]);
    app(ActivateCampaign::class)->handle($campaign, $admin);
    $obligation = $campaign->obligations()->whereHas('membership', fn ($q) => $q->where('user_id', $member->id))->firstOrFail();

    $this->actingAs($member)
        ->post(route('payment-proofs.store', ['current_family' => $family->slug]), [
            'target_type' => 'campaign_obligation',
            'campaign_obligation_id' => $obligation->id,
            'amount' => 4000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::Cash->value,
            'document' => validPngUpload('cash-receipt.png'),
            'idempotency_key' => 'proof-upload-key-2',
        ])
        ->assertRedirect();

    $secondProof = PaymentProof::query()->where('idempotency_key', 'proof-upload-key-2')->firstOrFail();

    $this->actingAs($admin)
        ->post(route('payment-proofs.reject', ['current_family' => $family->slug, 'payment_proof' => $secondProof->id]), [
            'reason' => 'Reference did not match bank alert.',
        ])
        ->assertRedirect();

    expect($secondProof->refresh()->status)->toBe(PaymentProofStatus::Rejected)
        ->and($secondProof->rejection_reason)->toBe('Reference did not match bank alert.')
        ->and(app(EffectiveLedger::class)->paymentsTotal($family->id))->toBe(3000);

    $this->actingAs($member)
        ->get(route('payment-proofs.index', ['current_family' => $family->slug]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Payments/Proofs')
            ->has('proofs', 2)
        );
});

it('blocks approving a payment proof whose paid_at falls inside a closed reconciliation period', function () {
    Storage::fake('local');

    $family = Family::factory()->create();
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $member = User::factory()->member()->create(['family_id' => $family->id]);

    ReconciliationPeriod::factory()->create([
        'family_id' => $family->id,
        'starts_at' => '2026-10-01',
        'ends_at' => '2026-10-31',
        'status' => ReconciliationPeriodStatus::Closed,
        'closed_by' => $admin->id,
    ]);

    $membership = $member->membershipForFamily($family);
    $proof = PaymentProof::factory()->create([
        'family_id' => $family->id,
        'family_membership_id' => $membership?->id,
        'submitted_by' => $member->id,
        'paid_at' => '2026-10-15',
        'status' => PaymentProofStatus::Pending,
    ]);

    $this->actingAs($admin)
        ->post(route('payment-proofs.approve', ['current_family' => $family->slug, 'payment_proof' => $proof->id]))
        ->assertRedirect()
        ->assertSessionHas('error');

    expect($proof->refresh()->status)->toBe(PaymentProofStatus::Pending);
});
