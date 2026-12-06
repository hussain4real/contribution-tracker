<?php

declare(strict_types=1);

namespace App\Support;

use App\Models\CampaignPaymentAllocation;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\FundAdjustment;
use App\Models\Payment;
use Illuminate\Database\Eloquent\Builder;

class EffectiveLedger
{
    /**
     * @param  list<int>|null  $branchIds
     * @return Builder<Payment>
     */
    public function paymentsForFamily(int $familyId, ?array $branchIds = null): Builder
    {
        return Payment::query()
            ->effective()
            ->whereIn(
                'contribution_id',
                Contribution::query()
                    ->where('family_id', $familyId)
                    ->when(
                        $branchIds !== null,
                        fn (Builder $query): Builder => $query->whereIntegerInRaw('branch_id', $branchIds ?? []),
                    )
                    ->select('id'),
            );
    }

    /**
     * @param  list<int>|null  $branchIds
     * @return Builder<CampaignPaymentAllocation>
     */
    public function campaignAllocationsForFamily(int $familyId, ?array $branchIds = null): Builder
    {
        return CampaignPaymentAllocation::query()
            ->where('family_id', $familyId)
            ->effective()
            ->when(
                $branchIds !== null,
                fn (Builder $query): Builder => $query->whereHas(
                    'campaign',
                    fn (Builder $campaignQuery): Builder => $campaignQuery->whereIntegerInRaw('branch_id', $branchIds ?? []),
                ),
            );
    }

    /**
     * @param  list<int>|null  $branchIds
     * @return Builder<Expense>
     */
    public function expensesForFamily(int $familyId, ?array $branchIds = null): Builder
    {
        return Expense::query()
            ->where('family_id', $familyId)
            ->effective()
            ->when(
                $branchIds !== null,
                fn (Builder $query): Builder => $query->whereIntegerInRaw('branch_id', $branchIds ?? []),
            );
    }

    /**
     * @param  list<int>|null  $branchIds
     * @return Builder<FundAdjustment>
     */
    public function adjustmentsForFamily(int $familyId, ?array $branchIds = null): Builder
    {
        return FundAdjustment::query()
            ->where('family_id', $familyId)
            ->effective()
            ->when(
                $branchIds !== null,
                fn (Builder $query): Builder => $query->whereIntegerInRaw('branch_id', $branchIds ?? []),
            );
    }

    /**
     * @param  list<int>|null  $branchIds
     */
    public function paymentsTotal(int $familyId, ?array $branchIds = null): int
    {
        return (int) $this->paymentsForFamily($familyId, $branchIds)->sum('amount')
            + (int) $this->campaignAllocationsForFamily($familyId, $branchIds)->sum('amount');
    }

    /**
     * @param  list<int>|null  $branchIds
     */
    public function expensesTotal(int $familyId, ?array $branchIds = null): int
    {
        return (int) $this->expensesForFamily($familyId, $branchIds)->sum('amount');
    }

    /**
     * @param  list<int>|null  $branchIds
     */
    public function adjustmentsTotal(int $familyId, ?array $branchIds = null): int
    {
        return (int) $this->adjustmentsForFamily($familyId, $branchIds)->sum('amount');
    }

    /**
     * @param  list<int>|null  $branchIds
     */
    public function balance(int $familyId, ?array $branchIds = null): int
    {
        return $this->paymentsTotal($familyId, $branchIds)
            + $this->adjustmentsTotal($familyId, $branchIds)
            - $this->expensesTotal($familyId, $branchIds);
    }
}
