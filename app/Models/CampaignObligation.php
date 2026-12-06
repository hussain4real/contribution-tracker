<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\CampaignObligationFactory;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int $campaign_id
 * @property int $installment_number
 * @property int|null $family_membership_id
 * @property int|null $household_id
 * @property string $subject_type
 * @property string $subject_name
 * @property int $expected_amount
 * @property Carbon $due_date
 * @property string $materialization_key
 * @property-read Family $family
 * @property-read Campaign $campaign
 * @property-read FamilyMembership|null $membership
 * @property-read Household|null $household
 * @property-read Collection<int, CampaignObligationWaiver> $waivers
 * @property-read Collection<int, CampaignPaymentAllocation> $allocations
 */
class CampaignObligation extends Model
{
    /** @use HasFactory<CampaignObligationFactory> */
    use HasFactory;

    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'campaign_id',
        'installment_number',
        'family_membership_id',
        'household_id',
        'subject_type',
        'subject_name',
        'expected_amount',
        'due_date',
        'materialization_key',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'installment_number' => 'integer',
            'expected_amount' => 'integer',
            'due_date' => 'date',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<Campaign, $this> */
    public function campaign(): BelongsTo
    {
        return $this->belongsTo(Campaign::class);
    }

    /** @return BelongsTo<FamilyMembership, $this> */
    public function membership(): BelongsTo
    {
        return $this->belongsTo(FamilyMembership::class, 'family_membership_id');
    }

    /** @return BelongsTo<Household, $this> */
    public function household(): BelongsTo
    {
        return $this->belongsTo(Household::class);
    }

    /** @return HasMany<CampaignObligationWaiver, $this> */
    public function waivers(): HasMany
    {
        return $this->hasMany(CampaignObligationWaiver::class);
    }

    /** @return HasMany<CampaignPaymentAllocation, $this> */
    public function allocations(): HasMany
    {
        return $this->hasMany(CampaignPaymentAllocation::class);
    }

    public function effectivePaidAmount(): int
    {
        return (int) $this->allocations()->effective()->sum('amount');
    }

    public function totalWaivedAmount(): int
    {
        return (int) $this->waivers()->sum('amount');
    }

    public function remainingAmount(): int
    {
        return max(0, $this->expected_amount - $this->effectivePaidAmount() - $this->totalWaivedAmount());
    }
}
