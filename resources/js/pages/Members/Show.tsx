import { Link, router } from '@inertiajs/react';
import {
    Archive,
    Bell,
    CalendarCheck2,
    CheckCircle2,
    Edit,
    Mail,
    MessageCircle,
    Receipt,
    RotateCcw,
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
    ConfirmDialog,
    EmptyState,
    Label,
    PageHeader,
    StatCard,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Textarea,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';

type PaymentStatusValue = 'paid' | 'partial' | 'unpaid' | 'overdue';

interface MemberContributionRow {
    id: number;
    year: number;
    month: number;
    period_label: string;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: PaymentStatusValue;
    status_label: string;
    due_date: string;
    payments: Array<{
        id: number;
        amount: number;
        paid_at: string;
        notes: string | null;
        recorder: { name: string | null };
    }>;
}

interface MembersShowProps {
    member: {
        id: number;
        name: string;
        email: string;
        role: string;
        role_label: string;
        category: number | null;
        category_label: string | null;
        monthly_amount: number | null;
        is_archived: boolean;
        archived_at: string | null;
        archive_reason: string | null;
        created_at: string;
        whatsapp_verified: boolean;
        web_push_subscribed: boolean;
    };
    contributions: MemberContributionRow[];
    summary: {
        total_expected: number;
        total_paid: number;
        total_outstanding: number;
        contribution_count: number;
    };
    canManageMembers: boolean;
    canViewContributions: boolean;
    canSendEmailReminder: boolean;
    canSendWhatsAppReminder: boolean;
    canSendWebPushReminder: boolean;
}

const STATUS_VARIANT: Record<PaymentStatusValue, 'success' | 'warning' | 'secondary' | 'destructive'> = {
    paid: 'success',
    partial: 'warning',
    unpaid: 'secondary',
    overdue: 'destructive',
};

export default function MembersShow({
    member,
    contributions,
    summary,
    canManageMembers,
    canViewContributions,
    canSendEmailReminder,
    canSendWhatsAppReminder,
    canSendWebPushReminder,
}: MembersShowProps) {
    const { family, auth } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [archiveOpen, setArchiveOpen] = useState(false);
    const [restoreOpen, setRestoreOpen] = useState(false);
    const [archiveReason, setArchiveReason] = useState('');
    const [submitting, setSubmitting] = useState(false);

    const canArchive =
        canManageMembers && !member.is_archived && auth.user?.id !== member.id && member.role !== 'admin';
    const canRestore = canManageMembers && member.is_archived;

    const handleArchive = () => {
        setSubmitting(true);
        router.delete(routes.family.members.destroy(slug, member.id), {
            data: { reason: archiveReason.trim() || undefined },
            onFinish: () => {
                setSubmitting(false);
                setArchiveOpen(false);
            },
        });
    };

    const handleRestore = () => {
        setSubmitting(true);
        router.post(
            routes.family.members.restore(slug, member.id),
            {},
            {
                onFinish: () => {
                    setSubmitting(false);
                    setRestoreOpen(false);
                },
            },
        );
    };

    return (
        <AppLayout title={member.name}>
            <PageHeader
                title={member.name}
                description={member.email}
                backHref={routes.family.members.index(slug)}
                backLabel="Back to members"
                badge={
                    <>
                        <Badge
                            variant={
                                member.role === 'admin'
                                    ? 'default'
                                    : member.role === 'financial_secretary'
                                      ? 'info'
                                      : 'secondary'
                            }
                        >
                            {member.role_label}
                        </Badge>
                        {member.is_archived && <Badge variant="warning">Archived</Badge>}
                    </>
                }
                actions={
                    <>
                        {auth.can?.record_payments && !member.is_archived && (
                            <Link
                                href={routes.family.payments.createForMember(slug, member.id)}
                                className={buttonClasses()}
                            >
                                <Receipt className="h-4 w-4" aria-hidden="true" />
                                Record payment
                            </Link>
                        )}
                        {canManageMembers && !member.is_archived && (
                            <Link
                                href={routes.family.members.edit(slug, member.id)}
                                className={buttonClasses({ variant: 'outline' })}
                            >
                                <Edit className="h-4 w-4" aria-hidden="true" />
                                Edit
                            </Link>
                        )}
                        {canArchive && (
                            <Button
                                variant="outline"
                                leftIcon={<Archive className="h-4 w-4" aria-hidden="true" />}
                                onClick={() => setArchiveOpen(true)}
                            >
                                Archive
                            </Button>
                        )}
                        {canRestore && (
                            <Button
                                variant="secondary"
                                leftIcon={<RotateCcw className="h-4 w-4" aria-hidden="true" />}
                                onClick={() => setRestoreOpen(true)}
                            >
                                Restore
                            </Button>
                        )}
                    </>
                }
            />

            <div className="space-y-6">
                {member.is_archived && (
                    <Alert variant="warning" title={`Archived on ${formatDate(member.archived_at)}`}>
                        {member.archive_reason ??
                            'This member is archived. Their contribution and payment history is preserved.'}
                    </Alert>
                )}

                <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                    <StatCard
                        label="Monthly Dues"
                        value={member.monthly_amount !== null ? formatCurrency(member.monthly_amount, currency) : '—'}
                        description={member.category_label ?? 'No category assigned'}
                        icon={<CalendarCheck2 className="h-4 w-4" />}
                    />
                    <StatCard
                        label="Total Expected (Recent)"
                        value={formatCurrency(summary.total_expected, currency)}
                        description={`Across ${summary.contribution_count} period(s)`}
                        icon={<Wallet className="h-4 w-4" />}
                    />
                    <StatCard
                        label="Total Paid"
                        value={formatCurrency(summary.total_paid, currency)}
                        description="Verified allocations"
                        icon={<CheckCircle2 className="h-4 w-4" />}
                        tone="success"
                    />
                    <StatCard
                        label="Outstanding"
                        value={formatCurrency(summary.total_outstanding, currency)}
                        description={summary.total_outstanding > 0 ? 'Balance due' : 'Fully paid'}
                        icon={<Receipt className="h-4 w-4" />}
                        tone={summary.total_outstanding > 0 ? 'warning' : 'success'}
                    />
                </div>

                <Card>
                    <CardHeader>
                        <CardTitle>Profile &amp; Reminder Channels</CardTitle>
                        <CardDescription>Joined {formatDate(member.created_at)}</CardDescription>
                    </CardHeader>
                    <CardContent className="flex flex-wrap gap-3">
                        <Badge variant={member.email ? 'success' : 'secondary'} icon={<Mail className="h-3.5 w-3.5" />}>
                            Email {member.email ? 'ready' : 'unavailable'}
                        </Badge>
                        <Badge
                            variant={member.whatsapp_verified ? 'success' : 'secondary'}
                            icon={<MessageCircle className="h-3.5 w-3.5" />}
                        >
                            WhatsApp {member.whatsapp_verified ? 'verified' : 'not verified'}
                        </Badge>
                        <Badge
                            variant={member.web_push_subscribed ? 'success' : 'secondary'}
                            icon={<Bell className="h-3.5 w-3.5" />}
                        >
                            {member.web_push_subscribed ? 'Push device registered' : 'No push devices registered'}
                        </Badge>
                        {(canSendEmailReminder || canSendWhatsAppReminder || canSendWebPushReminder) && (
                            <p className="w-full text-xs text-muted-foreground">
                                To send a manual reminder, open any unpaid contribution period below.
                            </p>
                        )}
                    </CardContent>
                </Card>

                {canViewContributions && (
                    <Card className="overflow-hidden">
                        <CardHeader>
                            <CardTitle>Recent Contributions</CardTitle>
                            <CardDescription>Latest 12 billing periods for this member.</CardDescription>
                        </CardHeader>
                        {contributions.length === 0 ? (
                            <CardContent>
                                <EmptyState
                                    icon={<CalendarCheck2 className="h-5 w-5" />}
                                    title="No contributions yet"
                                    description="Contributions will appear here once monthly dues are generated."
                                />
                            </CardContent>
                        ) : (
                            <Table>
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
                                    {contributions.map((c) => (
                                        <TableRow key={c.id}>
                                            <TableCell className="font-medium">{c.period_label}</TableCell>
                                            <TableCell className="text-sm text-muted-foreground">
                                                {formatDate(c.due_date)}
                                            </TableCell>
                                            <TableCell>
                                                <Badge variant={STATUS_VARIANT[c.status] ?? 'secondary'}>
                                                    {c.status_label}
                                                </Badge>
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {formatCurrency(c.expected_amount, currency)}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {formatCurrency(c.total_paid, currency)}
                                            </TableCell>
                                            <TableCell className="text-right font-medium tabular-money">
                                                {formatCurrency(c.balance, currency)}
                                            </TableCell>
                                            <TableCell className="text-right">
                                                <Link
                                                    href={routes.family.contributions.show(slug, c.id)}
                                                    className="text-xs font-medium text-primary hover:underline"
                                                >
                                                    View
                                                </Link>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </Card>
                )}
            </div>

            <ConfirmDialog
                open={archiveOpen}
                onClose={() => setArchiveOpen(false)}
                onConfirm={handleArchive}
                title={`Archive ${member.name}?`}
                description="They will no longer be included in future monthly dues, while all historical records remain intact."
                confirmLabel="Archive member"
                destructive
                loading={submitting}
            >
                <div className="space-y-1.5">
                    <Label htmlFor="archive-reason">Reason (optional)</Label>
                    <Textarea
                        id="archive-reason"
                        value={archiveReason}
                        onChange={(e) => setArchiveReason(e.target.value)}
                        placeholder="e.g. Relocated or stepped away from family dues"
                    />
                </div>
            </ConfirmDialog>

            <ConfirmDialog
                open={restoreOpen}
                onClose={() => setRestoreOpen(false)}
                onConfirm={handleRestore}
                title={`Restore ${member.name}?`}
                description="They will be returned to active membership and count toward your plan's member limit."
                confirmLabel="Restore member"
                loading={submitting}
            />
        </AppLayout>
    );
}
