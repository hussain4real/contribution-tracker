import { router, useForm } from '@inertiajs/react';
import { CheckCircle2, Download, FileCheck2, Upload, XCircle } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Select,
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

type ProofStatus = 'pending' | 'approved' | 'rejected';

interface ProofRow {
    id: number;
    target_type: string;
    target_label: string;
    submitted_by_name: string;
    amount: number;
    paid_at: string;
    method_label: string;
    reference: string | null;
    notes: string | null;
    filename: string;
    mime_type: string;
    status: ProofStatus;
    status_label: string;
    reviewed_by_name: string | null;
    reviewed_at: string | null;
    rejection_reason: string | null;
    payment_batch_id: number | null;
    receipt_number: number | null;
    created_at: string;
}

interface ProofsProps {
    proofs: ProofRow[];
    can_review: boolean;
    payment_methods: Array<{ value: string; label: string }>;
    campaign_obligations: Array<{ id: number; label: string; remaining_amount: number }>;
    idempotencyKey: string;
}

const PROOF_VARIANT: Record<ProofStatus, 'warning' | 'success' | 'destructive'> = {
    pending: 'warning',
    approved: 'success',
    rejected: 'destructive',
};

function generateIdempotencyKey(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
        return crypto.randomUUID();
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0;
        return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16);
    });
}

