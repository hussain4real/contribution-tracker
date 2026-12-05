<?php

declare(strict_types=1);

namespace App\Services;

use FamilyFunds\D1Staging\D1RuntimeClient;
use FamilyFunds\D1Staging\D1RuntimeProfile;
use Illuminate\Database\Query\Builder;
use Illuminate\Support\Facades\Config;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;
use LogicException;
use stdClass;
use Throwable;

/**
 * @phpstan-type Row array<string, int|float|string|null>
 * @phpstan-type Stats array{model_calls: int, tool_calls: int, failed_calls: int, input_tokens: int, output_tokens: int, audio_milliseconds: int, estimated_nano_usd: int|null, unpriced_calls: int}
 */
final class AiUsage
{
    private const Table = 'ai_usage_events';

    private const Totals = "
        count(case when kind <> 'tool' then 1 end) as model_calls,
        count(case when kind = 'tool' then 1 end) as tool_calls,
        coalesce(sum(case when failed then 1 else 0 end), 0) as failed_calls,
        coalesce(sum(input_tokens), 0) as input_tokens,
        coalesce(sum(output_tokens), 0) as output_tokens,
        coalesce(sum(audio_milliseconds), 0) as audio_milliseconds,
        sum(estimated_nano_usd) as estimated_nano_usd,
        count(case when kind <> 'tool' and estimated_nano_usd is null then 1 end) as unpriced_calls
    ";

    public const PageSize = 25;

    /** @var list<Row> */
    private array $pending = [];

    /** @param Row $event */
    public function record(array $event): void
    {
        if (! $this->usesD1()) {
            DB::table(self::Table)->insertOrIgnore($event);

            return;
        }

        if ($this->pending === []) {
            defer($this->flush(...))->always();
        }
        $this->pending[] = $event;
    }

    private function flush(): void
    {
        $events = $this->pending;
        $this->pending = [];

        try {
            $client = $this->d1();
            foreach (array_chunk($events, 50) as $chunk) {
                $batch = [];
                foreach ($chunk as $event) {
                    $builder = DB::table(self::Table);
                    $batch[] = [
                        'sql' => $builder->getGrammar()->compileInsertOrIgnore($builder, [$event]),
                        'params' => array_values($event),
                    ];
                }
                $client->request('/batch', ['batch' => $batch]);
            }
        } catch (Throwable $exception) {
            Log::warning('Could not save AI usage batch', ['exception' => $exception::class, 'events' => count($events)]);
        }
    }

    /**
     * @param  'family'|'user'|'tool'|'model'  $group
     * @return array{summary: Stats, groups: list<array{id: int|null, label: string, stats: Stats}>, hasMore: bool, recentTools: list<Row>, family: string|null, user: string|null}
     */
    public function report(string $since, ?int $familyId, ?int $userId, string $group, int $page): array
    {
        $base = DB::table(self::Table)->where('occurred_at', '>=', $since);
        if ($familyId !== null) {
            $base->where('ai_usage_events.family_id', $familyId);
        }
        if ($userId !== null) {
            $base->where('ai_usage_events.user_id', $userId);
        }

        $summary = $this->stats($this->rows((clone $base)->selectRaw(self::Totals))[0] ?? []);
        $groups = (clone $base)->selectRaw(self::Totals);
        match ($group) {
            'family' => $this->groupByOwner($groups, 'families', 'family_id'),
            'user' => $this->groupByOwner($groups, 'users', 'user_id'),
            'tool' => $groups->where('kind', 'tool')->addSelect('tool as label')->groupBy('tool'),
            'model' => $groups->whereNotNull('model')->addSelect('model as label', 'provider')->groupBy('provider', 'model'),
        };
        $ordered = $groups->orderByDesc('model_calls')->orderByDesc('tool_calls')->orderBy('label');
        if ($group === 'family' || $group === 'user') {
            $ordered->orderBy('owner_id');
        } elseif ($group === 'model') {
            $ordered->orderBy('provider');
        }

        $rows = $this->rows($ordered->offset(($page - 1) * self::PageSize)->limit(self::PageSize + 1));
        $results = [];
        foreach (array_slice($rows, 0, self::PageSize) as $row) {
            $label = $row['label'] ?? null;
            $provider = $row['provider'] ?? null;
            $results[] = [
                'id' => isset($row['owner_id']) ? (int) $row['owner_id'] : null,
                'label' => ($provider === null ? '' : $provider.' / ').($label ?? ($group === 'user' ? 'Deleted user' : 'No family')),
                'stats' => $this->stats($row),
            ];
        }

        $recentTools = $group === 'tool' ? $this->rows((clone $base)
            ->leftJoin('users', 'users.id', '=', 'ai_usage_events.user_id')
            ->leftJoin('families', 'families.id', '=', 'ai_usage_events.family_id')
            ->where('kind', 'tool')
            ->select('occurred_at', 'tool', 'failed', 'latency_milliseconds', 'users.name as user', 'families.name as family')
            ->orderByDesc('occurred_at')->orderByDesc('ai_usage_events.id')->limit(15)) : [];

        return [
            'summary' => $summary,
            'groups' => $results,
            'hasMore' => count($rows) > self::PageSize,
            'recentTools' => $recentTools,
            'family' => $this->ownerName('families', $familyId),
            'user' => $this->ownerName('users', $userId),
        ];
    }

