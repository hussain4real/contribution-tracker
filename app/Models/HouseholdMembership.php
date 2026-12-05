<?php

declare(strict_types=1);

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

/**
 * @property int $id
 * @property int $family_id
 * @property int $household_id
 * @property int $family_membership_id
 * @property-read Family $family
 * @property-read Household $household
 * @property-read FamilyMembership $familyMembership
 */
class HouseholdMembership extends Model
{
    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'household_id',
        'family_membership_id',
    ];

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<Household, $this> */
    public function household(): BelongsTo
    {
        return $this->belongsTo(Household::class);
    }

    /** @return BelongsTo<FamilyMembership, $this> */
    public function familyMembership(): BelongsTo
    {
        return $this->belongsTo(FamilyMembership::class, 'family_membership_id');
    }
}
