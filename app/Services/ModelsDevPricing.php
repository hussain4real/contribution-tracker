<?php

declare(strict_types=1);

namespace App\Services;

use Illuminate\Http\Client\ConnectionException;
use Illuminate\Http\Client\StrayRequestException;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Str;
use Laravel\Ai\Responses\Data\TextUsage;
use Laravel\Ai\Responses\Data\TranscriptionUsage;

final class ModelsDevPricing
{
    public const URL = 'https://models.dev/api.json';

    public function estimateNanoUsd(string $provider, string $model, string $requestedModel, TextUsage $usage): ?int
    {
        if ($usage->totalTokens() <= 0) {
            return null;
        }

        $provider = $provider === 'gemini' ? 'google' : $provider;
        $model = Str::chopStart($model, 'models/');
        $requestedModel = Str::chopStart($requestedModel, 'models/');
        $catalog = $this->catalog();
        $rates = $catalog[$provider][$model] ?? null;
        if ($rates === null && preg_match('/-\d{4}-\d{2}-\d{2}$/D', $model) === 1
            && str_starts_with($model, $requestedModel.'-')) {
            $rates = $catalog[$provider][$requestedModel] ?? null;
        }
        if ($rates === null) {
            return null;
        }

        $rates = $this->forContext($rates, $usage->inputTokens);
        $inputRate = $this->rate($rates[$usage instanceof TranscriptionUsage && isset($rates['input_audio']) ? 'input_audio' : 'input'] ?? null);
        $outputRate = $this->rate($rates['output'] ?? null);
        if (($usage->inputTokens > 0 && $inputRate === null) || ($usage->outputTokens > 0 && $outputRate === null)) {
            return null;
        }

        $cached = $usage->cacheReadInputTokens ?? 0;
        $written = $usage->cacheWriteInputTokens ?? 0;
        $reasoning = $usage->reasoningTokens ?? 0;
        $total = max(0, $usage->uncachedInputTokens()) * ($inputRate ?? 0)
            + $cached * ($this->rate($rates['cache_read'] ?? null) ?? $inputRate ?? 0)
            + $written * ($this->rate($rates['cache_write'] ?? null) ?? $inputRate ?? 0)
            + max(0, $usage->outputTokens - $reasoning) * ($outputRate ?? 0)
            + $reasoning * ($this->rate($rates['reasoning'] ?? null) ?? $outputRate ?? 0);

        // Models.dev publishes USD per million tokens. One USD is one billion nanodollars.
        return (int) round($total * 1000);
    }

    /** @return array<string, array<string, array<string, mixed>>> */
    private function catalog(): array
    {
        /** @var array<string, array<string, array<string, mixed>>> $catalog */
        $catalog = once(function (): array {
            $cache = Cache::store('file');
            $key = 'ai-usage:models-dev:v1';
            $cached = $cache->get($key);
            if (is_array($cached)) {
                return $cached;
            }

            try {
                $response = Http::acceptJson()->connectTimeout(1)->timeout(4)->get(self::URL);
                $data = $response->successful() ? $response->json() : null;
            } catch (ConnectionException|StrayRequestException) {
                $data = null;
            }

            $catalog = [];
            if (is_array($data)) {
                foreach (array_keys(config()->array('ai.providers')) as $provider) {
                    $provider = $provider === 'gemini' ? 'google' : $provider;
                    $definition = $data[$provider] ?? null;
                    $models = is_array($definition) ? ($definition['models'] ?? null) : null;
                    if (! is_array($models)) {
                        continue;
                    }
                    foreach ($models as $model => $metadata) {
                        $cost = is_array($metadata) ? ($metadata['cost'] ?? null) : null;
                        if (is_string($model) && is_array($cost)) {
                            $catalog[$provider][$model] = $cost;
                        }
                    }
                }
            }
            $cache->put($key, $catalog, $catalog === [] ? now()->addMinutes(5) : now()->addHours(12));

            return $catalog;
        });

        return $catalog;
    }

    /**
     * @param  array<string, mixed>  $rates
     * @return array<string, mixed>
     */
    private function forContext(array $rates, int $tokens): array
    {
        $threshold = -1;
        $match = [];
        $tiers = $rates['tiers'] ?? null;
        if (is_array($tiers)) {
            foreach ($tiers as $tier) {
                if (! is_array($tier) || ! is_array($tier['tier'] ?? null)) {
                    continue;
                }
                $size = $tier['tier']['size'] ?? null;
                if (($tier['tier']['type'] ?? null) === 'context' && is_int($size) && $tokens > $size && $size > $threshold) {
                    $threshold = $size;
                    $match = $tier;
                }
            }
        } elseif ($tokens > 200_000 && is_array($rates['context_over_200k'] ?? null)) {
            $match = $rates['context_over_200k'];
        }

        foreach (['input', 'output', 'cache_read', 'cache_write', 'reasoning', 'input_audio'] as $rate) {
            if (array_key_exists($rate, $match)) {
                $rates[$rate] = $match[$rate];
            }
        }

        return $rates;
    }

    private function rate(mixed $value): ?float
    {
        return is_numeric($value) && $value >= 0 ? (float) $value : null;
    }
}
