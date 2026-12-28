import { Link, router } from '@inertiajs/react';
import { CalendarCheck2, ChevronDown, Download, Filter, RotateCcw, Sparkles, Users } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import {
    Alert,
    Badge,
    Button,
    buttonClasses,
    Card,
    Dialog,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Pagination,
    Select,
    Skeleton,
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
import { cn, formatCurrency, formatDate } from '@/lib/utils';

type PaymentStatusValue = 'paid' | 'partial' | 'unpaid' | 'overdue';

interface ContributionRow {
    id: number;
    user_id: number;
    member_name: string;
    category: string | null;
    category_slug: string | null;
    year: number;
    month: number;
    period_label: string;
    due_date: string;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: PaymentStatusValue;
    status_label: string;
}

interface ContributionSummary {
    total_expected: number;
    total_paid: number;
    total_outstanding: number;
    collection_rate: number;
    record_count: number;
    status_counts: Record<PaymentStatusValue, number>;
}

interface ContributionsIndexProps {
    aiDraft?: Record<string, unknown> | null;
    contributions: {
        data: ContributionRow[];
        current_page: number;
        last_page: number;
        per_page: number;
        total: number;
        from: number;
        to: number;
    };
    filters: {
        date_from: string;
        date_to: string;
        member_id: number | null;
        category: string | null;
        status: string | null;
        min_outstanding: number | null;
        branch_id: number | null;
        search: string | null;
        per_page: number;
    };
    summary?: ContributionSummary;
    members: Array<{ id: number; name: string }>;
    categories: Array<{ slug: string; name: string }>;
    statuses: Array<{ value: string; label: string }>;
}

const STATUS_VARIANT: Record<PaymentStatusValue, 'success' | 'warning' | 'secondary' | 'destructive'> = {
    paid: 'success',
    partial: 'warning',
    unpaid: 'secondary',
    overdue: 'destructive',
};

function draftString(draft: Record<string, unknown> | null | undefined, key: string): string | undefined {
    const val = draft?.[key];
    if (typeof val === 'string' && val !== '') return val;
    if (typeof val === 'number' || typeof val === 'boolean') return String(val);
    return undefined;
}

function focusMobileFilters() {
    requestAnimationFrame(() => {
        const toggle = document.getElementById('contribution-filter-toggle');
        if (!toggle?.offsetWidth) return;
        toggle.focus({ preventScroll: true });
        toggle.scrollIntoView({ block: 'start' });
    });
}

export default function ContributionsIndex({
    aiDraft,
    contributions,
    filters,
    summary,
    members,
    categories,
    statuses,
}: ContributionsIndexProps) {
    const { family, branches = [], auth } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [filtersOpen, setFiltersOpen] = useState(Boolean(aiDraft));
    const [dateFrom, setDateFrom] = useState(draftString(aiDraft, 'date_from') ?? filters.date_from);
    const [dateTo, setDateTo] = useState(draftString(aiDraft, 'date_to') ?? filters.date_to);
    const [memberId, setMemberId] = useState(
        draftString(aiDraft, 'member_id') ?? (filters.member_id ? String(filters.member_id) : ''),
    );
    const [category, setCategory] = useState(draftString(aiDraft, 'category') ?? filters.category ?? '');
    const [status, setStatus] = useState(draftString(aiDraft, 'status') ?? filters.status ?? '');
    const [minOutstanding, setMinOutstanding] = useState(
        draftString(aiDraft, 'min_outstanding') ?? String(filters.min_outstanding ?? ''),
    );
    const [branchId, setBranchId] = useState(filters.branch_id ? String(filters.branch_id) : '');
    const [search, setSearch] = useState(draftString(aiDraft, 'search') ?? filters.search ?? '');
    const [perPage, setPerPage] = useState(String(filters.per_page));

    const [generateOpen, setGenerateOpen] = useState(false);
    const now = new Date();
    const [genYear, setGenYear] = useState(String(now.getUTCFullYear()));
    const [genMonth, setGenMonth] = useState(String(now.getUTCMonth() + 1));
    const [generating, setGenerating] = useState(false);

    const indexUrl = routes.family.contributions.index(slug);
    const pageUrl = (page: number) => routes.withQuery(indexUrl, { ...filters, page });
    const activeFilters = [
        filters.date_from !== `${now.getUTCFullYear()}-01-01` || filters.date_to !== `${now.getUTCFullYear()}-12-31`,
        filters.member_id,
        filters.category,
        filters.status,
        filters.min_outstanding != null,
        filters.branch_id,
        filters.search,
    ].filter(Boolean).length;
    const dateFormat: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' };

    const handleApplyFilters = (event: FormEvent) => {
        event.preventDefault();
        const url = routes.withQuery(indexUrl, {
            date_from: dateFrom || undefined,
            date_to: dateTo || undefined,
            member_id: memberId || undefined,
            category: category || undefined,
            status: status || undefined,
            min_outstanding: minOutstanding || undefined,
            branch_id: branchId || undefined,
            search: search.trim() || undefined,
            per_page: perPage,
        });
        router.visit(url, { preserveScroll: true, onSuccess: focusMobileFilters });
    };

    const handleReset = () => {
        router.visit(indexUrl, { onSuccess: focusMobileFilters });
    };

    const handleGenerate = (event: FormEvent) => {
        event.preventDefault();
        setGenerating(true);
        router.post(
            routes.family.contributions.generate(slug),
            {
                year: Number(genYear),
                month: Number(genMonth),
            },
            {
                preserveScroll: true,
                onFinish: () => {
                    setGenerating(false);
                    setGenerateOpen(false);
                },
            },
        );
    };

    const paginatedWithUrls = {
        ...contributions,
        prev_page_url: contributions.current_page > 1 ? pageUrl(contributions.current_page - 1) : null,
        next_page_url:
            contributions.current_page < contributions.last_page ? pageUrl(contributions.current_page + 1) : null,
    };

    const exportUrl = routes.withQuery(routes.family.reports.export(slug), {
        type: 'contribution_register',
        format: 'csv',
        date_from: filters.date_from,
        date_to: filters.date_to,
        member_id: filters.member_id ?? undefined,
        category: filters.category ?? undefined,
        status: filters.status ?? undefined,
        min_outstanding: filters.min_outstanding ?? undefined,
        search: filters.search ?? undefined,
        branch_id: filters.branch_id ?? undefined,
    });

    return (
        <AppLayout title="Contributions Register">
            <PageHeader
                title="Contributions Register"
                description="Review, filter, and follow up on member dues across billing periods."
                actions={
                    <>
                        <a href={exportUrl} className={buttonClasses({ variant: 'outline' })}>
                            <Download className="h-4 w-4" aria-hidden="true" />
                            Export CSV
                        </a>
                        {auth.user?.role === 'admin' && (
                            <Button
                                leftIcon={<CalendarCheck2 className="h-4 w-4" aria-hidden="true" />}
                                onClick={() => setGenerateOpen(true)}
                            >
                                Generate period
                            </Button>
                        )}
                    </>
                }
            />

            <div className="space-y-6">
                {aiDraft && (
                    <Alert
                        variant="info"
                        title={
                            <span className="inline-flex items-center gap-1.5">
                                <Sparkles className="h-4 w-4" aria-hidden="true" />
                                AI draft filters loaded
                            </span>
                        }
                    >
                        Review the prefilled filter values below and select Apply filters to run the query.
                    </Alert>
                )}

                <div className="grid grid-cols-2 gap-2 max-md:[&>div]:min-h-22 max-md:[&>div]:gap-1 max-md:[&>div]:p-3 max-md:[&_.tabular-money]:text-base max-md:[&_.tabular-money]:[overflow-wrap:anywhere] md:gap-4 lg:grid-cols-4">
                    {summary === undefined ? (
                        Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="rounded-lg md:h-28" />)
                    ) : (
                        <>
                            <StatCard
                                label="Expected"
                                value={formatCurrency(summary.total_expected, currency)}
                                description={`${summary.record_count} ${summary.record_count === 1 ? 'record' : 'records'}`}
                            />
                            <StatCard
                                label="Collected"
                                value={formatCurrency(summary.total_paid, currency)}
                                trend={`${summary.collection_rate}%`}
                                tone="success"
                            />
                            <StatCard
                                label="Outstanding"
                                value={formatCurrency(summary.total_outstanding, currency)}
                                tone={summary.total_outstanding > 0 ? 'warning' : 'success'}
                            />
                            <StatCard
                                label="Overdue / Unpaid"
                                value={
                                    <span className="tabular-money">
                                        {(summary.status_counts.overdue ?? 0) + (summary.status_counts.unpaid ?? 0)}
                                    </span>
                                }
                                description={`${summary.status_counts.overdue ?? 0} overdue · ${summary.status_counts.unpaid ?? 0} unpaid`}
                                tone={(summary.status_counts.overdue ?? 0) > 0 ? 'destructive' : 'default'}
                            />
                        </>
                    )}
                </div>

                <Card>
                    <div className="px-4 py-2.5 md:p-5">
                        <button
                            id="contribution-filter-toggle"
                            type="button"
                            aria-expanded={filtersOpen}
                            aria-controls="contribution-filters"
                            onClick={() => setFiltersOpen(!filtersOpen)}
                            className="app-tap flex min-h-11 w-full scroll-mt-24 items-center gap-3 rounded-md text-left focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:hidden"
                        >
                            <Filter className="size-4 shrink-0 text-primary" aria-hidden="true" />
                            <span className="min-w-0 flex-1">
                                <span className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                                    Filters
                                    {activeFilters > 0 && <Badge variant="success">{activeFilters} applied</Badge>}
                                </span>
                                <span className="mt-1 block text-xs text-muted-foreground">
                                    {formatDate(filters.date_from, dateFormat)} –{' '}
                                    {formatDate(filters.date_to, dateFormat)}
                                </span>
                            </span>
                            <ChevronDown
                                className={cn('size-4 shrink-0', filtersOpen && 'rotate-180')}
                                aria-hidden="true"
                            />
                        </button>
                        <form
                            id="contribution-filters"
                            aria-label="Contribution filters"
                            onSubmit={handleApplyFilters}
                            className={cn(
                                'gap-3 sm:grid-cols-2 md:grid lg:grid-cols-4',
                                filtersOpen ? 'grid max-md:mt-4' : 'hidden',
                            )}
                        >
                            <div className="space-y-1">
                                <Label htmlFor="filter-search">Search</Label>
                                <Input
                                    id="filter-search"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    placeholder="Member or period..."
                                />
                            </div>
                            <div className="space-y-1">
                                <Label htmlFor="filter-member">Member</Label>
                                <Select
                                    id="filter-member"
                                    value={memberId}
                                    onChange={(e) => setMemberId(e.target.value)}
                                >
                                    <option value="">All members</option>
                                    {members.map((m) => (
                                        <option key={m.id} value={String(m.id)}>
                                            {m.name}
                                        </option>
                                    ))}
                                </Select>
                            </div>
                            <div className="space-y-1">
                                <Label htmlFor="filter-category">Category</Label>
                                <Select
                                    id="filter-category"
                                    value={category}
                                    onChange={(e) => setCategory(e.target.value)}
                                >
                                    <option value="">All categories</option>
                                    {categories.map((cat) => (
                                        <option key={cat.slug} value={cat.slug}>
                                            {cat.name}
                                        </option>
                                    ))}
                                </Select>
                            </div>
                            <div className="space-y-1">
                                <Label htmlFor="filter-status">Status</Label>
                                <Select id="filter-status" value={status} onChange={(e) => setStatus(e.target.value)}>
                                    <option value="">All statuses</option>
                                    {statuses.map((s) => (
                                        <option key={s.value} value={s.value}>
                                            {s.label}
                                        </option>
                                    ))}
                                </Select>
                            </div>

                            <div className="space-y-1">
                                <Label htmlFor="filter-from">Due from</Label>
                                <Input
                                    id="filter-from"
                                    type="date"
                                    value={dateFrom}
                                    onChange={(e) => setDateFrom(e.target.value)}
                                />
                            </div>
                            <div className="space-y-1">
                                <Label htmlFor="filter-to">Due to</Label>
                                <Input
                                    id="filter-to"
                                    type="date"
                                    value={dateTo}
                                    onChange={(e) => setDateTo(e.target.value)}
                                />
                            </div>
                            <div className="space-y-1">
                                <Label htmlFor="filter-min">Min outstanding ({currency})</Label>
                                <Input
                                    id="filter-min"
                                    type="number"
                                    min={0}
                                    value={minOutstanding}
                                    onChange={(e) => setMinOutstanding(e.target.value)}
                                    placeholder="0"
                                />
                            </div>
                            <div className="space-y-1">
                                <Label htmlFor="filter-per-page">Rows per page</Label>
                                <Select
                                    id="filter-per-page"
                                    value={perPage}
                                    onChange={(e) => setPerPage(e.target.value)}
                                >
                                    <option value="25">25 rows</option>
                                    <option value="50">50 rows</option>
                                    <option value="100">100 rows</option>
                                </Select>
                            </div>

                            {family?.branches_enabled && branches.length > 0 && (
                                <div className="space-y-1">
                                    <Label htmlFor="filter-branch">Branch</Label>
                                    <Select
                                        id="filter-branch"
                                        value={branchId}
                                        onChange={(e) => setBranchId(e.target.value)}
                                    >
                                        <option value="">All branches</option>
                                        {branches.map((b) => (
                                            <option key={b.id} value={String(b.id)}>
                                                {b.name}
                                            </option>
                                        ))}
                                    </Select>
                                </div>
                            )}

                            <div className="flex flex-wrap items-end gap-2 sm:col-span-2 lg:col-span-4">
                                <Button type="submit" leftIcon={<Filter className="h-4 w-4" aria-hidden="true" />}>
                                    Apply filters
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
                    </div>
                </Card>

                {contributions.data.length === 0 ? (
                    <EmptyState
                        icon={<Users className="h-5 w-5" />}
                        headingAs="h2"
                        title="No contributions match these filters"
                        description="Try another search or reset the filters to see the full register."
                        action={
                            <Button variant="outline" size="sm" onClick={handleReset}>
                                Reset filters
                            </Button>
                        }
                    />
                ) : (
                    <>
                        <Card className="overflow-hidden">
                            <Table stackBelow="register" aria-label="Contributions register">
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Member</TableHead>
                                        <TableHead>Period</TableHead>
                                        <TableHead>Due Date</TableHead>
                                        <TableHead>Status</TableHead>
                                        <TableHead className="text-right">Expected</TableHead>
                                        <TableHead className="text-right">Paid</TableHead>
                                        <TableHead className="text-right">Balance</TableHead>
                                        <TableHead className="text-right">Action</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {contributions.data.map((row) => (
                                        <TableRow key={row.id}>
                                            <TableCell stackLabel="Member">
                                                <Link
                                                    href={routes.family.members.show(slug, row.user_id)}
                                                    className="font-medium text-foreground hover:text-primary"
                                                >
                                                    {row.member_name}
                                                </Link>
                                                {row.category && (
                                                    <p className="text-xs text-muted-foreground">{row.category}</p>
                                                )}
                                            </TableCell>
                                            <TableCell stackLabel="Period" className="text-sm">
                                                {row.period_label}
                                            </TableCell>
                                            <TableCell stackLabel="Due date" className="text-sm text-muted-foreground">
                                                {formatDate(row.due_date)}
                                            </TableCell>
                                            <TableCell stackLabel="Status">
                                                <Badge variant={STATUS_VARIANT[row.status] ?? 'secondary'}>
                                                    {row.status_label}
                                                </Badge>
                                            </TableCell>
                                            <TableCell stackLabel="Expected" className="text-right tabular-money">
                                                {formatCurrency(row.expected_amount, currency)}
                                            </TableCell>
                                            <TableCell stackLabel="Paid" className="text-right tabular-money">
                                                {formatCurrency(row.total_paid, currency)}
                                            </TableCell>
                                            <TableCell
                                                stackLabel="Balance"
                                                className="text-right font-medium tabular-money"
                                            >
                                                {formatCurrency(row.balance, currency)}
                                            </TableCell>
                                            <TableCell className="text-right">
                                                <Link
                                                    href={routes.family.contributions.show(slug, row.id)}
                                                    className="inline-flex min-h-8 items-center text-sm font-medium text-primary hover:underline"
                                                    aria-label={`Open ${row.period_label} contribution for ${row.member_name}`}
                                                >
                                                    Open
                                                </Link>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </Card>

                        <Pagination paginated={paginatedWithUrls} />
                    </>
                )}
            </div>

            <Dialog
                open={generateOpen}
                onClose={() => setGenerateOpen(false)}
                title="Generate Contributions"
                description="Create missing monthly dues entries for all active members with a category."
                size="sm"
            >
                <form onSubmit={handleGenerate} className="space-y-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="gen-year" required>
                                Year
                            </Label>
                            <Input
                                id="gen-year"
                                type="number"
                                min={2000}
                                max={2100}
                                value={genYear}
                                onChange={(e) => setGenYear(e.target.value)}
                                required
                            />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="gen-month" required>
                                Month
                            </Label>
                            <Select id="gen-month" value={genMonth} onChange={(e) => setGenMonth(e.target.value)}>
                                {Array.from({ length: 12 }, (_, idx) => {
                                    const monthNum = idx + 1;
                                    const label = new Intl.DateTimeFormat('en-GB', { month: 'long' }).format(
                                        new Date(Date.UTC(2026, idx, 1)),
                                    );
                                    return (
                                        <option key={monthNum} value={String(monthNum)}>
                                            {label}
                                        </option>
                                    );
                                })}
                            </Select>
                        </div>
                    </div>

                    <div className="flex justify-end gap-2 pt-2">
                        <Button variant="outline" onClick={() => setGenerateOpen(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={generating}>
                            Generate dues
                        </Button>
                    </div>
                </form>
            </Dialog>
        </AppLayout>
    );
}
