<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\AutopayAttemptStatus;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $autopay_mandate_id
 * @property int $family_id
 * @property string $billing_period
 * @property int $attempt_number
 * @property string $reference
 * @property int $amount
 * @property int $gross_amount_kobo
 * @property AutopayAttemptStatus $status
 * @property int|null $paystack_transaction_id
 * @property string|null $provider_status
 * @property string|null $challenge_url
 * @property string|null $failure_reason
 * @property Carbon|null $attempted_at
 * @property Carbon|null $completed_at
 */
class AutopayAttempt extends Model
{
    protected $fillable = [
        'autopay_mandate_id',
        'family_id',
        'billing_period',
        'attempt_number',
        'reference',
        'amount',
        'gross_amount_kobo',
        'status',
        'paystack_transaction_id',
        'provider_status',
        'challenge_url',
        'failure_reason',
        'attempted_at',
        'completed_at',
    ];

    protected $attributes = [
        'status' => 'queued',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'attempt_number' => 'integer',
            'amount' => 'integer',
            'gross_amount_kobo' => 'integer',
            'status' => AutopayAttemptStatus::class,
            'attempted_at' => 'datetime',
            'completed_at' => 'datetime',
        ];
    }

    /** @return BelongsTo<AutopayMandate, $this> */
    public function mandate(): BelongsTo
    {
        return $this->belongsTo(AutopayMandate::class, 'autopay_mandate_id');
    }

    /** @return BelongsTo<PaystackTransaction, $this> */
    public function transaction(): BelongsTo
    {
        return $this->belongsTo(PaystackTransaction::class, 'paystack_transaction_id');
    }
}
