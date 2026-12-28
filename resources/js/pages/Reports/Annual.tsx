import { Link, router } from '@inertiajs/react';
import { ChevronLeft, ChevronRight, Download } from 'lucide-react';
import {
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
    TableFooter,
    TableHead,
    TableHeader,
    TableRow,
    buttonClasses,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface MonthlyRow {
    month: number;
    month_name: string;
    short_name: string;
    expected: number;
    collected: number;
    outstanding: number;
    collection_rate: number;
    contribution_count: number;
}

interface AnnualTotal {
    expected: number;
    collected: number;
    outstanding: number;
    collection_rate: number;
}

interface CategoryBreakdown {
    label: string;
    expected: number;
    collected: number;
    outstanding: number;
    count: number;
}

interface AnnualReportProps {
    year: number;
    selected_branch_id?: number | null;
    monthly_breakdown: MonthlyRow[];
    total: AnnualTotal;
    by_category: Record<string, CategoryBreakdown>;
}

export default function ReportsAnnual({
    year,
    selected_branch_id,
    monthly_breakdown,
    total,
    by_category,
}: AnnualReportProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const goYear = (nextYear: number) => {
        router.get(routes.family.reports.annual(slug), {
            year: nextYear,
            ...(selected_branch_id ? { branch_id: selected_branch_id } : {}),
        });
    };

    const categories = Object.entries(by_category ?? {});
    const maxExpected = Math.max(1, ...monthly_breakdown.map((m) => Math.max(m.expected, m.collected)));

    return (
        <AppLayout title={`Annual Report — ${year}`}>
            <PageHeader
                title={`Annual report — ${year}`}
                description="Twelve-month contribution performance, collection rates, and category totals."
                backHref={routes.withQuery(routes.family.reports.index(slug), {
                    branch_id: selected_branch_id ?? undefined,
                })}
                backLabel="Back to reports"
                actions={
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => goYear(year - 1)}
                            leftIcon={<ChevronLeft className="h-4 w-4" aria-hidden="true" />}
                        >
                            {year - 1}
                        </Button>
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => goYear(year + 1)}
                            rightIcon={<ChevronRight className="h-4 w-4" aria-hidden="true" />}
                        >
                            {year + 1}
                        </Button>
                        <a
                            href={routes.withQuery(routes.family.reports.export(slug), {
                                type: 'contribution_register',
                                format: 'csv',
                                year,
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
                <StatCard label="Annual expected" value={formatCurrency(total.expected, currency)} />
                <StatCard label="Annual collected" value={formatCurrency(total.collected, currency)} tone="success" />
                <StatCard
                    label="Annual outstanding"
                    value={formatCurrency(total.outstanding, currency)}
                    tone={total.outstanding > 0 ? 'warning' : 'success'}
                />
                <StatCard label="Collection rate" value={`${total.collection_rate.toFixed(1)}%`} />
            </div>

            <Card className="mb-6">
                <CardHeader>
                    <CardTitle>Collection trajectory</CardTitle>
                </CardHeader>
                <CardContent>
                    <div className="grid grid-cols-6 items-end gap-2 sm:grid-cols-12">
                        {monthly_breakdown.map((m) => {
                            const expH = Math.round((m.expected / maxExpected) * 100);
                            const colH = Math.round((m.collected / maxExpected) * 100);
                            return (
                                <Link
                                    key={m.month}
                                    href={routes.withQuery(routes.family.reports.monthly(slug), {
                                        year,
                                        month: m.month,
                                        branch_id: selected_branch_id ?? undefined,
                                    })}
                                    className="group flex flex-col items-center gap-1.5"
                                    title={`${m.month_name}: ${formatCurrency(m.collected, currency)} / ${formatCurrency(m.expected, currency)}`}
                                >
                                    <div className="relative flex h-28 w-full max-w-[36px] items-end justify-center gap-0.5 rounded-t bg-muted/40 p-0.5">
                                        <div
                                            className="w-1/2 rounded-t bg-muted-foreground/25 transition-all group-hover:bg-muted-foreground/40"
                                            style={{ height: `${Math.max(expH, m.expected > 0 ? 4 : 0)}%` }}
                                        />
                                        <div
                                            className="w-1/2 rounded-t bg-primary transition-all group-hover:bg-primary/85"
                                            style={{ height: `${Math.max(colH, m.collected > 0 ? 4 : 0)}%` }}
                                        />
                                    </div>
                                    <span className="text-[11px] font-medium text-muted-foreground group-hover:text-foreground">
                                        {m.short_name}
                                    </span>
                                </Link>
                            );
                        })}
                    </div>
                    <div className="mt-4 flex items-center gap-4 text-xs text-muted-foreground">
                        <span className="inline-flex items-center gap-1.5">
                            <span className="h-2.5 w-2.5 rounded-xs bg-muted-foreground/30" /> Expected
                        </span>
                        <span className="inline-flex items-center gap-1.5">
                            <span className="h-2.5 w-2.5 rounded-xs bg-primary" /> Collected
                        </span>
                    </div>
                </CardContent>
            </Card>

            <Card className="mb-6">
                <CardHeader>
                    <CardTitle>Monthly breakdown</CardTitle>
                </CardHeader>
                <CardContent className="p-0">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Month</TableHead>
                                <TableHead className="text-right">Entries</TableHead>
                                <TableHead className="text-right">Expected</TableHead>
                                <TableHead className="text-right">Collected</TableHead>
                                <TableHead className="text-right">Outstanding</TableHead>
                                <TableHead className="text-right">Rate</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {monthly_breakdown.map((m) => (
                                <TableRow key={m.month}>
                                    <TableCell className="font-medium">
                                        <Link
                                            href={routes.withQuery(routes.family.reports.monthly(slug), {
                                                year,
                                                month: m.month,
                                                branch_id: selected_branch_id ?? undefined,
                                            })}
                                            className="text-primary hover:underline"
                                        >
                                            {m.month_name}
                                        </Link>
                                    </TableCell>
                                    <TableCell className="text-right tabular-money">{m.contribution_count}</TableCell>
                                    <TableCell className="text-right tabular-money">
                                        {formatCurrency(m.expected, currency)}
                                    </TableCell>
                                    <TableCell className="text-right text-success tabular-money">
                                        {formatCurrency(m.collected, currency)}
                                    </TableCell>
                                    <TableCell className="text-right tabular-money">
                                        {formatCurrency(m.outstanding, currency)}
                                    </TableCell>
                                    <TableCell className="text-right font-medium tabular-money">
                                        {m.collection_rate.toFixed(1)}%
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                        <TableFooter>
                            <TableRow>
                                <TableCell>Total</TableCell>
                                <TableCell className="text-right tabular-money">
                                    {monthly_breakdown.reduce((s, m) => s + m.contribution_count, 0)}
                                </TableCell>
                                <TableCell className="text-right tabular-money">
                                    {formatCurrency(total.expected, currency)}
                                </TableCell>
                                <TableCell className="text-right text-success tabular-money">
                                    {formatCurrency(total.collected, currency)}
                                </TableCell>
                                <TableCell className="text-right tabular-money">
                                    {formatCurrency(total.outstanding, currency)}
                                </TableCell>
                                <TableCell className="text-right tabular-money">
                                    {total.collection_rate.toFixed(1)}%
                                </TableCell>
                            </TableRow>
                        </TableFooter>
                    </Table>
                </CardContent>
            </Card>

            {categories.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle>By category</CardTitle>
                    </CardHeader>
                    <CardContent className="p-0">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Category</TableHead>
                                    <TableHead className="text-right">Entries</TableHead>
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
        </AppLayout>
    );
}
