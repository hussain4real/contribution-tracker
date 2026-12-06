<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Family;
use App\Models\PaystackAuthorization;
use App\Models\User;
use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;

/**
 * @extends Factory<PaystackAuthorization>
 */
class PaystackAuthorizationFactory extends Factory
{
    protected $model = PaystackAuthorization::class;

    /**
     * @return array<model-property<PaystackAuthorization>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => Family::factory(),
            'family_membership_id' => 1,
            'user_id' => User::factory(),
            'authorization_code_encrypted' => 'AUTH_'.Str::random(12),
            'authorization_email' => fake()->safeEmail(),
            'signature' => 'SIG_'.Str::random(16),
            'card_type' => 'visa',
            'last4' => '4081',
            'exp_month' => '12',
            'exp_year' => '2030',
            'bank' => 'TEST BANK',
            'channel' => 'card',
            'reusable' => true,
        ];
    }
}
