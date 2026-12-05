<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\FamilyPermission;
use Database\Factories\FamilyRoleFactory;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property string $name
 * @property string $slug
 * @property bool $is_system
 * @property string|null $system_key
 * @property bool $all_branches
 * @property list<string> $permissions
 * @property Carbon|null $created_at
 * @property Carbon|null $updated_at
 * @property-read Family $family
 * @property-read Collection<int, FamilyMembership> $memberships
 */
class FamilyRole extends Model
{
    /** @use HasFactory<FamilyRoleFactory> */
    use HasFactory;

    public const SystemOwner = 'owner';

    public const SystemAdmin = 'admin';

    public const SystemFinancialSecretary = 'financial_secretary';

    public const SystemMember = 'member';

    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'name',
        'slug',
        'is_system',
        'system_key',
        'all_branches',
        'permissions',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'is_system' => 'boolean',
            'all_branches' => 'boolean',
            'permissions' => 'array',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return HasMany<FamilyMembership, $this> */
    public function memberships(): HasMany
    {
        return $this->hasMany(FamilyMembership::class, 'family_role_id');
    }

    public function isOwnerTemplate(): bool
    {
        return $this->is_system && $this->system_key === self::SystemOwner;
    }

    public function hasPermission(FamilyPermission $permission): bool
    {
        if ($this->isOwnerTemplate()) {
            return true;
        }

        return in_array($permission->value, $this->permissions ?? [], true);
    }
}
