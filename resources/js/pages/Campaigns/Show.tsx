import { router, useForm } from '@inertiajs/react';
import { Ban, CheckCircle2, Edit2, HandCoins, Play, Receipt, SlidersHorizontal } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    Dialog,
    DialogFooter,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Select,
    StatCard,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Tabs,
    Textarea,
    type BadgeVariant,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';

interface CampaignDetail {
    id: number;
    name: string;
    description: string | null;
    status: string;
    status_label: string;
    schedule_type: string;
    schedule_label: string;
    assignment_scope: string;
    assignment_label: string;
    target_amount: number | null;
    amount_per_obligation: number;
    installment_count: number;
    installment_interval: string | null;
    starts_on: string;
    due_date: string;
    activated_at: string | null;
    closed_at: string | null;
    cancelled_at: string | null;
    cancellation_reason: string | null;
}

interface ObligationItem {
    id: number;
    installment_number: number;
    subject_type: string;
    subject_name: string;
    expected_amount: number;
    paid_amount: number;
    waived_amount: number;
    remaining_amount: number;
    due_date: string;
    status: string;
}

interface AllocationItem {
    id: number;
    payment_batch_id: number;
    receipt_number: string;
    subject_name: string;
    installment_number: number;
    amount: number;
    paid_at: string;
    method_label: string;
    recorded_by: string | null;
    is_reversed: boolean;
}

interface CampaignReport {
    progress: {
        expected: number;
        waived: number;
        net_expected: number;
        collected: number;
        outstanding: number;
        completion_rate: number;
        target_amount: number | null;
        obligation_count: number;
        settled_count: number;
    };
    household_progress: {
        household_id: number;
        household_name: string;
        obligations_count: number;
        expected: number;
        waived: number;
        collected: number;
        outstanding: number;
        completion_rate: number;
    }[];
    collection_velocity: {
        total_collected: number;
        active_days: number;
        average_per_day: number;
    };
}

interface CampaignShowProps {
    campaign: CampaignDetail;
    obligations: ObligationItem[];
    allocations: AllocationItem[];
    report: CampaignReport | null;
    can: {
        update: boolean;
        activate: boolean;
        record_payment: boolean;
        waive: boolean;
        close: boolean;
        cancel: boolean;
    };
    payment_methods: { value: string; label: string }[];
}

function obStatusVariant(status: string): BadgeVariant {
    switch (status) {
        case 'settled':
            return 'success';
        case 'waived':
            return 'info';
        case 'overdue':
            return 'destructive';
        case 'partial':
            return 'warning';
        default:
            return 'secondary';
    }
}

function campStatusVariant(status: string): BadgeVariant {
    switch (status) {
        case 'active':
            return 'success';
        case 'closed':
            return 'info';
        case 'cancelled':
            return 'destructive';
        default:
            return 'secondary';
    }
}

function generateIdempotencyKey(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
        return crypto.randomUUID();
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0;
        return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16);
    });
}

