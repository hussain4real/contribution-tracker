import { router } from '@inertiajs/react';
import { Activity, Filter, RotateCcw } from 'lucide-react';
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
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate, formatDateTime } from '@/lib/utils';
import type { Paginated } from '@/types';

interface Overview {
    period: string;
    received: number;
    expenses: number;
    adjustments: number;
    opening_balance: number;
    closing_balance: number;
    outstanding: number;
}

interface RangeSummary {
    start_date: string;
    end_date: string;
    received: number;
    expenses: number;
    adjustments: number;
}

interface ActivityEntry {
    id: number;
    kind: 'payment' | 'expense' | 'adjustment' | (string & {});
    date: string;
    amount: number;
    description: string;
}

interface AuditEventRow {
    id: number;
    action: string;
    actor: string;
    date: string;
    reason: string | null;
}

interface FamilyActivityProps {
    overview: Overview | null;
    rangeSummary: RangeSummary | null;
    entries: { data: ActivityEntry[] };
    events: Paginated<AuditEventRow>;
    filters: {
        mode: 'month' | 'range';
        period?: string;
        start_date?: string;
        end_date?: string;
        type: string;
        search: string;
    };
}

function kindVariant(kind: string): 'success' | 'destructive' | 'info' | 'secondary' {
    if (kind === 'payment') return 'success';
    if (kind === 'expense') return 'destructive';
    if (kind === 'adjustment') return 'info';
    return 'secondary';
}

