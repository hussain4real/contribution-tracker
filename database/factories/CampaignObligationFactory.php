<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Campaign;
use App\Models\CampaignObligation;
use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;

/**
 * @extends Factory<CampaignObligation>
 */
class CampaignObligationFactory extends Factory
{
    protected $model = CampaignObligation::class;

    /**
     * @return array<model-property<CampaignObligation>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => fn (array $attributes): mixed => Campaign::query()->whereKey($attributes['campaign_id'] ?? 0)->value('family_id') ?? 1,
            'campaign_id' => Campaign::factory(),
            'installment_number' => 1,
            'family_membership_id' => null,
            'household_id' => null,
            'subject_type' => 'member',
            'subject_name' => fake()->name(),
            'expected_amount' => 5000,
            'due_date' => now()->addMonth()->toDateString(),
            'materialization_key' => (string) Str::uuid(),
        ];
    }
}
