import { Link, router } from '@inertiajs/react';
import { Activity, ChevronLeft, ChevronRight, Coins, Cpu, Mic, Sparkles, Wrench, X } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Pagination,
    Select,
    StatCard,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';
import { formatDateTime } from '@/lib/utils';
import type { Paginated } from '@/types';

interface UsageStats {
    model_calls: number;
    tool_calls: number;
    failed_calls: number;
    input_tokens: number;
    output_tokens: number;
    audio_milliseconds: number;
    estimated_nano_usd: number | null;
    unpriced_calls: number;
}

interface UsageGroup {
    id: number | null;
    label: string;
    stats: UsageStats;
}

interface RecentToolCall {
    occurred_at: string;
    tool: string | null;
    failed: boolean;
    latency_milliseconds: number | null;
    user: string | null;
    family: string | null;
}

interface UsageReport {
    summary: UsageStats;
    groups: UsageGroup[];
    hasMore: boolean;
    recentTools: RecentToolCall[] | null;
    family: string | null;
    user: string | null;
}

interface AiUsageTotals {
    requests: number;
    model_calls: number;
    tool_calls: number;
    failed_calls: number;
    input_tokens: number;
    output_tokens: number;
    total_tokens: number;
    audio_milliseconds: number;
    estimated_nano_usd: number | null;
    estimated_usd: string;
    unpriced_calls: number;
}

interface AiUsageEventItem {
    id: string;
    occurred_at: string;
    kind: string;
    failed: boolean;
    provider: string | null;
    model: string | null;
    tool: string | null;
    input_tokens: number;
    output_tokens: number;
    audio_milliseconds: number | null;
    latency_milliseconds: number | null;
    estimated_nano_usd: number | null;
    estimated_usd: string;
    user_id: number | null;
    user_name: string | null;
    family_id: number | null;
    family_name: string | null;
}

interface AiUsageFilters {
    days: number;
    since: string;
    group: string;
    family_id: number | null;
    user_id: number | null;
    page: number;
}

interface AiUsageProps {
    group: string;
    days: number;
    since: string;
    page: number;
    report: UsageReport;
    totals: AiUsageTotals;
    events: Paginated<AiUsageEventItem>;
    filters: AiUsageFilters;
}

function formatNanoUSD(nanoUSD: number | null): string {
    if (nanoUSD === null) return '—';
    if (nanoUSD === 0) return '$0.00';
    if (nanoUSD < 1000) return '< $0.000001';
    return `$${(nanoUSD / 1_000_000_000).toFixed(6)}`;
}

function formatAudioDuration(ms: number | null | undefined): string {
    if (!ms || ms <= 0) return '—';
    const seconds = ms / 1000;
    if (seconds < 60) {
        return `${seconds.toFixed(1)}s`;
    }
    const mins = Math.floor(seconds / 60);
    const rem = Math.round(seconds % 60);
    return `${mins}m ${rem}s`;
}

function groupHeading(group: string): string {
    switch (group) {
        case 'user':
            return 'User';
        case 'tool':
            return 'Tool';
        case 'model':
            return 'Model';
        default:
            return 'Family';
    }
}

