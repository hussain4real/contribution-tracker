import { Link } from '@inertiajs/react';
import { ArrowRight, Building2, ExternalLink, Receipt, TrendingDown, Users, Wallet } from 'lucide-react';
import {
    Badge,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    EmptyState,
    PageHeader,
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
import { formatDate, formatRelativeTime } from '@/lib/utils';

interface DashboardStats {
    total_families: number;
    new_families_this_month: number;
    total_users: number;
    active_users: number;
    archived_users: number;
    total_contributions: number;
    total_payments: number;
    formatted_total_payments: string;
    total_expenses: number;
    formatted_total_expenses: string;
}

interface RecentFamilyItem {
    id: number;
    name: string;
    slug: string;
    currency: string;
    members_count: number;
    is_suspended: boolean;
    is_archived: boolean;
    created_at: string;
    suspended_at: string | null;
}

interface RecentPaymentItem {
    id: number;
    amount: number;
    formatted_amount: string;
    paid_at: string;
    member_name: string | null;
    recorder_name: string | null;
    created_at: string;
}

interface DashboardProps {
    stats: DashboardStats;
    recentFamilies: RecentFamilyItem[];
    recentPayments: RecentPaymentItem[];
    familyDashboardUrl: string;
}

function familyStatusBadge(family: RecentFamilyItem) {
    if (family.is_archived) {
        return <Badge variant="secondary">Archived</Badge>;
    }
    if (family.is_suspended) {
        return <Badge variant="destructive">Suspended</Badge>;
    }
    return <Badge variant="success">Active</Badge>;
}

export default function Dashboard({ stats, recentFamilies, recentPayments, familyDashboardUrl }: DashboardProps) {
    return (
        <PlatformLayout title="Dashboard">
            <PageHeader
                title="Platform Overview"
                description="Monitor workspace adoption, user activity, and payment volume across all FamilyFund workspaces."
                actions={
                    familyDashboardUrl ? (
                        <Link href={familyDashboardUrl} className={buttonClasses({ variant: 'outline' })}>
                            <ExternalLink className="h-4 w-4" aria-hidden="true" />
                            <span>Open family dashboard</span>
                        </Link>
                    ) : undefined
                }
            />

            <section aria-label="Key platform metrics" className="space-y-4">
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                    <StatCard
                        label="Total Families"
                        value={stats.total_families.toLocaleString()}
                        trend={`+${stats.new_families_this_month.toLocaleString()} this month`}
                        icon={<Building2 className="h-4 w-4" />}
                        tone="info"
                    />
                    <StatCard
                        label="Total Users"
                        value={stats.total_users.toLocaleString()}
                        description={`${stats.active_users.toLocaleString()} active · ${stats.archived_users.toLocaleString()} archived`}
                        icon={<Users className="h-4 w-4" />}
                    />
                    <StatCard
                        label="Total Contributions"
                        value={stats.total_contributions.toLocaleString()}
                        description="Generated contribution records"
                        icon={<Receipt className="h-4 w-4" />}
                    />
                </div>

                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                    <StatCard
                        label="Total Payments (Effective)"
                        value={stats.formatted_total_payments}
                        description="Excludes reversed payment batches"
                        icon={<Wallet className="h-4 w-4" />}
                        tone="success"
                    />
                    <StatCard
                        label="Total Expenses (Effective)"
                        value={stats.formatted_total_expenses}
                        description="Excludes reversed expenses"
                        icon={<TrendingDown className="h-4 w-4" />}
                        tone="warning"
                    />
                </div>
            </section>

            <div className="mt-8 grid grid-cols-1 gap-6 xl:grid-cols-2">
                <Card className="flex flex-col">
                    <CardHeader className="flex flex-row items-start justify-between gap-4">
                        <div className="space-y-1">
                            <CardTitle>Recent Families</CardTitle>
                            <CardDescription>Latest 10 workspaces created on the platform.</CardDescription>
                        </div>
                        <Link
                            href={routes.platform.families.index()}
                            className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                        >
                            <span>View all</span>
                            <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                        </Link>
                    </CardHeader>
                    <CardContent className="p-0">
                        {recentFamilies.length === 0 ? (
                            <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                                <EmptyState
                                    icon={<Building2 className="h-5 w-5" />}
                                    title="No families yet"
                                    description="Workspaces will appear here as soon as families sign up."
                                />
                            </div>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Family</TableHead>
                                        <TableHead>Members</TableHead>
                                        <TableHead>Status</TableHead>
                                        <TableHead className="text-right">Created</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {recentFamilies.map((family) => (
                                        <TableRow key={family.id}>
                                            <TableCell>
                                                <Link
                                                    href={routes.platform.families.show(family.id)}
                                                    className="group block min-w-0"
                                                >
                                                    <span className="block truncate font-medium text-foreground group-hover:text-primary group-hover:underline">
                                                        {family.name}
                                                    </span>
                                                    <span className="block truncate text-xs text-muted-foreground">
                                                        {family.slug} · {family.currency}
                                                    </span>
                                                </Link>
                                            </TableCell>
                                            <TableCell className="tabular-money">
                                                {family.members_count.toLocaleString()}
                                            </TableCell>
                                            <TableCell>{familyStatusBadge(family)}</TableCell>
                                            <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                                                {formatDate(family.created_at)}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>

                <Card className="flex flex-col">
                    <CardHeader className="flex flex-row items-start justify-between gap-4">
                        <div className="space-y-1">
                            <CardTitle>Recent Payments</CardTitle>
                            <CardDescription>Most recent non-reversed payments recorded.</CardDescription>
                        </div>
                    </CardHeader>
                    <CardContent className="p-0">
                        {recentPayments.length === 0 ? (
                            <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                                <EmptyState
                                    icon={<Wallet className="h-5 w-5" />}
                                    title="No payments recorded"
                                    description="Effective payments across workspaces will show up here."
                                />
                            </div>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Member</TableHead>
                                        <TableHead className="text-right">Amount</TableHead>
                                        <TableHead>Recorded by</TableHead>
                                        <TableHead className="text-right">Paid</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {recentPayments.map((payment) => (
                                        <TableRow key={payment.id}>
                                            <TableCell className="font-medium text-foreground">
                                                {payment.member_name ?? '—'}
                                            </TableCell>
                                            <TableCell className="text-right font-medium text-emerald-700 tabular-money dark:text-emerald-300">
                                                {payment.formatted_amount}
                                            </TableCell>
                                            <TableCell className="text-xs text-muted-foreground">
                                                {payment.recorder_name ?? 'System'}
                                            </TableCell>
                                            <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                                                <span className="block">{formatDate(payment.paid_at)}</span>
                                                <span className="block opacity-75">
                                                    {formatRelativeTime(payment.created_at)}
                                                </span>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
            </div>
        </PlatformLayout>
    );
}
