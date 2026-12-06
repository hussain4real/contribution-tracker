<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\Family;
use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;

/**
 * @extends Factory<Campaign>
 */
class CampaignFactory extends Factory
{
    protected $model = Campaign::class;

    /**
     * @return array<model-property<Campaign>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => Family::factory(),
            'created_by' => null,
            'name' => fake()->sentence(3),
            'description' => fake()->sentence(),
            'status' => CampaignStatus::Draft,
            'schedule_type' => CampaignScheduleType::OneTime,
            'target_amount' => 50000,
            'amount_per_obligation' => 5000,
            'installment_count' => 1,
            'installment_interval' => null,
            'starts_on' => now()->toDateString(),
            'due_date' => now()->addMonth()->toDateString(),
            'assignment_scope' => CampaignAssignmentScope::AllMembers,
            'assignment_config' => null,
            'idempotency_key' => (string) Str::uuid(),
        ];
    }
}
