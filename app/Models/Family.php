<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\FamilyFactory;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\BelongsToMany;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Carbon;
use LogicException;

/**
 * @property string $member_financial_visibility
 * @property bool $branches_enabled
 * @property array<string, mixed>|null $expense_approval_settings
 * @property int|null $created_by
 * @property int $id
 * @property string $name
 * @property string $slug
 * @property string $currency
 * @property int $due_day
 * @property array<string, mixed>|null $reminder_settings
 * @property Carbon|null $trial_ends_at
 * @property Carbon|null $trial_started_at
 * @property Carbon|null $details_reviewed_at
 * @property Carbon|null $contribution_rules_reviewed_at
 * @property int|null $max_members
 * @property Carbon|null $created_at
 * @property string|null $bank_name
 * @property string|null $account_name
 * @property string|null $account_number
 * @property string|null $bank_code
 * @property Carbon|null $suspended_at
 * @property Carbon|null $archived_at
 * @property int|null $archived_by
 * @property string|null $archive_reason
 * @property Carbon|null $purge_after
 * @property Carbon|null $legal_hold_at
 * @property int|null $legal_hold_by
 * @property string|null $legal_hold_reason
 * @property string|null $paystack_subaccount_code
 * @property string|null $paystack_customer_code
 * @property string|null $paystack_subscription_code
 * @property string|null $paystack_subscription_email_token
 * @property string|null $subscription_status
 * @property Carbon|null $current_period_end
 * @property int|null $platform_plan_id
 * @property int|null $platform_plan_override_id
 * @property PlatformPlan|null $platformPlan
 * @property PlatformPlan|null $platformPlanOverride
 * @property User|null $owner
 * @property Collection<int, User> $members
 * @property Collection<int, FamilyMembership> $memberships
 * @property Collection<int, FamilyCategory> $categories
 * @property Collection<int, Household> $households
 * @property Collection<int, Campaign> $campaigns
 * @property Collection<int, FamilyBranch> $branches
 * @property Collection<int, FamilyRole> $familyRoles
 * @property int $members_count
 */
class Family extends Model
{
    public const DEFAULT_REMINDER_SETTINGS = ['reminder_day' => 25, 'follow_up_day' => 28, 'time' => '08:00', 'channels' => ['mail', 'whatsapp', 'webpush']];

    /** @use HasFactory<FamilyFactory> */
    use HasFactory;

    /**
     * The attributes that are mass assignable.
     *
     * @var list<string>
     */
    protected $fillable = [
        'name',
        'slug',
        'currency',
        'due_day',
        'reminder_settings',
        'member_financial_visibility',
        'branches_enabled',
        'expense_approval_settings',
        'bank_name',
        'account_name',
        'account_number',
        'bank_code',
        'created_by',
        'trial_ends_at',
        'trial_started_at',
        'max_members',
        'suspended_at',
        'archived_at',
        'archived_by',
        'archive_reason',
        'purge_after',
        'legal_hold_at',
        'legal_hold_by',
        'legal_hold_reason',
        'paystack_subaccount_code',
        'paystack_customer_code',
        'paystack_subscription_code',
        'paystack_subscription_email_token',
        'subscription_status',
        'current_period_end',
        'platform_plan_id',
    ];

    /** @var array<string, mixed> */
    protected $attributes = ['member_financial_visibility' => 'summary'];

    /**
     * Get the attributes that should be cast.
     *
     * @return array<string, string>
     */
    protected function casts(): array
    {
        return [
            'due_day' => 'integer',
            'branches_enabled' => 'boolean',
            'reminder_settings' => 'array',
            'expense_approval_settings' => 'array',
            'trial_ends_at' => 'datetime',
            'trial_started_at' => 'datetime',
            'details_reviewed_at' => 'datetime',
            'contribution_rules_reviewed_at' => 'datetime',
            'max_members' => 'integer',
            'suspended_at' => 'datetime',
            'archived_at' => 'datetime',
            'purge_after' => 'datetime',
            'legal_hold_at' => 'datetime',
            'current_period_end' => 'datetime',
        ];
    }

    public function getRouteKeyName(): string
    {
        return 'slug';
    }

