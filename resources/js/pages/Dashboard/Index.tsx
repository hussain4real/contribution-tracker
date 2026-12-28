import { Link, router } from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowRight,
    CalendarCheck2,
    CheckCircle2,
    Clock,
    CreditCard,
    Flag,
    Receipt,
    TrendingUp,
    UserPlus,
    Users,
    Wallet,
} from 'lucide-react';
import { useState } from 'react';
import {
    Alert,
    Badge,
    Button,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    EmptyState,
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
import { formatCurrency, formatDate } from '@/lib/utils';

type PaymentStatusValue = 'paid' | 'partial' | 'unpaid' | 'overdue';

interface FinancialOverview {
    period: string;
    received: number;
    expenses: number;
    adjustments: number;
    opening_balance: number;
    closing_balance: number;
    outstanding: number;
}

interface MonthlyBreakdownRow {
    period: string;
    year: number;
    month: number;
    expected: number;
    collected: number;
}

interface DashboardSummary {
    total_members: number;
    total_expected: number;
    total_collected: number;
    current_month_collected: number;
    total_outstanding: number;
    monthly_breakdown: MonthlyBreakdownRow[];
    overdue_count: number;
    current_month_collection_rate: number;
}

interface MemberStatusRow {
    id: number;
    name: string;
    category: string | null;
    category_label: string | null;
    expected_amount: number;
    total_paid: number;
    current_month_status: PaymentStatusValue;
    current_month_balance: number;
    accrued_balance: number;
    contribution_id: number;
    has_overdue: boolean;
}

interface RecentPaymentRow {
    id: number;
    amount: number;
    paid_at: string;
    member_name: string;
    category: string | null;
    recorded_by: string | null;
    month: number;
    year: number;
}

interface OverdueMemberRow {
    id: number;
    name: string;
    category: string | null;
    category_label: string | null;
    month: number;
    year: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    contribution_id: number;
}

interface FamilyAggregate {
    total_expected: number;
    total_collected: number;
    total_outstanding: number;
    collection_rate: number;
}

interface PersonalStatus {
    expected_amount: number;
    total_paid: number;
    current_month_balance: number;
    current_month_status: PaymentStatusValue;
}

interface OnboardingSummary {
    completed: number;
    total: number;
    next: { title: string; url: string } | null;
    invitations: { pending: number; expired: number; accepted: number };
}

interface DashboardProps {
    can_record_payments: boolean;
    can_generate_contributions: boolean;
    has_pending_contributions: boolean;
    selected_branch_id: number | null;
    can_view_financial_activity: boolean;
    fund_balance?: number;
    financial_overview?: FinancialOverview;
    expense_requests_pending?: number;
    summary?: DashboardSummary;
    member_statuses?: MemberStatusRow[];
    recent_payments?: RecentPaymentRow[];
    overdue_members?: OverdueMemberRow[];
    family_aggregate?: FamilyAggregate;
    personal?: PersonalStatus;
    onboarding?: OnboardingSummary;
}

const STATUS_META: Record<
    PaymentStatusValue,
    { label: string; variant: 'success' | 'warning' | 'secondary' | 'destructive' }
> = {
    paid: { label: 'Paid', variant: 'success' },
    partial: { label: 'Partial', variant: 'warning' },
    unpaid: { label: 'Unpaid', variant: 'secondary' },
    overdue: { label: 'Overdue', variant: 'destructive' },
};

function monthLabel(year: number, month: number): string {
    return new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' }).format(
        new Date(Date.UTC(year, month - 1, 1)),
    );
}

