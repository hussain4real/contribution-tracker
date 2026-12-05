<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Enums\FamilyPermission;
use App\Models\Family;
use App\Models\FamilyRole;
use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;

/**
 * @extends Factory<FamilyRole>
 */
class FamilyRoleFactory extends Factory
{
    protected $model = FamilyRole::class;

    /**
     * @return array<model-property<FamilyRole>, mixed>
     */
    public function definition(): array
    {
        $name = fake()->unique()->jobTitle();

        return [
            'family_id' => Family::factory(),
            'name' => $name,
            'slug' => Str::slug($name),
            'is_system' => false,
            'system_key' => null,
            'all_branches' => false,
            'permissions' => [
                FamilyPermission::MembersView->value,
                FamilyPermission::PaymentsRecord->value,
                FamilyPermission::ReportsView->value,
            ],
        ];
    }
}
