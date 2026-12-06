<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Enums\AutopayAmountPolicy;
use App\Enums\AutopayStatus;
use App\Models\AutopayMandate;
use App\Models\Family;
use App\Models\PaystackAuthorization;
use App\Models\User;
use Illuminate\Database\Eloquent\Factories\Factory;

/**
 * @extends Factory<AutopayMandate>
 */
class AutopayMandateFactory extends Factory
{
    protected $model = AutopayMandate::class;

    /**
     * @return array<model-property<AutopayMandate>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => Family::factory(),
            'family_membership_id' => 1,
            'user_id' => User::factory(),
            'paystack_authorization_id' => PaystackAuthorization::factory(),
            'status' => AutopayStatus::Active,
            'amount_policy' => AutopayAmountPolicy::MonthlyDue,
            'fixed_amount' => null,
            'max_charge_amount' => 25000,
            'charge_day_of_month' => 1,
            'next_attempt_at' => now('UTC')->subMinute(),
            'consecutive_failures' => 0,
            'consent_version' => 'v1',
            'consented_at' => now('UTC'),
        ];
    }
}
