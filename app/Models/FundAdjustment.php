<?php

declare(strict_types=1);

namespace App\Models;

use App\Support\CurrencyFormatter;
use Database\Factories\FundAdjustmentFactory;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\MorphMany;
use Illuminate\Database\Eloquent\Relations\MorphOne;
use Illuminate\Support\Carbon;
use LogicException;

/**
 * @property int $id
 * @property int $family_id
 * @property int|null $branch_id
 * @property int $amount
 * @property Carbon|null $created_at
 * @property string $description
 * @property string|null $idempotency_key
 * @property int|null $recorded_by
 * @property Carbon $recorded_at
 * @property User|null $recorder
 * @property-read FinancialReversal|null $reversal
 * @property-read string $formatted_amount
 */
class FundAdjustment extends Model
{
    /** @use HasFactory<FundAdjustmentFactory> */
    use HasFactory;

    public const MORPH_TYPE = 'fund_adjustment';

    /**
     * The attributes that are mass assignable.
     *
     * @var list<string>
     */
    protected $fillable = [
        'family_id',
        'branch_id',
        'amount',
        'description',
        'recorded_at',
        'recorded_by',
        'idempotency_key',
    ];

    /**
     * Get the attributes that should be cast.
     *
     * @return array<string, string>
     */
    protected function casts(): array
    {
        return [
            'amount' => 'integer',
            'recorded_at' => 'datetime',
        ];
    }

    // =========================================================================
    // Relationships
    // =========================================================================

    /**
     * The family this adjustment belongs to.
     *
     * @return BelongsTo<Family, $this>
     */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<FamilyBranch, $this> */
    public function branch(): BelongsTo
    {
        return $this->belongsTo(FamilyBranch::class, 'branch_id');
    }

    /**
     * The user who recorded this adjustment.
     *
     * @return BelongsTo<User, $this>
     */
    public function recorder(): BelongsTo
    {
        return $this->belongsTo(User::class, 'recorded_by');
    }

    /** @return MorphOne<FinancialReversal, $this> */
    public function reversal(): MorphOne
    {
        return $this->morphOne(FinancialReversal::class, 'reversible');
    }

    /** @return MorphMany<ReconciliationLink, $this> */
    public function reconciliationLinks(): MorphMany
    {
        return $this->morphMany(ReconciliationLink::class, 'reconcilable');
    }

    // =========================================================================
    // Scopes
    // =========================================================================

    /**
     * Scope to order by most recent first.
     *
     * @param  Builder<FundAdjustment>  $query
     * @return Builder<FundAdjustment>
     */
    public function scopeLatestFirst(Builder $query): Builder
    {
        return $query->orderBy('recorded_at', 'desc');
    }

    /**
     * @param  Builder<FundAdjustment>  $query
     * @return Builder<FundAdjustment>
     */
    public function scopeEffective(Builder $query): Builder
    {
        return $query->whereDoesntHave('reversal');
    }

    public function isReversed(): bool
    {
        return $this->relationLoaded('reversal')
            ? $this->reversal instanceof FinancialReversal
            : $this->reversal()->exists();
    }

    // =========================================================================
    // Accessors
    // =========================================================================

    /**
     * Get the formatted amount.
     */
    public function getFormattedAmountAttribute(): string
    {
        return CurrencyFormatter::format($this->amount, $this->family?->currency);
    }

    protected static function booted(): void
    {
        static::updating(fn (): never => throw new LogicException('Posted fund adjustments are immutable.'));
        static::deleting(fn (): never => throw new LogicException('Posted fund adjustments cannot be deleted.'));
    }
}
