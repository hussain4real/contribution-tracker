<?php

declare(strict_types=1);

namespace App\Models;

use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int $campaign_id
 * @property int $campaign_obligation_id
 * @property int $payment_batch_id
 * @property int $amount
 * @property Carbon $paid_at
 * @property int|null $recorded_by
 * @property string|null $notes
 * @property-read Family $family
 * @property-read Campaign $campaign
 * @property-read CampaignObligation $obligation
 * @property-read PaymentBatch $batch
 * @property-read User|null $recorder
 */
class CampaignPaymentAllocation extends Model
{
    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'campaign_id',
        'campaign_obligation_id',
        'payment_batch_id',
        'amount',
        'paid_at',
        'recorded_by',
        'notes',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'amount' => 'integer',
            'paid_at' => 'date',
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

    /** @return BelongsTo<CampaignObligation, $this> */
    public function obligation(): BelongsTo
    {
        return $this->belongsTo(CampaignObligation::class, 'campaign_obligation_id');
    }

    /** @return BelongsTo<PaymentBatch, $this> */
    public function batch(): BelongsTo
    {
        return $this->belongsTo(PaymentBatch::class, 'payment_batch_id');
    }

    /** @return BelongsTo<User, $this> */
    public function recorder(): BelongsTo
    {
        return $this->belongsTo(User::class, 'recorded_by');
    }

    /**
     * Exclude allocations whose payment batch has been reversed.
     *
     * @param  Builder<CampaignPaymentAllocation>  $query
     * @return Builder<CampaignPaymentAllocation>
     */
    public function scopeEffective(Builder $query): Builder
    {
        return self::applyEffectiveConstraint($query);
    }

    /**
     * Apply the non-reversed batch constraint to any Eloquent query targeting allocations.
     *
     * @template TModel of \Illuminate\Database\Eloquent\Model
     *
     * @param  Builder<TModel>  $query
     * @return Builder<TModel>
     */
    public static function applyEffectiveConstraint(Builder $query): Builder
    {
        return $query->whereHas('batch', function (Builder $sub): void {
            $sub->whereDoesntHave('reversal');
        });
    }

    protected static function booted(): void
    {
        static::updating(fn (): never => throw new \LogicException('Campaign payment allocations are immutable.'));
        static::deleting(fn (): never => throw new \LogicException('Campaign payment allocations cannot be deleted.'));
    }
}
