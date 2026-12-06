<?php

declare(strict_types=1);

namespace App\Actions\Campaigns;

use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class CloseCampaign
{
    public function __construct(private readonly AuditEventRecorder $audit) {}

    public function handle(Campaign $campaign, User $actor): Campaign
    {
        return DB::transaction(function () use ($campaign, $actor): Campaign {
            $locked = Campaign::query()->lockForUpdate()->findOrFail($campaign->id);

            if ($locked->status !== CampaignStatus::Active) {
                throw ValidationException::withMessages([
                    'status' => 'Only active campaigns can be closed.',
                ]);
            }

            $locked->forceFill([
                'status' => CampaignStatus::Closed,
                'closed_at' => now(),
            ])->save();

            $this->audit->record(
                $locked,
                'campaign.closed',
                $locked->family_id,
                actorId: $actor->id,
                before: ['status' => CampaignStatus::Active->value],
                after: ['status' => CampaignStatus::Closed->value],
            );

            return $locked->refresh();
        }, 3);
    }
}
