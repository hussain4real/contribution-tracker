<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\PaymentMethod;
use App\Enums\PaymentProofStatus;
use Database\Factories\PaymentProofFactory;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int $family_membership_id
 * @property int $submitted_by
 * @property string $target_type
 * @property int|null $campaign_obligation_id
 * @property int $amount
 * @property Carbon $paid_at
 * @property PaymentMethod $method
 * @property string|null $reference
 * @property string|null $notes
 * @property string $disk
 * @property string $path
 * @property string $filename
 * @property string $mime_type
 * @property int $size
 * @property string $sha256
 * @property string $idempotency_key
 * @property bool $ready
 * @property PaymentProofStatus $status
 * @property int|null $reviewed_by
 * @property Carbon|null $reviewed_at
 * @property string|null $rejection_reason
 * @property int|null $payment_batch_id
 */
class PaymentProof extends Model
{
    /** @use HasFactory<PaymentProofFactory> */
    use HasFactory;

    public const MORPH_TYPE = 'payment_proof';

    protected $fillable = [
        'family_id',
        'family_membership_id',
        'submitted_by',
        'target_type',
        'campaign_obligation_id',
        'amount',
        'paid_at',
        'method',
        'reference',
        'notes',
        'disk',
        'path',
        'filename',
        'mime_type',
        'size',
        'sha256',
        'idempotency_key',
        'ready',
        'status',
        'reviewed_by',
        'reviewed_at',
        'rejection_reason',
        'payment_batch_id',
    ];

    protected $attributes = [
        'disk' => 'local',
        'ready' => false,
        'status' => 'pending',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'amount' => 'integer',
            'paid_at' => 'date',
            'method' => PaymentMethod::class,
            'size' => 'integer',
            'ready' => 'boolean',
            'status' => PaymentProofStatus::class,
            'reviewed_at' => 'datetime',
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
    public function submitter(): BelongsTo
    {
        return $this->belongsTo(User::class, 'submitted_by');
    }

    /** @return BelongsTo<User, $this> */
    public function reviewer(): BelongsTo
    {
        return $this->belongsTo(User::class, 'reviewed_by');
    }

    /** @return BelongsTo<CampaignObligation, $this> */
    public function campaignObligation(): BelongsTo
    {
        return $this->belongsTo(CampaignObligation::class);
    }

    /** @return BelongsTo<PaymentBatch, $this> */
    public function paymentBatch(): BelongsTo
    {
        return $this->belongsTo(PaymentBatch::class);
    }
}