export default function PaymentsProofs({
    proofs,
    can_review,
    payment_methods,
    campaign_obligations,
    idempotencyKey,
}: ProofsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const today = new Date().toISOString().slice(0, 10);

    const form = useForm<{
        target_type: string;
        campaign_obligation_id: string;
        amount: string;
        paid_at: string;
        method: string;
        reference: string;
        notes: string;
        document: File | null;
        idempotency_key: string;
    }>({
        target_type: 'contribution',
        campaign_obligation_id: '',
        amount: '',
        paid_at: today,
        method: payment_methods[0]?.value ?? 'bank_transfer',
        reference: '',
        notes: '',
        document: null,
        idempotency_key: idempotencyKey,
    });

    const [approvingProof, setApprovingProof] = useState<ProofRow | null>(null);
    const [rejectingProof, setRejectingProof] = useState<ProofRow | null>(null);
    const [rejectReason, setRejectReason] = useState('');
    const [actionLoading, setActionLoading] = useState(false);
    const [fileInputKey, setFileInputKey] = useState(0);

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        form.post(routes.family.proofs.store(slug), {
            forceFormData: true,
            preserveScroll: true,
            onSuccess: (page) => {
                const serverKey = (page.props as { idempotencyKey?: unknown }).idempotencyKey;
                const nextKey =
                    typeof serverKey === 'string' && serverKey.length > 0 && serverKey !== form.data.idempotency_key
                        ? serverKey
                        : generateIdempotencyKey();
                form.setData((prev) => ({
                    ...prev,
                    amount: '',
                    reference: '',
                    notes: '',
                    document: null,
                    idempotency_key: nextKey,
                }));
                setFileInputKey((k) => k + 1);
            },
        });
    };

    const handleApprove = () => {
        if (!approvingProof) return;
        setActionLoading(true);
        router.post(
            routes.family.proofs.approve(slug, approvingProof.id),
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setActionLoading(false);
                    setApprovingProof(null);
                },
            },
        );
    };

    const handleReject = () => {
        if (!rejectingProof || rejectReason.trim().length < 3) return;
        setActionLoading(true);
        router.post(
            routes.family.proofs.reject(slug, rejectingProof.id),
            { reason: rejectReason.trim() },
            {
                preserveScroll: true,
                onFinish: () => {
                    setActionLoading(false);
                    setRejectingProof(null);
                    setRejectReason('');
                },
            },
        );
    };

    return (
        <AppLayout title="Payment Proofs">
            <PageHeader
                title="Payment Proofs"
                description={
                    can_review
                        ? 'Review uploaded bank transfer receipts and approve them to issue official payment receipts.'
                        : 'Upload proof of a bank transfer or cash payment for officer verification.'
                }
            />

            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>Submit Payment Proof</CardTitle>
                        <CardDescription>Accepted formats: PDF, JPG, or PNG up to 10 MB.</CardDescription>
                    </CardHeader>
                    <form onSubmit={handleSubmit}>
                        <CardContent className="grid gap-4 sm:grid-cols-2">
                            <div className="space-y-1.5">
                                <Label htmlFor="proof-target" required>
                                    Payment target
                                </Label>
                                <Select
                                    id="proof-target"
                                    value={form.data.target_type}
                                    onChange={(e) => form.setData('target_type', e.target.value)}
                                >
                                    <option value="contribution">Monthly contributions</option>
                                    {campaign_obligations.length > 0 && (
                                        <option value="campaign_obligation">Campaign obligation</option>
                                    )}
                                </Select>
                                <InputError message={form.errors.target_type} />
                            </div>

                            {form.data.target_type === 'campaign_obligation' && (
                                <div className="space-y-1.5">
                                    <Label htmlFor="proof-campaign" required>
                                        Campaign obligation
                                    </Label>
                                    <Select
                                        id="proof-campaign"
                                        value={form.data.campaign_obligation_id}
                                        onChange={(e) => form.setData('campaign_obligation_id', e.target.value)}
                                        required
                                    >
                                        <option value="">Select obligation...</option>
                                        {campaign_obligations.map((ob) => (
                                            <option key={ob.id} value={String(ob.id)}>
                                                {ob.label} ({formatCurrency(ob.remaining_amount, currency)} left)
                                            </option>
                                        ))}
                                    </Select>
                                    <InputError message={form.errors.campaign_obligation_id} />
                                </div>
                            )}

                            <div className="space-y-1.5">
                                <Label htmlFor="proof-amount" required>
                                    Amount ({currency})
                                </Label>
                                <Input
                                    id="proof-amount"
                                    type="number"
                                    min={1}
                                    required
                                    value={form.data.amount}
                                    onChange={(e) => form.setData('amount', e.target.value)}
                                    invalid={Boolean(form.errors.amount)}
                                />
                                <InputError message={form.errors.amount} />
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="proof-date" required>
                                    Date paid
                                </Label>
                                <Input
                                    id="proof-date"
                                    type="date"
                                    required
                                    max={today}
                                    value={form.data.paid_at}
                                    onChange={(e) => form.setData('paid_at', e.target.value)}
                                    invalid={Boolean(form.errors.paid_at)}
                                />
                                <InputError message={form.errors.paid_at} />
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="proof-method" required>
                                    Method
                                </Label>
                                <Select
                                    id="proof-method"
                                    value={form.data.method}
                                    onChange={(e) => form.setData('method', e.target.value)}
                                >
                                    {payment_methods.map((m) => (
                                        <option key={m.value} value={m.value}>
                                            {m.label}
                                        </option>
                                    ))}
                                </Select>
                                <InputError message={form.errors.method} />
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="proof-ref">Reference (optional)</Label>
                                <Input
                                    id="proof-ref"
                                    type="text"
                                    value={form.data.reference}
                                    onChange={(e) => form.setData('reference', e.target.value)}
                                    placeholder="Transfer reference"
                                    invalid={Boolean(form.errors.reference)}
                                />
                                <InputError message={form.errors.reference} />
                            </div>

                            <div className="space-y-1.5 sm:col-span-2">
                                <Label htmlFor="proof-file" required>
                                    Receipt or screenshot (PDF, JPG, PNG)
                                </Label>
                                <Input
                                    key={fileInputKey}
                                    id="proof-file"
                                    type="file"
                                    accept=".pdf,.jpg,.jpeg,.png"
                                    required
                                    onChange={(e) => form.setData('document', e.target.files?.[0] ?? null)}
                                    invalid={Boolean(form.errors.document)}
                                />
                                <InputError message={form.errors.document || form.errors.idempotency_key} />
                            </div>

                            <div className="space-y-1.5 sm:col-span-2">
                                <Label htmlFor="proof-notes">Notes (optional)</Label>
                                <Textarea
                                    id="proof-notes"
                                    value={form.data.notes}
                                    onChange={(e) => form.setData('notes', e.target.value)}
                                    placeholder="Optional note for the reviewing officer"
                                    invalid={Boolean(form.errors.notes)}
                                />
                                <InputError message={form.errors.notes} />
                            </div>
                        </CardContent>
                        <CardFooter className="justify-end">
                            <Button
                                type="submit"
                                loading={form.processing}
                                leftIcon={<Upload className="h-4 w-4" aria-hidden="true" />}
                            >
                                Submit proof
                            </Button>
                        </CardFooter>
                    </form>
                </Card>

                <Card className="overflow-hidden">
                    <CardHeader>
                        <CardTitle>Submitted Proofs</CardTitle>
                        <CardDescription>
                            {can_review
                                ? 'All recent proof submissions in this family.'
                                : 'Your submitted proof records and review statuses.'}
                        </CardDescription>
                    </CardHeader>
                    {proofs.length === 0 ? (
                        <CardContent>
                            <EmptyState
                                icon={<FileCheck2 className="h-5 w-5" />}
                                title="No payment proofs submitted"
                                description="Submitted receipts will appear here for tracking and approval."
                            />
                        </CardContent>
                    ) : (
                        <Table stackBelow="receipts">
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Proof / Submitted by</TableHead>
                                    <TableHead>Target / Method</TableHead>
                                    <TableHead>Paid Date</TableHead>
                                    <TableHead className="text-right">Amount</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Actions</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {proofs.map((proof) => (
                                    <TableRow key={proof.id}>
                                        <TableCell stackFullWidth>
                                            <p className="font-semibold">Proof #{proof.id}</p>
                                            <p className="font-medium">{proof.submitted_by_name}</p>
                                            <p className="text-xs text-muted-foreground">{proof.filename}</p>
                                        </TableCell>
                                        <TableCell stackFullWidth stackLabel="Target / Method">
                                            <p className="text-sm">{proof.target_label}</p>
                                            <p className="text-xs text-muted-foreground">
                                                {proof.method_label}
                                                {proof.reference ? ` · ${proof.reference}` : ''}
                                            </p>
                                        </TableCell>
                                        <TableCell stackLabel="Paid date" className="text-sm text-muted-foreground">
                                            {formatDate(proof.paid_at)}
                                        </TableCell>
                                        <TableCell
                                            stackLabel="Amount"
                                            className="text-right font-semibold tabular-money"
                                        >
                                            {formatCurrency(proof.amount, currency)}
                                        </TableCell>
                                        <TableCell stackFullWidth stackLabel="Status">
                                            <Badge variant={PROOF_VARIANT[proof.status] ?? 'secondary'}>
                                                {proof.status_label}
                                            </Badge>
                                            {proof.receipt_number && (
                                                <p className="mt-1 text-[11px] text-muted-foreground tabular-money">
                                                    Receipt #{proof.receipt_number}
                                                </p>
                                            )}
                                            {proof.rejection_reason && (
                                                <details className="mt-1 max-w-48 text-xs">
                                                    <summary className="cursor-pointer py-1 font-medium text-primary">
                                                        Rejection reason
                                                    </summary>
                                                    <p className="[overflow-wrap:anywhere]">{proof.rejection_reason}</p>
                                                </details>
                                            )}
                                        </TableCell>
                                        <TableCell stackFullWidth className="text-right">
                                            <div className="inline-flex flex-wrap items-center gap-2">
                                                <a
                                                    href={routes.family.proofs.download(slug, proof.id)}
                                                    aria-label={`Download proof #${proof.id}`}
                                                    className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                                                >
                                                    <Download className="h-3.5 w-3.5" aria-hidden="true" />
                                                    File
                                                </a>
                                                {can_review && proof.status === 'pending' && (
                                                    <>
                                                        <Button
                                                            variant="outline"
                                                            size="sm"
                                                            leftIcon={
                                                                <CheckCircle2
                                                                    className="h-3.5 w-3.5 text-emerald-700"
                                                                    aria-hidden="true"
                                                                />
                                                            }
                                                            onClick={() => setApprovingProof(proof)}
                                                        >
                                                            Approve
                                                        </Button>
                                                        <Button
                                                            variant="outline"
                                                            size="sm"
                                                            leftIcon={
                                                                <XCircle
                                                                    className="h-3.5 w-3.5 text-destructive"
                                                                    aria-hidden="true"
                                                                />
                                                            }
                                                            onClick={() => {
                                                                setRejectingProof(proof);
                                                                setRejectReason('');
                                                            }}
                                                        >
                                                            Reject
                                                        </Button>
                                                    </>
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
                open={Boolean(approvingProof)}
                onClose={() => setApprovingProof(null)}
                onConfirm={handleApprove}
                title="Approve payment proof?"
                description={
                    approvingProof
                        ? `Approving records ${formatCurrency(approvingProof.amount, currency)} from ${approvingProof.submitted_by_name} and issues an official receipt.`
                        : undefined
                }
                confirmLabel="Approve & issue receipt"
                loading={actionLoading}
            />

            <ConfirmDialog
                open={Boolean(rejectingProof)}
                onClose={() => setRejectingProof(null)}
                onConfirm={handleReject}
                title="Reject payment proof?"
                description="Provide a brief explanation so the member knows what to correct."
                confirmLabel="Reject proof"
                destructive
                loading={actionLoading}
            >
                <div className="space-y-1.5">
                    <Label htmlFor="reject-reason" required>
                        Rejection reason
                    </Label>
                    <Textarea
                        id="reject-reason"
                        value={rejectReason}
                        onChange={(e) => setRejectReason(e.target.value)}
                        placeholder="e.g. Receipt image is unreadable or amount does not match bank statement"
                        required
                    />
                </div>
            </ConfirmDialog>
        </AppLayout>
    );
}
