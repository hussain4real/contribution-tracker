<?php

declare(strict_types=1);

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Support\Carbon;
use LogicException;

/**
 * @property int $id
 * @property int $autopay_mandate_id
 * @property int $family_id
 * @property int|null $actor_id
 * @property string $event_type
 * @property array<string, mixed>|null $metadata
 * @property string|null $ip_address
 * @property string|null $user_agent
 * @property Carbon|null $created_at
 */
class AutopayConsentEvent extends Model
{
    protected $fillable = [
        'autopay_mandate_id',
        'family_id',
        'actor_id',
        'event_type',
        'metadata',
        'ip_address',
        'user_agent',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'metadata' => 'array',
        ];
    }

    /** @return BelongsTo<AutopayMandate, $this> */
    public function mandate(): BelongsTo
    {
        return $this->belongsTo(AutopayMandate::class, 'autopay_mandate_id');
    }

    /** @return BelongsTo<User, $this> */
    public function actor(): BelongsTo
    {
        return $this->belongsTo(User::class, 'actor_id');
    }

    protected static function booted(): void
    {
        static::updating(fn (): never => throw new LogicException('Autopay consent history is immutable.'));
        static::deleting(fn (): never => throw new LogicException('Autopay consent history cannot be deleted.'));
    }
}