export default function FamilyActivity({ overview, rangeSummary, entries, events, filters }: FamilyActivityProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [mode, setMode] = useState<'month' | 'range'>(filters.mode);
    const [period, setPeriod] = useState(filters.period ?? new Date().toISOString().slice(0, 7));
    const [startDate, setStartDate] = useState(filters.start_date ?? '');
    const [endDate, setEndDate] = useState(filters.end_date ?? '');
    const [kind, setKind] = useState(filters.type || 'all');
    const [search, setSearch] = useState(filters.search ?? '');

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        const url = routes.withQuery(routes.family.activity(slug), {
            period: mode === 'month' ? period : undefined,
            start_date: mode === 'range' ? startDate : undefined,
            end_date: mode === 'range' ? endDate : undefined,
            type: kind !== 'all' ? kind : undefined,
            search: search.trim() || undefined,
        });
        router.visit(url, { preserveScroll: true });
    };

    const handleReset = () => {
        router.visit(routes.family.activity(slug));
    };

    return (
        <AppLayout title="Activity & Audit Log">
            <PageHeader
                title="Activity & Audit Log"
                description="Review ledger movements and audit trail events across your family workspace."
            />

            <div className="space-y-6">
                <Card>
                    <CardContent className="p-4 sm:p-5">
                        <form onSubmit={handleSubmit} className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
                            <div className="space-y-1">
                                <Label htmlFor="act-mode">Period mode</Label>
                                <Select
                                    id="act-mode"
                                    value={mode}
                                    onChange={(e) => setMode(e.target.value as 'month' | 'range')}
                                >
                                    <option value="month">Single month</option>
                                    <option value="range">Custom date range</option>
                                </Select>
                            </div>

                            {mode === 'month' ? (
                                <div className="space-y-1">
                                    <Label htmlFor="act-period">Month</Label>
                                    <Input
                                        id="act-period"
                                        type="month"
                                        value={period}
                                        onChange={(e) => setPeriod(e.target.value)}
                                        required
                                    />
                                </div>
                            ) : (
                                <>
                                    <div className="space-y-1">
                                        <Label htmlFor="act-start">Start date</Label>
                                        <Input
                                            id="act-start"
                                            type="date"
                                            value={startDate}
                                            onChange={(e) => setStartDate(e.target.value)}
                                            required
                                        />
                                    </div>
                                    <div className="space-y-1">
                                        <Label htmlFor="act-end">End date</Label>
                                        <Input
                                            id="act-end"
                                            type="date"
                                            value={endDate}
                                            onChange={(e) => setEndDate(e.target.value)}
                                            required
                                        />
                                    </div>
                                </>
                            )}

                            <div className="space-y-1">
                                <Label htmlFor="act-type">Type</Label>
                                <Select id="act-type" value={kind} onChange={(e) => setKind(e.target.value)}>
                                    <option value="all">All movements</option>
                                    <option value="payment">Payments</option>
                                    <option value="expense">Expenses</option>
                                    <option value="adjustment">Adjustments</option>
                                </Select>
                            </div>

                            <div className="space-y-1">
                                <Label htmlFor="act-search">Search</Label>
                                <Input
                                    id="act-search"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    placeholder="Description or action..."
                                />
                            </div>

                            <div className="flex items-end gap-2 sm:col-span-2 lg:col-span-5">
                                <Button type="submit" leftIcon={<Filter className="h-4 w-4" aria-hidden="true" />}>
                                    Apply
                                </Button>
                                <Button
                                    type="button"
                                    variant="outline"
                                    leftIcon={<RotateCcw className="h-4 w-4" aria-hidden="true" />}
                                    onClick={handleReset}
                                >
                                    Reset
                                </Button>
                            </div>
                        </form>
                    </CardContent>
                </Card>

                {overview && (
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        <StatCard
                            label="Opening Balance"
                            value={formatCurrency(overview.opening_balance, currency)}
                            description={overview.period}
                        />
                        <StatCard
                            label="Received"
                            value={formatCurrency(overview.received, currency, { signed: true })}
                            tone="success"
                        />
                        <StatCard
                            label="Expenses"
                            value={formatCurrency(overview.expenses, currency)}
                            tone={overview.expenses > 0 ? 'warning' : 'default'}
                        />
                        <StatCard
                            label="Closing Balance"
                            value={formatCurrency(overview.closing_balance, currency)}
                            description={`Adjustments: ${formatCurrency(overview.adjustments, currency, { signed: true })}`}
                            tone={overview.closing_balance >= 0 ? 'success' : 'destructive'}
                        />
                    </div>
                )}

                {rangeSummary && (
                    <div className="grid gap-4 sm:grid-cols-3">
                        <StatCard
                            label="Received"
                            value={formatCurrency(rangeSummary.received, currency)}
                            description={`${formatDate(rangeSummary.start_date)} – ${formatDate(rangeSummary.end_date)}`}
                            tone="success"
                        />
                        <StatCard
                            label="Expenses"
                            value={formatCurrency(rangeSummary.expenses, currency)}
                            tone="warning"
                        />
                        <StatCard
                            label="Adjustments"
                            value={formatCurrency(rangeSummary.adjustments, currency, { signed: true })}
                            tone="info"
                        />
                    </div>
                )}

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle>Financial Entries</CardTitle>
                        <CardDescription>Up to 100 latest movements matching your filters.</CardDescription>
                    </CardHeader>
                    {entries.data.length === 0 ? (
                        <CardContent>
                            <EmptyState
                                icon={<Activity className="h-5 w-5" />}
                                title="No financial entries in this period"
                                description="Payments, expenses, and adjustments will appear here automatically."
                            />
                        </CardContent>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Date</TableHead>
                                    <TableHead>Type</TableHead>
                                    <TableHead>Description</TableHead>
                                    <TableHead className="text-right">Amount</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {entries.data.map((entry) => (
                                    <TableRow key={`${entry.kind}-${entry.id}`}>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {formatDate(entry.date)}
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant={kindVariant(entry.kind)} className="capitalize">
                                                {entry.kind}
                                            </Badge>
                                        </TableCell>
                                        <TableCell className="font-medium">{entry.description}</TableCell>
                                        <TableCell
                                            className={`text-right font-semibold tabular-money ${
                                                entry.kind === 'expense'
                                                    ? 'text-destructive'
                                                    : entry.kind === 'payment'
                                                      ? 'text-emerald-700 dark:text-emerald-300'
                                                      : ''
                                            }`}
                                        >
                                            {entry.kind === 'expense'
                                                ? `-${formatCurrency(entry.amount, currency)}`
                                                : formatCurrency(entry.amount, currency, {
                                                      signed: entry.kind === 'adjustment',
                                                  })}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </Card>

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle>Audit Events</CardTitle>
                        <CardDescription>Immutable log of administrative and ledger actions.</CardDescription>
                    </CardHeader>
                    {events.data.length === 0 ? (
                        <CardContent>
                            <p className="text-sm text-muted-foreground">No audit events recorded for this period.</p>
                        </CardContent>
                    ) : (
                        <>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Timestamp</TableHead>
                                        <TableHead>Action</TableHead>
                                        <TableHead>Actor</TableHead>
                                        <TableHead>Notes</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {events.data.map((ev) => (
                                        <TableRow key={ev.id}>
                                            <TableCell className="text-xs text-muted-foreground">
                                                {formatDateTime(ev.date)}
                                            </TableCell>
                                            <TableCell className="font-medium">{ev.action}</TableCell>
                                            <TableCell className="text-sm">{ev.actor}</TableCell>
                                            <TableCell className="max-w-xs truncate text-xs text-muted-foreground">
                                                {ev.reason ?? '—'}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                            <div className="px-5 pb-4">
                                <Pagination paginated={events} />
                            </div>
                        </>
                    )}
                </Card>
            </div>
        </AppLayout>
    );
}
