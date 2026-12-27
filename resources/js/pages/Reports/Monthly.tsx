import { router } from '@inertiajs/react';
import { ChevronLeft, ChevronRight, Download } from 'lucide-react';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardHeader,
    CardTitle,
    PageHeader,
    StatCard,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    buttonClasses,
    type BadgeVariant,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface ReviewSummary {
    total_expected: number;
    total_collected: number;
    total_outstanding: number;
    collection_rate: number;
    member_count: number;
    status_counts: Record<string, number>;
}

interface CategoryBreakdown {
    label: string;
    expected: number;
    collected: number;
    outstanding: number;
    count: number;
}

interface ReviewMemberRow {
    membership_id: number;
    user_id: number;
    member_name: string;
    category: string;
    category_label: string;
    contribution_id: number | null;
    expected_amount: number;
    paid_amount: number;
    balance: number;
    status: string;
    status_label: string;
}

interface MonthlyReportProps {
    year: number;
    month: number;
    month_name: string;
    selected_branch_id?: number | null;
    summary: ReviewSummary;
    by_category: Record<string, CategoryBreakdown>;
    members: ReviewMemberRow[];
}

function paymentBadgeVariant(status: string): BadgeVariant {
    switch (status) {
        case 'paid':
            return 'success';
        case 'partial':
            return 'warning';
        case 'overdue':
            return 'destructive';
        default:
            return 'secondary';
    }
}

export default function ReportsMonthly({
    year,
    month,
    month_name,
    selected_branch_id,
    summary,
    by_category,
    members,
}: MonthlyReportProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const goMonth = (delta: number) => {
        const d = new Date(Date.UTC(year, month - 1 + delta, 1));
        router.get(routes.family.reports.monthly(slug), {
            year: d.getUTCFullYear(),
            month: d.getUTCMonth() + 1,
            ...(selected_branch_id ? { branch_id: selected_branch_id } : {}),
        });
    };

    const categories = Object.entries(by_category ?? {});

    return (
        <AppLayout title={`Monthly Report — ${month_name} ${year}`}>
            <PageHeader
                title={`${month_name} ${year}`}
                description="Monthly contribution collection summary broken down by category and member."
                backHref={routes.withQuery(routes.family.reports.index(slug), {
                    branch_id: selected_branch_id ?? undefined,
                })}
                backLabel="Back to reports"
                actions={
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => goMonth(-1)}
                            leftIcon={<ChevronLeft className="h-4 w-4" aria-hidden="true" />}
                        >
                            Prev
                        </Button>
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => goMonth(1)}
                            rightIcon={<ChevronRight className="h-4 w-4" aria-hidden="true" />}
                        >
                            Next
                        </Button>
                        <a
                            href={routes.withQuery(routes.family.reports.export(slug), {
                                type: 'contribution_register',
                                format: 'csv',
                                year,
                                month,
                                branch_id: selected_branch_id ?? undefined,
                            })}
                            className={buttonClasses({ variant: 'primary', size: 'sm' })}
                        >
                            <Download className="h-4 w-4" aria-hidden="true" />
                            <span>Export CSV</span>
                        </a>
                    </div>
                }
            />

            <div className="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <StatCard label="Expected" value={formatCurrency(summary.total_expected, currency)} />
                <StatCard label="Collected" value={formatCurrency(summary.total_collected, currency)} tone="success" />
                <StatCard
                    label="Outstanding"
                    value={formatCurrency(summary.total_outstanding, currency)}
                    tone={summary.total_outstanding > 0 ? 'warning' : 'success'}
                />
                <StatCard
                    label="Collection rate"
                    value={`${summary.collection_rate.toFixed(1)}%`}
                    description={`${summary.member_count} active members`}
                />
            </div>

            {categories.length > 0 && (
                <Card className="mb-6">
                    <CardHeader>
                        <CardTitle>By category</CardTitle>
                    </CardHeader>
                    <CardContent className="p-0">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Category</TableHead>
                                    <TableHead className="text-right">Members</TableHead>
                                    <TableHead className="text-right">Expected</TableHead>
                                    <TableHead className="text-right">Collected</TableHead>
                                    <TableHead className="text-right">Outstanding</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {categories.map(([key, cat]) => (
                                    <TableRow key={key}>
                                        <TableCell className="font-medium text-foreground">{cat.label}</TableCell>
                                        <TableCell className="text-right tabular-money">{cat.count}</TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {formatCurrency(cat.expected, currency)}
                                        </TableCell>
                                        <TableCell className="text-right text-success tabular-money">
                                            {formatCurrency(cat.collected, currency)}
                                        </TableCell>
                                        <TableCell className="text-right font-medium tabular-money">
                                            {formatCurrency(cat.outstanding, currency)}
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
                    <CardTitle>Member breakdown</CardTitle>
                </CardHeader>
                <CardContent className="p-0">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Member</TableHead>
                                <TableHead>Category</TableHead>
                                <TableHead className="text-right">Expected</TableHead>
                                <TableHead className="text-right">Paid</TableHead>
                                <TableHead className="text-right">Balance</TableHead>
                                <TableHead>Status</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {members.map((m) => (
                                <TableRow key={m.membership_id}>
                                    <TableCell className="font-medium text-foreground">{m.member_name}</TableCell>
                                    <TableCell>
                                        <Badge variant="outline">{m.category_label}</Badge>
                                    </TableCell>
                                    <TableCell className="text-right tabular-money">
                                        {formatCurrency(m.expected_amount, currency)}
                                    </TableCell>
                                    <TableCell className="text-right text-success tabular-money">
                                        {formatCurrency(m.paid_amount, currency)}
                                    </TableCell>
                                    <TableCell className="text-right font-semibold tabular-money">
                                        {formatCurrency(m.balance, currency)}
                                    </TableCell>
                                    <TableCell>
                                        <Badge variant={paymentBadgeVariant(m.status)}>{m.status_label}</Badge>
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </AppLayout>
    );
}
