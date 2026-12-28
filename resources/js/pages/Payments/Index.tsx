import { Link, router } from '@inertiajs/react';
import { Download, Receipt, RefreshCw, RotateCcw, Search } from 'lucide-react';
import { useMemo, useState } from 'react';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    EmptyState,
    Input,
    Label,
    PageHeader,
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

interface PayingMember {
    id: number;
    name: string;
    email: string;
    category: string | null;
    category_label: string | null;
    monthly_amount: number;
}

interface ReceiptDelivery {
    id: number;
    channel: string;
    status: string;
    failure_reason: string | null;
    can_retry: boolean;
}

interface ReceiptRow {
    id: number;
    receipt_number: number;
    member_name: string;
    total_amount: number;
    paid_at: string;
    method: string;
    source: string;
    reference: string | null;
    recorded_by: string | null;
    allocations_count: number;
    is_reversed: boolean;
    reversal_reason: string | null;
    can_reverse: boolean;
    deliveries: ReceiptDelivery[];
}

interface PaymentsIndexProps {
    members: PayingMember[];
    receipts: ReceiptRow[];
}

function deliveryChannel(channel: string): string {
    if (channel === 'mail') return 'Email';
    if (channel === 'whatsapp') return 'WhatsApp';
    return channel;
}

function deliveryVariant(status: string): 'success' | 'warning' | 'destructive' | 'info' | 'secondary' {
    if (['delivered', 'read', 'accepted', 'sent'].includes(status)) return 'success';
    if (['queued', 'pending'].includes(status)) return 'info';
    if (status === 'unconfirmed') return 'warning';
    if (status === 'failed') return 'destructive';
    return 'secondary';
}

