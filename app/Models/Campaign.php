<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use Database\Factories\CampaignFactory;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Carbon;

/**
 * @property int $id
 * @property int $family_id
 * @property int|null $branch_id
 * @property int|null $created_by
 * @property string $name
 * @property string|null $description
 * @property CampaignStatus $status
 * @property CampaignScheduleType $schedule_type
 * @property int|null $target_amount
 * @property int $amount_per_obligation
 * @property int $installment_count
 * @property string|null $installment_interval
 * @property Carbon $starts_on
 * @property Carbon $due_date
 * @property CampaignAssignmentScope $assignment_scope
 * @property array<string, mixed>|null $assignment_config
 * @property Carbon|null $activated_at
 * @property Carbon|null $closed_at
 * @property Carbon|null $cancelled_at
 * @property string|null $cancellation_reason
 * @property string $idempotency_key
 * @property-read Family $family
 * @property-read User|null $creator
 * @property-read Collection<int, CampaignObligation> $obligations
 * @property-read Collection<int, CampaignPaymentAllocation> $allocations
 */
class Campaign extends Model
{
    /** @use HasFactory<CampaignFactory> */
    use HasFactory;

    /** @var list<string> */
    protected $fillable = [
        'family_id',
        'branch_id',
        'created_by',
        'name',
        'description',
        'status',
        'schedule_type',
        'target_amount',
        'amount_per_obligation',
        'installment_count',
        'installment_interval',
        'starts_on',
        'due_date',
        'assignment_scope',
        'assignment_config',
        'activated_at',
        'closed_at',
        'cancelled_at',
        'cancellation_reason',
        'idempotency_key',
    ];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return [
            'status' => CampaignStatus::class,
            'schedule_type' => CampaignScheduleType::class,
            'target_amount' => 'integer',
            'amount_per_obligation' => 'integer',
            'installment_count' => 'integer',
            'starts_on' => 'date',
            'due_date' => 'date',
            'assignment_scope' => CampaignAssignmentScope::class,
            'assignment_config' => 'array',
            'activated_at' => 'datetime',
            'closed_at' => 'datetime',
            'cancelled_at' => 'datetime',
        ];
    }

    /** @return BelongsTo<Family, $this> */
    public function family(): BelongsTo
    {
        return $this->belongsTo(Family::class);
    }

    /** @return BelongsTo<FamilyBranch, $this> */
    public function branch(): BelongsTo
    {
        return $this->belongsTo(FamilyBranch::class, 'branch_id');
    }

    /** @return BelongsTo<User, $this> */
    public function creator(): BelongsTo
    {
        return $this->belongsTo(User::class, 'created_by');
    }

    /** @return HasMany<CampaignObligation, $this> */
    public function obligations(): HasMany
    {
        return $this->hasMany(CampaignObligation::class);
    }

    /** @return HasMany<CampaignPaymentAllocation, $this> */
    public function allocations(): HasMany
    {
        return $this->hasMany(CampaignPaymentAllocation::class);
    }
}
