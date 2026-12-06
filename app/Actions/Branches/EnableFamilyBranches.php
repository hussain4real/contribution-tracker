<?php

declare(strict_types=1);

namespace App\Actions\Branches;

use App\Models\BranchMembership;
use App\Models\Campaign;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\Family;
use App\Models\FamilyBranch;
use App\Models\FamilyMembership;
use App\Models\FundAdjustment;
use App\Models\PaymentBatch;
use App\Models\ReconciliationPeriod;
use App\Models\ReportArtifact;
use App\Models\ReportDelivery;
use App\Models\ReportSchedule;
use App\Services\FamilyRoleService;
use Illuminate\Database\Eloquent\Collection as EloquentCollection;
use Illuminate\Support\Facades\DB;

class EnableFamilyBranches
{
    public function __construct(
        private readonly FamilyRoleService $roleService,
    ) {}

    public function handle(Family $family): FamilyBranch
    {
        return DB::transaction(function () use ($family): FamilyBranch {
            $lockedFamily = Family::query()->lockForUpdate()->findOrFail($family->id);

            /** @var FamilyBranch $headOffice */
            $headOffice = FamilyBranch::query()->firstOrCreate(
                [
                    'family_id' => $lockedFamily->id,
                    'slug' => 'head-office',
                ],
                [
                    'name' => 'Head Office',
                    'code' => 'HQ',
                    'is_head_office' => true,
                ],
            );

            if (! $lockedFamily->branches_enabled) {
                $lockedFamily->forceFill(['branches_enabled' => true])->save();
            }

            $this->roleService->migrateLegacyRoles($lockedFamily);

            FamilyMembership::query()
                ->where('family_id', $lockedFamily->id)
                ->orderBy('id')
                ->chunkById(200, function (EloquentCollection $memberships) use ($lockedFamily, $headOffice): void {
                    foreach ($memberships as $membership) {
                        $branchId = $membership->primary_branch_id ?? $headOffice->id;

                        if ($membership->primary_branch_id === null) {
                            $membership->forceFill(['primary_branch_id' => $headOffice->id])->save();
                        }

                        BranchMembership::query()->firstOrCreate(
                            [
                                'branch_id' => $branchId,
                                'family_membership_id' => $membership->id,
                            ],
                            [
                                'family_id' => $lockedFamily->id,
                                'is_primary' => true,
                                'is_branch_officer' => $membership->role->canRecordPayments(),
                            ],
                        );
                    }
                });

            $this->backfillBranchColumn(Contribution::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(PaymentBatch::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(Expense::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(FundAdjustment::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(Campaign::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(ReconciliationPeriod::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(ReportSchedule::class, $lockedFamily->id, $headOffice->id);
            $this->backfillBranchColumn(ReportArtifact::class, $lockedFamily->id, $headOffice->id);

            ReportDelivery::query()
                ->whereNull('branch_id')
                ->whereHas('schedule', fn ($query) => $query->where('family_id', $lockedFamily->id))
                ->orderBy('id')
                ->chunkById(200, function (EloquentCollection $deliveries) use ($headOffice): void {
                    ReportDelivery::query()
                        ->whereIntegerInRaw('id', $deliveries->pluck('id')->all())
                        ->update(['branch_id' => $headOffice->id]);
                });

            $family->refresh();

            return $headOffice;
        });
    }

    /**
     * @param  class-string<Contribution|PaymentBatch|Expense|FundAdjustment|Campaign|ReconciliationPeriod|ReportSchedule|ReportArtifact>  $modelClass
     */
    private function backfillBranchColumn(string $modelClass, int $familyId, int $branchId): void
    {
        $modelClass::query()
            ->where('family_id', $familyId)
            ->whereNull('branch_id')
            ->orderBy('id')
            ->chunkById(200, function (EloquentCollection $records) use ($modelClass, $branchId): void {
                $modelClass::query()
                    ->whereIntegerInRaw('id', $records->pluck('id')->all())
                    ->update(['branch_id' => $branchId]);
            });
    }
}
