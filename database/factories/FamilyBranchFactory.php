<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Family;
use App\Models\FamilyBranch;
use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;

/**
 * @extends Factory<FamilyBranch>
 */
class FamilyBranchFactory extends Factory
{
    protected $model = FamilyBranch::class;

    /**
     * @return array<model-property<FamilyBranch>, mixed>
     */
    public function definition(): array
    {
        $name = fake()->unique()->city().' Branch';

        return [
            'family_id' => Family::factory(),
            'name' => $name,
            'slug' => Str::slug($name),
            'code' => strtoupper(fake()->unique()->lexify('???')),
            'is_head_office' => false,
            'archived_at' => null,
            'archived_by' => null,
        ];
    }

    public function headOffice(): static
    {
        return $this->state(fn (): array => [
            'name' => 'Head Office',
            'slug' => 'head-office',
            'code' => 'HQ',
            'is_head_office' => true,
        ]);
    }
}