export default function DashboardIndex({
    can_record_payments,
    can_generate_contributions,
    has_pending_contributions,
    selected_branch_id,
    can_view_financial_activity,
    fund_balance,
    financial_overview,
    expense_requests_pending = 0,
    summary,
    member_statuses,
    recent_payments,
    overdue_members,
    family_aggregate,
    personal,
    onboarding,
}: DashboardProps) {
    const { family, branches = [], auth } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const [generating, setGenerating] = useState(false);
    const [loadingOverdue, setLoadingOverdue] = useState(false);

    const handleBranchChange = (value: string) => {
        const url = routes.withQuery(routes.family.dashboard(slug), {
            branch_id: value || undefined,
        });
        router.visit(url, { preserveScroll: true });
    };

    const handleGenerate = () => {
        setGenerating(true);
        router.post(
            routes.family.contributions.generate(slug),
            {},
            {
                preserveScroll: true,
                onFinish: () => setGenerating(false),
            },
        );
    };

    const handleLoadOverdue = () => {
        setLoadingOverdue(true);
        router.reload({
            only: ['overdue_members'],
            onFinish: () => setLoadingOverdue(false),
        });
    };

    const showOfficerView = Boolean(summary);
    const hasUnfinishedOnboarding = onboarding && onboarding.completed < onboarding.total;

    return (
        <AppLayout title="Dashboard">
            <PageHeader
                title={family ? `${family.name}` : 'Dashboard'}
                description="Overview of family contributions, balances, and recent activity."
                badge={auth.user?.role_label ? <Badge variant="default">{auth.user.role_label}</Badge> : undefined}
                actions={
                    <>
                        {family?.branches_enabled && branches.length > 0 && (
                            <div className="w-44">
                                <Select
                                    aria-label="Filter by branch"
                                    value={selected_branch_id ? String(selected_branch_id) : ''}
                                    onChange={(e) => handleBranchChange(e.target.value)}
                                >
                                    <option value="">All branches</option>
                                    {branches.map((branch) => (
                                        <option key={branch.id} value={String(branch.id)}>
                                            {branch.name}
                                        </option>
                                    ))}
                                </Select>
                            </div>
                        )}

                        {can_generate_contributions && has_pending_contributions && (
                            <Button
                                variant="secondary"
                                loading={generating}
                                leftIcon={<CalendarCheck2 className="h-4 w-4" aria-hidden="true" />}
                                onClick={handleGenerate}
                            >
                                Generate monthly dues
                            </Button>
                        )}

                        {can_record_payments ? (
                            <Link href={routes.family.payments.index(slug)} className={buttonClasses()}>
                                <Receipt className="h-4 w-4" aria-hidden="true" />
                                <span>Record payment</span>
                            </Link>
                        ) : (
                            <Link href={routes.family.pay.index(slug)} className={buttonClasses()}>
                                <CreditCard className="h-4 w-4" aria-hidden="true" />
                                <span>Pay dues</span>
                            </Link>
                        )}
                    </>
                }
            />

            <div className="space-y-6">
                {hasUnfinishedOnboarding && (
                    <Alert
                        variant="info"
                        title={
                            <span className="flex items-center gap-2">
                                <Flag className="h-4 w-4" aria-hidden="true" />
                                Family setup: {onboarding.completed} of {onboarding.total} steps complete
                            </span>
                        }
                    >
                        <div className="mt-1 flex flex-wrap items-center justify-between gap-3">
                            <p>
                                {onboarding.next
                                    ? `Next step: ${onboarding.next.title}.`
                                    : 'Finish reviewing your workspace checklist.'}
                                {onboarding.invitations.pending > 0 && (
                                    <> {onboarding.invitations.pending} pending invitation(s).</>
                                )}
                            </p>
                            <Link
                                href={routes.family.onboarding(slug)}
                                className={buttonClasses({ variant: 'outline', size: 'sm' })}
                            >
                                Continue setup
                                <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                            </Link>
                        </div>
                    </Alert>
                )}

                {expense_requests_pending > 0 && (
                    <Alert
                        variant="warning"
                        title={`${expense_requests_pending} expense request${expense_requests_pending === 1 ? '' : 's'} waiting for review or payout`}
                    >
                        <div className="mt-1 flex flex-wrap items-center justify-between gap-3">
                            <p>Officers should review pending requests to keep the ledger up to date.</p>
                            <Link
                                href={routes.family.expenseRequests.index(slug)}
                                className={buttonClasses({ variant: 'outline', size: 'sm' })}
                            >
                                Review requests
                            </Link>
                        </div>
                    </Alert>
                )}

                {showOfficerView && summary ? (
                    <>
                        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                            {fund_balance !== undefined && (
                                <StatCard
                                    label="Fund Balance"
                                    value={formatCurrency(fund_balance, currency)}
                                    description="Effective ledger balance"
                                    icon={<Wallet className="h-4 w-4" />}
                                    tone={fund_balance >= 0 ? 'success' : 'destructive'}
                                />
                            )}
                            <StatCard
                                label="Collected This Month"
                                value={formatCurrency(summary.current_month_collected, currency)}
                                description={`of ${formatCurrency(summary.total_expected, currency)} expected`}
                                trend={`${summary.current_month_collection_rate}%`}
                                icon={<TrendingUp className="h-4 w-4" />}
                                tone="success"
                            />
                            <StatCard
                                label="Outstanding This Month"
                                value={formatCurrency(summary.total_outstanding, currency)}
                                description={`${summary.total_members} active members`}
                                icon={<Clock className="h-4 w-4" />}
                                tone={summary.total_outstanding > 0 ? 'warning' : 'default'}
                            />
                            <StatCard
                                label="Overdue Items"
                                value={<span className="tabular-money">{summary.overdue_count}</span>}
                                description={summary.overdue_count > 0 ? 'Needs follow-up' : 'All caught up'}
                                icon={<AlertTriangle className="h-4 w-4" />}
                                tone={summary.overdue_count > 0 ? 'destructive' : 'success'}
                            />
                        </div>

                        {financial_overview && (
                            <Card>
                                <CardHeader className="flex flex-wrap items-center justify-between gap-4 sm:flex-row pb-3">
                                    <div>
                                        <CardTitle as="h2">Monthly Ledger Overview</CardTitle>
                                        <CardDescription>
                                            Cashflow summary for {financial_overview.period}
                                        </CardDescription>
                                    </div>
                                    {can_view_financial_activity && (
                                        <Link
                                            href={routes.family.activity(slug)}
                                            className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                                        >
                                            View activity
                                            <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                                        </Link>
                                    )}
                                </CardHeader>
                                <CardContent>
                                    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                                        {[
                                            { label: 'Opening Balance', value: financial_overview.opening_balance },
                                            { label: 'Received', value: financial_overview.received, signed: true },
                                            { label: 'Expenses', value: -financial_overview.expenses, signed: true },
                                            {
                                                label: 'Adjustments',
                                                value: financial_overview.adjustments,
                                                signed: true,
                                            },
                                            { label: 'Closing Balance', value: financial_overview.closing_balance },
                                        ].map((item) => (
                                            <div
                                                key={item.label}
                                                className="rounded-md border border-border/70 bg-muted/30 p-3"
                                            >
                                                <dt className="text-xs font-medium text-muted-foreground">
                                                    {item.label}
                                                </dt>
                                                <dd className="mt-1 text-base font-semibold text-foreground tabular-money">
                                                    {formatCurrency(item.value, currency, { signed: item.signed })}
                                                </dd>
                                            </div>
                                        ))}
                                    </dl>
                                </CardContent>
                            </Card>
                        )}

                        <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                            <Card className="min-w-0 lg:col-span-2">
                                <CardHeader className="items-start justify-between sm:flex-row sm:items-center sm:gap-4">
                                    <div>
                                        <CardTitle as="h2">Current Month Member Status</CardTitle>
                                        <CardDescription>
                                            Track each member&apos;s expected dues and remaining balance.
                                        </CardDescription>
                                    </div>
                                    <Link
                                        href={routes.family.contributions.index(slug)}
                                        className={buttonClasses({ variant: 'outline', size: 'sm' })}
                                    >
                                        Full register
                                    </Link>
                                </CardHeader>
                                <CardContent className="p-0">
                                    {member_statuses && member_statuses.length > 0 ? (
                                        <Table stackBelow="compact" aria-label="Current month member status">
                                            <TableHeader>
                                                <TableRow>
                                                    <TableHead>Member</TableHead>
                                                    <TableHead>Status</TableHead>
                                                    <TableHead className="text-right">Expected</TableHead>
                                                    <TableHead className="text-right">Paid</TableHead>
                                                    <TableHead className="text-right">Accrued</TableHead>
                                                    <TableHead className="text-right">Action</TableHead>
                                                </TableRow>
                                            </TableHeader>
                                            <TableBody>
                                                {member_statuses.map((row) => {
                                                    const meta =
                                                        STATUS_META[row.current_month_status] ?? STATUS_META.unpaid;
                                                    return (
                                                        <TableRow key={row.id}>
                                                            <TableCell stackLabel="Member">
                                                                <Link
                                                                    href={routes.family.members.show(slug, row.id)}
                                                                    className="font-medium text-foreground hover:text-primary"
                                                                >
                                                                    {row.name}
                                                                </Link>
                                                                {row.category_label && (
                                                                    <p className="text-xs text-muted-foreground">
                                                                        {row.category_label}
                                                                    </p>
                                                                )}
                                                            </TableCell>
                                                            <TableCell stackLabel="Status">
                                                                <Badge variant={meta.variant}>{meta.label}</Badge>
                                                                {row.has_overdue &&
                                                                    row.current_month_status !== 'overdue' && (
                                                                        <span className="mt-1 block text-[11px] font-medium text-destructive">
                                                                            Prior overdue
                                                                        </span>
                                                                    )}
                                                            </TableCell>
                                                            <TableCell
                                                                stackLabel="Expected"
                                                                className="text-right tabular-money"
                                                            >
                                                                {formatCurrency(row.expected_amount, currency)}
                                                            </TableCell>
                                                            <TableCell
                                                                stackLabel="Paid"
                                                                className="text-right tabular-money"
                                                            >
                                                                {formatCurrency(row.total_paid, currency)}
                                                            </TableCell>
                                                            <TableCell
                                                                stackLabel="Accrued"
                                                                className="text-right font-medium tabular-money"
                                                            >
                                                                {formatCurrency(row.accrued_balance, currency)}
                                                            </TableCell>
                                                            <TableCell className="text-right">
                                                                <Link
                                                                    href={routes.family.contributions.show(
                                                                        slug,
                                                                        row.contribution_id,
                                                                    )}
                                                                    className="inline-flex min-h-8 items-center text-sm font-medium text-primary hover:underline"
                                                                    aria-label={`View contribution for ${row.name}`}
                                                                >
                                                                    View dues
                                                                </Link>
                                                            </TableCell>
                                                        </TableRow>
                                                    );
                                                })}
                                            </TableBody>
                                        </Table>
                                    ) : (
                                        <div className="p-6">
                                            <EmptyState
                                                icon={<Users className="h-5 w-5" />}
                                                title="No contributions for this month yet"
                                                description="Generate monthly dues once members have contribution categories assigned."
                                                action={
                                                    <Link
                                                        href={routes.family.members.index(slug)}
                                                        className={buttonClasses({ variant: 'outline', size: 'sm' })}
                                                    >
                                                        <UserPlus className="h-3.5 w-3.5" aria-hidden="true" />
                                                        Manage members
                                                    </Link>
                                                }
                                            />
                                        </div>
                                    )}
                                </CardContent>
                            </Card>

                            <div className="min-w-0 space-y-6">
                                <Card>
                                    <CardHeader className="flex flex-row items-center justify-between gap-2">
                                        <CardTitle as="h2">Recent Payments</CardTitle>
                                        <Link
                                            href={routes.family.payments.index(slug)}
                                            className="text-xs font-medium text-primary hover:underline"
                                        >
                                            See all
                                        </Link>
                                    </CardHeader>
                                    <CardContent>
                                        {recent_payments && recent_payments.length > 0 ? (
                                            <ul className="divide-y divide-border/70">
                                                {recent_payments.map((p) => (
                                                    <li
                                                        key={p.id}
                                                        className="flex items-start justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
                                                    >
                                                        <div className="min-w-0">
                                                            <p className="truncate text-sm font-medium text-foreground">
                                                                {p.member_name}
                                                            </p>
                                                            <p className="text-xs text-muted-foreground">
                                                                {monthLabel(p.year, p.month)} · {formatDate(p.paid_at)}
                                                            </p>
                                                        </div>
                                                        <span className="shrink-0 text-sm font-semibold text-emerald-700 tabular-money dark:text-emerald-300">
                                                            {formatCurrency(p.amount, currency)}
                                                        </span>
                                                    </li>
                                                ))}
                                            </ul>
                                        ) : (
                                            <p className="text-sm text-muted-foreground">No payments recorded yet.</p>
                                        )}
                                    </CardContent>
                                </Card>

                                {summary.overdue_count > 0 && (
                                    <Card>
                                        <CardHeader>
                                            <CardTitle as="h2">Overdue Follow-ups</CardTitle>
                                            <CardDescription>
                                                Load every overdue contribution item across prior months.
                                            </CardDescription>
                                        </CardHeader>
                                        <CardContent>
                                            {overdue_members === undefined ? (
                                                <Button
                                                    variant="outline"
                                                    className="w-full"
                                                    loading={loadingOverdue}
                                                    onClick={handleLoadOverdue}
                                                >
                                                    Load {summary.overdue_count} overdue item
                                                    {summary.overdue_count === 1 ? '' : 's'}
                                                </Button>
                                            ) : overdue_members.length === 0 ? (
                                                <p className="flex items-center gap-2 text-sm text-emerald-700 dark:text-emerald-300">
                                                    <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                                                    No overdue contributions.
                                                </p>
                                            ) : (
                                                <ul className="divide-y divide-border/70">
                                                    {overdue_members.slice(0, 8).map((item) => (
                                                        <li
                                                            key={item.contribution_id}
                                                            className="flex items-center justify-between gap-2 py-2.5 first:pt-0 last:pb-0"
                                                        >
                                                            <div className="min-w-0">
                                                                <Link
                                                                    href={routes.family.contributions.show(
                                                                        slug,
                                                                        item.contribution_id,
                                                                    )}
                                                                    className="block truncate text-sm font-medium text-foreground hover:text-primary"
                                                                >
                                                                    {item.name}
                                                                </Link>
                                                                <p className="text-xs text-muted-foreground">
                                                                    {monthLabel(item.year, item.month)}
                                                                </p>
                                                            </div>
                                                            <span className="shrink-0 text-sm font-semibold text-destructive tabular-money">
                                                                {formatCurrency(item.balance, currency)}
                                                            </span>
                                                        </li>
                                                    ))}
                                                </ul>
                                            )}
                                        </CardContent>
                                    </Card>
                                )}
                            </div>
                        </div>

                        {summary.monthly_breakdown.length > 0 && (
                            <Card>
                                <CardHeader>
                                    <CardTitle as="h2">Monthly Collection Breakdown</CardTitle>
                                    <CardDescription>
                                        Expected vs collected amounts grouped by billing period.
                                    </CardDescription>
                                </CardHeader>
                                <CardContent className="p-0">
                                    <Table stackBelow="compact" aria-label="Monthly collection breakdown">
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>Period</TableHead>
                                                <TableHead className="text-right">Expected</TableHead>
                                                <TableHead className="text-right">Collected</TableHead>
                                                <TableHead className="text-right">Rate</TableHead>
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {summary.monthly_breakdown.slice(0, 12).map((row) => {
                                                const rate =
                                                    row.expected > 0
                                                        ? Math.round((row.collected / row.expected) * 1000) / 10
                                                        : 0;
                                                return (
                                                    <TableRow key={row.period}>
                                                        <TableCell stackLabel="Period" className="font-medium">
                                                            {monthLabel(row.year, row.month)}
                                                        </TableCell>
                                                        <TableCell
                                                            stackLabel="Expected"
                                                            className="text-right tabular-money"
                                                        >
                                                            {formatCurrency(row.expected, currency)}
                                                        </TableCell>
                                                        <TableCell
                                                            stackLabel="Collected"
                                                            className="text-right tabular-money"
                                                        >
                                                            {formatCurrency(row.collected, currency)}
                                                        </TableCell>
                                                        <TableCell stackLabel="Rate" className="text-right">
                                                            <div className="inline-flex items-center gap-2">
                                                                <div className="hidden h-1.5 w-20 overflow-hidden rounded-full bg-muted sm:block">
                                                                    <div
                                                                        className="h-full rounded-full bg-primary"
                                                                        style={{ width: `${Math.min(100, rate)}%` }}
                                                                    />
                                                                </div>
                                                                <span className="text-xs font-medium tabular-money">
                                                                    {rate}%
                                                                </span>
                                                            </div>
                                                        </TableCell>
                                                    </TableRow>
                                                );
                                            })}
                                        </TableBody>
                                    </Table>
                                </CardContent>
                            </Card>
                        )}
                    </>
                ) : (
                    <>
                        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                            {personal && (
                                <>
                                    <StatCard
                                        label="My Expected Dues"
                                        value={formatCurrency(personal.expected_amount, currency)}
                                        description="Current month"
                                        icon={<CalendarCheck2 className="h-4 w-4" />}
                                    />
                                    <StatCard
                                        label="Paid This Month"
                                        value={formatCurrency(personal.total_paid, currency)}
                                        description={STATUS_META[personal.current_month_status]?.label ?? 'Unpaid'}
                                        icon={<CheckCircle2 className="h-4 w-4" />}
                                        tone={
                                            personal.total_paid >= personal.expected_amount &&
                                            personal.expected_amount > 0
                                                ? 'success'
                                                : 'default'
                                        }
                                    />
                                    <StatCard
                                        label="Remaining Balance"
                                        value={formatCurrency(personal.current_month_balance, currency)}
                                        description={personal.current_month_balance > 0 ? 'Due this cycle' : 'Settled'}
                                        icon={<Clock className="h-4 w-4" />}
                                        tone={
                                            personal.current_month_status === 'overdue'
                                                ? 'destructive'
                                                : personal.current_month_balance > 0
                                                  ? 'warning'
                                                  : 'success'
                                        }
                                    />
                                </>
                            )}
                            {fund_balance !== undefined && (
                                <StatCard
                                    label="Family Fund Balance"
                                    value={formatCurrency(fund_balance, currency)}
                                    description="Current balance"
                                    icon={<Wallet className="h-4 w-4" />}
                                    tone="info"
                                />
                            )}
                        </div>

                        {family_aggregate && (
                            <Card>
                                <CardHeader>
                                    <CardTitle as="h2">Family Collection Snapshot</CardTitle>
                                    <CardDescription>Aggregate totals for the current month.</CardDescription>
                                </CardHeader>
                                <CardContent className="grid gap-4 sm:grid-cols-4">
                                    <div>
                                        <p className="text-xs font-medium text-muted-foreground">Expected</p>
                                        <p className="mt-1 text-lg font-semibold tabular-money">
                                            {formatCurrency(family_aggregate.total_expected, currency)}
                                        </p>
                                    </div>
                                    <div>
                                        <p className="text-xs font-medium text-muted-foreground">Collected</p>
                                        <p className="mt-1 text-lg font-semibold text-emerald-700 tabular-money dark:text-emerald-300">
                                            {formatCurrency(family_aggregate.total_collected, currency)}
                                        </p>
                                    </div>
                                    <div>
                                        <p className="text-xs font-medium text-muted-foreground">Outstanding</p>
                                        <p className="mt-1 text-lg font-semibold tabular-money">
                                            {formatCurrency(family_aggregate.total_outstanding, currency)}
                                        </p>
                                    </div>
                                    <div>
                                        <p className="text-xs font-medium text-muted-foreground">Collection Rate</p>
                                        <p className="mt-1 text-lg font-semibold tabular-money">
                                            {family_aggregate.collection_rate}%
                                        </p>
                                    </div>
                                </CardContent>
                            </Card>
                        )}

                        <Card>
                            <CardHeader>
                                <CardTitle as="h2">Quick Actions</CardTitle>
                            </CardHeader>
                            <CardContent className="flex flex-wrap gap-3">
                                <Link href={routes.family.contributions.my(slug)} className={buttonClasses()}>
                                    <Wallet className="h-4 w-4" aria-hidden="true" />
                                    My contributions &amp; receipts
                                </Link>
                                <Link
                                    href={routes.family.pay.index(slug)}
                                    className={buttonClasses({ variant: 'outline' })}
                                >
                                    <CreditCard className="h-4 w-4" aria-hidden="true" />
                                    Pay online
                                </Link>
                                <Link
                                    href={routes.family.proofs.index(slug)}
                                    className={buttonClasses({ variant: 'outline' })}
                                >
                                    <Receipt className="h-4 w-4" aria-hidden="true" />
                                    Submit payment proof
                                </Link>
                            </CardContent>
                        </Card>
                    </>
                )}
            </div>
        </AppLayout>
    );
}
