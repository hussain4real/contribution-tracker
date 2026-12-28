import { Link } from '@inertiajs/react';
import { ExternalLink, Receipt } from 'lucide-react';
import {
    Badge,
    Card,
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
import type { Paginated } from '@/types';

interface BudgetDetailEntry {
    id: number;
    description: string;
    amount: number;
    spent_at: string;
    url: string;
}

interface BudgetDetailsProps {
    entries: Paginated<BudgetDetailEntry>;
    total: number;
    month: string;
    category: string;
    kind: 'actual' | 'committed' | (string & {});
}

export default function BudgetDetails({ entries, total, month, category, kind }: BudgetDetailsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const isCommitted = kind === 'committed';
    const rows = entries.data ?? [];

    return (
        <AppLayout title={`${category} — ${isCommitted ? 'Committed' : 'Actual'} Spend`}>
            <PageHeader
                title={category}
                description={`${isCommitted ? 'Approved/submitted expense requests' : 'Posted non-reversed expenses'} for ${month}.`}
                backHref={routes.withQuery(routes.family.expenseBudgets.index(slug), { month })}
                backLabel="Back to budgets"
                badge={<Badge variant={isCommitted ? 'info' : 'success'}>{isCommitted ? 'Committed' : 'Actual'}</Badge>}
            />

            <div className="mb-6 max-w-xs">
                <StatCard
                    label={isCommitted ? 'Total committed' : 'Total actual spend'}
                    value={formatCurrency(total, currency)}
                    tone={isCommitted ? 'info' : 'default'}
                />
            </div>

            {rows.length === 0 ? (
                <EmptyState
                    icon={<Receipt className="h-5 w-5" aria-hidden="true" />}
                    title="No entries found"
                    description={`There are no ${isCommitted ? 'committed requests' : 'posted expenses'} in ${category} for ${month}.`}
                />
            ) : (
                <Card>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Date</TableHead>
                                <TableHead>Description</TableHead>
                                <TableHead className="text-right">Amount</TableHead>
                                <TableHead className="text-right">Record</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.map((entry) => (
                                <TableRow key={entry.id}>
                                    <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                        {formatDate(entry.spent_at)}
                                    </TableCell>
                                    <TableCell className="font-medium text-foreground">{entry.description}</TableCell>
                                    <TableCell className="text-right font-semibold tabular-money">
                                        {formatCurrency(entry.amount, currency)}
                                    </TableCell>
                                    <TableCell className="text-right">
                                        <Link
                                            href={entry.url}
                                            className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                                        >
                                            <span>View</span>
                                            <ExternalLink className="h-3 w-3" aria-hidden="true" />
                                        </Link>
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                    <div className="border-t border-border/70 px-4 pb-4">
                        <Pagination paginated={entries} />
                    </div>
                </Card>
            )}
        </AppLayout>
    );
}
