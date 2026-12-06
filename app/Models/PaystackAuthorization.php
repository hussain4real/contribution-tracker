<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\PaystackAuthorizationFactory;
use Illuminate\Database\Eloquent\Builder;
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
 * @property string $authorization_code_encrypted
 * @property string $authorization_email
 * @property string|null $signature
 * @property string|null $card_type
 * @property string|null $last4
 * @property string|null $exp_month
 * @property string|null $exp_year
 * @property string|null $bank
 * @property string $channel
 * @property bool $reusable
 * @property Carbon|null $revoked_at
 * @property Carbon|null $last_used_at
 */
class PaystackAuthorization extends Model
{
    /** @use HasFactory<PaystackAuthorizationFactory> */
    use HasFactory;

    protected $fillable = [
        'family_id',
        'family_membership_id',
        'user_id',
        'authorization_code_encrypted',
        'authorization_email',
        'signature',
        'card_type',
        'last4',
        'exp_month',
        'exp_year',
        'bank',
        'channel',
        'reusable',
        'revoked_at',
        'last_used_at',
    ];

    /** @var list<string> */
    protected $hidden = [
        'authorization_code_encrypted',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'authorization_code_encrypted' => 'encrypted',
            'reusable' => 'boolean',
            'revoked_at' => 'datetime',
            'last_used_at' => 'datetime',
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

    /** @return HasMany<AutopayMandate, $this> */
    public function mandates(): HasMany
    {
        return $this->hasMany(AutopayMandate::class);
    }

    /**
     * @param  Builder<PaystackAuthorization>  $query
     * @return Builder<PaystackAuthorization>
     */
    public function scopeActive(Builder $query): Builder
    {
        return $query->whereNull('revoked_at')->where('reusable', true);
    }
}
