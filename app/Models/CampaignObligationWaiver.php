<?php

declare(strict_types=1);

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

/**
 * @property int $id
 * @property int $family_id
 * @property int $campaign_obligation_id
 * @property int $amount
 * @property string $reason
 * @property int|null $waived_by
 * @property string $request_id
 * @property-read Family $family
 * @property-read CampaignObligation $obligation
 * @property-read User|null $waiverActor
 */
class CampaignObligationWaiver extends Model
{
    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'campaign_obligation_id',
        'amount',
        'reason',
        'waived_by',
        'request_id',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'amount' => 'integer',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<CampaignObligation, $this> */
    public function obligation(): BelongsTo
    {
        return $this->belongsTo(CampaignObligation::class, 'campaign_obligation_id');
    }

    /** @return BelongsTo<User, $this> */
    public function waiverActor(): BelongsTo
    {
        return $this->belongsTo(User::class, 'waived_by');
    }
}
