import { Link, router } from '@inertiajs/react';
import { Bell, CheckCircle2, Clock, Mail, MessageCircle, Receipt, RefreshCw, Wallet } from 'lucide-react';
import { useState } from 'react';
import {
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

type PaymentStatusValue = 'paid' | 'partial' | 'unpaid' | 'overdue';

interface ReminderDelivery {
    id: number;
    type: string;
    channel: string;
    status: string;
    created_at: string;
    failure_reason: string | null;
    can_retry: boolean;
}

interface ContributionShowProps {
    contribution: {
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
            created_at: string;
        }>;
        user: {
            id: number;
            name: string;
            email: string;
            category: string | null;
            whatsapp_verified: boolean;
            web_push_subscribed: boolean;
        } | null;
    };
    can_record_payment: boolean;
    can_send_email_reminder: boolean;
    can_send_whatsapp_reminder: boolean;
    can_send_web_push_reminder: boolean;
    reminder_deliveries: ReminderDelivery[];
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

function deliveryVariant(status: string): 'success' | 'warning' | 'destructive' | 'info' | 'secondary' {
    switch (status) {
        case 'delivered':
        case 'read':
        case 'accepted':
        case 'sent':
            return 'success';
        case 'queued':
        case 'pending':
            return 'info';
        case 'unconfirmed':
            return 'warning';
        case 'failed':
            return 'destructive';
        default:
            return 'secondary';
    }
}

export default function ContributionsShow({
    contribution,
    can_record_payment,
    can_send_email_reminder,
    can_send_whatsapp_reminder,
    can_send_web_push_reminder,
    reminder_deliveries,
}: ContributionShowProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const [sendingChannel, setSendingChannel] = useState<string | null>(null);
    const [retryingId, setRetryingId] = useState<number | null>(null);

    const statusMeta = STATUS_META[contribution.status] ?? STATUS_META.unpaid;
    const member = contribution.user;

    const sendReminder = (channel: 'email' | 'whatsapp' | 'webpush') => {
        const url =
            channel === 'email'
                ? routes.family.contributions.emailReminder(slug, contribution.id)
                : channel === 'whatsapp'
                  ? routes.family.contributions.whatsappReminder(slug, contribution.id)
                  : routes.family.contributions.webPushReminder(slug, contribution.id);

        setSendingChannel(channel);
        router.post(
            url,
            {},
            {
                preserveScroll: true,
                onFinish: () => setSendingChannel(null),
            },
        );
    };

    const retryDelivery = (deliveryId: number) => {
        setRetryingId(deliveryId);
        router.post(
            routes.family.contributions.retryReminderDelivery(slug, deliveryId),
            {},
            {
                preserveScroll: true,
                onFinish: () => setRetryingId(null),
            },
        );
    };

    const showReminderCard =
        contribution.balance > 0 &&
        (can_send_email_reminder || can_send_whatsapp_reminder || can_send_web_push_reminder);

    return (
        <AppLayout title={`${contribution.period_label} Contribution`}>
            <PageHeader
                title={contribution.period_label}
                description={
                    member
                        ? `${member.name}${member.category ? ` · ${member.category}` : ''} · Due ${formatDate(contribution.due_date)}`
                        : `Due ${formatDate(contribution.due_date)}`
                }
                backHref={
                    can_record_payment ? routes.family.contributions.index(slug) : routes.family.contributions.my(slug)
                }
                backLabel={can_record_payment ? 'Back to register' : 'Back to my contributions'}
                badge={<Badge variant={statusMeta.variant}>{statusMeta.label}</Badge>}
                actions={
                    can_record_payment && member && contribution.balance > 0 ? (
                        <Link
                            href={routes.family.payments.createForMember(slug, member.id)}
                            className={buttonClasses()}
                        >
                            <Receipt className="h-4 w-4" aria-hidden="true" />
                            Record payment
                        </Link>
                    ) : undefined
                }
            />

            <div className="space-y-6">
                <div className="grid gap-4 sm:grid-cols-3">
                    <StatCard
                        label="Expected Amount"
                        value={formatCurrency(contribution.expected_amount, currency)}
                        description={`Due ${formatDate(contribution.due_date)}`}
                        icon={<Wallet className="h-4 w-4" />}
                    />
                    <StatCard
                        label="Total Paid"
                        value={formatCurrency(contribution.total_paid, currency)}
                        description={`${contribution.payments.length} allocation(s)`}
                        icon={<CheckCircle2 className="h-4 w-4" />}
                        tone="success"
                    />
                    <StatCard
                        label="Remaining Balance"
                        value={formatCurrency(contribution.balance, currency)}
                        description={contribution.balance > 0 ? statusMeta.label : 'Settled'}
                        icon={<Clock className="h-4 w-4" />}
                        tone={
                            contribution.status === 'overdue'
                                ? 'destructive'
                                : contribution.balance > 0
                                  ? 'warning'
                                  : 'success'
                        }
                    />
                </div>

                {showReminderCard && member && (
                    <Card>
                        <CardHeader>
                            <CardTitle>Send Reminder</CardTitle>
                            <CardDescription>
                                Gently remind {member.name} about the remaining{' '}
                                <span className="font-medium text-foreground tabular-money">
                                    {formatCurrency(contribution.balance, currency)}
                                </span>{' '}
                                balance via their enabled channels.
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-2.5">
                            {can_send_email_reminder && (
                                <Button
                                    variant="outline"
                                    disabled={!member.email}
                                    loading={sendingChannel === 'email'}
                                    leftIcon={<Mail className="h-4 w-4" aria-hidden="true" />}
                                    onClick={() => sendReminder('email')}
                                >
                                    Send Email Reminder
                                </Button>
                            )}
                            {can_send_whatsapp_reminder && (
                                <Button
                                    variant="outline"
                                    disabled={!member.whatsapp_verified}
                                    loading={sendingChannel === 'whatsapp'}
                                    leftIcon={<MessageCircle className="h-4 w-4" aria-hidden="true" />}
                                    onClick={() => sendReminder('whatsapp')}
                                >
                                    {member.whatsapp_verified ? 'Send WhatsApp Reminder' : 'WhatsApp not verified'}
                                </Button>
                            )}
                            {can_send_web_push_reminder && (
                                <Button
                                    variant="outline"
                                    disabled={!member.web_push_subscribed}
                                    loading={sendingChannel === 'webpush'}
                                    leftIcon={<Bell className="h-4 w-4" aria-hidden="true" />}
                                    onClick={() => sendReminder('webpush')}
                                >
                                    {member.web_push_subscribed
                                        ? 'Send Web Push Reminder'
                                        : 'No push devices registered'}
                                </Button>
                            )}
                        </CardContent>
                    </Card>
                )}

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle>Payment Allocations</CardTitle>
                        <CardDescription>Recorded payments applied to this billing period.</CardDescription>
                    </CardHeader>
                    {contribution.payments.length === 0 ? (
                        <CardContent>
                            <EmptyState
                                icon={<Receipt className="h-5 w-5" />}
                                title="No payments recorded for this period"
                                description="When a payment is allocated to this month, it will appear here."
                            />
                        </CardContent>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Date Paid</TableHead>
                                    <TableHead>Recorded By</TableHead>
                                    <TableHead>Notes</TableHead>
                                    <TableHead className="text-right">Amount</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {contribution.payments.map((payment) => (
                                    <TableRow key={payment.id}>
                                        <TableCell className="font-medium">{formatDate(payment.paid_at)}</TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {payment.recorder.name ?? 'System'}
                                        </TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {payment.notes ?? '—'}
                                        </TableCell>
                                        <TableCell className="text-right font-semibold text-emerald-700 tabular-money dark:text-emerald-300">
                                            {formatCurrency(payment.amount, currency)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </Card>

                {can_record_payment && reminder_deliveries.length > 0 && (
                    <Card className="overflow-hidden">
                        <CardHeader>
                            <CardTitle>Reminder Delivery Log</CardTitle>
                            <CardDescription>Track queued, delivered, and failed reminder attempts.</CardDescription>
                        </CardHeader>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Sent At</TableHead>
                                    <TableHead>Channel</TableHead>
                                    <TableHead>Type</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Details</TableHead>
                                    <TableHead className="text-right">Action</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {reminder_deliveries.map((d) => (
                                    <TableRow key={d.id}>
                                        <TableCell className="text-sm">{formatDateTime(d.created_at)}</TableCell>
                                        <TableCell className="text-sm capitalize">{d.channel}</TableCell>
                                        <TableCell className="text-sm capitalize">
                                            {d.type.replaceAll('_', ' ')}
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant={deliveryVariant(d.status)}>{d.status}</Badge>
                                        </TableCell>
                                        <TableCell className="max-w-xs truncate text-xs text-muted-foreground">
                                            {d.failure_reason ?? '—'}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            {d.can_retry && (
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    loading={retryingId === d.id}
                                                    leftIcon={<RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />}
                                                    onClick={() => retryDelivery(d.id)}
                                                >
                                                    Retry
                                                </Button>
                                            )}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </Card>
                )}
            </div>
        </AppLayout>
    );
}
