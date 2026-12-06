<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Family;
use App\Models\Household;
use Illuminate\Database\Eloquent\Factories\Factory;

/**
 * @extends Factory<Household>
 */
class HouseholdFactory extends Factory
{
    protected $model = Household::class;

    /**
     * @return array<model-property<Household>, mixed>
     */
    public function definition(): array
    {
        return [
            'family_id' => Family::factory(),
            'name' => fake()->unique()->lastName().' Household',
            'primary_payer_membership_id' => null,
            'archived_at' => null,
            'created_by' => null,
        ];
    }
}
