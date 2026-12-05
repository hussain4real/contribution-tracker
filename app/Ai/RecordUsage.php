<?php

declare(strict_types=1);

namespace App\Ai;

use App\Ai\Agents\FamilyAssistant;
use App\Ai\Agents\FamilySubAgent;
use App\Models\User;
use App\Services\AiUsage;
use App\Services\ModelsDevPricing;
use Illuminate\Support\Facades\Log;
use Laravel\Ai\Events\StepCompleted;
use Laravel\Ai\Events\StepFailed;
use Laravel\Ai\Events\ToolFailed;
use Laravel\Ai\Events\ToolInvoked;
use Laravel\Ai\Events\TranscriptionGenerated;
use Laravel\Ai\Responses\Data\TextUsage;
use Laravel\Ai\Responses\Data\TranscriptionUsage;
use Laravel\Ai\Tools\ToolNameResolver;
use Throwable;

final class RecordUsage
{
    public function __construct(private AiUsage $usage, private ModelsDevPricing $pricing) {}

    public function handle(StepCompleted|StepFailed|ToolInvoked|ToolFailed|TranscriptionGenerated $event): void
    {
        if ($event instanceof TranscriptionGenerated) {
            $actor = auth()->user();
        } else {
            if (! $event->agent instanceof FamilyAssistant && ! $event->agent instanceof FamilySubAgent) {
                return;
            }
            $actor = $event->agent->user;
        }
        if (! $actor instanceof User) {
            return;
        }

        try {
            $details = match (true) {
                $event instanceof ToolInvoked, $event instanceof ToolFailed => [
                    'id' => hash('sha256', $event->invocationId.':tool:'.$event->toolInvocationId),
                    'kind' => 'tool',
                    'tool' => ToolNameResolver::resolve($event->tool),
                    'failed' => (int) ($event instanceof ToolFailed),
                    'latency_milliseconds' => (int) round($event->time),
                ],
                $event instanceof TranscriptionGenerated => [
                    'id' => hash('sha256', $event->invocationId.':transcription'),
                    'kind' => 'transcription',
                    ...$this->modelUsage($event->response->meta->provider ?? $event->provider->name(),
                        $event->response->meta->model ?? $event->model, $event->model, $event->response->usage),
                ],
                default => [
                    'id' => hash('sha256', $event->invocationId.':model:'.$event->stepNumber),
                    'kind' => 'model',
                    'failed' => (int) ($event instanceof StepFailed),
                    'latency_milliseconds' => (int) round($event->time),
                    ...$this->modelUsage(
                        ($event instanceof StepCompleted ? $event->response->meta->provider : null) ?? $event->provider->name(),
                        ($event instanceof StepCompleted ? $event->response->meta->model : null) ?? $event->model,
                        $event->model,
                        $event instanceof StepCompleted ? $event->response->usage : null,
                    ),
                ],
            };

            $this->usage->record([
                ...$details,
                'user_id' => $actor->id,
                'family_id' => $actor->current_family_id ?? $actor->family_id,
                'occurred_at' => now('UTC')->toDateTimeString(),
            ]);
        } catch (Throwable $exception) {
            Log::warning('Could not record AI usage', ['exception' => $exception::class]);
        }
    }

    /** @return array<string, int|string|null> */
    private function modelUsage(string $provider, string $model, string $requestedModel, ?TextUsage $usage): array
    {
        return [
            'provider' => $provider,
            'model' => $model,
            'input_tokens' => $usage->inputTokens ?? 0,
            'output_tokens' => $usage->outputTokens ?? 0,
            'cache_read_input_tokens' => $usage?->cacheReadInputTokens,
            'cache_write_input_tokens' => $usage?->cacheWriteInputTokens,
            'reasoning_tokens' => $usage?->reasoningTokens,
            'audio_milliseconds' => $usage instanceof TranscriptionUsage && $usage->audioSeconds !== null
                ? (int) round($usage->audioSeconds * 1000) : null,
            'estimated_nano_usd' => $usage === null ? null : rescue(
                fn (): ?int => $this->pricing->estimateNanoUsd($provider, $model, $requestedModel, $usage),
                report: false,
            ),
        ];
    }
}
