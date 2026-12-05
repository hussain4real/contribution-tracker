<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\HouseholdFactory;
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
 * @property int|null $primary_payer_membership_id
 * @property Carbon|null $archived_at
 * @property int|null $created_by
 * @property-read Family $family
 * @property-read FamilyMembership|null $primaryPayer
 * @property-read User|null $creator
 * @property-read Collection<int, HouseholdMembership> $memberships
 * @property-read Collection<int, CampaignObligation> $obligations
 */
class Household extends Model
{
    /** @use HasFactory<HouseholdFactory> */
    use HasFactory;

    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'name',
        'primary_payer_membership_id',
        'archived_at',
        'created_by',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'archived_at' => 'datetime',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<FamilyMembership, $this> */
    public function primaryPayer(): BelongsTo
    {
        return $this->belongsTo(FamilyMembership::class, 'primary_payer_membership_id');
    }

    /** @return BelongsTo<User, $this> */
    public function creator(): BelongsTo
    {
        return $this->belongsTo(User::class, 'created_by');
    }

    /** @return HasMany<HouseholdMembership, $this> */
    public function memberships(): HasMany
    {
        return $this->hasMany(HouseholdMembership::class);
    }

    /** @return HasMany<CampaignObligation, $this> */
    public function obligations(): HasMany
    {
        return $this->hasMany(CampaignObligation::class);
    }

    /**
     * @param  Builder<Household>  $query
     * @return Builder<Household>
     */
    public function scopeActive(Builder $query): Builder
    {
        return $query->whereNull($this->qualifyColumn('archived_at'));
    }

    public function isArchived(): bool
    {
        return $this->archived_at !== null;
    }
}
