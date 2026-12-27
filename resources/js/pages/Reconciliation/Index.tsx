import { router, useForm } from '@inertiajs/react';
import { Calendar, CheckCircle2, Link2, Lock, RotateCcw, Scale, Trash2, Upload } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Dialog,
    DialogFooter,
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
    Tabs,
    Textarea,
    type BadgeVariant,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';
import type { Paginated } from '@/types';

interface WorkspaceFilters {
    status?: string;
    direction?: string;
    search?: string;
}

interface Suggestion {
    type: string;
    id: number;
    label: string;
    amount: number;
    date: string;
}

interface WorkspaceLinkItem {
    id: number;
    type: string;
    target_id: number;
    label: string;
    amount: number;
}

interface WorkspaceTransaction {
    id: number;
    date: string;
    direction: string;
    direction_label: string;
    amount: number;
    reference: string | null;
    description: string | null;
    source_account: string | null;
    status: string;
    status_label: string;
    linked_amount: number;
    remaining_amount: number;
    ignored_reason: string | null;
    disputed_reason: string | null;
    suggestions: Suggestion[] | null;
    links: WorkspaceLinkItem[];
}

interface ReconciliationImport {
    id: number;
    original_name: string;
    status: string;
    row_count: number;
    imported_count: number;
    duplicate_count: number;
    headers: string[];
    preview_rows: Record<string, string | null>[];
    created_at: string;
}

interface ReconciliationPeriod {
    id: number;
    starts_at: string;
    ends_at: string;
    status: string;
    bank_net: number | null;
    ledger_net: number | null;
    variance: number | null;
    closed_at: string | null;
    reopen_reason: string | null;
}

interface ReconciliationIndexProps {
    filters: WorkspaceFilters;
    transactions: Paginated<WorkspaceTransaction>;
    total: number;
    summary: Record<string, number>;
    imports: ReconciliationImport[];
    periods: ReconciliationPeriod[];
    preview_import: ReconciliationImport | null;
    can_reopen: boolean;
}

function statusVariant(status: string): BadgeVariant {
    switch (status) {
        case 'matched':
            return 'success';
        case 'suggested':
            return 'info';
        case 'disputed':
            return 'destructive';
        case 'ignored':
            return 'secondary';
        default:
            return 'warning';
    }
}

