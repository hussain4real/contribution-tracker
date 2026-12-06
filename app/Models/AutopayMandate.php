<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\AutopayAmountPolicy;
use App\Enums\AutopayStatus;
use Database\Factories\AutopayMandateFactory;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int $family_membership_id
 * @property int $user_id
 * @property int $paystack_authorization_id
 * @property AutopayStatus $status
 * @property AutopayAmountPolicy $amount_policy
 * @property int|null $fixed_amount
 * @property int $max_charge_amount
 * @property int $charge_day_of_month
 * @property Carbon|null $next_attempt_at
 * @property int $consecutive_failures
 * @property string $consent_version
 * @property Carbon $consented_at
 * @property string|null $consent_ip
 * @property string|null $consent_user_agent
 * @property Carbon|null $paused_at
 * @property Carbon|null $cancelled_at
 */
class AutopayMandate extends Model
{
    /** @use HasFactory<AutopayMandateFactory> */
    use HasFactory;

    public const MORPH_TYPE = 'autopay_mandate';

    protected $fillable = [
        'family_id',
        'family_membership_id',
        'user_id',
        'paystack_authorization_id',
        'status',
        'amount_policy',
        'fixed_amount',
        'max_charge_amount',
        'charge_day_of_month',
        'next_attempt_at',
        'consecutive_failures',
        'consent_version',
        'consented_at',
        'consent_ip',
        'consent_user_agent',
        'paused_at',
        'cancelled_at',
    ];

    protected $attributes = [
        'status' => 'active',
        'amount_policy' => 'monthly_due',
        'charge_day_of_month' => 1,
        'consecutive_failures' => 0,
        'consent_version' => 'v1',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'status' => AutopayStatus::class,
            'amount_policy' => AutopayAmountPolicy::class,
            'fixed_amount' => 'integer',
            'max_charge_amount' => 'integer',
            'charge_day_of_month' => 'integer',
            'next_attempt_at' => 'datetime',
            'consecutive_failures' => 'integer',
            'consented_at' => 'datetime',
            'paused_at' => 'datetime',
            'cancelled_at' => 'datetime',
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
    public function user(): BelongsTo
    {
        return $this->belongsTo(User::class);
    }

    /** @return BelongsTo<PaystackAuthorization, $this> */
    public function authorization(): BelongsTo
    {
        return $this->belongsTo(PaystackAuthorization::class, 'paystack_authorization_id');
    }

    /** @return HasMany<AutopayConsentEvent, $this> */
    public function consentEvents(): HasMany
    {
        return $this->hasMany(AutopayConsentEvent::class);
    }

    /** @return HasMany<AutopayAttempt, $this> */
    public function attempts(): HasMany
    {
        return $this->hasMany(AutopayAttempt::class);
    }
}
