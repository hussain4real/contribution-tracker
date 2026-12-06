<x-filament-panels::page>
    @pushOnce('styles')
        @vite('resources/css/ai-usage.css')
    @endPushOnce

    @php
        $summary = $report['summary'];
        $labels = ['family' => 'Families', 'user' => 'Users', 'tool' => 'Tools', 'model' => 'Models'];
        $metrics = [
            'Model calls' => number_format($summary['model_calls']),
            'Input tokens' => number_format($summary['input_tokens']),
            'Output tokens' => number_format($summary['output_tokens']),
            'Tool calls' => number_format($summary['tool_calls']),
            'Estimated cost' => $this->cost($summary['estimated_nano_usd']),
        ];
    @endphp

    <div class="flex flex-wrap items-end justify-between gap-4">
        <div class="flex flex-wrap items-center gap-2">
            @if ($report['family'] !== null)
                <x-filament::button size="sm" color="gray" icon="heroicon-m-x-mark" wire:click="filterFamily(null)" aria-label="Clear family filter">
                    {{ $report['family'] }}
                </x-filament::button>
            @endif
            @if ($report['user'] !== null)
                <x-filament::button size="sm" color="gray" icon="heroicon-m-x-mark" wire:click="filterUser(null)" aria-label="Clear user filter">
                    {{ $report['user'] }}
                </x-filament::button>
            @endif
        </div>
        <div class="space-y-1">
            <label for="usage-period" class="text-sm font-medium">Period (UTC)</label>
            <x-filament::input.wrapper>
                <x-filament::input.select id="usage-period" wire:model.live="days">
                    <option value="7">Last 7 days</option>
                    <option value="30">Last 30 days</option>
                    <option value="90">Last 90 days</option>
                </x-filament::input.select>
            </x-filament::input.wrapper>
        </div>
    </div>

    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
        @foreach ($metrics as $label => $value)
            <x-filament::section compact wire:key="metric-{{ $label }}">
                <dl>
                    <dt class="text-sm font-medium text-gray-500 dark:text-gray-400">{{ $label }}</dt>
                    <dd class="mt-1 text-xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ $value }}</dd>
                </dl>
                @if ($label === 'Estimated cost')
                    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">USD · {{ number_format($summary['unpriced_calls']) }} unpriced</p>
                @elseif ($label === 'Model calls' && $summary['audio_milliseconds'] > 0)
                    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ number_format($summary['audio_milliseconds'] / 1000, 1) }} s transcribed</p>
                @endif
            </x-filament::section>
        @endforeach
    </div>

    <x-filament::section>
        <x-slot name="heading">Usage breakdown</x-slot>
        <div class="space-y-4">
            <x-filament::tabs label="Usage breakdown">
                @foreach ($labels as $key => $label)
                    <x-filament::tabs.item :active="$group === $key" wire:click="showBreakdown('{{ $key }}')">
                        {{ $label }}
                    </x-filament::tabs.item>
                @endforeach
            </x-filament::tabs>

            @if ($report['groups'] === [])
                <p class="py-6 text-sm text-gray-500 dark:text-gray-400">No {{ $group === 'tool' ? 'tool executions' : 'usage' }} in this period.</p>
            @else
                <div class="overflow-x-auto">
                    <table class="w-full text-left text-sm">
                        <caption class="sr-only">AI usage by {{ strtolower($labels[$group]) }}</caption>
                        <thead class="border-b border-gray-200 text-gray-500 dark:border-gray-800 dark:text-gray-400">
                            <tr>
                                <th scope="col" class="px-3 py-3">{{ ucfirst($group) }}</th>
                                @if ($group !== 'tool')
                                    <th scope="col" class="px-3 py-3 text-right">Model calls</th>
                                    <th scope="col" class="px-3 py-3 text-right">Input tokens</th>
                                    <th scope="col" class="px-3 py-3 text-right">Output tokens</th>
                                    <th scope="col" class="px-3 py-3 text-right">Cost (USD)</th>
                                    <th scope="col" class="px-3 py-3 text-right">Unpriced</th>
                                @endif
                                @if ($group !== 'model')
                                    <th scope="col" class="px-3 py-3 text-right">Tool calls</th>
                                @endif
                                <th scope="col" class="px-3 py-3 text-right">Failed</th>
                            </tr>
                        </thead>
                        <tbody class="divide-y divide-gray-100 dark:divide-gray-800">
                            @foreach ($report['groups'] as $row)
                                @php($stats = $row['stats'])
                                <tr>
                                    <th scope="row" class="px-3 py-3 text-left font-medium">
                                        @if ($row['id'] !== null && $group === 'family')
                                            <x-filament::link tag="button" wire:click="filterFamily({{ $row['id'] }})">{{ $row['label'] }}</x-filament::link>
                                        @elseif ($row['id'] !== null && $group === 'user')
                                            <x-filament::link tag="button" wire:click="filterUser({{ $row['id'] }})">{{ $row['label'] }}</x-filament::link>
                                        @else
                                            {{ $row['label'] }}
                                        @endif
                                    </th>
                                    @if ($group !== 'tool')
                                        <td class="px-3 py-3 text-right tabular-nums">{{ number_format($stats['model_calls']) }}</td>
                                        <td class="px-3 py-3 text-right tabular-nums">{{ number_format($stats['input_tokens']) }}</td>
                                        <td class="px-3 py-3 text-right tabular-nums">{{ number_format($stats['output_tokens']) }}</td>
                                        <td class="px-3 py-3 text-right tabular-nums">{{ $this->cost($stats['estimated_nano_usd']) }}</td>
                                        <td class="px-3 py-3 text-right tabular-nums">{{ number_format($stats['unpriced_calls']) }}</td>
                                    @endif
                                    @if ($group !== 'model')
                                        <td class="px-3 py-3 text-right tabular-nums">{{ number_format($stats['tool_calls']) }}</td>
                                    @endif
                                    <td class="px-3 py-3 text-right tabular-nums">{{ number_format($stats['failed_calls']) }}</td>
                                </tr>
                            @endforeach
                        </tbody>
                    </table>
                </div>
            @endif

            @if ($pageNumber > 1 || $report['hasMore'])
                <nav class="flex items-center justify-end gap-3" aria-label="Usage pages">
                    <x-filament::button size="sm" color="gray" :disabled="$pageNumber <= 1" wire:click="changePage(-1)">
                        Previous
                    </x-filament::button>
                    <span class="text-sm">Page {{ $pageNumber }}</span>
                    <x-filament::button size="sm" color="gray" :disabled="! $report['hasMore']" wire:click="changePage(1)">
                        Next
                    </x-filament::button>
                </nav>
            @endif
        </div>
    </x-filament::section>

    @if ($group === 'tool' && $report['recentTools'] !== [])
        <x-filament::section>
            <x-slot name="heading">Recent tool executions</x-slot>
            <div class="overflow-x-auto">
                <table class="w-full text-left text-sm">
                    <thead class="border-b border-gray-200 text-gray-500 dark:border-gray-800 dark:text-gray-400">
                        <tr>
                            <th scope="col" class="px-3 py-3">Time (UTC)</th>
                            <th scope="col" class="px-3 py-3">Tool</th>
                            <th scope="col" class="px-3 py-3">User</th>
                            <th scope="col" class="px-3 py-3">Family</th>
                            <th scope="col" class="px-3 py-3">Result</th>
                            <th scope="col" class="px-3 py-3 text-right">Duration</th>
                        </tr>
                    </thead>
                    <tbody class="divide-y divide-gray-100 dark:divide-gray-800">
                        @foreach ($report['recentTools'] as $call)
                            <tr>
                                <td class="px-3 py-3 whitespace-nowrap tabular-nums">{{ $call['occurred_at'] }}</td>
                                <th scope="row" class="px-3 py-3 font-medium">{{ $call['tool'] }}</th>
                                <td class="px-3 py-3">{{ $call['user'] ?? 'Deleted user' }}</td>
                                <td class="px-3 py-3">{{ $call['family'] ?? 'No family' }}</td>
                                <td class="px-3 py-3">
                                    <x-filament::badge :color="$call['failed'] ? 'danger' : 'gray'">
                                        {{ $call['failed'] ? 'Failed' : 'Returned' }}
                                    </x-filament::badge>
                                </td>
                                <td class="px-3 py-3 text-right whitespace-nowrap tabular-nums">{{ number_format((int) $call['latency_milliseconds']) }} ms</td>
                            </tr>
                        @endforeach
                    </tbody>
                </table>
            </div>
        </x-filament::section>
    @endif

    <p class="text-sm text-gray-500 dark:text-gray-400">
        Model costs are estimated from reported tokens and
        <x-filament::link href="https://models.dev/" target="_blank" rel="noopener">Models.dev</x-filament::link>
        prices at capture time. Tool executions are counted separately.
    </p>
</x-filament-panels::page>
