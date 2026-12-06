<?php

declare(strict_types=1);

namespace App\Services;

use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\CampaignPaymentAllocation;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Support\Carbon;
use Illuminate\Support\Collection;

class CampaignReportService
{
    /**
     * Build summary metrics, overdue list, household breakdown, and velocity for a campaign.
     *
     * @return array{
     *     progress: array{expected: int, waived: int, net_expected: int, collected: int, outstanding: int, completion_rate: float, target_amount: int|null, obligation_count: int, settled_count: int},
     *     overdue_obligations: list<array{id: int, subject_type: string, subject_name: string, installment_number: int, expected_amount: int, paid_amount: int, waived_amount: int, remaining_amount: int, due_date: string}>,
     *     household_progress: list<array{household_id: int, household_name: string, obligations_count: int, expected: int, waived: int, collected: int, outstanding: int, completion_rate: float}>,
     *     collection_velocity: array{total_collected: int, active_days: int, average_per_day: float, timeline: list<array{date: string, amount: int, cumulative: int}>},
     *     outstanding_obligations: list<array{id: int, subject_type: string, subject_name: string, installment_number: int, expected_amount: int, paid_amount: int, waived_amount: int, remaining_amount: int, due_date: string}>
     * }
     */
    public function summary(Campaign $campaign): array
    {
        /** @var Collection<int, CampaignObligation> $obligations */
        $obligations = $campaign->obligations()
            ->withSum([
                'allocations as paid_total' => function (Builder $query): void {
                    CampaignPaymentAllocation::applyEffectiveConstraint($query);
                },
            ], 'amount')
            ->withSum('waivers as waived_total', 'amount')
            ->orderBy('due_date')
            ->orderBy('subject_name')
            ->get();

        $expected = 0;
        $waived = 0;
        $collected = 0;
        $settledCount = 0;
        $today = now()->toDateString();

        $overdue = [];
        $outstandingList = [];
        $householdBuckets = [];

        foreach ($obligations as $obligation) {
            $obligationExpected = $obligation->expected_amount;
            $paidAttr = $obligation->getAttribute('paid_total');
            $waivedAttr = $obligation->getAttribute('waived_total');
            $obligationPaid = is_numeric($paidAttr) ? (int) $paidAttr : 0;
            $obligationWaived = is_numeric($waivedAttr) ? (int) $waivedAttr : 0;
            $obligationRemaining = max(0, $obligationExpected - $obligationPaid - $obligationWaived);

            $expected += $obligationExpected;
            $waived += $obligationWaived;
            $collected += $obligationPaid;

            if ($obligationRemaining === 0) {
                $settledCount++;
            } else {
                $item = [
                    'id' => $obligation->id,
                    'subject_type' => $obligation->subject_type,
                    'subject_name' => $obligation->subject_name,
                    'installment_number' => $obligation->installment_number,
                    'expected_amount' => $obligationExpected,
                    'paid_amount' => $obligationPaid,
                    'waived_amount' => $obligationWaived,
                    'remaining_amount' => $obligationRemaining,
                    'due_date' => $obligation->due_date->toDateString(),
                ];

                $outstandingList[] = $item;

                if ($obligation->due_date->toDateString() < $today) {
                    $overdue[] = $item;
                }
            }

            if ($obligation->household_id !== null) {
                $householdId = $obligation->household_id;
                $householdBuckets[$householdId] ??= [
                    'household_id' => $householdId,
                    'household_name' => $obligation->subject_name,
                    'obligations_count' => 0,
                    'expected' => 0,
                    'waived' => 0,
                    'collected' => 0,
                    'outstanding' => 0,
                    'completion_rate' => 0.0,
                ];

                $householdBuckets[$householdId]['obligations_count']++;
                $householdBuckets[$householdId]['expected'] += $obligationExpected;
                $householdBuckets[$householdId]['waived'] += $obligationWaived;
                $householdBuckets[$householdId]['collected'] += $obligationPaid;
                $householdBuckets[$householdId]['outstanding'] += $obligationRemaining;
            }
        }

        foreach ($householdBuckets as $householdId => $bucket) {
            $net = max(0, $bucket['expected'] - $bucket['waived']);
            $householdBuckets[$householdId]['completion_rate'] = $net > 0
                ? round(($bucket['collected'] / $net) * 100, 1)
                : 100.0;
        }

        $netExpected = max(0, $expected - $waived);
        $outstanding = max(0, $netExpected - $collected);

        return [
            'progress' => [
                'expected' => $expected,
                'waived' => $waived,
                'net_expected' => $netExpected,
                'collected' => $collected,
                'outstanding' => $outstanding,
                'completion_rate' => $netExpected > 0 ? round(($collected / $netExpected) * 100, 1) : 0.0,
                'target_amount' => $campaign->target_amount,
                'obligation_count' => $obligations->count(),
                'settled_count' => $settledCount,
            ],
            'overdue_obligations' => $overdue,
            'household_progress' => array_values($householdBuckets),
            'collection_velocity' => $this->velocity($campaign, $collected),
            'outstanding_obligations' => $outstandingList,
        ];
    }

    /**
     * @return array{total_collected: int, active_days: int, average_per_day: float, timeline: list<array{date: string, amount: int, cumulative: int}>}
     */
    private function velocity(Campaign $campaign, int $totalCollected): array
    {
        /** @var Collection<int, object{paid_date: string, day_total: numeric-string|int|float}> $dailyRows */
        $dailyRows = CampaignPaymentAllocation::query()
            ->where('campaign_id', $campaign->id)
            ->effective()
            ->selectRaw('paid_at as paid_date, SUM(amount) as day_total')
            ->groupBy('paid_at')
            ->orderBy('paid_at')
            ->toBase()
            ->get();

        $cumulative = 0;
        $timeline = [];
        foreach ($dailyRows as $row) {
            $amount = (int) $row->day_total;
            $cumulative += $amount;
            $timeline[] = [
                'date' => Carbon::parse($row->paid_date)->toDateString(),
                'amount' => $amount,
                'cumulative' => $cumulative,
            ];
        }

        $startDate = ($campaign->activated_at ?? $campaign->starts_on)->startOfDay();
        $endDate = ($campaign->closed_at ?? $campaign->cancelled_at ?? now())->startOfDay();
        $activeDays = max(1, (int) $startDate->diffInDays($endDate) + 1);

        return [
            'total_collected' => $totalCollected,
            'active_days' => $activeDays,
            'average_per_day' => round($totalCollected / $activeDays, 2),
            'timeline' => $timeline,
        ];
    }
}
