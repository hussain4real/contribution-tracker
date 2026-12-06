<?php

declare(strict_types=1);

namespace App\Actions\Campaigns;

use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\Family;
use App\Models\Household;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class ActivateCampaign
{
    public function __construct(private readonly AuditEventRecorder $audit) {}

    public function handle(Campaign $campaign, User $actor): Campaign
    {
        return DB::transaction(function () use ($campaign, $actor): Campaign {
            $locked = Campaign::query()->lockForUpdate()->findOrFail($campaign->id);

            if ($locked->status === CampaignStatus::Closed || $locked->status === CampaignStatus::Cancelled) {
                throw ValidationException::withMessages([
                    'status' => 'Closed or cancelled campaigns cannot be activated.',
                ]);
            }

            $family = Family::query()->lockForUpdate()->findOrFail($locked->family_id);
            $wasDraft = $locked->status === CampaignStatus::Draft;

            $subjects = $this->resolveSubjects($locked, $family);

            if ($subjects === []) {
                throw ValidationException::withMessages([
                    'assignment_scope' => 'At least one active member or household must match this campaign before activation.',
                ]);
            }

            $installmentCount = $locked->schedule_type === CampaignScheduleType::Installment
                ? max(1, $locked->installment_count)
                : 1;

            for ($installment = 1; $installment <= $installmentCount; $installment++) {
                $dueDate = $this->dueDateForInstallment($locked, $installment, $installmentCount);

                foreach ($subjects as $subject) {
                    $key = "{$subject['subject_type']}:{$subject['subject_id']}:inst:{$installment}";

                    CampaignObligation::query()->firstOrCreate(
                        [
                            'campaign_id' => $locked->id,
                            'materialization_key' => $key,
                        ],
                        [
                            'family_id' => $family->id,
                            'installment_number' => $installment,
                            'family_membership_id' => $subject['family_membership_id'],
                            'household_id' => $subject['household_id'],
                            'subject_type' => $subject['subject_type'],
                            'subject_name' => $subject['subject_name'],
                            'expected_amount' => $locked->amount_per_obligation,
                            'due_date' => $dueDate,
                        ],
                    );
                }
            }

            if ($wasDraft) {
                $locked->forceFill([
                    'status' => CampaignStatus::Active,
                    'activated_at' => now(),
                ])->save();

                $this->audit->record(
                    $locked,
                    'campaign.activated',
                    $family->id,
                    actorId: $actor->id,
                    after: [
                        'status' => CampaignStatus::Active->value,
                        'obligations_count' => $locked->obligations()->count(),
                    ],
                );
            }

            return $locked->refresh();
        }, 3);
    }

    /**
     * @return list<array{subject_type: 'member'|'household', subject_id: int, family_membership_id: int|null, household_id: int|null, subject_name: string}>
     */
    private function resolveSubjects(Campaign $campaign, Family $family): array
    {
        $config = $campaign->assignment_config ?? [];

        if ($campaign->assignment_scope === CampaignAssignmentScope::Households) {
            $householdIds = $this->positiveIds($config['household_ids'] ?? null);

            $households = $family->households()
                ->active()
                ->when($householdIds !== [], fn ($query) => $query->whereIn('id', $householdIds))
                ->orderBy('name')
                ->get();

            $subjects = [];
            foreach ($households as $household) {
                $subjects[] = [
                    'subject_type' => 'household',
                    'subject_id' => $household->id,
                    'family_membership_id' => null,
                    'household_id' => $household->id,
                    'subject_name' => $household->name,
                ];
            }

            return $subjects;
        }

        $query = $family->memberships()->active()->with('user:id,name');

        if ($campaign->assignment_scope === CampaignAssignmentScope::SelectedCategories) {
            $categoryIds = $this->positiveIds($config['category_ids'] ?? null);
            $query->whereIn('family_category_id', $categoryIds !== [] ? $categoryIds : [-1]);
        } elseif ($campaign->assignment_scope === CampaignAssignmentScope::SelectedMembers) {
            $membershipIds = $this->positiveIds($config['membership_ids'] ?? null);
            $query->whereIn('id', $membershipIds !== [] ? $membershipIds : [-1]);
        }

        $subjects = [];
        foreach ($query->orderBy('id')->get() as $membership) {
            $subjects[] = [
                'subject_type' => 'member',
                'subject_id' => $membership->id,
                'family_membership_id' => $membership->id,
                'household_id' => null,
                'subject_name' => $membership->displayName(),
            ];
        }

        return $subjects;
    }

    /**
     * @return list<int>
     */
    private function positiveIds(mixed $raw): array
    {
        if (! is_array($raw)) {
            return [];
        }

        $ids = [];
        foreach ($raw as $value) {
            if (is_numeric($value) && (int) $value > 0) {
                $ids[] = (int) $value;
            }
        }

        return array_values(array_unique($ids));
    }

    private function dueDateForInstallment(Campaign $campaign, int $installment, int $installmentCount): string
    {
        if ($campaign->schedule_type === CampaignScheduleType::OneTime || $installmentCount === 1) {
            return $campaign->due_date->toDateString();
        }

        $monthsPerStep = $campaign->installment_interval === 'quarterly' ? 3 : 1;
        $computed = Carbon::parse($campaign->starts_on)->addMonthsNoOverflow($monthsPerStep * ($installment - 1));

        return $computed->toDateString();
    }
}
