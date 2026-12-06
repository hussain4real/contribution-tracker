<?php

declare(strict_types=1);

namespace App\Actions\Campaigns;

use App\Enums\CampaignScheduleType;
use App\Enums\CampaignStatus;
use App\Models\Campaign;
use App\Models\User;
use App\Support\AuditEventRecorder;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class UpdateActiveCampaignSchedule
{
    public function __construct(private readonly AuditEventRecorder $audit) {}

    /**
     * @param  array{name: string, description?: string|null, target_amount?: int|null, amount_per_obligation: int, due_date: string}  $attributes
     */
    public function handle(Campaign $campaign, User $actor, array $attributes): Campaign
    {
        return DB::transaction(function () use ($campaign, $actor, $attributes): Campaign {
            $locked = Campaign::query()->lockForUpdate()->findOrFail($campaign->id);

            if (! $locked->status->isMutable()) {
                throw ValidationException::withMessages([
                    'status' => 'Closed or cancelled campaigns cannot be edited.',
                ]);
            }

            $before = [
                'name' => $locked->name,
                'target_amount' => $locked->target_amount,
                'amount_per_obligation' => $locked->amount_per_obligation,
                'due_date' => $locked->due_date->toDateString(),
            ];

            $locked->forceFill([
                'name' => $attributes['name'],
                'description' => $attributes['description'] ?? null,
                'target_amount' => $attributes['target_amount'] ?? null,
                'amount_per_obligation' => $attributes['amount_per_obligation'],
                'due_date' => $attributes['due_date'],
            ])->save();

            if ($locked->status === CampaignStatus::Active) {
                $today = now()->toDateString();
                $futureQuery = $locked->obligations()
                    ->where('due_date', '>', $today)
                    ->whereDoesntHave('allocations')
                    ->whereDoesntHave('waivers');

                $updates = ['expected_amount' => $locked->amount_per_obligation];
                if ($locked->schedule_type === CampaignScheduleType::OneTime) {
                    $updates['due_date'] = $locked->due_date->toDateString();
                }

                $futureQuery->update($updates);
            }

            $this->audit->record(
                $locked,
                'campaign.schedule_updated',
                $locked->family_id,
                actorId: $actor->id,
                before: $before,
                after: [
                    'name' => $locked->name,
                    'target_amount' => $locked->target_amount,
                    'amount_per_obligation' => $locked->amount_per_obligation,
                    'due_date' => $locked->due_date->toDateString(),
                ],
            );

            return $locked->refresh();
        }, 3);
    }
}