    /**
     * @param  'families'|'users'  $table
     * @param  'family_id'|'user_id'  $foreignKey
     */
    private function groupByOwner(Builder $query, string $table, string $foreignKey): Builder
    {
        $key = 'ai_usage_events.'.$foreignKey;

        return $query->leftJoin($table, $table.'.id', '=', $key)
            ->addSelect($key.' as owner_id', $table.'.name as label')
            ->groupBy($key, $table.'.name');
    }

    /** @param 'families'|'users' $table */
    private function ownerName(string $table, ?int $id): ?string
    {
        if ($id === null) {
            return null;
        }
        $name = $this->rows(DB::table($table)->where('id', $id)->select('name')->limit(1))[0]['name'] ?? null;

        return is_string($name) ? $name : '#'.$id;
    }

    /**
     * @param  Row  $row
     * @return Stats
     */
    private function stats(array $row): array
    {
        return [
            'model_calls' => (int) ($row['model_calls'] ?? 0),
            'tool_calls' => (int) ($row['tool_calls'] ?? 0),
            'failed_calls' => (int) ($row['failed_calls'] ?? 0),
            'input_tokens' => (int) ($row['input_tokens'] ?? 0),
            'output_tokens' => (int) ($row['output_tokens'] ?? 0),
            'audio_milliseconds' => (int) ($row['audio_milliseconds'] ?? 0),
            'estimated_nano_usd' => isset($row['estimated_nano_usd']) ? (int) $row['estimated_nano_usd'] : null,
            'unpriced_calls' => (int) ($row['unpriced_calls'] ?? 0),
        ];
    }

    /** @return list<Row> */
    private function rows(Builder $query): array
    {
        if (! $this->usesD1()) {
            /** @var list<Row> $rows */
            $rows = $query->get()->map(fn (stdClass $row): array => (array) $row)->all();

            return $rows;
        }

        $bindings = array_map(
            static fn (mixed $binding): int|string => is_int($binding) || is_string($binding)
                ? $binding : throw new LogicException('Unsupported AI usage query binding.'),
            $query->getBindings(),
        );

        return $this->d1()->rows($query->toSql(), $bindings);
    }

    private function usesD1(): bool
    {
        return config('d1-production.enabled') === true || config('d1-staging.enabled') === true;
    }

    private function d1(): D1RuntimeClient
    {
        return once(fn (): D1RuntimeClient => new D1RuntimeClient(
            Config::string(D1RuntimeProfile::key('url')),
            Config::string(D1RuntimeProfile::key('token')),
            Config::string(D1RuntimeProfile::key('database')),
        ));
    }
}
