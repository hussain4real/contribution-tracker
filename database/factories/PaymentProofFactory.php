<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Enums\PaymentMethod;
use App\Enums\PaymentProofStatus;
use App\Models\Family;
use App\Models\PaymentProof;
use App\Models\User;
use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;

/**
 * @extends Factory<PaymentProof>
 */
class PaymentProofFactory extends Factory
{
    protected $model = PaymentProof::class;

    /**
     * @return array<model-property<PaymentProof>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => Family::factory(),
            'family_membership_id' => 1,
            'submitted_by' => User::factory(),
            'target_type' => 'contribution',
            'campaign_obligation_id' => null,
            'amount' => 5000,
            'paid_at' => now()->toDateString(),
            'method' => PaymentMethod::BankTransfer,
            'reference' => 'PROOF-'.Str::upper(Str::random(6)),
            'notes' => 'Transfer receipt',
            'disk' => 'local',
            'path' => 'payment-proofs/1/'.Str::uuid().'.pdf',
            'filename' => 'transfer-receipt.pdf',
            'mime_type' => 'application/pdf',
            'size' => 1024,
            'sha256' => hash('sha256', 'sample-proof'),
            'idempotency_key' => (string) Str::uuid(),
            'ready' => true,
            'status' => PaymentProofStatus::Pending,
        ];
    }
}
