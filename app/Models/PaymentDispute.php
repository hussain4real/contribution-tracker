<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\DisputeStatus;
use Database\Factories\PaymentDisputeFactory;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int $family_membership_id
 * @property int $opened_by
 * @property string $disputable_type
 * @property int $disputable_id
 * @property string $subject
 * @property string $description
 * @property DisputeStatus $status
 * @property string|null $resolution_note
 * @property int|null $resolved_by
 * @property Carbon|null $resolved_at
 * @property Carbon|null $created_at
 */
class PaymentDispute extends Model
{
    /** @use HasFactory<PaymentDisputeFactory> */
    use HasFactory;

    public const MORPH_TYPE = 'payment_dispute';

    protected $fillable = [
        'family_id',
        'family_membership_id',
        'opened_by',
        'disputable_type',
        'disputable_id',
        'subject',
        'description',
        'status',
        'resolution_note',
        'resolved_by',
        'resolved_at',
    ];

    protected $attributes = [
        'status' => 'open',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'disputable_id' => 'integer',
            'status' => DisputeStatus::class,
            'resolved_at' => 'datetime',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<FamilyMembership, $this> */
    public function membership(): BelongsTo
    {
        return $this->belongsTo(FamilyMembership::class, 'family_membership_id');
    }

    /** @return BelongsTo<User, $this> */
    public function opener(): BelongsTo
    {
        return $this->belongsTo(User::class, 'opened_by');
    }

    /** @return BelongsTo<User, $this> */
    public function resolver(): BelongsTo
    {
        return $this->belongsTo(User::class, 'resolved_by');
    }

    /** @return HasMany<PaymentDisputeMessage, $this> */
    public function messages(): HasMany
    {
        return $this->hasMany(PaymentDisputeMessage::class);
    }
}