    /** @return array{reminder_day: int, follow_up_day: int, time: string, channels: list<string>} */
    public function reminderSettingsForMonth(string $month): array
    {
        $defaults = self::DEFAULT_REMINDER_SETTINGS;
        $settings = $this->reminder_settings;
        if (! is_array($settings)) {
            return $defaults;
        }
        $revisions = is_array($settings['history'] ?? null) ? $settings['history'] : [];
        $revisions[] = $settings;
        $selected = null;
        foreach ($revisions as $revision) {
            if (! is_array($revision) || ! is_string($revision['effective_from'] ?? null)) {
                continue;
            }
            if ($revision['effective_from'] <= $month && ($selected === null || $revision['effective_from'] > $selected['effective_from'])) {
                $selected = $revision;
            }
        }
        if ($selected === null) {
            return $defaults;
        }
        $settings = $selected;
        $first = $settings['reminder_day'] ?? null;
        $second = $settings['follow_up_day'] ?? null;
        $time = $settings['time'] ?? null;
        $channels = $settings['channels'] ?? null;
        if (! is_int($first) || $first < 1 || $first > 28 || ! is_int($second) || $second <= $first || $second > 28
            || ! is_string($time) || preg_match('/^([01][0-9]|2[0-3]):[0-5][0-9]$/D', $time) !== 1
            || ! is_array($channels) || ! array_is_list($channels)) {
            throw new \UnexpectedValueException('Invalid family contribution reminder settings.');
        }

        $validChannels = [];
        foreach ($channels as $channel) {
            if (! is_string($channel) || ! in_array($channel, ['mail', 'whatsapp', 'webpush'], true)) {
                throw new \UnexpectedValueException('Invalid family contribution reminder settings.');
            }
            $validChannels[] = $channel;
        }

        return ['reminder_day' => $first, 'follow_up_day' => $second, 'time' => $time, 'channels' => $validChannels];
    }

    // =========================================================================
    // Helper Methods
    // =========================================================================

    /**
     * Check if the family is currently suspended.
     */
    public function isSuspended(): bool
    {
        return $this->suspended_at !== null;
    }

    public function isArchived(): bool
    {
        return $this->archived_at !== null;
    }

    public function isOnLegalHold(): bool
    {
        return $this->legal_hold_at !== null;
    }

    /**
     * Check if the family has an active Paystack subaccount.
     */
    public function hasPaystackSubaccount(): bool
    {
        return $this->paystack_subaccount_code !== null;
    }

    /**
     * Check if the family has an active subscription.
     */
    public function hasActiveSubscription(): bool
    {
        return $this->subscription_status === 'active';
    }

    /**
     * Check if the family has bank details configured.
     */
    public function hasBankDetails(): bool
    {
        return filled($this->bank_code) && filled($this->account_number);
    }

    // =========================================================================
    // Relationships
    // =========================================================================

    /**
     * The user who created this family.
     *
     * @return BelongsTo<User, $this>
     */
    public function owner(): BelongsTo
    {
        return $this->belongsTo(User::class, 'created_by');
    }

    /**
     * The platform plan this family is subscribed to.
     *
     * @return BelongsTo<PlatformPlan, $this>
     */
    public function platformPlan(): BelongsTo
    {
        return $this->belongsTo(PlatformPlan::class);
    }

    /** @return BelongsTo<PlatformPlan, $this> */
    public function platformPlanOverride(): BelongsTo
    {
        return $this->belongsTo(PlatformPlan::class);
    }

    /**
     * Members belonging to this family.
     *
     * @return BelongsToMany<User, $this, FamilyMembership, 'pivot'>
     */
    public function members(): BelongsToMany
    {
        return $this->belongsToMany(User::class, 'family_members')
            ->using(FamilyMembership::class)
            ->withPivot([
                'id',
                'display_name',
                'role',
                'category',
                'family_category_id',
                'archived_at',
                'archived_by',
                'archive_reason',
            ])
            ->withTimestamps();
    }

    /**
     * Membership rows belonging to this family.
     *
     * @return HasMany<FamilyMembership, $this>
     */
    public function memberships(): HasMany
    {
        return $this->hasMany(FamilyMembership::class);
    }

    /**
     * Categories defined for this family.
     *
     * @return HasMany<FamilyCategory, $this>
     */
    public function categories(): HasMany
    {
        return $this->hasMany(FamilyCategory::class);
    }

    /** @return HasMany<FamilyGoal, $this> */
    public function goals(): HasMany
    {
        return $this->hasMany(FamilyGoal::class);
    }

