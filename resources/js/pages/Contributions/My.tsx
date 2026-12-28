import { Link, usePage } from '@inertiajs/react';
import { CalendarCheck2, CheckCircle2, CreditCard, Download, FileCheck2, Receipt, Wallet } from 'lucide-react';
import {
    Alert,
    Badge,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    EmptyState,
    PageHeader,
    Pagination,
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

interface MyContributionRow {
    id: number;
    year: number;
    month: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: PaymentStatusValue;
    period_label: string;
    due_date: string;
    payments: Array<{
        id: number;
        amount: number;
        paid_at: string;
        notes: string | null;
        recorder: { id: number | null; name: string | null };
    }>;
}

interface ReceiptRow {
    id: number;
    receipt_number: number;
    amount: number;
    paid_at: string;
    is_reversed: boolean;
    periods: string[];
}

interface ContributionsMyProps {
    member_id: number;
    next_contribution: {
        period_label: string;
        due_date: string;
        balance: number;
        can_pay_online: boolean;
    } | null;
    latest_payment: {
        paid_at: string;
        amount: number;
    } | null;
    receipts: {
        data: ReceiptRow[];
        current_page: number;
        last_page: number;
        per_page: number;
        total: number;
        from: number;
        to: number;
    };
    online_payments_available: boolean;
    statement_period: {
        date_from: string;
        date_to: string;
    };
    contributions: MyContributionRow[];
    personal_stats: {
        total_expected: number;
        total_paid: number;
        total_outstanding: number;
        payment_rate: number;
        contribution_count: number;
    };
    family_aggregate?: {
        total_expected: number;
        total_collected: number;
        total_outstanding: number;
        collection_rate: number;
        period_label: string;
    };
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

export default function ContributionsMy({
    next_contribution,
    latest_payment,
    receipts,
    online_payments_available,
    statement_period,
    contributions,
    personal_stats,
    family_aggregate,
}: ContributionsMyProps) {
    const { family } = useAppProps();
    const { flash } = usePage<{ flash?: { payment_result?: { kind?: string; message?: string } } }>().props;
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const paymentResult = flash?.payment_result;

    const statementUrl = routes.withQuery(routes.family.contributions.myStatement(slug), {
        type: 'member_statement',
        format: 'pdf',
        date_from: statement_period.date_from,
        date_to: statement_period.date_to,
    });

    const receiptsPaginated = {
        ...receipts,
        prev_page_url:
            receipts.current_page > 1
                ? routes.withQuery(routes.family.contributions.my(slug), {
                      receipts_page: receipts.current_page - 1,
                  })
                : null,
        next_page_url:
            receipts.current_page < receipts.last_page
                ? routes.withQuery(routes.family.contributions.my(slug), {
                      receipts_page: receipts.current_page + 1,
                  })
                : null,
    };

    return (
        <AppLayout title="My Contributions">
            <PageHeader
                title="My Contributions"
                description="Your personal dues balance, payment history, and downloadable receipts."
                actions={
                    <>
                        <a href={statementUrl} className={buttonClasses({ variant: 'outline' })}>
                            <Download className="h-4 w-4" aria-hidden="true" />
                            Annual statement
                        </a>
                        <Link href={routes.family.proofs.index(slug)} className={buttonClasses({ variant: 'outline' })}>
                            <FileCheck2 className="h-4 w-4" aria-hidden="true" />
                            Upload proof
                        </Link>
                        {online_payments_available && (
                            <Link href={routes.family.pay.index(slug)} className={buttonClasses()}>
                                <CreditCard className="h-4 w-4" aria-hidden="true" />
                                Pay online
                            </Link>
                        )}
                    </>
                }
            />

            <div className="space-y-6">
                {paymentResult?.message && (
                    <Alert variant={paymentResult.kind === 'success' ? 'success' : 'destructive'}>
                        {paymentResult.message}
                    </Alert>
                )}

                {next_contribution && (
                    <Card className="border-primary/25 bg-accent/35">
                        <div className="flex flex-col justify-between gap-4 p-5 sm:flex-row sm:items-center">
                            <div className="space-y-1">
                                <p className="text-xs font-semibold tracking-wide text-primary uppercase">
                                    Next due contribution
                                </p>
                                <h2 className="text-lg font-semibold text-foreground">
                                    {next_contribution.period_label} ·{' '}
                                    <span className="tabular-money">
                                        {formatCurrency(next_contribution.balance, currency)}
                                    </span>
                                </h2>
                                <p className="text-sm text-muted-foreground">
                                    Due {formatDate(next_contribution.due_date)}
                                </p>
                            </div>
                            {online_payments_available && next_contribution.can_pay_online && (
                                <Link href={routes.family.pay.index(slug)} className={buttonClasses()}>
                                    <CreditCard className="h-4 w-4" aria-hidden="true" />
                                    Pay now
                                </Link>
                            )}
                        </div>
                    </Card>
                )}

                <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                    <StatCard
                        label="Total Expected"
                        value={formatCurrency(personal_stats.total_expected, currency)}
                        description={`${personal_stats.contribution_count} billing ${personal_stats.contribution_count === 1 ? 'period' : 'periods'}`}
                        icon={<CalendarCheck2 className="h-4 w-4" />}
                    />
                    <StatCard
                        label="Total Paid"
                        value={formatCurrency(personal_stats.total_paid, currency)}
                        trend={`${personal_stats.payment_rate}%`}
                        icon={<CheckCircle2 className="h-4 w-4" />}
                        tone="success"
                    />
                    <StatCard
                        label="Outstanding"
                        value={formatCurrency(personal_stats.total_outstanding, currency)}
                        description={personal_stats.total_outstanding > 0 ? 'Balance due' : 'All settled'}
                        icon={<Wallet className="h-4 w-4" />}
                        tone={personal_stats.total_outstanding > 0 ? 'warning' : 'success'}
                    />
                    <StatCard
                        label="Latest Payment"
                        value={latest_payment ? formatCurrency(latest_payment.amount, currency) : '—'}
                        description={latest_payment ? formatDate(latest_payment.paid_at) : 'No payments yet'}
                        icon={<Receipt className="h-4 w-4" />}
                    />
                </div>

                {family_aggregate && (
                    <Card>
                        <CardHeader className="pb-3">
                            <CardTitle as="h2">Family Collection Snapshot</CardTitle>
                            <CardDescription>{family_aggregate.period_label}</CardDescription>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-4">
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Expected</p>
                                <p className="mt-1 text-base font-semibold tabular-money">
                                    {formatCurrency(family_aggregate.total_expected, currency)}
                                </p>
                            </div>
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Collected</p>
                                <p className="mt-1 text-base font-semibold text-emerald-700 tabular-money dark:text-emerald-300">
                                    {formatCurrency(family_aggregate.total_collected, currency)}
                                </p>
                            </div>
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Outstanding</p>
                                <p className="mt-1 text-base font-semibold tabular-money">
                                    {formatCurrency(family_aggregate.total_outstanding, currency)}
                                </p>
                            </div>
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Rate</p>
                                <p className="mt-1 text-base font-semibold tabular-money">
                                    {family_aggregate.collection_rate}%
                                </p>
                            </div>
                        </CardContent>
                    </Card>
                )}

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle as="h2">Contribution History</CardTitle>
                        <CardDescription>Every monthly dues record assigned to you.</CardDescription>
                    </CardHeader>
                    {contributions.length === 0 ? (
                        <CardContent>
                            <EmptyState
                                icon={<CalendarCheck2 className="h-5 w-5" />}
                                title="No contributions yet"
                                description="Your monthly dues will appear here once generated by your family admin."
                            />
                        </CardContent>
                    ) : (
                        <Table stackBelow="register" aria-label="Contribution history">
                            <TableHeader>
                                <TableRow>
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
                                {contributions.map((c) => {
                                    const meta = STATUS_META[c.status] ?? STATUS_META.unpaid;
                                    return (
                                        <TableRow key={c.id}>
                                            <TableCell stackLabel="Period" className="font-medium">
                                                {c.period_label}
                                            </TableCell>
                                            <TableCell stackLabel="Due date" className="text-sm text-muted-foreground">
                                                {formatDate(c.due_date)}
                                            </TableCell>
                                            <TableCell stackLabel="Status">
                                                <Badge variant={meta.variant}>{meta.label}</Badge>
                                            </TableCell>
                                            <TableCell stackLabel="Expected" className="text-right tabular-money">
                                                {formatCurrency(c.expected_amount, currency)}
                                            </TableCell>
                                            <TableCell stackLabel="Paid" className="text-right tabular-money">
                                                {formatCurrency(c.total_paid, currency)}
                                            </TableCell>
                                            <TableCell
                                                stackLabel="Balance"
                                                className="text-right font-medium tabular-money"
                                            >
                                                {formatCurrency(c.balance, currency)}
                                            </TableCell>
                                            <TableCell stackFullWidth className="text-right">
                                                <Link
                                                    href={routes.family.contributions.show(slug, c.id)}
                                                    aria-label={`Details for ${c.period_label} contribution`}
                                                    className="inline-flex min-h-8 items-center text-sm font-medium text-primary hover:underline"
                                                >
                                                    Details
                                                </Link>
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    )}
                </Card>

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle as="h2">Payment Receipts</CardTitle>
                        <CardDescription>Download official PDF receipts for your recorded payments.</CardDescription>
                    </CardHeader>
                    {receipts.data.length === 0 ? (
                        <CardContent>
                            <EmptyState
                                icon={<Receipt className="h-5 w-5" />}
                                title="No receipts yet"
                                description="Receipts are issued automatically when your payments are recorded or confirmed."
                            />
                        </CardContent>
                    ) : (
                        <>
                            <Table stackBelow="register" aria-label="Payment receipts">
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Receipt</TableHead>
                                        <TableHead>Paid Date</TableHead>
                                        <TableHead>Periods Covered</TableHead>
                                        <TableHead>Status</TableHead>
                                        <TableHead className="text-right">Amount</TableHead>
                                        <TableHead className="text-right">PDF</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {receipts.data.map((r) => (
                                        <TableRow key={r.id}>
                                            <TableCell stackLabel="Receipt" className="font-medium tabular-money">
                                                #{r.receipt_number}
                                            </TableCell>
                                            <TableCell stackLabel="Paid date" className="text-sm text-muted-foreground">
                                                {formatDate(r.paid_at)}
                                            </TableCell>
                                            <TableCell
                                                stackLabel="Periods covered"
                                                className="text-sm text-muted-foreground"
                                            >
                                                {r.periods.length > 0 ? r.periods.join(', ') : '—'}
                                            </TableCell>
                                            <TableCell stackLabel="Status">
                                                <Badge variant={r.is_reversed ? 'destructive' : 'success'}>
                                                    {r.is_reversed ? 'Reversed' : 'Valid'}
                                                </Badge>
                                            </TableCell>
                                            <TableCell
                                                stackLabel="Amount"
                                                className="text-right font-medium tabular-money"
                                            >
                                                {formatCurrency(r.amount, currency)}
                                            </TableCell>
                                            <TableCell className="text-right">
                                                <a
                                                    href={routes.family.payments.receipt(slug, r.id)}
                                                    aria-label={`Download receipt #${r.receipt_number} as PDF`}
                                                    className="inline-flex min-h-8 items-center gap-1 text-sm font-medium text-primary hover:underline"
                                                >
                                                    <Download className="h-3.5 w-3.5" aria-hidden="true" />
                                                    Download
                                                </a>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                            <div className="px-5 pb-4">
                                <Pagination paginated={receiptsPaginated} />
                            </div>
                        </>
                    )}
                </Card>
            </div>
        </AppLayout>
    );
}