export default function PaymentsIndex({ members, receipts }: PaymentsIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [memberSearch, setMemberSearch] = useState('');
    const [reversingReceipt, setReversingReceipt] = useState<ReceiptRow | null>(null);
    const [reversalReason, setReversalReason] = useState('');
    const [reversalError, setReversalError] = useState<string | null>(null);
    const [submitting, setSubmitting] = useState(false);
    const [retryingId, setRetryingId] = useState<number | null>(null);

    const filteredMembers = useMemo(() => {
        const term = memberSearch.trim().toLowerCase();
        if (!term) return members;
        return members.filter(
            (m) =>
                m.name.toLowerCase().includes(term) ||
                m.email.toLowerCase().includes(term) ||
                (m.category_label ?? '').toLowerCase().includes(term),
        );
    }, [members, memberSearch]);

    const handleReverseConfirm = () => {
        if (!reversingReceipt) return;
        const reason = reversalReason.trim();
        if (reason.length < 5) {
            setReversalError('Please provide a reason of at least 5 characters.');
            return;
        }
        setReversalError(null);
        setSubmitting(true);
        router.post(
            routes.family.payments.reverseBatch(slug, reversingReceipt.id),
            { reason },
            {
                preserveScroll: true,
                onSuccess: () => {
                    setReversingReceipt(null);
                    setReversalReason('');
                },
                onFinish: () => setSubmitting(false),
            },
        );
    };

    const handleRetryDelivery = (deliveryId: number) => {
        setRetryingId(deliveryId);
        router.post(
            routes.family.payments.retryReceiptDelivery(slug, deliveryId),
            {},
            {
                preserveScroll: true,
                onFinish: () => setRetryingId(null),
            },
        );
    };

    return (
        <AppLayout title="Payments & Receipts">
            <PageHeader
                title="Payments & Receipts"
                description="Select a member to record a new payment, download receipts, or reverse an entry with audit tracking."
            />

            <div className="space-y-6">
                <Card>
                    <CardHeader className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
                        <div>
                            <CardTitle as="h2">Record a Payment</CardTitle>
                            <CardDescription>
                                Choose the member who paid to review allocation and issue a receipt.
                            </CardDescription>
                        </div>
                        <div className="relative w-full sm:w-64">
                            <Search
                                className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                                aria-hidden="true"
                            />
                            <Input
                                type="search"
                                value={memberSearch}
                                onChange={(e) => setMemberSearch(e.target.value)}
                                placeholder="Find member..."
                                className="pl-9"
                                aria-label="Find member to record payment"
                            />
                        </div>
                    </CardHeader>
                    <CardContent>
                        {filteredMembers.length === 0 ? (
                            <p className="text-sm text-muted-foreground">No members match your search.</p>
                        ) : (
                            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-3">
                                {filteredMembers.map((member) => (
                                    <Link
                                        key={member.id}
                                        href={routes.family.payments.createForMember(slug, member.id)}
                                        className="flex items-center justify-between gap-3 rounded-lg border border-border bg-card p-3.5 transition-colors hover:border-primary/40 hover:bg-accent/40"
                                    >
                                        <div className="min-w-0">
                                            <p className="truncate text-sm font-semibold text-foreground">
                                                {member.name}
                                            </p>
                                            <p className="truncate text-xs text-muted-foreground">
                                                {member.category_label ?? 'Member'}
                                            </p>
                                        </div>
                                        <span className="shrink-0 text-xs font-semibold text-primary tabular-money">
                                            {formatCurrency(member.monthly_amount, currency)}/mo
                                        </span>
                                    </Link>
                                ))}
                            </div>
                        )}
                    </CardContent>
                </Card>

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle as="h2">Recent Payment Receipts</CardTitle>
                        <CardDescription>
                            {receipts.length === 50
                                ? 'Showing the 50 most recent receipts.'
                                : `${receipts.length} ${receipts.length === 1 ? 'receipt' : 'receipts'}`}
                        </CardDescription>
                    </CardHeader>
                    {receipts.length === 0 ? (
                        <CardContent>
                            <EmptyState
                                icon={<Receipt className="h-5 w-5" />}
                                title="No payments recorded yet"
                                description="Select a member above to record the first payment and generate a receipt."
                            />
                        </CardContent>
                    ) : (
                        <Table stackBelow="receipts" aria-label="Recent payment receipts">
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Receipt</TableHead>
                                    <TableHead>Member</TableHead>
                                    <TableHead>Date / Method</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Delivery</TableHead>
                                    <TableHead className="text-right">Amount</TableHead>
                                    <TableHead className="text-right">Actions</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {receipts.map((receipt) => (
                                    <TableRow key={receipt.id}>
                                        <TableCell stackLabel="Receipt">
                                            <p className="font-semibold tabular-money">#{receipt.receipt_number}</p>
                                            <p className="text-xs text-muted-foreground">
                                                {receipt.allocations_count}{' '}
                                                {receipt.allocations_count === 1 ? 'period' : 'periods'}
                                            </p>
                                        </TableCell>
                                        <TableCell stackLabel="Member">
                                            <p className="font-medium text-foreground">{receipt.member_name}</p>
                                            {receipt.recorded_by && (
                                                <p className="text-xs text-muted-foreground">
                                                    By {receipt.recorded_by}
                                                </p>
                                            )}
                                        </TableCell>
                                        <TableCell stackLabel="Date and method">
                                            <p className="text-sm">{formatDate(receipt.paid_at)}</p>
                                            <p className="text-xs text-muted-foreground">
                                                {receipt.method} · {receipt.source}
                                                {receipt.reference ? ` · ${receipt.reference}` : ''}
                                            </p>
                                        </TableCell>
                                        <TableCell stackLabel="Status">
                                            <Badge variant={receipt.is_reversed ? 'destructive' : 'success'}>
                                                {receipt.is_reversed ? 'Reversed' : 'Recorded'}
                                            </Badge>
                                            {receipt.reversal_reason && (
                                                <details className="mt-1 max-w-48 text-xs text-muted-foreground">
                                                    <summary className="cursor-pointer py-1 font-medium text-primary">
                                                        Reversal reason
                                                    </summary>
                                                    <p className="[overflow-wrap:anywhere]">
                                                        {receipt.reversal_reason}
                                                    </p>
                                                </details>
                                            )}
                                        </TableCell>
                                        <TableCell stackLabel="Delivery">
                                            {receipt.deliveries.length === 0 ? (
                                                <span className="text-xs text-muted-foreground">—</span>
                                            ) : (
                                                <div className="flex flex-col gap-1.5">
                                                    {receipt.deliveries.map((d) => (
                                                        <div key={d.id} className="flex flex-wrap items-center gap-1.5">
                                                            <span className="text-xs text-muted-foreground">
                                                                {deliveryChannel(d.channel)}
                                                            </span>
                                                            <Badge
                                                                variant={deliveryVariant(d.status)}
                                                                className="max-w-full whitespace-normal! [overflow-wrap:anywhere]"
                                                            >
                                                                {d.status.charAt(0).toUpperCase() + d.status.slice(1)}
                                                            </Badge>
                                                            {d.can_retry && (
                                                                <button
                                                                    type="button"
                                                                    disabled={retryingId === d.id}
                                                                    onClick={() => handleRetryDelivery(d.id)}
                                                                    aria-label={`Retry ${deliveryChannel(d.channel)} delivery for receipt #${receipt.receipt_number}`}
                                                                    className="inline-flex min-h-8 cursor-pointer items-center gap-1 text-xs font-medium text-primary hover:underline disabled:opacity-50"
                                                                >
                                                                    <RefreshCw
                                                                        className="h-3.5 w-3.5"
                                                                        aria-hidden="true"
                                                                    />
                                                                    Retry
                                                                </button>
                                                            )}
                                                        </div>
                                                    ))}
                                                </div>
                                            )}
                                        </TableCell>
                                        <TableCell
                                            stackLabel="Amount"
                                            className="text-right font-semibold tabular-money"
                                        >
                                            {formatCurrency(receipt.total_amount, currency)}
                                        </TableCell>
                                        <TableCell stackFullWidth className="text-right">
                                            <div className="inline-flex flex-wrap items-center gap-4">
                                                <a
                                                    href={routes.family.payments.receipt(slug, receipt.id)}
                                                    aria-label={`PDF for receipt #${receipt.receipt_number}`}
                                                    className="inline-flex min-h-9 items-center gap-1 text-sm font-medium text-primary hover:underline"
                                                >
                                                    <Download className="h-3.5 w-3.5" aria-hidden="true" />
                                                    PDF
                                                </a>
                                                {receipt.can_reverse && (
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        aria-label={`Reverse receipt #${receipt.receipt_number}`}
                                                        leftIcon={<RotateCcw className="h-3 w-3" aria-hidden="true" />}
                                                        onClick={() => {
                                                            setReversingReceipt(receipt);
                                                            setReversalReason('');
                                                            setReversalError(null);
                                                        }}
                                                    >
                                                        Reverse
                                                    </Button>
                                                )}
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </Card>
            </div>

            <ConfirmDialog
                open={Boolean(reversingReceipt)}
                onClose={() => setReversingReceipt(null)}
                onConfirm={handleReverseConfirm}
                title={reversingReceipt ? `Reverse Receipt #${reversingReceipt.receipt_number}?` : 'Reverse Receipt'}
                description={
                    reversingReceipt
                        ? `This reverses ${formatCurrency(reversingReceipt.total_amount, currency)} for ${reversingReceipt.member_name}. The original entry remains in the audit trail.`
                        : undefined
                }
                confirmLabel="Reverse payment"
                destructive
                loading={submitting}
            >
                <div className="space-y-1.5">
                    <Label htmlFor="reversal-reason" required>
                        Reason for reversal
                    </Label>
                    <Textarea
                        id="reversal-reason"
                        value={reversalReason}
                        onChange={(e) => setReversalReason(e.target.value)}
                        placeholder="e.g. Duplicate entry or bounced transfer"
                        invalid={Boolean(reversalError)}
                        required
                    />
                    {reversalError && (
                        <p role="alert" className="text-xs text-destructive">
                            {reversalError}
                        </p>
                    )}
                </div>
            </ConfirmDialog>
        </AppLayout>
    );
}