    /** @return HasMany<FamilyBranch, $this> */
    public function branches(): HasMany
    {
        return $this->hasMany(FamilyBranch::class);
    }

    /** @return HasMany<FamilyRole, $this> */
    public function familyRoles(): HasMany
    {
        return $this->hasMany(FamilyRole::class);
    }

    /**
     * Contributions belonging to this family.
     *
     * @return HasMany<Contribution, $this>
     */
    public function contributions(): HasMany
    {
        return $this->hasMany(Contribution::class);
    }

    /** @return HasMany<PaymentBatch, $this> */
    public function paymentBatches(): HasMany
    {
        return $this->hasMany(PaymentBatch::class);
    }

    /** @return HasMany<ExpenseCategory, $this> */
    public function expenseCategories(): HasMany
    {
        return $this->hasMany(ExpenseCategory::class);
    }

    /** @return HasMany<ExpenseBudget, $this> */
    public function expenseBudgets(): HasMany
    {
        return $this->hasMany(ExpenseBudget::class);
    }

    /** @return HasMany<ExpenseTemplate, $this> */
    public function expenseTemplates(): HasMany
    {
        return $this->hasMany(ExpenseTemplate::class);
    }

    /** @return HasMany<ExpenseRequest, $this> */
    public function expenseRequests(): HasMany
    {
        return $this->hasMany(ExpenseRequest::class);
    }

    /**
     * Expenses belonging to this family.
     *
     * @return HasMany<Expense, $this>
     */
    public function expenses(): HasMany
    {
        return $this->hasMany(Expense::class);
    }

    /**
     * Fund adjustments belonging to this family.
     *
     * @return HasMany<FundAdjustment, $this>
     */
    public function fundAdjustments(): HasMany
    {
        return $this->hasMany(FundAdjustment::class);
    }

    /**
     * Invitations for this family.
     *
     * @return HasMany<FamilyInvitation, $this>
     */
    public function invitations(): HasMany
    {
        return $this->hasMany(FamilyInvitation::class);
    }

    /** @return HasMany<ReportArtifact, $this> */
    public function reportArtifacts(): HasMany
    {
        return $this->hasMany(ReportArtifact::class);
    }

    /** @return HasMany<ReportSchedule, $this> */
    public function reportSchedules(): HasMany
    {
        return $this->hasMany(ReportSchedule::class);
    }

    /** @return HasMany<PaymentRiskPrediction, $this> */
    public function paymentRiskPredictions(): HasMany
    {
        return $this->hasMany(PaymentRiskPrediction::class);
    }

    /** @return HasMany<ReconciliationImport, $this> */
    public function reconciliationImports(): HasMany
    {
        return $this->hasMany(ReconciliationImport::class);
    }

    /** @return HasMany<BankTransaction, $this> */
    public function bankTransactions(): HasMany
    {
        return $this->hasMany(BankTransaction::class);
    }

    /** @return HasMany<ReconciliationPeriod, $this> */
    public function reconciliationPeriods(): HasMany
    {
        return $this->hasMany(ReconciliationPeriod::class);
    }

    /** @return HasMany<ProviderSettlementGroup, $this> */
    public function providerSettlementGroups(): HasMany
    {
        return $this->hasMany(ProviderSettlementGroup::class);
    }

    /** @return HasMany<Household, $this> */
    public function households(): HasMany
    {
        return $this->hasMany(Household::class);
    }

    /** @return HasMany<Campaign, $this> */
    public function campaigns(): HasMany
    {
        return $this->hasMany(Campaign::class);
    }

    /** @return HasMany<PaymentProof, $this> */
    public function paymentProofs(): HasMany
    {
        return $this->hasMany(PaymentProof::class);
    }

    /** @return HasMany<PaymentDispute, $this> */
    public function paymentDisputes(): HasMany
    {
        return $this->hasMany(PaymentDispute::class);
    }

    protected static function booted(): void
    {
        static::deleting(function (Family $family): void {
            if (
                $family->contributions()->exists()
                || $family->paymentBatches()->exists()
                || $family->expenses()->exists()
                || $family->fundAdjustments()->exists()
                || $family->reconciliationImports()->exists()
                || $family->reconciliationPeriods()->exists()
                || $family->providerSettlementGroups()->exists()
                || $family->campaigns()->exists()
            ) {
                throw new LogicException('A family with financial history cannot be deleted.');
            }
        });
    }
}
