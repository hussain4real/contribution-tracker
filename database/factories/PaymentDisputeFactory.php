<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Enums\DisputeStatus;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\PaymentDispute;
use App\Models\User;
use Illuminate\Database\Eloquent\Factories\Factory;

/**
 * @extends Factory<PaymentDispute>
 */
class PaymentDisputeFactory extends Factory
{
    protected $model = PaymentDispute::class;

    /**
     * @return array<model-property<PaymentDispute>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => Family::factory(),
            'family_membership_id' => 1,
            'opened_by' => User::factory(),
            'disputable_type' => 'contribution',
            'disputable_id' => Contribution::factory(),
            'subject' => 'Contribution balance discrepancy',
            'description' => 'My transfer on Friday has not been reflected yet.',
            'status' => DisputeStatus::Open,
        ];
    }
}
