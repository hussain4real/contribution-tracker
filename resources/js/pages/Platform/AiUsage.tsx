import { Link, router } from '@inertiajs/react';
import {
    Activity,
    ArrowUpRight,
    AudioLines,
    ChevronDown,
    ChevronLeft,
    ChevronRight,
    CircleAlert,
    Coins,
    Cpu,
    MessageCircle,
    Monitor,
    SlidersHorizontal,
    X,
} from 'lucide-react';
import { useState, type FormEvent, type ReactNode } from 'react';
import {
    Badge,
    Button,
    Card,
    CardDescription,
    CardHeader,
    CardTitle,
    Input,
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
import { cn } from '@/lib/utils';
import type { Paginated } from '@/types';

const groups = {
    channel: 'Channels',
    user: 'People',
    family: 'Families',
    model: 'Models',
    provider: 'Providers',
    kind: 'Operations',
    tool: 'Tools',
};
const channels = { whatsapp: 'WhatsApp', app: 'In-app', unknown: 'Unattributed' };
const operations = { model: 'Model step', transcription: 'Transcription', speech: 'Spoken reply', tool: 'Tool call' };
const results = { success: 'Successful', failed: 'Failed' };
const pricing = { priced: 'Estimate available', unpriced: 'Estimate missing' };
const ordering = {
    newest: 'Newest first',
    oldest: 'Oldest first',
    tokens: 'Most tokens',
    cost: 'Highest cost',
    latency: 'Slowest first',
};
type Group = keyof typeof groups;
type Filter = {
    view: 'calls' | 'voice';
    days: number;
    since: string;
    until: string;
    group: Group;
    group_page: number;
    family_id: number | null;
    user_id: number | null;
    person: string;
    family_name: string;
    channel: keyof typeof channels | '';
    kind: keyof typeof operations | '';
    model: string;
    provider: string;
    tool: string;
    status: keyof typeof results | '';
    pricing: keyof typeof pricing | '';
    sort: keyof typeof ordering;
    min_tokens: number | null;
    max_tokens: number | null;
};
type Usage = {
    input_tokens: number;
    output_tokens: number;
    cache_read_tokens: number | null;
    cache_write_tokens: number | null;
    reasoning_tokens: number | null;
    audio_milliseconds: number | null;
    estimated_nano_usd: number | null;
};
type Stats = Usage & {
    requests: number;
    people: number;
    families: number;
    total_tokens: number;
    tool_calls: number;
    transcriptions: number;
    speech_replies: number;
    failed_calls: number;
    unpriced_calls: number;
    avg_latency_ms: number | null;
};
type UsageGroup = { id: number | null; label: string; provider: string | null; stats: Stats };
type UsageEvent = Usage & {
    id: string;
    channel: keyof typeof channels;
    kind: keyof typeof operations;
    occurred_at: string;
    user_id: number | null;
    user_name: string | null;
    family_id: number | null;
    family_name: string | null;
    provider: string | null;
    model: string | null;
    tool: string | null;
    failed: boolean;
    latency_milliseconds: number | null;
    estimated_usd: string;
};
interface SharedProps {
    filters: Filter;
    report: { groups: UsageGroup[]; hasMore: boolean; family: string | null; user: string | null };
    totals: Stats & { estimated_usd: string };
    options: Record<'model' | 'provider' | 'tool', string[]>;
}
type VoiceNote = SharedProps['totals'] & { steps: UsageEvent[] };
type Calls = { events: Paginated<UsageEvent>; voiceNotes?: never };
type Notes = { voiceNotes: Paginated<VoiceNote>; events?: never };
type Props = SharedProps & (Calls | Notes);
const numbers = new Intl.NumberFormat('en-US');
const number = (value: number) => numbers.format(value);
function count(n: number, singular: string, plural = singular + 's') {
    return number(n) + ' ' + (n === 1 ? singular : plural);
}
const utc = new Intl.DateTimeFormat('en-GB', {
    timeZone: 'UTC',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
});
function duration(ms: number | null) {
    if (ms === null) return '—';
    if (ms < 1000) return `${Math.round(ms)} ms`;
    if (ms < 60000) return `${(ms / 1000).toFixed(1)} s`;
    const seconds = Math.round(ms / 1000);
    return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
}

function cost(nano: number | null) {
    if (nano === null) return '—';
    if (!nano) return '$0.00';
    return nano < 1000 ? '< $0.000001' : '$' + (nano / 1_000_000_000).toFixed(6);
}

function href(filters: Filter, changes: Partial<Filter> & { page?: number }) {
    return routes.withQuery(routes.platform.aiUsage(), { ...filters, group_page: 1, ...changes });
}

function UsageViews({ filters: f }: Pick<Props, 'filters'>) {
    return (
        <nav aria-label="AI usage views" className="flex gap-4 border-b border-border sm:gap-6">
            {(['calls', 'voice'] as const).map((view) => (
                <Link
                    key={view}
                    href={href(f, { view, channel: view === f.view ? f.channel : '' })}
                    aria-current={f.view === view ? 'page' : undefined}
                    className={cn(
                        'flex items-center gap-2 border-b-2 pb-3 text-sm font-semibold',
                        f.view === view
                            ? 'border-primary text-primary'
                            : 'border-transparent text-muted-foreground hover:text-foreground',
                    )}
                >
                    {view === 'voice' ? (
                        <AudioLines aria-hidden="true" className="size-4" />
                    ) : (
                        <Activity aria-hidden="true" className="size-4" />
                    )}
                    {view === 'voice' ? 'WhatsApp voice notes' : 'All calls'}
                </Link>
            ))}
        </nav>
    );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
    return (
        <label className="grid min-w-0 gap-1.5 text-sm font-medium">
            {label}
            {children}
        </label>
    );
}

function Choices({ values }: { values: Record<string, string> }) {
    return Object.entries(values).map(([key, label]) => (
        <option key={key} value={key}>
            {label}
        </option>
    ));
}

function UsageFilters({ filters: f, report, options }: Pick<Props, 'filters' | 'report' | 'options'>) {
    const [period, setPeriod] = useState(f.since || f.until ? 'custom' : String(f.days));
    const [expanded, setExpanded] = useState(false);
    const [error, setError] = useState('');
    const [submitting, setSubmitting] = useState(false);
    const chips: [keyof Filter, string][] = [];
    if (f.channel && f.view !== 'voice') chips.push(['channel', channels[f.channel]]);
    if (f.model) chips.push(['model', f.model]);
    if (f.provider) chips.push(['provider', f.provider]);
    if (f.kind) chips.push(['kind', operations[f.kind]]);
    if (f.status) chips.push(['status', results[f.status]]);
    if (f.tool) chips.push(['tool', f.tool]);
    if (f.pricing) chips.push(['pricing', pricing[f.pricing]]);
    if (f.person) chips.push(['person', 'Person · ' + f.person]);
    if (f.family_name) chips.push(['family_name', 'Family · ' + f.family_name]);
    if (f.user_id) chips.push(['user_id', `${report.user || 'User'} · #${f.user_id}`]);
    if (f.family_id) chips.push(['family_id', `${report.family || 'Family'} · #${f.family_id}`]);
    if (f.min_tokens !== null) chips.push(['min_tokens', 'Min ' + number(f.min_tokens) + ' tokens']);
    if (f.max_tokens !== null) chips.push(['max_tokens', 'Max ' + number(f.max_tokens) + ' tokens']);
    if (f.since || f.until) {
        const start = f.since ? 'From ' + f.since.slice(0, 10) : 'Last ' + count(f.days, 'day');
        chips.push(['since', start + (f.until ? ' through ' + f.until : '')]);
    }

    function apply(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        const query: Record<string, string> = {};
        new FormData(event.currentTarget).forEach((v, key) => {
            if (typeof v === 'string') query[key] = v.trim();
        });
        if (query.since && query.until && query.since > query.until) {
            setError('Choose an end date on or after the start date.');
            return;
        }
        if (query.min_tokens && query.max_tokens && Number(query.min_tokens) > Number(query.max_tokens)) {
            setExpanded(true);
            setError('Maximum tokens must be at least the minimum.');
            return;
        }
        setError('');
        setSubmitting(true);
        const url = routes.withQuery(routes.platform.aiUsage(), {
            ...query,
            view: f.view,
            sort: f.sort,
            group: f.group,
            family_id: f.family_id,
            user_id: f.user_id,
            days: period === 'custom' ? undefined : period,
        });
        router.get(url, {}, { preserveScroll: true, onFinish: () => setSubmitting(false) });
    }

    function select(key: 'model' | 'provider' | 'tool', label: string) {
        const values = options[key] ?? [];
        return (
            <Field label={label}>
                <Select name={key} defaultValue={f[key]} className="min-w-0">
                    <option value="">All {label.toLowerCase()}s</option>
                    {f[key] && !values.includes(f[key]) && <option value={f[key]}>{f[key]}</option>}
                    {values.map((v) => (
                        <option key={v} value={v}>
                            {v}
                        </option>
                    ))}
                </Select>
            </Field>
        );
    }

    const familyField = (
        <Field label="Family">
            <Input type="search" name="family_name" defaultValue={f.family_name} placeholder="Search by family" />
        </Field>
    );

    return (
        <Card className="@container p-4 sm:p-5">
            <form onSubmit={apply} className="space-y-4" aria-label="Filter AI usage">
                <div className="grid min-w-0 gap-3 @sm:grid-cols-2 @4xl:grid-cols-4">
                    <Field label="Period">
                        <Select value={period} onChange={(e) => setPeriod(e.target.value)}>
                            <option value="1">Last 24 hours</option>
                            {[7, 30, 90].map((d) => (
                                <option key={d} value={d}>
                                    Last {d} days
                                </option>
                            ))}
                            <option value="custom">Custom dates</option>
                        </Select>
                    </Field>
                    {f.view === 'voice' ? (
                        familyField
                    ) : (
                        <Field label="Channel">
                            <Select name="channel" defaultValue={f.channel}>
                                <option value="">All channels</option>
                                <Choices values={channels} />
                            </Select>
                        </Field>
                    )}
                    {select('model', 'Model')}
                    <Field label="Person">
                        <Input type="search" name="person" defaultValue={f.person} placeholder="Search by name" />
                    </Field>
                </div>
                {period === 'custom' && (
                    <div className="grid gap-3 @sm:grid-cols-2">
                        <Field label="From (UTC)">
                            <Input name="since" type="date" defaultValue={f.since.slice(0, 10)} required />
                        </Field>
                        <Field label="Through (UTC)">
                            <Input name="until" type="date" defaultValue={f.until} />
                        </Field>
                    </div>
                )}
                <div id="usage-extra" hidden={!expanded}>
                    <div className="grid gap-3 @sm:grid-cols-2 @4xl:grid-cols-4">
                        {f.view !== 'voice' && familyField}
                        <Field label="Operation">
                            <Select name="kind" defaultValue={f.kind}>
                                <option value="">All operations</option>
                                <Choices values={operations} />
                            </Select>
                        </Field>
                        {select('provider', 'Provider')}
                        {select('tool', 'Tool')}
                        <Field label="Status">
                            <Select name="status" defaultValue={f.status}>
                                <option value="">All statuses</option>
                                <Choices values={results} />
                            </Select>
                        </Field>
                        <Field label="Cost estimate">
                            <Select name="pricing" defaultValue={f.pricing}>
                                <option value="">All estimates</option>
                                <Choices values={pricing} />
                            </Select>
                        </Field>
                        <Field label="Minimum tokens">
                            <Input
                                name="min_tokens"
                                type="number"
                                min="0"
                                step="1"
                                inputMode="numeric"
                                defaultValue={f.min_tokens ?? ''}
                                placeholder="0"
                            />
                        </Field>
                        <Field label="Maximum tokens">
                            <Input
                                name="max_tokens"
                                type="number"
                                min="0"
                                step="1"
                                inputMode="numeric"
                                defaultValue={f.max_tokens ?? ''}
                                placeholder="No limit"
                            />
                        </Field>
                    </div>
                </div>
                {error && (
                    <p role="alert" className="text-sm text-destructive">
                        {error}
                    </p>
                )}
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <Button
                        type="button"
                        variant="outline"
                        aria-controls="usage-extra"
                        aria-expanded={expanded}
                        leftIcon={<SlidersHorizontal className="size-4" />}
                        onClick={() => setExpanded(!expanded)}
                    >
                        {expanded ? 'Fewer filters' : 'More filters'}
                    </Button>
                    <div className="flex items-center gap-4">
                        <Link
                            href={routes.withQuery(routes.platform.aiUsage(), { view: f.view })}
                            preserveScroll
                            className="text-sm font-medium text-muted-foreground hover:text-foreground"
                        >
                            Reset
                        </Link>
                        <Button type="submit" loading={submitting}>
                            Apply filters
                        </Button>
                    </div>
                </div>
            </form>
            {chips.length > 0 && (
                <div className="mt-4 flex flex-wrap gap-2 border-t border-border pt-4" aria-label="Active filters">
                    {chips.map(([key, label]) => (
                        <Link
                            key={key}
                            preserveScroll
                            href={href(f, key === 'since' ? { since: '', until: '' } : { [key]: null })}
                            aria-label={'Remove ' + label}
                            className="inline-flex max-w-full items-center gap-2 rounded-full border border-primary/20 bg-accent px-3 py-1.5 text-xs font-medium text-accent-foreground hover:border-primary"
                        >
                            <span className="truncate">{label}</span>
                            <X className="size-3.5 shrink-0" aria-hidden="true" />
                        </Link>
                    ))}
                </div>
            )}
        </Card>
    );
}

function Totals({ totals: t, noteCount }: Pick<Props, 'totals'> & { noteCount?: number }) {
    return (
        <section aria-label="Usage totals" className="space-y-3">
            <div className="grid grid-cols-2 gap-3 [overflow-wrap:anywhere] xl:grid-cols-4 [&>div]:justify-start max-sm:[&>div]:p-3 max-sm:[&_.text-2xl]:text-lg max-sm:[&_[aria-hidden=true]]:hidden">
                <StatCard
                    label={noteCount === undefined ? 'Total calls' : 'Voice notes'}
                    value={number(noteCount ?? t.requests)}
                    icon={noteCount === undefined ? <Activity className="size-4" /> : <AudioLines className="size-4" />}
                    description={
                        noteCount === undefined
                            ? `${count(t.tool_calls, 'tool call')} · ${duration(t.avg_latency_ms)} average`
                            : count(t.requests, 'call')
                    }
                />
                <StatCard
                    label="Tokens"
                    value={number(t.total_tokens)}
                    icon={<Cpu className="size-4" />}
                    description={`${number(t.input_tokens)} in · ${number(t.output_tokens)} out`}
                />
                <StatCard
                    label={t.unpriced_calls && t.estimated_nano_usd !== null ? 'Partial estimate' : 'Estimated cost'}
                    value={t.estimated_usd}
                    icon={<Coins className="size-4" />}
                    className="[overflow-wrap:anywhere]"
                    description={
                        t.unpriced_calls
                            ? `${count(t.unpriced_calls, 'call without an estimate', 'calls without estimates')}`
                            : 'Estimated in USD'
                    }
                />
                <StatCard
                    label="Failed calls"
                    icon={<CircleAlert className="size-4" />}
                    value={number(t.failed_calls)}
                    tone={t.failed_calls ? 'warning' : 'default'}
                    description={
                        t.requests
                            ? `${((100 * t.failed_calls) / t.requests).toFixed(1)}% of all calls`
                            : 'No calls in this view'
                    }
                />
            </div>
            <div className="flex flex-wrap gap-x-5 gap-y-1.5 px-1 text-xs text-muted-foreground tabular-nums">
                <span>
                    {count(t.people, 'person', 'people')} · {count(t.families, 'family', 'families')}
                </span>
                <span className="inline-flex items-center gap-1.5">
                    <AudioLines aria-hidden="true" className="size-4" />
                    {count(t.transcriptions, 'transcription')}{' '}
                    {t.audio_milliseconds ? `· ${duration(t.audio_milliseconds)}` : ''}
                </span>
                <span>{count(t.speech_replies, 'spoken reply', 'spoken replies')}</span>
                <span>Cache read · {number(t.cache_read_tokens ?? 0)}</span>
                <span>Cache write · {number(t.cache_write_tokens ?? 0)}</span>
                <span>Reasoning · {number(t.reasoning_tokens ?? 0)}</span>
            </div>
        </section>
    );
}

function groupFilter(key: Group, row: UsageGroup): Partial<Filter> | null {
    switch (key) {
        case 'user':
            return row.id ? { user_id: row.id, group: 'model' } : null;
        case 'family':
            return row.id ? { family_id: row.id, group: 'user' } : null;
        case 'channel':
            return { channel: row.label as Filter['channel'], group: 'user' };
        case 'model':
            return { model: row.label, provider: row.provider ?? '', group: 'user' };
        case 'kind':
            return { kind: row.label as Filter['kind'], group: 'user' };
        case 'provider':
            return { provider: row.label, group: 'model' };
        case 'tool':
            return { tool: row.label, group: 'user' };
    }
}

function groupLabel(key: Group, label: string) {
    if (key === 'channel') return channels[label as keyof typeof channels] ?? label;
    if (key === 'kind') return operations[label as keyof typeof operations] ?? label;
    return label;
}

function UsageSort({ filters: f }: Pick<Props, 'filters'>) {
    return (
        <Select
            className="h-9! w-auto! max-w-full"
            aria-label={f.view === 'voice' ? 'Sort voice notes' : 'Sort calls and breakdown'}
            value={f.sort}
            onChange={(e) =>
                router.get(href(f, { sort: e.target.value as Filter['sort'] }), {}, { preserveScroll: true })
            }
        >
            <Choices values={f.view === 'voice' ? { ...ordering, latency: 'Highest average latency' } : ordering} />
        </Select>
    );
}

function Breakdown({ filters: f, report, totals, events }: Omit<SharedProps, 'options'> & Calls) {
    const group = f.group;
    return (
        <Card className="min-w-0">
            <CardHeader className="gap-4 pb-4 sm:pb-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <CardTitle as="h2">Usage breakdown</CardTitle>
                    <UsageSort filters={f} />
                </div>
                <nav aria-label="Group usage by" className="hidden flex-wrap items-center gap-1 md:flex">
                    {Object.entries(groups).map(([key, label]) => (
                        <Link
                            key={key}
                            preserveScroll
                            href={href(f, { group: key as Group, page: events.current_page })}
                            aria-current={group === key ? 'page' : undefined}
                            className={cn(
                                'rounded-md px-3 py-2 text-sm font-medium transition-colors',
                                group === key
                                    ? 'bg-accent text-accent-foreground'
                                    : 'text-muted-foreground hover:bg-muted hover:text-foreground',
                            )}
                        >
                            {label}
                        </Link>
                    ))}
                </nav>
                <div className="md:hidden">
                    <Field label="Group usage by">
                        <Select
                            value={group}
                            onChange={(e) =>
                                router.get(
                                    href(f, { group: e.target.value as Group, page: events.current_page }),
                                    {},
                                    { preserveScroll: true },
                                )
                            }
                        >
                            <Choices values={groups} />
                        </Select>
                    </Field>
                </div>
                <CardDescription>
                    {group === 'channel'
                        ? 'Select a channel to see who used it. Older calls without a recorded channel appear as Unattributed.'
                        : group === 'tool'
                          ? 'Only tool calls appear here. Select a tool to filter the whole page.'
                          : group === 'model' || group === 'provider'
                            ? 'Calls without a recorded ' +
                              group +
                              ' are excluded here. Select a row name to filter the whole page.'
                            : 'Select a name to filter every section, including the individual calls below.'}
                </CardDescription>
            </CardHeader>
            {report.groups.length ? (
                <Table
                    aria-label={groups[group] + ' usage'}
                    stackBelow="register"
                    className="border-t border-border tabular-nums"
                >
                    <TableHeader>
                        <TableRow>
                            <TableHead>{groups[group]}</TableHead>
                            <TableHead className="text-right">Calls</TableHead>
                            <TableHead className="text-right">Input</TableHead>
                            <TableHead className="text-right">Output</TableHead>
                            <TableHead className="text-right">Total tokens</TableHead>
                            <TableHead className="text-right">Avg. time</TableHead>
                            <TableHead className="text-right">Failed</TableHead>
                            <TableHead className="text-right">Est. USD</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {report.groups.map((row) => {
                            const { stats: s } = row;
                            const filter = groupFilter(group, row);
                            const title = groupLabel(group, row.label);
                            const share = totals.requests ? (s.requests / totals.requests) * 100 : 0;
                            return (
                                <TableRow key={JSON.stringify([row.id, row.provider, row.label])}>
                                    <TableCell stackFullWidth className="max-w-64 [overflow-wrap:anywhere]">
                                        {filter ? (
                                            <Link
                                                preserveScroll
                                                href={href(f, filter)}
                                                className="inline-flex items-center gap-1.5 font-semibold text-primary hover:underline"
                                            >
                                                {title}
                                                <ArrowUpRight className="size-3.5 shrink-0" aria-hidden="true" />
                                            </Link>
                                        ) : (
                                            title
                                        )}
                                        {row.provider && (
                                            <p className="text-xs text-muted-foreground">{row.provider}</p>
                                        )}
                                        {row.id !== null && (
                                            <span className="ml-1.5 text-xs text-muted-foreground">#{row.id}</span>
                                        )}
                                    </TableCell>
                                    <TableCell className="text-right" stackLabel="Calls">
                                        <span className="font-medium">{number(s.requests)}</span>{' '}
                                        <span className="text-xs text-muted-foreground">{share.toFixed(1)}%</span>
                                        <div
                                            aria-hidden="true"
                                            className="mt-1 h-1 w-20 max-w-full overflow-hidden rounded-full bg-muted sm:ml-auto"
                                        >
                                            <div
                                                className="h-full rounded-full bg-primary"
                                                style={{ width: share + '%' }}
                                            />
                                        </div>
                                    </TableCell>
                                    <TableCell className="text-right" stackLabel="Input tokens">
                                        {number(s.input_tokens)}
                                    </TableCell>
                                    <TableCell className="text-right" stackLabel="Output tokens">
                                        {number(s.output_tokens)}
                                    </TableCell>
                                    <TableCell className="text-right font-semibold" stackLabel="Total tokens">
                                        {number(s.total_tokens)}
                                    </TableCell>
                                    <TableCell className="text-right" stackLabel="Average time">
                                        {duration(s.avg_latency_ms)}
                                    </TableCell>
                                    <TableCell
                                        className={cn('text-right', s.failed_calls > 0 && 'text-destructive')}
                                        stackLabel="Failed"
                                    >
                                        {number(s.failed_calls)}
                                    </TableCell>
                                    <TableCell className="text-right" stackLabel="Estimated USD">
                                        {cost(s.estimated_nano_usd)}
                                        {s.unpriced_calls > 0 && (
                                            <p className="text-xs text-muted-foreground">
                                                {number(s.unpriced_calls)} unpriced
                                            </p>
                                        )}
                                    </TableCell>
                                </TableRow>
                            );
                        })}
                    </TableBody>
                </Table>
            ) : (
                <p className="border-t border-border p-6 text-sm text-muted-foreground">
                    No matching {groups[group].toLowerCase()} in this view.
                </p>
            )}
            {(report.hasMore || f.group_page > 1) && (
                <nav
                    aria-label="Breakdown pages"
                    className="flex items-center justify-end gap-4 border-t border-border p-4 text-sm"
                >
                    {f.group_page > 1 && (
                        <Link
                            preserveScroll
                            href={href(f, { group_page: f.group_page - 1, page: events.current_page })}
                            className="flex items-center gap-1 text-primary"
                        >
                            <ChevronLeft className="size-4" />
                            Previous
                        </Link>
                    )}
                    Page {f.group_page}
                    {report.hasMore && (
                        <Link
                            preserveScroll
                            href={href(f, { group_page: f.group_page + 1, page: events.current_page })}
                            className="flex items-center gap-1 text-primary"
                        >
                            Next
                            <ChevronRight className="size-4" />
                        </Link>
                    )}
                </nav>
            )}
        </Card>
    );
}

function TokenDetails({ event: e, showUnit = false }: { event: UsageEvent; showUnit?: boolean }) {
    if (e.kind === 'tool' || e.kind === 'speech') return <>—</>;
    const total = e.input_tokens + e.output_tokens;
    return (
        <details className="text-sm">
            <summary
                className="cursor-pointer font-medium hover:text-primary"
                aria-label={`${count(total, 'token')}, show breakdown`}
            >
                {showUnit ? count(total, 'token') : number(total)}
            </summary>
            <dl className="mt-2 space-y-1 text-xs">
                {Object.entries({
                    Input: e.input_tokens,
                    Output: e.output_tokens,
                    'Cache read': e.cache_read_tokens,
                    'Cache write': e.cache_write_tokens,
                    Reasoning: e.reasoning_tokens,
                }).map(([label, v]) => (
                    <div key={label} className="flex flex-wrap justify-between gap-x-2">
                        <dt className="text-muted-foreground">{label}</dt>
                        <dd>{v === null ? '—' : number(v)}</dd>
                    </div>
                ))}
            </dl>
        </details>
    );
}

function VoiceStep({ event: e }: { event: UsageEvent }) {
    return (
        <li className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 gap-y-1 py-3 text-sm @xl:grid-cols-[1fr_1.4fr_1fr_7rem]">
            <div className="flex flex-wrap items-center gap-1.5 font-medium">
                {e.kind === 'model' ? 'AI response' : operations[e.kind]}
                {e.failed && <Badge variant="destructive">Failed</Badge>}
            </div>
            <div className="row-start-2 text-xs text-muted-foreground [overflow-wrap:anywhere] @xl:row-start-auto">
                <span className="block text-sm text-foreground">{e.tool || e.model || '—'}</span>
                {[e.provider, duration(e.latency_milliseconds)].filter(Boolean).join(' · ')}
            </div>
            <div className="row-start-2 text-right text-xs text-muted-foreground @xl:row-start-auto @xl:text-left">
                {e.kind === 'model' || e.input_tokens + e.output_tokens > 0 ? (
                    <TokenDetails event={e} showUnit />
                ) : e.kind === 'transcription' && e.audio_milliseconds ? (
                    duration(e.audio_milliseconds)
                ) : null}
            </div>
            <div className="col-start-2 row-start-1 text-right font-medium @xl:col-start-auto @xl:row-start-auto">
                {e.estimated_nano_usd === null && e.kind !== 'tool' ? 'Unpriced' : e.estimated_usd}
            </div>
        </li>
    );
}

function VoiceNotes({ voiceNotes: notes, filters }: Notes & Pick<Props, 'filters'>) {
    return (
        <Card className="@container min-w-0">
            <CardHeader>
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <CardTitle as="h2">Cost per voice note</CardTitle>
                    <UsageSort filters={filters} />
                </div>
                <CardDescription>
                    Expand a note for the cost of each step. If a call matches your filters, the total includes the
                    whole note. Times are in UTC.
                </CardDescription>
            </CardHeader>
            {notes.data.map((note, index) => {
                const first = note.steps?.[0];
                if (!first) return null;
                const label =
                    note.estimated_nano_usd === null
                        ? 'No estimate'
                        : note.unpriced_calls
                          ? 'Partial estimate'
                          : 'Estimated total';
                return (
                    <details
                        key={first.id}
                        open={index === 0}
                        className="group/note border-t border-border tabular-nums"
                    >
                        <summary className="flex cursor-pointer list-none items-center gap-3 p-4 hover:bg-muted/50 focus-visible:outline-primary @xl:px-6 [&::-webkit-details-marker]:hidden">
                            <span className="grid min-w-0 flex-1 gap-1 text-sm @2xl:grid-cols-2 @2xl:items-center">
                                <span className="grid gap-0.5 [overflow-wrap:anywhere]">
                                    <strong className="font-semibold">{first.user_name || 'Deleted user'}</strong>
                                    <span className="text-xs text-muted-foreground">
                                        {first.family_name || 'No family'}
                                    </span>
                                </span>
                                <span className="grid gap-1 text-xs text-muted-foreground">
                                    <time dateTime={first.occurred_at}>{utc.format(new Date(first.occurred_at))}</time>
                                    <span>
                                        {note.audio_milliseconds ? duration(note.audio_milliseconds) + ' · ' : ''}
                                        {count(note.total_tokens, 'token')} · {count(note.requests, 'call')}
                                    </span>
                                    {note.failed_calls > 0 && (
                                        <span className="text-destructive">
                                            {count(note.failed_calls, 'failed call')}
                                        </span>
                                    )}
                                </span>
                            </span>
                            <span className="grid gap-0.5 text-right">
                                <span
                                    className={cn(
                                        'text-xs text-muted-foreground',
                                        note.unpriced_calls > 0 && 'font-semibold',
                                    )}
                                >
                                    {label}
                                </span>
                                <strong className="text-base font-semibold">{note.estimated_usd}</strong>
                            </span>
                            <ChevronDown
                                aria-hidden="true"
                                className="size-4 shrink-0 text-muted-foreground group-open/note:rotate-180"
                            />
                        </summary>
                        <div className="mx-4 mb-4 rounded-md bg-muted/40 px-3 @xl:mx-6 @xl:px-4">
                            <ol className="divide-y divide-border" aria-label="Recorded calls">
                                {note.steps.map((step) => (
                                    <VoiceStep key={step.id} event={step} />
                                ))}
                            </ol>
                            {!note.speech_replies && (
                                <p className="border-t border-border py-3 text-xs text-muted-foreground">
                                    No spoken reply recorded.
                                </p>
                            )}
                        </div>
                    </details>
                );
            })}
            {!notes.data.length && (
                <p role="status" className="border-t border-border p-6 text-sm text-muted-foreground">
                    No linked WhatsApp voice notes match these filters. Older calls without a link are in All calls.
                </p>
            )}
            {notes.last_page > 1 && (
                <div className="border-t border-border px-4 pb-4">
                    <Pagination paginated={notes} />
                </div>
            )}
        </Card>
    );
}

function ActivityLog({ events, filters: f }: Calls & Pick<Props, 'filters'>) {
    return (
        <Card className="min-w-0">
            <CardHeader>
                <CardTitle as="h2">
                    Call history{' '}
                    <span className="ml-1 text-sm font-normal text-muted-foreground">{number(events.total)}</span>
                </CardTitle>
                <CardDescription>
                    Times are in UTC. Expand a token count for details. Cache and reasoning tokens are shown separately
                    and never added twice.
                </CardDescription>
            </CardHeader>
            {events.data.length ? (
                <Table
                    stackBelow="register"
                    aria-label="Individual AI calls"
                    className="border-t border-border tabular-nums"
                >
                    <TableHeader>
                        <TableRow>
                            <TableHead>Time (UTC)</TableHead>
                            <TableHead>Person / Family</TableHead>
                            <TableHead>Channel</TableHead>
                            <TableHead>Model or tool</TableHead>
                            <TableHead>Tokens</TableHead>
                            <TableHead>Result</TableHead>
                            <TableHead className="text-right">Est. USD</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {events.data.map((e) => {
                            const [date, time] = utc.format(new Date(e.occurred_at)).split(', ');
                            return (
                                <TableRow key={e.id}>
                                    <TableCell stackLabel="Time (UTC)" className="text-xs whitespace-nowrap">
                                        <time dateTime={e.occurred_at}>
                                            {date}
                                            <span className="block text-muted-foreground">{time}</span>
                                        </time>
                                    </TableCell>
                                    <TableCell
                                        stackLabel="Person / Family"
                                        className="max-w-56 [overflow-wrap:anywhere]"
                                    >
                                        {e.user_id ? (
                                            <Link
                                                preserveScroll
                                                className="font-medium text-primary hover:underline"
                                                href={href(f, { user_id: e.user_id, group: 'model' })}
                                            >
                                                {e.user_name || 'User #' + e.user_id}
                                            </Link>
                                        ) : (
                                            'Deleted user'
                                        )}
                                        {e.family_id ? (
                                            <Link
                                                preserveScroll
                                                className="block text-xs text-muted-foreground hover:underline"
                                                href={href(f, { family_id: e.family_id, group: 'user' })}
                                            >
                                                {e.family_name || 'Family #' + e.family_id}
                                            </Link>
                                        ) : (
                                            <span className="block text-xs text-muted-foreground">No family</span>
                                        )}
                                    </TableCell>
                                    <TableCell stackLabel="Channel">
                                        <span className="inline-flex items-center gap-1.5">
                                            {e.channel === 'whatsapp' ? (
                                                <MessageCircle className="size-3.5 text-primary" aria-hidden="true" />
                                            ) : e.channel === 'app' ? (
                                                <Monitor className="size-3.5" aria-hidden="true" />
                                            ) : null}
                                            {channels[e.channel] ?? 'Unattributed'}
                                        </span>
                                        <p className="text-xs text-muted-foreground">
                                            {operations[e.kind] ?? e.kind}
                                            {e.audio_milliseconds ? ' · ' + duration(e.audio_milliseconds) : ''}
                                        </p>
                                    </TableCell>
                                    <TableCell stackLabel="Model or tool" className="max-w-60 [overflow-wrap:anywhere]">
                                        <span className="font-medium">{e.tool || e.model || '—'}</span>
                                        {e.provider && <p className="text-xs text-muted-foreground">{e.provider}</p>}
                                    </TableCell>
                                    <TableCell stackLabel="Tokens">
                                        <TokenDetails event={e} />
                                    </TableCell>
                                    <TableCell stackLabel="Result">
                                        <Badge variant={e.failed ? 'destructive' : 'success'}>
                                            {e.failed ? 'Failed' : 'Successful'}
                                        </Badge>
                                        <p className="mt-1 text-xs text-muted-foreground">
                                            {duration(e.latency_milliseconds)}
                                        </p>
                                    </TableCell>
                                    <TableCell className="text-right" stackLabel="Estimated USD">
                                        {e.estimated_nano_usd === null && e.kind !== 'tool'
                                            ? 'Unpriced'
                                            : e.estimated_usd}
                                    </TableCell>
                                </TableRow>
                            );
                        })}
                    </TableBody>
                </Table>
            ) : (
                <p role="status" className="border-t border-border p-6 text-sm text-muted-foreground">
                    No calls match these filters. Try a wider date range or{' '}
                    <Link href={routes.platform.aiUsage()} className="text-primary underline">
                        reset filters
                    </Link>
                    .
                </p>
            )}
            {events.last_page > 1 && (
                <div className="border-t border-border px-4 pb-4">
                    <Pagination paginated={events} />
                </div>
            )}
        </Card>
    );
}

export default function AiUsage({ filters, report, totals, events, voiceNotes, options }: Props) {
    return (
        <PlatformLayout title="AI Usage">
            <PageHeader
                title="AI usage"
                description="See who uses the assistant, where requests come from and what they cost."
            />
            <div className="grid min-w-0 grid-cols-1 gap-5">
                <UsageViews filters={filters} />
                <UsageFilters key={JSON.stringify(filters)} filters={filters} report={report} options={options} />
                <Totals totals={totals} noteCount={voiceNotes?.total} />
                {voiceNotes ? (
                    <VoiceNotes filters={filters} voiceNotes={voiceNotes} />
                ) : (
                    <>
                        <Breakdown filters={filters} report={report} totals={totals} events={events} />
                        <ActivityLog filters={filters} events={events} />
                    </>
                )}
            </div>
        </PlatformLayout>
    );
}
