<?php

declare(strict_types=1);

namespace App\Actions\Campaigns;

use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class CancelCampaign
{
    public function __construct(private readonly AuditEventRecorder $audit) {}

    public function handle(Campaign $campaign, User $actor, string $reason): Campaign
    {
        $trimmedReason = trim($reason);
        if ($trimmedReason === '') {
            throw ValidationException::withMessages([
                'reason' => 'A cancellation reason is required.',
            ]);
        }

        return DB::transaction(function () use ($campaign, $actor, $trimmedReason): Campaign {
            $locked = Campaign::query()->lockForUpdate()->findOrFail($campaign->id);

            if ($locked->status === CampaignStatus::Cancelled) {
                return $locked;
            }

            if (! $locked->status->isMutable()) {
                throw ValidationException::withMessages([
                    'status' => 'Closed campaigns cannot be cancelled.',
                ]);
            }

            $previousStatus = $locked->status->value;
            $locked->forceFill([
                'status' => CampaignStatus::Cancelled,
                'cancelled_at' => now(),
                'cancellation_reason' => $trimmedReason,
            ])->save();

            $this->audit->record(
                $locked,
                'campaign.cancelled',
                $locked->family_id,
                actorId: $actor->id,
                before: ['status' => $previousStatus],
                after: ['status' => CampaignStatus::Cancelled->value, 'reason' => $trimmedReason],
            );

            return $locked->refresh();
        }, 3);
    }
}
