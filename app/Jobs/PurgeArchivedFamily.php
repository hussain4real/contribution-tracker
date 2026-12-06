<?php

declare(strict_types=1);

namespace App\Jobs;

use App\Models\Family;
use App\Models\FamilyMembership;
use Illuminate\Contracts\Queue\ShouldBeUnique;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;

class PurgeArchivedFamily implements ShouldBeUnique, ShouldQueue
{
    use Queueable;

    public int $tries = 3;

    public int $uniqueFor = 3600;

    public function __construct(public readonly int $familyId)
    {
        $this->afterCommit();
    }

    public function uniqueId(): string
    {
        return (string) $this->familyId;
    }

    public function handle(): void
    {
        $family = Family::query()->find($this->familyId);

        if (! $family instanceof Family || ! $family->isArchived() || $family->isOnLegalHold() || $family->purge_after?->isFuture()) {
            return;
        }

        DB::transaction(function (): void {
            $family = Family::query()->lockForUpdate()->find($this->familyId);
            if (! $family instanceof Family || ! $family->isArchived() || $family->isOnLegalHold() || $family->purge_after?->isFuture()) {
                return;
            }

            Storage::disk('local')->deleteDirectory("expense-documents/{$family->id}");
            Storage::disk('local')->deleteDirectory("reports/{$family->id}");
            Storage::disk('local')->deleteDirectory("reconciliation/{$family->id}");

            DB::table('payments')->whereIn('contribution_id', DB::table('contributions')->where('family_id', $family->id)->select('id'))->delete();
            DB::table('financial_reversals')->where('family_id', $family->id)->delete();
            DB::table('provider_settlement_groups')->where('family_id', $family->id)->delete();
            DB::table('payment_batches')->where('family_id', $family->id)->delete();
            DB::table('expenses')->where('family_id', $family->id)->delete();
            DB::table('expense_requests')->where('family_id', $family->id)->delete();
            DB::table('expense_templates')->where('family_id', $family->id)->delete();
            DB::table('expense_budgets')->where('family_id', $family->id)->delete();
            DB::table('expense_categories')->where('family_id', $family->id)->delete();
            $conversations = DB::table('agent_conversations')
                ->where('participant_type', (new FamilyMembership)->getMorphClass())
                ->whereIn('participant_id', $family->memberships()->select('id'));
            DB::table('agent_conversation_messages')->whereIn('conversation_id', (clone $conversations)->select('id'))->delete();
            $conversations->delete();

            DB::table('users')->where('family_id', $family->id)->update(['family_id' => null]);
            DB::table('users')->where('current_family_id', $family->id)->update(['current_family_id' => null]);

            Family::withoutEvents(fn (): bool => (bool) $family->delete());
        });
    }
}