export default function CampaignsShow({
    campaign,
    obligations,
    allocations,
    report,
    can,
    payment_methods,
}: CampaignShowProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const today = new Date().toISOString().slice(0, 10);

    const [activeTab, setActiveTab] = useState<'obligations' | 'payments' | 'households'>('obligations');
    const [payingOb, setPayingOb] = useState<ObligationItem | null>(null);
    const [pendingPayKeys, setPendingPayKeys] = useState<Record<number, string>>({});
    const [waivingOb, setWaivingOb] = useState<ObligationItem | null>(null);
    const [showEdit, setShowEdit] = useState(false);
    const [showCancel, setShowCancel] = useState(false);
    const [showActivate, setShowActivate] = useState(false);
    const [showClose, setShowClose] = useState(false);

    const payForm = useForm({
        amount: '',
        paid_at: today,
        method: payment_methods[0]?.value ?? 'bank_transfer',
        reference: '',
        notes: '',
        idempotency_key: '',
    });

    const waiverForm = useForm({ amount: '', reason: '' });

    const editForm = useForm({
        name: campaign.name,
        description: campaign.description ?? '',
        target_amount: campaign.target_amount !== null ? String(campaign.target_amount) : '',
        amount_per_obligation: String(campaign.amount_per_obligation),
        due_date: campaign.due_date,
    });

    const cancelForm = useForm({ reason: '' });

    const openPayDialog = (ob: ObligationItem) => {
        const key = pendingPayKeys[ob.id] ?? generateIdempotencyKey();
        if (!pendingPayKeys[ob.id]) {
            setPendingPayKeys((prev) => ({ ...prev, [ob.id]: key }));
        }
        payForm.clearErrors();
        payForm.setData({
            amount: String(ob.remaining_amount),
            paid_at: today,
            method: payment_methods[0]?.value ?? 'bank_transfer',
            reference: '',
            notes: '',
            idempotency_key: key,
        });
        setPayingOb(ob);
    };

    const submitPay = (e: FormEvent) => {
        e.preventDefault();
        if (!payingOb) return;
        const paidObId = payingOb.id;
        payForm.transform((data) => ({
            amount: Number.parseInt(data.amount, 10) || 0,
            paid_at: data.paid_at,
            method: data.method,
            reference: data.reference || null,
            notes: data.notes || null,
            idempotency_key: data.idempotency_key,
        }));
        payForm.post(routes.family.campaigns.obligationPaymentStore(slug, paidObId), {
            preserveScroll: true,
            onSuccess: () => {
                setPendingPayKeys((prev) => {
                    const next = { ...prev };
                    delete next[paidObId];
                    return next;
                });
                payForm.setData({
                    amount: '',
                    paid_at: today,
                    method: payment_methods[0]?.value ?? 'bank_transfer',
                    reference: '',
                    notes: '',
                    idempotency_key: generateIdempotencyKey(),
                });
                setPayingOb(null);
            },
        });
    };

    const submitWaiver = (e: FormEvent) => {
        e.preventDefault();
        if (!waivingOb) return;
        waiverForm.transform((data) => ({
            amount: Number.parseInt(data.amount, 10) || 0,
            reason: data.reason,
        }));
        waiverForm.post(routes.family.campaigns.obligationWaiverStore(slug, waivingOb.id), {
            preserveScroll: true,
            onSuccess: () => setWaivingOb(null),
        });
    };

    const submitEdit = (e: FormEvent) => {
        e.preventDefault();
        editForm.transform((data) => ({
            name: data.name,
            description: data.description || null,
            target_amount: data.target_amount ? Number.parseInt(data.target_amount, 10) : null,
            amount_per_obligation: Number.parseInt(data.amount_per_obligation, 10) || 0,
            due_date: data.due_date,
        }));
        editForm.put(routes.family.campaigns.update(slug, campaign.id), {
            preserveScroll: true,
            onSuccess: () => setShowEdit(false),
        });
    };

    const submitCancel = (e: FormEvent) => {
        e.preventDefault();
        cancelForm.post(routes.family.campaigns.cancel(slug, campaign.id), {
            preserveScroll: true,
            onSuccess: () => setShowCancel(false),
        });
    };

    return (
        <AppLayout title={campaign.name}>
            <PageHeader
                title={campaign.name}
                description={campaign.description || `${campaign.schedule_label} · ${campaign.assignment_label}`}
                backHref={routes.family.campaigns.index(slug)}
                backLabel="Back to campaigns"
                badge={<Badge variant={campStatusVariant(campaign.status)}>{campaign.status_label}</Badge>}
                actions={
                    <div className="flex flex-wrap items-center gap-2">
                        {can.update && (
                            <Button
                                variant="outline"
                                size="sm"
                                onClick={() => setShowEdit(true)}
                                leftIcon={<Edit2 className="h-3.5 w-3.5" aria-hidden="true" />}
                            >
                                Edit
                            </Button>
                        )}
                        {can.activate && (
                            <Button
                                size="sm"
                                onClick={() => setShowActivate(true)}
                                leftIcon={<Play className="h-3.5 w-3.5" aria-hidden="true" />}
                            >
                                Activate
                            </Button>
                        )}
                        {can.close && (
                            <Button
                                variant="outline"
                                size="sm"
                                onClick={() => setShowClose(true)}
                                leftIcon={<CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />}
                            >
                                Close
                            </Button>
                        )}
                        {can.cancel && (
                            <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => {
                                    cancelForm.reset();
                                    setShowCancel(true);
                                }}
                                leftIcon={<Ban className="h-3.5 w-3.5 text-destructive" aria-hidden="true" />}
                            >
                                Cancel
                            </Button>
                        )}
                    </div>
                }
            />

            {campaign.status === 'cancelled' && campaign.cancellation_reason && (
                <Alert variant="destructive" title="Campaign cancelled" className="mb-6">
                    Reason: {campaign.cancellation_reason}. Existing payments and obligations remain preserved for
                    audit.
                </Alert>
            )}

            {report && (
                <div className="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                    <StatCard
                        label="Collected"
                        value={formatCurrency(report.progress.collected, currency)}
                        tone="success"
                        description={`${report.progress.completion_rate.toFixed(1)}% of net expected`}
                    />
                    <StatCard
                        label="Outstanding"
                        value={formatCurrency(report.progress.outstanding, currency)}
                        tone={report.progress.outstanding > 0 ? 'warning' : 'success'}
                        description={`${report.progress.settled_count}/${report.progress.obligation_count} settled`}
                    />
                    <StatCard label="Waived" value={formatCurrency(report.progress.waived, currency)} tone="info" />
                    <StatCard
                        label="Velocity / day"
                        value={formatCurrency(report.collection_velocity.average_per_day, currency)}
                        description={`${report.collection_velocity.active_days} active days`}
                    />
                </div>
            )}

            <Card className="mb-6">
                <CardContent className="grid gap-3 p-4 text-xs sm:grid-cols-4">
                    <div>
                        <span className="text-muted-foreground">Amount per obligation</span>
                        <p className="mt-0.5 font-semibold text-foreground tabular-money">
                            {formatCurrency(campaign.amount_per_obligation, currency)}
                        </p>
                    </div>
                    <div>
                        <span className="text-muted-foreground">Starts on</span>
                        <p className="mt-0.5 font-medium text-foreground tabular-money">
                            {formatDate(campaign.starts_on)}
                        </p>
                    </div>
                    <div>
                        <span className="text-muted-foreground">Due date</span>
                        <p className="mt-0.5 font-medium text-foreground tabular-money">
                            {formatDate(campaign.due_date)}
                        </p>
                    </div>
                    <div>
                        <span className="text-muted-foreground">Scope</span>
                        <p className="mt-0.5 font-medium text-foreground">{campaign.assignment_label}</p>
                    </div>
                </CardContent>
            </Card>

            <Tabs
                activeId={activeTab}
                onChange={(id) => setActiveTab(id as 'obligations' | 'payments' | 'households')}
                className="mb-6"
                tabs={[
                    { id: 'obligations', label: 'Obligations', count: obligations.length },
                    { id: 'payments', label: 'Payments', count: allocations.length },
                    ...(report && report.household_progress.length > 0
                        ? [{ id: 'households', label: 'Households', count: report.household_progress.length }]
                        : []),
                ]}
            />

            {activeTab === 'obligations' && (
                <>
                    {obligations.length === 0 ? (
                        <EmptyState
                            icon={<SlidersHorizontal className="h-5 w-5" aria-hidden="true" />}
                            title="No obligations materialized yet"
                            description="Activate this draft campaign to generate obligations for assigned members or households."
                        />
                    ) : (
                        <Card>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Subject</TableHead>
                                        <TableHead>Due</TableHead>
                                        <TableHead className="text-right">Expected</TableHead>
                                        <TableHead className="text-right">Paid</TableHead>
                                        <TableHead className="text-right">Waived</TableHead>
                                        <TableHead className="text-right">Remaining</TableHead>
                                        <TableHead>Status</TableHead>
                                        {(can.record_payment || can.waive) && (
                                            <TableHead className="text-right">Actions</TableHead>
                                        )}
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {obligations.map((ob) => (
                                        <TableRow key={ob.id}>
                                            <TableCell>
                                                <p className="font-medium text-foreground">{ob.subject_name}</p>
                                                {campaign.installment_count > 1 && (
                                                    <p className="text-xs text-muted-foreground">
                                                        Installment #{ob.installment_number}
                                                    </p>
                                                )}
                                            </TableCell>
                                            <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                                {formatDate(ob.due_date)}
                                            </TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {formatCurrency(ob.expected_amount, currency)}
                                            </TableCell>
                                            <TableCell className="text-right text-success tabular-money">
                                                {formatCurrency(ob.paid_amount, currency)}
                                            </TableCell>
                                            <TableCell className="text-right text-muted-foreground tabular-money">
                                                {formatCurrency(ob.waived_amount, currency)}
                                            </TableCell>
                                            <TableCell className="text-right font-semibold tabular-money">
                                                {formatCurrency(ob.remaining_amount, currency)}
                                            </TableCell>
                                            <TableCell>
                                                <Badge variant={obStatusVariant(ob.status)} className="capitalize">
                                                    {ob.status}
                                                </Badge>
                                            </TableCell>
                                            {(can.record_payment || can.waive) && (
                                                <TableCell className="text-right">
                                                    {ob.remaining_amount > 0 ? (
                                                        <div className="flex justify-end gap-1.5">
                                                            {can.record_payment && (
                                                                <Button
                                                                    variant="outline"
                                                                    size="sm"
                                                                    onClick={() => openPayDialog(ob)}
                                                                    leftIcon={
                                                                        <HandCoins
                                                                            className="h-3.5 w-3.5"
                                                                            aria-hidden="true"
                                                                        />
                                                                    }
                                                                >
                                                                    Pay
                                                                </Button>
                                                            )}
                                                            {can.waive && (
                                                                <Button
                                                                    variant="ghost"
                                                                    size="sm"
                                                                    onClick={() => {
                                                                        waiverForm.clearErrors();
                                                                        waiverForm.setData({
                                                                            amount: String(ob.remaining_amount),
                                                                            reason: '',
                                                                        });
                                                                        setWaivingOb(ob);
                                                                    }}
                                                                >
                                                                    Waive
                                                                </Button>
                                                            )}
                                                        </div>
                                                    ) : (
                                                        <span className="text-xs text-muted-foreground">—</span>
                                                    )}
                                                </TableCell>
                                            )}
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </Card>
                    )}
                </>
            )}

            {activeTab === 'payments' && (
                <>
                    {allocations.length === 0 ? (
                        <EmptyState
                            icon={<Receipt className="h-5 w-5" aria-hidden="true" />}
                            title="No payments recorded yet"
                            description="Payments allocated to campaign obligations will appear here with receipt numbers."
                        />
                    ) : (
                        <Card>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Date</TableHead>
                                        <TableHead>Receipt</TableHead>
                                        <TableHead>Subject</TableHead>
                                        <TableHead>Method</TableHead>
                                        <TableHead>Recorded by</TableHead>
                                        <TableHead className="text-right">Amount</TableHead>
                                        <TableHead>Status</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {allocations.map((a) => (
                                        <TableRow key={a.id} className={a.is_reversed ? 'opacity-70' : undefined}>
                                            <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                                {formatDate(a.paid_at)}
                                            </TableCell>
                                            <TableCell className="font-mono text-xs">{a.receipt_number}</TableCell>
                                            <TableCell className="font-medium text-foreground">
                                                {a.subject_name}
                                            </TableCell>
                                            <TableCell>{a.method_label}</TableCell>
                                            <TableCell className="text-muted-foreground">
                                                {a.recorded_by ?? '—'}
                                            </TableCell>
                                            <TableCell className="text-right font-semibold tabular-money">
                                                {formatCurrency(a.amount, currency)}
                                            </TableCell>
                                            <TableCell>
                                                <Badge variant={a.is_reversed ? 'destructive' : 'success'}>
                                                    {a.is_reversed ? 'Reversed' : 'Posted'}
                                                </Badge>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </Card>
                    )}
                </>
            )}

            {activeTab === 'households' && report && (
                <Card>
                    <CardHeader>
                        <CardTitle>Household progress</CardTitle>
                        <CardDescription>Aggregated obligation fulfillment per household.</CardDescription>
                    </CardHeader>
                    <CardContent className="p-0">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Household</TableHead>
                                    <TableHead className="text-right">Expected</TableHead>
                                    <TableHead className="text-right">Waived</TableHead>
                                    <TableHead className="text-right">Collected</TableHead>
                                    <TableHead className="text-right">Outstanding</TableHead>
                                    <TableHead className="text-right">Progress</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {report.household_progress.map((hh) => (
                                    <TableRow key={hh.household_id}>
                                        <TableCell className="font-medium text-foreground">
                                            {hh.household_name}
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {formatCurrency(hh.expected, currency)}
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {formatCurrency(hh.waived, currency)}
                                        </TableCell>
                                        <TableCell className="text-right text-success tabular-money">
                                            {formatCurrency(hh.collected, currency)}
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {formatCurrency(hh.outstanding, currency)}
                                        </TableCell>
                                        <TableCell className="text-right font-semibold tabular-money">
                                            {hh.completion_rate.toFixed(1)}%
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}

            {/* Record Payment Dialog */}
            <Dialog
                open={payingOb !== null}
                onClose={() => setPayingOb(null)}
                title={payingOb ? `Record payment — ${payingOb.subject_name}` : 'Record payment'}
                size="sm"
            >
                <form onSubmit={submitPay} className="space-y-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="cp-amount" required>
                                Amount ({currency})
                            </Label>
                            <Input
                                id="cp-amount"
                                type="number"
                                min={1}
                                value={payForm.data.amount}
                                onChange={(e) => payForm.setData('amount', e.target.value)}
                                required
                            />
                            <InputError message={payForm.errors.amount} />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="cp-date" required>
                                Payment date
                            </Label>
                            <Input
                                id="cp-date"
                                type="date"
                                value={payForm.data.paid_at}
                                onChange={(e) => payForm.setData('paid_at', e.target.value)}
                                required
                            />
                        </div>
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="cp-method" required>
                            Method
                        </Label>
                        <Select
                            id="cp-method"
                            value={payForm.data.method}
                            onChange={(e) => payForm.setData('method', e.target.value)}
                        >
                            {payment_methods.map((m) => (
                                <option key={m.value} value={m.value}>
                                    {m.label}
                                </option>
                            ))}
                        </Select>
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="cp-ref">Reference (optional)</Label>
                        <Input
                            id="cp-ref"
                            value={payForm.data.reference}
                            onChange={(e) => payForm.setData('reference', e.target.value)}
                        />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="cp-notes">Notes (optional)</Label>
                        <Textarea
                            id="cp-notes"
                            value={payForm.data.notes}
                            onChange={(e) => payForm.setData('notes', e.target.value)}
                        />
                        <InputError message={payForm.errors.idempotency_key} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setPayingOb(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={payForm.processing}>
                            Record payment
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Waiver Dialog */}
            <Dialog
                open={waivingOb !== null}
                onClose={() => setWaivingOb(null)}
                title={waivingOb ? `Waive obligation — ${waivingOb.subject_name}` : 'Waive obligation'}
                size="sm"
            >
                <form onSubmit={submitWaiver} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="wv-amount" required>
                            Waiver amount ({currency})
                        </Label>
                        <Input
                            id="wv-amount"
                            type="number"
                            min={1}
                            value={waiverForm.data.amount}
                            onChange={(e) => waiverForm.setData('amount', e.target.value)}
                            required
                        />
                        <InputError message={waiverForm.errors.amount} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="wv-reason" required>
                            Reason
                        </Label>
                        <Textarea
                            id="wv-reason"
                            value={waiverForm.data.reason}
                            onChange={(e) => waiverForm.setData('reason', e.target.value)}
                            required
                        />
                        <InputError message={waiverForm.errors.reason} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setWaivingOb(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={waiverForm.processing}>
                            Apply waiver
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Edit Campaign Dialog */}
            <Dialog open={showEdit} onClose={() => setShowEdit(false)} title="Edit campaign" size="sm">
                <form onSubmit={submitEdit} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="ec-name" required>
                            Name
                        </Label>
                        <Input
                            id="ec-name"
                            value={editForm.data.name}
                            onChange={(e) => editForm.setData('name', e.target.value)}
                            required
                        />
                        <InputError message={editForm.errors.name} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="ec-desc">Description</Label>
                        <Textarea
                            id="ec-desc"
                            value={editForm.data.description}
                            onChange={(e) => editForm.setData('description', e.target.value)}
                        />
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="ec-amt" required>
                                Per obligation
                            </Label>
                            <Input
                                id="ec-amt"
                                type="number"
                                min={1}
                                value={editForm.data.amount_per_obligation}
                                onChange={(e) => editForm.setData('amount_per_obligation', e.target.value)}
                                required
                            />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="ec-due" required>
                                Due date
                            </Label>
                            <Input
                                id="ec-due"
                                type="date"
                                value={editForm.data.due_date}
                                onChange={(e) => editForm.setData('due_date', e.target.value)}
                                required
                            />
                        </div>
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowEdit(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={editForm.processing}>
                            Save changes
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Cancel Campaign Dialog */}
            <Dialog open={showCancel} onClose={() => setShowCancel(false)} title="Cancel campaign" size="sm">
                <form onSubmit={submitCancel} className="space-y-4">
                    <Alert variant="warning">
                        Existing payments and obligation records will remain preserved for auditing.
                    </Alert>
                    <div className="space-y-1.5">
                        <Label htmlFor="cancel-reason" required>
                            Reason
                        </Label>
                        <Textarea
                            id="cancel-reason"
                            value={cancelForm.data.reason}
                            onChange={(e) => cancelForm.setData('reason', e.target.value)}
                            required
                        />
                        <InputError message={cancelForm.errors.reason} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCancel(false)}>
                            Back
                        </Button>
                        <Button type="submit" variant="destructive" loading={cancelForm.processing}>
                            Confirm cancellation
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            <ConfirmDialog
                open={showActivate}
                onClose={() => setShowActivate(false)}
                onConfirm={() =>
                    router.post(
                        routes.family.campaigns.activate(slug, campaign.id),
                        {},
                        { preserveScroll: true, onSuccess: () => setShowActivate(false) },
                    )
                }
                title="Activate campaign?"
                description="Activating will materialize obligations for all assigned members or households."
                confirmLabel="Activate campaign"
            />

            <ConfirmDialog
                open={showClose}
                onClose={() => setShowClose(false)}
                onConfirm={() =>
                    router.post(
                        routes.family.campaigns.close(slug, campaign.id),
                        {},
                        { preserveScroll: true, onSuccess: () => setShowClose(false) },
                    )
                }
                title="Close campaign?"
                description="Closed campaigns stop accepting new payments while preserving all reports and receipts."
                confirmLabel="Close campaign"
            />
        </AppLayout>
    );
}