export default function AiUsage({ group, days, since, page, report, totals, events, filters }: AiUsageProps) {
    const [selectedDays, setSelectedDays] = useState(String(days));
    const [selectedGroup, setSelectedGroup] = useState(group);
    const [familyId, setFamilyId] = useState(filters.family_id !== null ? String(filters.family_id) : '');
    const [userId, setUserId] = useState(filters.user_id !== null ? String(filters.user_id) : '');

    const hasScopedFilters = Boolean(filters.family_id || filters.user_id || filters.since);

    const navigate = (overrides: Record<string, string | number | null | undefined> = {}) => {
        const query = {
            days: overrides.days ?? selectedDays,
            group: overrides.group ?? selectedGroup,
            family_id: 'family_id' in overrides ? overrides.family_id : familyId.trim(),
            user_id: 'user_id' in overrides ? overrides.user_id : userId.trim(),
            page: overrides.page ?? undefined,
            since: 'since' in overrides ? overrides.since : filters.since || undefined,
        };
        router.get(
            routes.withQuery(routes.platform.aiUsage(), query),
            {},
            {
                preserveState: true,
                preserveScroll: true,
                replace: true,
            },
        );
    };

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        navigate({ page: 1 });
    };

    const resetFilters = () => {
        setSelectedDays('30');
        setSelectedGroup('family');
        setFamilyId('');
        setUserId('');
        router.get(routes.platform.aiUsage(), {}, { preserveState: true, preserveScroll: true, replace: true });
    };

    const drillIntoGroup = (item: UsageGroup) => {
        if (item.id === null) return;
        if (group === 'family') {
            setFamilyId(String(item.id));
            navigate({ family_id: String(item.id), page: 1 });
        } else if (group === 'user') {
            setUserId(String(item.id));
            navigate({ user_id: String(item.id), page: 1 });
        }
    };

    return (
        <PlatformLayout title="AI Usage">
            <PageHeader
                title="AI Usage & Cost"
                description={`Model steps, tool executions, token volume, and estimated USD cost since ${formatDateTime(since)}.`}
                badge={
                    <div className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="info">Last {days} days</Badge>
                        {report.family && <Badge variant="secondary">Family: {report.family}</Badge>}
                        {report.user && <Badge variant="secondary">User: {report.user}</Badge>}
                    </div>
                }
            />

            <Card className="mb-6">
                <CardContent className="p-4 sm:p-5">
                    <form onSubmit={handleSubmit} className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <div className="space-y-1.5">
                            <Label htmlFor="ai-days">Window</Label>
                            <Select id="ai-days" value={selectedDays} onChange={(e) => setSelectedDays(e.target.value)}>
                                <option value="7">Last 7 days</option>
                                <option value="30">Last 30 days</option>
                                <option value="90">Last 90 days</option>
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="ai-group">Group by</Label>
                            <Select
                                id="ai-group"
                                value={selectedGroup}
                                onChange={(e) => setSelectedGroup(e.target.value)}
                            >
                                <option value="family">Family</option>
                                <option value="user">User</option>
                                <option value="tool">Tool</option>
                                <option value="model">Model</option>
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="ai-family-id">Family ID</Label>
                            <Input
                                id="ai-family-id"
                                type="number"
                                min={1}
                                value={familyId}
                                onChange={(e) => setFamilyId(e.target.value)}
                                placeholder="All families"
                            />
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="ai-user-id">User ID</Label>
                            <Input
                                id="ai-user-id"
                                type="number"
                                min={1}
                                value={userId}
                                onChange={(e) => setUserId(e.target.value)}
                                placeholder="All users"
                            />
                        </div>

                        <div className="flex items-end gap-2">
                            <Button type="submit" size="md">
                                Apply
                            </Button>
                            {hasScopedFilters && (
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="md"
                                    leftIcon={<X className="h-3.5 w-3.5" />}
                                    onClick={resetFilters}
                                >
                                    Reset
                                </Button>
                            )}
                        </div>
                    </form>
                </CardContent>
            </Card>

            <section aria-label="AI usage totals" className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <StatCard
                    label="Total Requests"
                    value={totals.requests.toLocaleString()}
                    description={`${totals.model_calls.toLocaleString()} model · ${totals.tool_calls.toLocaleString()} tool · ${totals.failed_calls.toLocaleString()} failed`}
                    icon={<Activity className="h-4 w-4" />}
                    tone={totals.failed_calls > 0 ? 'warning' : 'info'}
                />
                <StatCard
                    label="Total Tokens"
                    value={totals.total_tokens.toLocaleString()}
                    description={`${totals.input_tokens.toLocaleString()} in · ${totals.output_tokens.toLocaleString()} out`}
                    icon={<Cpu className="h-4 w-4" />}
                />
                <StatCard
                    label="Estimated Cost"
                    value={totals.estimated_usd}
                    description={
                        totals.unpriced_calls > 0
                            ? `${totals.unpriced_calls.toLocaleString()} unpriced calls`
                            : 'Based on models.dev catalog'
                    }
                    icon={<Coins className="h-4 w-4" />}
                    tone="success"
                />
                <StatCard
                    label="Audio Transcribed"
                    value={formatAudioDuration(totals.audio_milliseconds)}
                    description="Total processed audio duration"
                    icon={<Mic className="h-4 w-4" />}
                />
            </section>

            <Card className="mb-6">
                <CardHeader className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                    <div className="space-y-1">
                        <CardTitle>Usage by {groupHeading(group)}</CardTitle>
                        <CardDescription>
                            Aggregated breakdown across the selected time window (page {page}).
                        </CardDescription>
                    </div>
                    {(page > 1 || report.hasMore) && (
                        <div className="flex items-center gap-1.5">
                            <Button
                                variant="outline"
                                size="sm"
                                disabled={page <= 1}
                                leftIcon={<ChevronLeft className="h-3.5 w-3.5" />}
                                onClick={() => navigate({ page: Math.max(1, page - 1) })}
                            >
                                Prev
                            </Button>
                            <Button
                                variant="outline"
                                size="sm"
                                disabled={!report.hasMore}
                                rightIcon={<ChevronRight className="h-3.5 w-3.5" />}
                                onClick={() => navigate({ page: page + 1 })}
                            >
                                Next
                            </Button>
                        </div>
                    )}
                </CardHeader>
                <CardContent className="p-0">
                    {report.groups.length === 0 ? (
                        <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                            <EmptyState
                                icon={<Sparkles className="h-5 w-5" />}
                                title="No AI usage in this window"
                                description="Events will appear here once members run assistant prompts, tools, or transcriptions."
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>{groupHeading(group)}</TableHead>
                                    <TableHead className="text-right">Model calls</TableHead>
                                    <TableHead className="text-right">Tool calls</TableHead>
                                    <TableHead className="text-right">Failed</TableHead>
                                    <TableHead className="text-right">Input tokens</TableHead>
                                    <TableHead className="text-right">Output tokens</TableHead>
                                    <TableHead className="text-right">Audio</TableHead>
                                    <TableHead className="text-right">Est. USD</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {report.groups.map((item, idx) => {
                                    const canDrill = item.id !== null && (group === 'family' || group === 'user');
                                    return (
                                        <TableRow key={`${item.label}-${item.id ?? idx}`}>
                                            <TableCell className="font-medium text-foreground">
                                                {canDrill ? (
                                                    <button
                                                        type="button"
                                                        onClick={() => drillIntoGroup(item)}
                                                        className="cursor-pointer text-left font-medium text-primary hover:underline"
                                                    >
                                                        {item.label}
                                                    </button>
                                                ) : (
                                                    item.label
                                                )}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {item.stats.model_calls.toLocaleString()}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {item.stats.tool_calls.toLocaleString()}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {item.stats.failed_calls > 0 ? (
                                                    <span className="font-medium text-destructive">
                                                        {item.stats.failed_calls.toLocaleString()}
                                                    </span>
                                                ) : (
                                                    <span className="text-muted-foreground">0</span>
                                                )}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {item.stats.input_tokens.toLocaleString()}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {item.stats.output_tokens.toLocaleString()}
                                            </TableCell>
                                            <TableCell className="text-right text-xs text-muted-foreground tabular-money">
                                                {formatAudioDuration(item.stats.audio_milliseconds)}
                                            </TableCell>
                                            <TableCell className="text-right font-mono text-xs tabular-money">
                                                {formatNanoUSD(item.stats.estimated_nano_usd)}
                                                {item.stats.unpriced_calls > 0 && (
                                                    <span className="block text-[10px] text-muted-foreground">
                                                        +{item.stats.unpriced_calls} unpriced
                                                    </span>
                                                )}
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            {group === 'tool' && report.recentTools && report.recentTools.length > 0 && (
                <Card className="mb-6">
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <Wrench className="h-4 w-4 text-primary" aria-hidden="true" />
                            <span>Recent Tool Calls</span>
                        </CardTitle>
                        <CardDescription>Latest 15 tool invocations in this window.</CardDescription>
                    </CardHeader>
                    <CardContent className="p-0">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Tool</TableHead>
                                    <TableHead>User</TableHead>
                                    <TableHead>Family</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Latency</TableHead>
                                    <TableHead className="text-right">Occurred</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {report.recentTools.map((call, idx) => (
                                    <TableRow key={`${call.occurred_at}-${call.tool ?? idx}-${idx}`}>
                                        <TableCell className="font-mono text-xs font-medium text-foreground">
                                            {call.tool ?? '—'}
                                        </TableCell>
                                        <TableCell className="text-sm text-foreground">{call.user ?? '—'}</TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {call.family ?? '—'}
                                        </TableCell>
                                        <TableCell>
                                            {call.failed ? (
                                                <Badge variant="destructive">Failed</Badge>
                                            ) : (
                                                <Badge variant="success">OK</Badge>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-right font-mono text-xs tabular-money">
                                            {call.latency_milliseconds !== null
                                                ? `${call.latency_milliseconds.toLocaleString()} ms`
                                                : '—'}
                                        </TableCell>
                                        <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                                            {formatDateTime(call.occurred_at)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}

            <Card>
                <CardHeader>
                    <CardTitle>Event Log</CardTitle>
                    <CardDescription>
                        Individual recorded AI usage events ({events.total.toLocaleString()} total).
                    </CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                    {events.data.length === 0 ? (
                        <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                            <EmptyState
                                icon={<Activity className="h-5 w-5" />}
                                title="No events logged"
                                description="No individual AI events match the selected filters."
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Occurred</TableHead>
                                    <TableHead>Kind</TableHead>
                                    <TableHead>Target</TableHead>
                                    <TableHead>Family</TableHead>
                                    <TableHead>User</TableHead>
                                    <TableHead className="text-right">Tokens (in / out)</TableHead>
                                    <TableHead className="text-right">Latency</TableHead>
                                    <TableHead className="text-right">Est. USD</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {events.data.map((ev) => (
                                    <TableRow key={ev.id}>
                                        <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                                            {formatDateTime(ev.occurred_at)}
                                        </TableCell>
                                        <TableCell>
                                            <div className="flex items-center gap-1.5">
                                                <Badge variant="outline" className="capitalize">
                                                    {ev.kind}
                                                </Badge>
                                                {ev.failed && <Badge variant="destructive">Failed</Badge>}
                                            </div>
                                        </TableCell>
                                        <TableCell className="font-mono text-xs text-foreground">
                                            {ev.kind === 'tool'
                                                ? (ev.tool ?? '—')
                                                : [ev.provider, ev.model].filter(Boolean).join(' / ') || '—'}
                                        </TableCell>
                                        <TableCell>
                                            {ev.family_id && ev.family_name ? (
                                                <Link
                                                    href={routes.platform.families.show(ev.family_id)}
                                                    className="text-sm text-foreground hover:text-primary hover:underline"
                                                >
                                                    {ev.family_name}
                                                </Link>
                                            ) : (
                                                <span className="text-xs text-muted-foreground">—</span>
                                            )}
                                        </TableCell>
                                        <TableCell>
                                            {ev.user_id && ev.user_name ? (
                                                <Link
                                                    href={routes.platform.users.show(ev.user_id)}
                                                    className="text-sm text-foreground hover:text-primary hover:underline"
                                                >
                                                    {ev.user_name}
                                                </Link>
                                            ) : (
                                                <span className="text-xs text-muted-foreground">—</span>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-right font-mono text-xs tabular-money">
                                            {ev.input_tokens > 0 || ev.output_tokens > 0
                                                ? `${ev.input_tokens.toLocaleString()} / ${ev.output_tokens.toLocaleString()}`
                                                : ev.audio_milliseconds
                                                  ? formatAudioDuration(ev.audio_milliseconds)
                                                  : '—'}
                                        </TableCell>
                                        <TableCell className="text-right font-mono text-xs text-muted-foreground tabular-money">
                                            {ev.latency_milliseconds !== null
                                                ? `${ev.latency_milliseconds.toLocaleString()} ms`
                                                : '—'}
                                        </TableCell>
                                        <TableCell className="text-right font-mono text-xs tabular-money">
                                            {ev.estimated_usd}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <Pagination paginated={events} />
        </PlatformLayout>
    );
}
