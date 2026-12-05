<?php

declare(strict_types=1);

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $payment_dispute_id
 * @property int $family_id
 * @property int $author_id
 * @property string $body
 * @property Carbon|null $created_at
 */
class PaymentDisputeMessage extends Model
{
    protected $fillable = [
        'payment_dispute_id',
        'family_id',
        'author_id',
        'body',
    ];

    /** @return BelongsTo<PaymentDispute, $this> */
    public function dispute(): BelongsTo
    {
        return $this->belongsTo(PaymentDispute::class, 'payment_dispute_id');
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<User, $this> */
    public function author(): BelongsTo
    {
        return $this->belongsTo(User::class, 'author_id');
    }
}