export default function ReconciliationIndex({
    filters,
    transactions,
    total,
    summary,
    imports,
    periods,
    preview_import,
    can_reopen,
}: ReconciliationIndexProps) {
    const { family, branches } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [activeTab, setActiveTab] = useState<'transactions' | 'imports' | 'periods'>(
        preview_import ? 'imports' : 'transactions',
    );
    const [search, setSearch] = useState(filters.search ?? '');
    const [statusFilter, setStatusFilter] = useState(filters.status ?? '');
    const [directionFilter, setDirectionFilter] = useState(filters.direction ?? '');
    const transactionRows = transactions.data ?? [];

    useEffect(() => {
        setSearch(filters.search ?? '');
        setStatusFilter(filters.status ?? '');
        setDirectionFilter(filters.direction ?? '');
    }, [filters.search, filters.status, filters.direction]);

    const [showUpload, setShowUpload] = useState(false);
    const [showNewPeriod, setShowNewPeriod] = useState(false);
    const [linkingTx, setLinkingTx] = useState<WorkspaceTransaction | null>(null);
    const [statusTx, setStatusTx] = useState<WorkspaceTransaction | null>(null);
    const [reopeningPeriod, setReopeningPeriod] = useState<ReconciliationPeriod | null>(null);

    const uploadForm = useForm<{ statement: File | null }>({ statement: null });
    const commitForm = useForm({
        date: preview_import?.headers?.[0] ?? '',
        description: '',
        reference: '',
        amount: '',
        credit: '',
        debit: '',
        direction: '',
        source_account: '',
    });
    const linkForm = useForm({
        target_type: 'payment_batch',
        target_id: '',
        amount: '',
        notes: '',
    });
    const txStatusForm = useForm({ status: 'matched', reason: '' });
    const periodForm = useForm({ starts_at: '', ends_at: '', branch_id: '' });
    const reopenForm = useForm({ reason: '' });

    const applyFilters = (next: { status?: string; direction?: string; search?: string }) => {
        const nextStatus = next.status ?? statusFilter;
        const nextDirection = next.direction ?? directionFilter;
        const nextSearch = next.search ?? search;
        const params: Record<string, string> = {};
        if (nextStatus) params.status = nextStatus;
        if (nextDirection) params.direction = nextDirection;
        if (nextSearch.trim()) params.search = nextSearch.trim();
        router.get(routes.family.reconciliation.index(slug), params, {
            preserveState: true,
            preserveScroll: true,
        });
    };

    const submitUpload = (e: FormEvent) => {
        e.preventDefault();
        uploadForm.post(routes.family.reconciliation.importStore(slug), {
            forceFormData: true,
            onSuccess: () => {
                setShowUpload(false);
                uploadForm.reset();
                setActiveTab('imports');
            },
        });
    };

    const submitCommit = (e: FormEvent) => {
        e.preventDefault();
        if (!preview_import) return;
        commitForm.transform((data) => ({
            date: data.date,
            description: data.description || null,
            reference: data.reference || null,
            amount: data.amount || null,
            credit: data.credit || null,
            debit: data.debit || null,
            direction: data.direction || null,
            source_account: data.source_account || null,
        }));
        commitForm.post(routes.family.reconciliation.importCommit(slug, preview_import.id), {
            preserveScroll: true,
        });
    };

    const openLink = (tx: WorkspaceTransaction, suggestion?: Suggestion) => {
        linkForm.clearErrors();
        linkForm.setData({
            target_type: suggestion?.type ?? 'payment_batch',
            target_id: suggestion ? String(suggestion.id) : '',
            amount: String(suggestion?.amount ?? tx.remaining_amount),
            notes: suggestion ? 'Matched from suggestion' : '',
        });
        setLinkingTx(tx);
    };

    const submitLink = (e: FormEvent) => {
        e.preventDefault();
        if (!linkingTx) return;
        linkForm.transform((data) => ({
            target_type: data.target_type,
            target_id: Number.parseInt(data.target_id, 10) || 0,
            amount: Number.parseInt(data.amount, 10) || 0,
            notes: data.notes || null,
        }));
        linkForm.post(routes.family.reconciliation.linkStore(slug, linkingTx.id), {
            preserveScroll: true,
            onSuccess: () => setLinkingTx(null),
        });
    };

    const submitTxStatus = (e: FormEvent) => {
        e.preventDefault();
        if (!statusTx) return;
        txStatusForm.patch(routes.family.reconciliation.transactionStatus(slug, statusTx.id), {
            preserveScroll: true,
            onSuccess: () => setStatusTx(null),
        });
    };

    const submitPeriod = (e: FormEvent) => {
        e.preventDefault();
        periodForm.transform((data) => ({
            starts_at: data.starts_at,
            ends_at: data.ends_at,
            branch_id: data.branch_id ? Number(data.branch_id) : null,
        }));
        periodForm.post(routes.family.reconciliation.periodStore(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowNewPeriod(false);
                periodForm.reset();
            },
        });
    };

    const submitReopen = (e: FormEvent) => {
        e.preventDefault();
        if (!reopeningPeriod) return;
        reopenForm.post(routes.family.reconciliation.periodReopen(slug, reopeningPeriod.id), {
            preserveScroll: true,
            onSuccess: () => {
                setReopeningPeriod(null);
                reopenForm.reset();
            },
        });
    };

    return (
        <AppLayout title="Reconciliation">
            <PageHeader
                title="Bank reconciliation"
                description="Import bank statements, match ledger entries, and close accounting periods with immutable snapshots."
                actions={
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            variant="outline"
                            onClick={() => {
                                periodForm.clearErrors();
                                setShowNewPeriod(true);
                            }}
                            leftIcon={<Calendar className="h-4 w-4" aria-hidden="true" />}
                        >
                            Open period
                        </Button>
                        <Button
                            onClick={() => {
                                uploadForm.clearErrors();
                                setShowUpload(true);
                            }}
                            leftIcon={<Upload className="h-4 w-4" aria-hidden="true" />}
                        >
                            Import CSV
                        </Button>
                    </div>
                }
            />

            <div className="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                <StatCard label="Total lines" value={total} icon={<Scale className="h-4 w-4" aria-hidden="true" />} />
                <StatCard label="Unmatched" value={summary.unmatched ?? 0} tone="warning" />
                <StatCard label="Suggested" value={summary.suggested ?? 0} tone="info" />
                <StatCard label="Matched" value={summary.matched ?? 0} tone="success" />
                <StatCard label="Disputed" value={summary.disputed ?? 0} tone="destructive" />
            </div>

            {preview_import && (
                <Card className="mb-6 border-primary/40">
                    <CardHeader>
                        <CardTitle>Map statement columns: {preview_import.original_name}</CardTitle>
                        <CardDescription>
                            Confirm which CSV columns map to transaction date, description, reference, and amounts.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form onSubmit={submitCommit} className="space-y-4">
                            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                                {(
                                    [
                                        { key: 'date', label: 'Date column', required: true },
                                        { key: 'amount', label: 'Single amount column', required: false },
                                        { key: 'credit', label: 'Credit column', required: false },
                                        { key: 'debit', label: 'Debit column', required: false },
                                        { key: 'direction', label: 'Direction column', required: false },
                                        { key: 'reference', label: 'Reference column', required: false },
                                        { key: 'description', label: 'Description column', required: false },
                                        { key: 'source_account', label: 'Source account', required: false },
                                    ] as const
                                ).map((field) => (
                                    <div key={field.key} className="space-y-1.5">
                                        <Label htmlFor={`map-${field.key}`} required={field.required}>
                                            {field.label}
                                        </Label>
                                        <Select
                                            id={`map-${field.key}`}
                                            value={commitForm.data[field.key]}
                                            onChange={(e) => commitForm.setData(field.key, e.target.value)}
                                            required={field.required}
                                        >
                                            <option value="">{field.required ? 'Select column…' : 'None'}</option>
                                            {(preview_import.headers ?? []).map((h) => (
                                                <option key={h} value={h}>
                                                    {h}
                                                </option>
                                            ))}
                                        </Select>
                                    </div>
                                ))}
                            </div>
                            <InputError message={commitForm.errors.date} />

                            {preview_import.preview_rows?.length > 0 && (
                                <div className="rounded-md border border-border">
                                    <Table>
                                        <TableHeader>
                                            <TableRow>
                                                {preview_import.headers.map((h) => (
                                                    <TableHead key={h}>{h}</TableHead>
                                                ))}
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {preview_import.preview_rows.slice(0, 5).map((row, idx) => (
                                                <TableRow key={idx}>
                                                    {preview_import.headers.map((h) => (
                                                        <TableCell key={h} className="whitespace-nowrap text-xs">
                                                            {row[h] ?? '—'}
                                                        </TableCell>
                                                    ))}
                                                </TableRow>
                                            ))}
                                        </TableBody>
                                    </Table>
                                </div>
                            )}

                            <div className="flex justify-end gap-2">
                                <Button type="submit" loading={commitForm.processing}>
                                    Commit import
                                </Button>
                            </div>
                        </form>
                    </CardContent>
                </Card>
            )}

            <Tabs
                activeId={activeTab}
                onChange={(id) => setActiveTab(id as 'transactions' | 'imports' | 'periods')}
                className="mb-6"
                tabs={[
                    { id: 'transactions', label: 'Transactions', count: total },
                    { id: 'imports', label: 'Statement imports', count: imports.length },
                    { id: 'periods', label: 'Accounting periods', count: periods.length },
                ]}
            />

            {activeTab === 'transactions' && (
                <div className="space-y-4">
                    <Card>
                        <CardContent className="p-4">
                            <form
                                onSubmit={(e) => {
                                    e.preventDefault();
                                    applyFilters({ search });
                                }}
                                className="flex flex-wrap items-end gap-3"
                            >
                                <div className="min-w-[200px] flex-1 space-y-1">
                                    <Label htmlFor="rec-search">Search reference or description</Label>
                                    <Input
                                        id="rec-search"
                                        value={search}
                                        onChange={(e) => setSearch(e.target.value)}
                                        placeholder="Reference or narration…"
                                    />
                                </div>
                                <div className="w-44 space-y-1">
                                    <Label htmlFor="rec-status">Status</Label>
                                    <Select
                                        id="rec-status"
                                        value={statusFilter}
                                        onChange={(e) => {
                                            setStatusFilter(e.target.value);
                                            applyFilters({ status: e.target.value });
                                        }}
                                    >
                                        <option value="">All statuses</option>
                                        <option value="unmatched">Unmatched</option>
                                        <option value="suggested">Suggested</option>
                                        <option value="matched">Matched</option>
                                        <option value="ignored">Ignored</option>
                                        <option value="disputed">Disputed</option>
                                    </Select>
                                </div>
                                <div className="w-40 space-y-1">
                                    <Label htmlFor="rec-dir">Direction</Label>
                                    <Select
                                        id="rec-dir"
                                        value={directionFilter}
                                        onChange={(e) => {
                                            setDirectionFilter(e.target.value);
                                            applyFilters({ direction: e.target.value });
                                        }}
                                    >
                                        <option value="">All</option>
                                        <option value="credit">Credit</option>
                                        <option value="debit">Debit</option>
                                    </Select>
                                </div>
                                <Button type="submit" variant="secondary">
                                    Filter
                                </Button>
                            </form>
                        </CardContent>
                    </Card>

                    {transactionRows.length === 0 ? (
                        <EmptyState
                            icon={<Scale className="h-5 w-5" aria-hidden="true" />}
                            title="No bank transactions match these filters"
                            description="Import a CSV bank statement to start matching credits and debits against the family ledger."
                        />
                    ) : (
                        <Card>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Date</TableHead>
                                        <TableHead>Details</TableHead>
                                        <TableHead className="text-right">Amount</TableHead>
                                        <TableHead>Links / Suggestions</TableHead>
                                        <TableHead>Status</TableHead>
                                        <TableHead className="text-right">Actions</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {transactionRows.map((tx) => (
                                        <TableRow key={tx.id}>
                                            <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                                {formatDate(tx.date)}
                                            </TableCell>
                                            <TableCell className="max-w-xs">
                                                <p className="font-medium text-foreground">
                                                    {tx.description || tx.reference || `Transaction #${tx.id}`}
                                                </p>
                                                {tx.reference && (
                                                    <p className="font-mono text-xs text-muted-foreground">
                                                        Ref: {tx.reference}
                                                    </p>
                                                )}
                                                {(tx.ignored_reason || tx.disputed_reason) && (
                                                    <p className="mt-0.5 text-xs text-muted-foreground">
                                                        {tx.ignored_reason || tx.disputed_reason}
                                                    </p>
                                                )}
                                            </TableCell>
                                            <TableCell
                                                className={`text-right font-semibold whitespace-nowrap tabular-money ${
                                                    tx.direction === 'credit' ? 'text-success' : 'text-destructive'
                                                }`}
                                            >
                                                {tx.direction === 'credit' ? '+' : '−'}
                                                {formatCurrency(tx.amount, currency)}
                                                {tx.remaining_amount > 0 && tx.linked_amount > 0 && (
                                                    <span className="block text-[11px] font-normal text-muted-foreground">
                                                        {formatCurrency(tx.remaining_amount, currency)} unlinked
                                                    </span>
                                                )}
                                            </TableCell>
                                            <TableCell className="max-w-sm">
                                                <div className="space-y-1.5">
                                                    {tx.links.map((link) => (
                                                        <div
                                                            key={link.id}
                                                            className="flex items-center justify-between gap-2 rounded border border-emerald-200 bg-emerald-50/60 px-2 py-1 text-xs dark:border-emerald-900 dark:bg-emerald-950/30"
                                                        >
                                                            <span className="truncate">
                                                                {link.label} ({formatCurrency(link.amount, currency)})
                                                            </span>
                                                            <button
                                                                type="button"
                                                                onClick={() =>
                                                                    router.delete(
                                                                        routes.family.reconciliation.linkDestroy(
                                                                            slug,
                                                                            link.id,
                                                                        ),
                                                                        { preserveScroll: true },
                                                                    )
                                                                }
                                                                className="cursor-pointer text-muted-foreground hover:text-destructive"
                                                                aria-label="Remove link"
                                                            >
                                                                <Trash2 className="h-3 w-3" aria-hidden="true" />
                                                            </button>
                                                        </div>
                                                    ))}
                                                    {tx.remaining_amount > 0 &&
                                                        (tx.suggestions ?? []).map((s) => (
                                                            <button
                                                                key={`${s.type}-${s.id}`}
                                                                type="button"
                                                                onClick={() => openLink(tx, s)}
                                                                className="flex w-full cursor-pointer items-center justify-between gap-2 rounded border border-dashed border-primary/40 bg-accent/40 px-2 py-1 text-left text-xs text-accent-foreground hover:bg-accent"
                                                            >
                                                                <span className="truncate">Match: {s.label}</span>
                                                                <span className="shrink-0 font-medium tabular-money">
                                                                    {formatCurrency(s.amount, currency)}
                                                                </span>
                                                            </button>
                                                        ))}
                                                    {tx.links.length === 0 && (tx.suggestions ?? []).length === 0 && (
                                                        <span className="text-xs text-muted-foreground">—</span>
                                                    )}
                                                </div>
                                            </TableCell>
                                            <TableCell>
                                                <Badge variant={statusVariant(tx.status)}>{tx.status_label}</Badge>
                                            </TableCell>
                                            <TableCell className="text-right">
                                                <div className="flex justify-end gap-1.5">
                                                    {tx.remaining_amount > 0 && (
                                                        <Button
                                                            variant="outline"
                                                            size="sm"
                                                            onClick={() => openLink(tx)}
                                                            leftIcon={
                                                                <Link2 className="h-3.5 w-3.5" aria-hidden="true" />
                                                            }
                                                        >
                                                            Link
                                                        </Button>
                                                    )}
                                                    <Button
                                                        variant="ghost"
                                                        size="sm"
                                                        onClick={() => {
                                                            txStatusForm.clearErrors();
                                                            txStatusForm.setData({ status: tx.status, reason: '' });
                                                            setStatusTx(tx);
                                                        }}
                                                    >
                                                        Status
                                                    </Button>
                                                </div>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </Card>
                    )}

                    <Pagination paginated={transactions} />
                </div>
            )}

            {activeTab === 'imports' && (
                <Card>
                    {imports.length === 0 ? (
                        <CardContent className="p-8">
                            <EmptyState
                                icon={<Upload className="h-5 w-5" aria-hidden="true" />}
                                title="No statements imported yet"
                                description="Upload a CSV bank statement to preview columns and import transactions safely."
                            />
                        </CardContent>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>File</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Rows</TableHead>
                                    <TableHead className="text-right">Imported</TableHead>
                                    <TableHead className="text-right">Duplicates skipped</TableHead>
                                    <TableHead>Uploaded</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {imports.map((imp) => (
                                    <TableRow key={imp.id}>
                                        <TableCell className="font-medium text-foreground">
                                            {imp.original_name}
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant={imp.status === 'imported' ? 'success' : 'warning'}>
                                                {imp.status}
                                            </Badge>
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">{imp.row_count}</TableCell>
                                        <TableCell className="text-right tabular-money">{imp.imported_count}</TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {imp.duplicate_count}
                                        </TableCell>
                                        <TableCell className="text-muted-foreground">
                                            {formatDate(imp.created_at)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </Card>
            )}

            {activeTab === 'periods' && (
                <div className="space-y-4">
                    <Alert variant="info">
                        Closed accounting periods lock their date ranges against retroactive ledger edits while
                        preserving an immutable snapshot.
                    </Alert>
                    {periods.length === 0 ? (
                        <EmptyState
                            icon={<Calendar className="h-5 w-5" aria-hidden="true" />}
                            title="No reconciliation periods defined"
                            description="Open a period to track bank net vs ledger net and close monthly books."
                            action={<Button onClick={() => setShowNewPeriod(true)}>Open first period</Button>}
                        />
                    ) : (
                        <Card>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Date range</TableHead>
                                        <TableHead>Status</TableHead>
                                        <TableHead className="text-right">Bank net</TableHead>
                                        <TableHead className="text-right">Ledger net</TableHead>
                                        <TableHead className="text-right">Variance</TableHead>
                                        <TableHead className="text-right">Actions</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {periods.map((period) => (
                                        <TableRow key={period.id}>
                                            <TableCell className="font-medium whitespace-nowrap tabular-money">
                                                {formatDate(period.starts_at)} – {formatDate(period.ends_at)}
                                            </TableCell>
                                            <TableCell>
                                                <Badge
                                                    variant={period.status === 'closed' ? 'success' : 'warning'}
                                                    icon={
                                                        period.status === 'closed' ? (
                                                            <Lock className="h-3 w-3" aria-hidden="true" />
                                                        ) : (
                                                            <CheckCircle2 className="h-3 w-3" aria-hidden="true" />
                                                        )
                                                    }
                                                >
                                                    {period.status}
                                                </Badge>
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {period.bank_net !== null
                                                    ? formatCurrency(period.bank_net, currency)
                                                    : '—'}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {period.ledger_net !== null
                                                    ? formatCurrency(period.ledger_net, currency)
                                                    : '—'}
                                            </TableCell>
                                            <TableCell className="text-right font-semibold tabular-money">
                                                {period.variance !== null
                                                    ? formatCurrency(period.variance, currency, { signed: true })
                                                    : '—'}
                                            </TableCell>
                                            <TableCell className="text-right">
                                                {period.status === 'open' ? (
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        onClick={() =>
                                                            router.post(
                                                                routes.family.reconciliation.periodClose(
                                                                    slug,
                                                                    period.id,
                                                                ),
                                                                {},
                                                                { preserveScroll: true },
                                                            )
                                                        }
                                                        leftIcon={<Lock className="h-3.5 w-3.5" aria-hidden="true" />}
                                                    >
                                                        Close period
                                                    </Button>
                                                ) : can_reopen ? (
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        onClick={() => {
                                                            reopenForm.reset();
                                                            reopenForm.clearErrors();
                                                            setReopeningPeriod(period);
                                                        }}
                                                        leftIcon={
                                                            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                                                        }
                                                    >
                                                        Reopen
                                                    </Button>
                                                ) : (
                                                    <span className="text-xs text-muted-foreground">Locked</span>
                                                )}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </Card>
                    )}

                    <Pagination paginated={transactions} />
                </div>
            )}

            {/* Upload CSV Dialog */}
            <Dialog
                open={showUpload}
                onClose={() => setShowUpload(false)}
                title="Import CSV bank statement"
                description="Upload a plain-text CSV statement (max 10 MB). You will confirm column mapping before rows are imported."
                size="sm"
            >
                <form onSubmit={submitUpload} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="statement-file" required>
                            CSV statement file
                        </Label>
                        <input
                            id="statement-file"
                            type="file"
                            accept=".csv,.txt,text/csv,text/plain"
                            onChange={(e) => uploadForm.setData('statement', e.target.files?.[0] ?? null)}
                            className="block w-full cursor-pointer rounded-md border border-input bg-card px-3 py-2 text-sm text-foreground file:mr-3 file:rounded file:border-0 file:bg-muted file:px-2.5 file:py-1 file:text-xs file:font-medium file:text-foreground"
                            required
                        />
                        <InputError message={uploadForm.errors.statement} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowUpload(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={uploadForm.processing} disabled={!uploadForm.data.statement}>
                            Upload & preview
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Link Transaction Dialog */}
            <Dialog
                open={linkingTx !== null}
                onClose={() => setLinkingTx(null)}
                title="Link bank transaction"
                description={
                    linkingTx
                        ? `Unlinked remaining: ${formatCurrency(linkingTx.remaining_amount, currency)}`
                        : undefined
                }
                size="sm"
            >
                <form onSubmit={submitLink} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="link-type" required>
                            Ledger record type
                        </Label>
                        <Select
                            id="link-type"
                            value={linkForm.data.target_type}
                            onChange={(e) => linkForm.setData('target_type', e.target.value)}
                        >
                            <option value="payment_batch">Payment batch</option>
                            <option value="expense">Expense</option>
                            <option value="fund_adjustment">Fund adjustment</option>
                            <option value="provider_settlement_group">Paystack settlement group</option>
                        </Select>
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="link-target-id" required>
                                Record ID
                            </Label>
                            <Input
                                id="link-target-id"
                                type="number"
                                min={1}
                                value={linkForm.data.target_id}
                                onChange={(e) => linkForm.setData('target_id', e.target.value)}
                                required
                            />
                            <InputError message={linkForm.errors.target_id} />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="link-amount" required>
                                Amount ({currency})
                            </Label>
                            <Input
                                id="link-amount"
                                type="number"
                                min={1}
                                value={linkForm.data.amount}
                                onChange={(e) => linkForm.setData('amount', e.target.value)}
                                required
                            />
                            <InputError message={linkForm.errors.amount} />
                        </div>
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="link-notes">Notes (optional)</Label>
                        <Textarea
                            id="link-notes"
                            value={linkForm.data.notes}
                            onChange={(e) => linkForm.setData('notes', e.target.value)}
                            maxLength={500}
                        />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setLinkingTx(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={linkForm.processing}>
                            Save link
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Transaction Status Dialog */}
            <Dialog
                open={statusTx !== null}
                onClose={() => setStatusTx(null)}
                title="Update transaction status"
                size="sm"
            >
                <form onSubmit={submitTxStatus} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="tx-status-select" required>
                            Status
                        </Label>
                        <Select
                            id="tx-status-select"
                            value={txStatusForm.data.status}
                            onChange={(e) => txStatusForm.setData('status', e.target.value)}
                        >
                            <option value="unmatched">Unmatched</option>
                            <option value="suggested">Suggested</option>
                            <option value="matched">Matched</option>
                            <option value="ignored">Ignored</option>
                            <option value="disputed">Disputed</option>
                        </Select>
                        <InputError message={txStatusForm.errors.status} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="tx-status-reason">Reason (required for ignored/disputed)</Label>
                        <Textarea
                            id="tx-status-reason"
                            value={txStatusForm.data.reason}
                            onChange={(e) => txStatusForm.setData('reason', e.target.value)}
                            maxLength={500}
                        />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setStatusTx(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={txStatusForm.processing}>
                            Update status
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Open Period Dialog */}
            <Dialog
                open={showNewPeriod}
                onClose={() => setShowNewPeriod(false)}
                title="Open reconciliation period"
                size="sm"
            >
                <form onSubmit={submitPeriod} className="space-y-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="period-start" required>
                                Starts on
                            </Label>
                            <Input
                                id="period-start"
                                type="date"
                                value={periodForm.data.starts_at}
                                onChange={(e) => periodForm.setData('starts_at', e.target.value)}
                                required
                            />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="period-end" required>
                                Ends on
                            </Label>
                            <Input
                                id="period-end"
                                type="date"
                                value={periodForm.data.ends_at}
                                onChange={(e) => periodForm.setData('ends_at', e.target.value)}
                                required
                            />
                        </div>
                    </div>
                    {family?.branches_enabled && branches && branches.length > 0 && (
                        <div className="space-y-1.5">
                            <Label htmlFor="period-branch">Branch</Label>
                            <Select
                                id="period-branch"
                                value={periodForm.data.branch_id}
                                onChange={(e) => periodForm.setData('branch_id', e.target.value)}
                            >
                                <option value="">Default branch</option>
                                {branches.map((b) => (
                                    <option key={b.id} value={b.id}>
                                        {b.name}
                                    </option>
                                ))}
                            </Select>
                        </div>
                    )}
                    <InputError message={periodForm.errors.starts_at || periodForm.errors.ends_at} />
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowNewPeriod(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={periodForm.processing}>
                            Create period
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Reopen Period Dialog */}
            <Dialog
                open={reopeningPeriod !== null}
                onClose={() => setReopeningPeriod(null)}
                title="Reopen closed period"
                description="The previous closed snapshot remains preserved in the audit log."
                size="sm"
            >
                <form onSubmit={submitReopen} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="reopen-reason" required>
                            Audit reason
                        </Label>
                        <Textarea
                            id="reopen-reason"
                            value={reopenForm.data.reason}
                            onChange={(e) => reopenForm.setData('reason', e.target.value)}
                            maxLength={500}
                            required
                        />
                        <InputError message={reopenForm.errors.reason} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setReopeningPeriod(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={reopenForm.processing}>
                            Reopen period
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
