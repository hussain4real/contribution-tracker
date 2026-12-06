<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\FamilyBranchFactory;
use Illuminate\Database\Eloquent\Builder;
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
 * @property string|null $code
 * @property bool $is_head_office
 * @property Carbon|null $archived_at
 * @property int|null $archived_by
 * @property Carbon|null $created_at
 * @property Carbon|null $updated_at
 * @property-read Family $family
 * @property-read Collection<int, BranchMembership> $memberships
 * @property-read Collection<int, FamilyMembership> $primaryMemberships
 */
class FamilyBranch extends Model
{
    /** @use HasFactory<FamilyBranchFactory> */
    use HasFactory;

    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'name',
        'slug',
        'code',
        'is_head_office',
        'archived_at',
        'archived_by',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'is_head_office' => 'boolean',
            'archived_at' => 'datetime',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return HasMany<BranchMembership, $this> */
    public function memberships(): HasMany
    {
        return $this->hasMany(BranchMembership::class, 'branch_id');
    }

    /** @return HasMany<FamilyMembership, $this> */
    public function primaryMemberships(): HasMany
    {
        return $this->hasMany(FamilyMembership::class, 'primary_branch_id');
    }

    /**
     * @param  Builder<FamilyBranch>  $query
     * @return Builder<FamilyBranch>
     */
    public function scopeActive(Builder $query): Builder
    {
        return $query->whereNull('archived_at');
    }

    public function isArchived(): bool
    {
        return $this->archived_at !== null;
    }
}
