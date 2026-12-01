<?php

declare(strict_types=1);

namespace App\Services;

use App\Features\AiAssistant;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\User;
use App\Support\PlatformPlanCatalog;
use Illuminate\Database\Query\Builder;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\DB;
use Laravel\Ai\Approvals\Decision;
use Laravel\Ai\Approvals\Decisions;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Contracts\ConversationStore;
use Laravel\Ai\Enums\MessageStatus;
use Laravel\Ai\Tools\Request;
use Laravel\Pennant\Feature;

class AiToolApprovals
{
    private const int LifetimeMinutes = 10;

    public function membership(User $user, Family $family): FamilyMembership
    {
        $membership = $user->membershipForFamily($family);
        abort_unless($membership instanceof FamilyMembership && ! $family->isArchived() && ! $family->isSuspended(), 403);

        return $membership;
    }

    public function conversations(User|FamilyMembership $participant): Builder
    {
        return DB::table('agent_conversations')
            ->where('participant_type', $participant->getMorphClass())
            ->where('participant_id', $participant->getKey());
    }

    /** @return array{message_id: string, expired: bool, calls: list<array{id: string, tool: string, arguments: array<string, mixed>, reason: string|null}>}|null */
    public function pending(string $conversation): ?array
    {
        $message = DB::table('agent_conversation_messages')->where('conversation_id', $conversation)
            ->orderByDesc('id')->first(['id', 'role', 'status', 'updated_at']);
        if ($message === null || $message->role !== 'assistant' || $message->status !== MessageStatus::Paused->value
            || ! is_string($message->id) || ! is_string($message->updated_at)) {
            return null;
        }

        $store = app(ConversationStore::class);
        $calls = array_map(fn (PendingApproval $approval): array => [
            'id' => $approval->id,
            'tool' => $approval->tool,
            'arguments' => $approval->arguments,
            'reason' => $approval->reason,
        ], $store->pendingApprovalsFor($conversation));

        return $calls === [] ? null : [
            'message_id' => $message->id,
            'expired' => now()->gte(Carbon::parse($message->updated_at)->addMinutes(self::LifetimeMinutes)),
            'calls' => $calls,
        ];
    }

    /**
     * @param  array<string, string>  $input
     * @return array{decisions: Decisions, approved: array<string, string>}
     */
    public function decide(FamilyMembership $membership, string $conversation, string $message, array $input): array
    {
        abort_unless($this->conversations($membership)->where('id', $conversation)->exists(), 404);
        $pending = $this->pending($conversation);
        abort_unless($pending !== null && $pending['message_id'] === $message, 409, 'This approval request has already changed.');

        $callIds = array_column($pending['calls'], 'id');
        abort_if(array_diff(array_keys($input), $callIds) !== [], 422, 'One of the decisions is for an unknown action.');
        $decisions = [];
        $approved = [];
        foreach ($pending['calls'] as $call) {
            $id = $call['id'];
            abort_unless(isset($input[$id]), 422, 'Choose a decision for every proposed action.');
            abort_if($input[$id] === 'approve' && $pending['expired'], 410, 'The proposal expired. Ask the assistant to prepare a new one.');
            if ($input[$id] === 'approve') {
                abort_if($call['tool'] === 'SendInvitation' && ! $membership->role->canAddMembers(), 403);
                $decisions[$id] = Decision::approve();
                $approved[$id] = $this->fingerprint($call['tool'], $call['arguments']);
            } else {
                $decisions[$id] = Decision::reject('The user declined this action.');
            }
        }
        $key = 'ai-approval:'.hash('sha256', $conversation.'|'.$message.'|'.implode('|', array_keys($decisions)));
        abort_unless(Cache::add($key, true, now()->addMinutes(self::LifetimeMinutes)), 409, 'This decision is already being processed.');

        return ['decisions' => Decisions::from($decisions), 'approved' => $approved];
    }

    /** @param array<string, string> $approved */
    public function consume(FamilyMembership $membership, string $tool, Request $request, array $approved): bool
    {
        $id = $request->toolCallId();
        $family = $membership->family;
        Feature::flushCache();
        if ($family->isArchived() || $family->isSuspended() || ! app(FamilyEntitlements::class)->allows($family, PlatformPlanCatalog::AiAssistant)
            || ! Feature::for($membership->user)->active(AiAssistant::class)) {
            return false;
        }

        return $id !== null
            && ($approved[$id] ?? null) === $this->fingerprint($tool, $request->all())
            && Cache::add('ai-tool-execution:'.hash('sha256', $membership->id.'|'.$id.'|'.$approved[$id]), true, now()->addMinutes(self::LifetimeMinutes));
    }

    /** @param array<string, mixed> $arguments */
    private function fingerprint(string $tool, array $arguments): string
    {
        ksort($arguments);

        return hash('sha256', $tool.'|'.json_encode($arguments, JSON_THROW_ON_ERROR));
    }
}
