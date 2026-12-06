<?php

declare(strict_types=1);

namespace App\Actions\Campaigns;

use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\CampaignObligation;
use App\Models\CampaignObligationWaiver;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class WaiveCampaignObligation
{
    public function __construct(private readonly AuditEventRecorder $audit) {}

    public function handle(
        CampaignObligation $obligation,
        User $actor,
        int $amount,
        string $reason,
    ): CampaignObligationWaiver {
        $trimmedReason = trim($reason);
        if ($trimmedReason === '') {
            throw ValidationException::withMessages([
                'reason' => 'A waiver reason is required.',
            ]);
        }

        if ($amount < 1) {
            throw ValidationException::withMessages([
                'amount' => 'Waiver amount must be at least 1.',
            ]);
        }

        return DB::transaction(function () use ($obligation, $actor, $amount, $trimmedReason): CampaignObligationWaiver {
            $locked = CampaignObligation::query()->lockForUpdate()->findOrFail($obligation->id);
            $campaign = Campaign::query()->lockForUpdate()->findOrFail($locked->campaign_id);

            if ($campaign->status !== CampaignStatus::Active) {
                throw ValidationException::withMessages([
                    'campaign' => 'Waivers can only be recorded for active campaigns.',
                ]);
            }

            $remaining = $locked->remainingAmount();
            if ($amount > $remaining) {
                throw ValidationException::withMessages([
                    'amount' => "Waiver amount cannot exceed the remaining balance ({$remaining}).",
                ]);
            }

            $waiver = CampaignObligationWaiver::query()->create([
                'family_id' => $locked->family_id,
                'campaign_obligation_id' => $locked->id,
                'amount' => $amount,
                'reason' => $trimmedReason,
                'waived_by' => $actor->id,
                'request_id' => $this->audit->requestId(),
            ]);

            $this->audit->record(
                $waiver,
                'campaign_obligation.waived',
                $locked->family_id,
                actorId: $actor->id,
                after: [
                    'campaign_id' => $campaign->id,
                    'campaign_obligation_id' => $locked->id,
                    'amount' => $amount,
                    'reason' => $trimmedReason,
                ],
            );

            return $waiver;
        }, 3);
    }
}
