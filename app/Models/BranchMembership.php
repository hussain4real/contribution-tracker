<?php

declare(strict_types=1);

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int $branch_id
 * @property int $family_membership_id
 * @property bool $is_primary
 * @property bool $is_branch_officer
 * @property Carbon|null $created_at
 * @property Carbon|null $updated_at
 * @property-read Family $family
 * @property-read FamilyBranch $branch
 * @property-read FamilyMembership $familyMembership
 */
class BranchMembership extends Model
{
    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'branch_id',
        'family_membership_id',
        'is_primary',
        'is_branch_officer',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'is_primary' => 'boolean',
            'is_branch_officer' => 'boolean',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<FamilyBranch, $this> */
    public function branch(): BelongsTo
    {
        return $this->belongsTo(FamilyBranch::class, 'branch_id');
    }

    /** @return BelongsTo<FamilyMembership, $this> */
    public function familyMembership(): BelongsTo
    {
        return $this->belongsTo(FamilyMembership::class, 'family_membership_id');
    }
}
