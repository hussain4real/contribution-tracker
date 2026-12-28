import { router, useForm } from '@inertiajs/react';
import { AlertTriangle, Info, RefreshCw, ShieldAlert } from 'lucide-react';
import {
    Alert,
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

interface ReadinessState {
    status: string;
    message: string;
    can_refresh: boolean;
}

interface ReadinessModelSummary {
    version: string;
    trained_at: string;
    training_window: string;
    prevalence: number;
    threshold: number;
}

interface PredictionRow {
    contribution_id: number;
    member_name: string;
    period: string;
    amount: number;
    due_date: string;
    cutoff_at: string;
    probability: number | null;
    advisory_band: 'priority_review' | 'routine_review' | (string & {}) | null;
    history_tier: string;
    history_periods: number;
    factors: string[];
    warning: string;
}

interface PaymentRiskIndexProps {
    readiness: ReadinessState;
    model: ReadinessModelSummary | null;
    filters: {
        period: string;
        band: string | null;
    };
    predictions: PredictionRow[];
    summary: {
        total: number;
        priority: number;
        routine: number;
        unavailable: number;
    };
}

export default function PaymentRiskIndex({ readiness, model, filters, predictions, summary }: PaymentRiskIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const refreshForm = useForm({ period: filters.period });

    const applyFilter = (nextPeriod: string, nextBand: string | null) => {
        router.get(
            routes.family.paymentRisk.index(slug),
            {
                period: nextPeriod || filters.period,
                ...(nextBand ? { band: nextBand } : {}),
            },
            { preserveState: true, preserveScroll: true },
        );
    };

    const handleRefresh = () => {
        refreshForm.setData('period', filters.period);
        refreshForm.post(routes.family.paymentRisk.refresh(slug), {
            preserveScroll: true,
        });
    };

    const isReady = readiness.status === 'ready';

    return (
        <AppLayout title="Payment Risk (Advisory)">
            <PageHeader
                title="Payment risk insights"
                description="Advisory point-in-time signals derived strictly from history recorded before each contribution was created."
                badge={<Badge variant="info">Advisory only</Badge>}
                actions={
                    <Button
                        variant="outline"
                        onClick={handleRefresh}
                        disabled={!readiness.can_refresh || refreshForm.processing}
                        loading={refreshForm.processing}
                        leftIcon={<RefreshCw className="h-4 w-4" aria-hidden="true" />}
                    >
                        Refresh signals
                    </Button>
                }
            />

            <Alert variant="warning" title="Advisory point-in-time signals — officer review only" className="mb-6">
                These estimates are informational snapshots reconstructed strictly before each contribution&apos;s
                creation cutoff. They are never automated decisions and must never trigger reminders, sanctions, pricing
                changes, financial mutations, or AI actions.
            </Alert>

            <div className="mb-6 grid gap-4 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <CardTitle className="flex items-center gap-2 text-base">
                                <ShieldAlert className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
                                Model readiness
                            </CardTitle>
                            <Badge variant={isReady ? 'success' : 'warning'}>{isReady ? 'Ready' : 'Unavailable'}</Badge>
                        </div>
                        <CardDescription>{readiness.message}</CardDescription>
                    </CardHeader>
                    {model && (
                        <CardContent>
                            <dl className="grid gap-3 text-xs sm:grid-cols-4">
                                <div>
                                    <dt className="text-muted-foreground">Version</dt>
                                    <dd className="mt-0.5 font-mono font-medium text-foreground">{model.version}</dd>
                                </div>
                                <div>
                                    <dt className="text-muted-foreground">Trained</dt>
                                    <dd className="mt-0.5 font-medium text-foreground tabular-money">
                                        {formatDate(model.trained_at)}
                                    </dd>
                                </div>
                                <div>
                                    <dt className="text-muted-foreground">Training window</dt>
                                    <dd className="mt-0.5 font-medium text-foreground">{model.training_window}</dd>
                                </div>
                                <div>
                                    <dt className="text-muted-foreground">Base rate / cutoff</dt>
                                    <dd className="mt-0.5 font-medium text-foreground tabular-money">
                                        {(model.prevalence * 100).toFixed(1)}% / {(model.threshold * 100).toFixed(1)}%
                                    </dd>
                                </div>
                            </dl>
                        </CardContent>
                    )}
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle className="text-base">Filter period</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        <div className="space-y-1">
                            <Label htmlFor="risk-period">Contribution month</Label>
                            <Input
                                id="risk-period"
                                type="month"
                                value={filters.period}
                                onChange={(e) => {
                                    refreshForm.setData('period', e.target.value);
                                    applyFilter(e.target.value, filters.band);
                                }}
                            />
                        </div>
                        <div className="space-y-1">
                            <Label htmlFor="risk-band">Advisory band</Label>
                            <Select
                                id="risk-band"
                                value={filters.band ?? ''}
                                onChange={(e) => applyFilter(filters.period, e.target.value || null)}
                            >
                                <option value="">All bands</option>
                                <option value="priority_review">Priority review</option>
                                <option value="routine_review">Routine review</option>
                            </Select>
                        </div>
                    </CardContent>
                </Card>
            </div>

            <div className="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <StatCard label="Signals evaluated" value={summary.total} />
                <StatCard
                    label="Priority review"
                    value={summary.priority}
                    tone={summary.priority > 0 ? 'warning' : 'default'}
                    icon={<AlertTriangle className="h-4 w-4" aria-hidden="true" />}
                />
                <StatCard label="Routine review" value={summary.routine} tone="info" />
                <StatCard
                    label="Unavailable history"
                    value={summary.unavailable}
                    icon={<Info className="h-4 w-4" aria-hidden="true" />}
                />
            </div>

            {!isReady ? (
                <EmptyState
                    icon={<ShieldAlert className="h-5 w-5" aria-hidden="true" />}
                    title="Advisory model unavailable"
                    description="No signals are displayed when the active model cannot pass its integrity and freshness gates."
                />
            ) : predictions.length === 0 ? (
                <EmptyState
                    icon={<Info className="h-5 w-5" aria-hidden="true" />}
                    title="No advisory snapshots for this period"
                    description="Select Refresh signals to compute point-in-time advisory estimates for contributions in this month."
                />
            ) : (
                <Card>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Member</TableHead>
                                <TableHead className="text-right">Expected</TableHead>
                                <TableHead>Due date</TableHead>
                                <TableHead className="text-right">Signal</TableHead>
                                <TableHead>Advisory band</TableHead>
                                <TableHead>Point-in-time factors &amp; caveats</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {predictions.map((row) => (
                                <TableRow key={row.contribution_id}>
                                    <TableCell>
                                        <p className="font-medium text-foreground">{row.member_name}</p>
                                        <p className="text-[11px] text-muted-foreground">
                                            Cutoff: {formatDateTime(row.cutoff_at)}
                                        </p>
                                    </TableCell>
                                    <TableCell className="text-right tabular-money">
                                        {formatCurrency(row.amount, currency)}
                                    </TableCell>
                                    <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                        {row.due_date ? formatDate(row.due_date) : '—'}
                                    </TableCell>
                                    <TableCell className="text-right font-semibold tabular-money">
                                        {row.probability !== null ? `${(row.probability * 100).toFixed(0)}%` : '—'}
                                    </TableCell>
                                    <TableCell>
                                        {row.advisory_band === 'priority_review' ? (
                                            <Badge variant="warning">Priority review</Badge>
                                        ) : row.advisory_band === 'routine_review' ? (
                                            <Badge variant="info">Routine review</Badge>
                                        ) : (
                                            <Badge variant="secondary">Unavailable</Badge>
                                        )}
                                    </TableCell>
                                    <TableCell className="max-w-md space-y-1 text-xs">
                                        {row.factors.length > 0 && (
                                            <ul className="list-inside list-disc space-y-0.5 text-foreground">
                                                {row.factors.map((factor, idx) => (
                                                    <li key={idx}>{factor}</li>
                                                ))}
                                            </ul>
                                        )}
                                        {row.warning && (
                                            <p className="text-muted-foreground">
                                                History ({row.history_periods} periods): {row.warning}
                                            </p>
                                        )}
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </Card>
            )}
        </AppLayout>
    );
}
