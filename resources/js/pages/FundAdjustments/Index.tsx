import { useForm } from '@inertiajs/react';
import { Plus, RotateCcw, SlidersHorizontal, Sparkles } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    Dialog,
    DialogFooter,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Pagination,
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
import type { Paginated } from '@/types';

interface AdjustmentRow {
    id: number;
    amount: number;
    description: string;
    recorded_at: string;
    recorded_by: string | null;
    created_at: string;
    is_reversed: boolean;
    reversal_reason: string | null;
    can_reverse: boolean;
}

interface FundAdjustmentsIndexProps {
    adjustments: Paginated<AdjustmentRow>;
    can_create: boolean;
    aiDraft: Record<string, unknown> | null;
    idempotencyKey: string;
    idempotencyScope: string;
}

function readDraftString(draft: Record<string, unknown> | null, key: string): string {
    const val = draft?.[key];
    if (typeof val === 'string') return val;
    if (typeof val === 'number' || typeof val === 'boolean') return String(val);
    return '';
}

function generateKey(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
        return crypto.randomUUID();
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0;
        return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16);
    });
}

export default function FundAdjustmentsIndex({
    adjustments,
    can_create,
    aiDraft,
    idempotencyKey,
    idempotencyScope,
}: FundAdjustmentsIndexProps) {
    const { family, branches } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const today = new Date().toISOString().slice(0, 10);

    const [showCreate, setShowCreate] = useState(Boolean(aiDraft));
    const [reversing, setReversing] = useState<AdjustmentRow | null>(null);

    const createForm = useForm({
        amount: readDraftString(aiDraft, 'amount'),
        description: readDraftString(aiDraft, 'description'),
        recorded_at: readDraftString(aiDraft, 'recorded_at') || today,
        idempotency_key: idempotencyKey,
        branch_id: readDraftString(aiDraft, 'branch_id'),
    });

    const reverseForm = useForm({ reason: '' });

    const submitCreate = (e: FormEvent) => {
        e.preventDefault();
        createForm.transform((data) => ({
            amount: Number.parseInt(data.amount, 10) || 0,
            description: data.description,
            recorded_at: data.recorded_at,
            idempotency_key: data.idempotency_key,
            branch_id: data.branch_id ? Number(data.branch_id) : null,
        }));
        createForm.post(routes.family.fundAdjustments.store(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowCreate(false);
                createForm.setData({
                    amount: '',
                    description: '',
                    recorded_at: today,
                    idempotency_key: generateKey(),
                    branch_id: '',
                });
            },
        });
    };

    const submitReverse = (e: FormEvent) => {
        e.preventDefault();
        if (!reversing) return;
        reverseForm.post(routes.family.fundAdjustments.reverse(slug, reversing.id), {
            preserveScroll: true,
            onSuccess: () => {
                setReversing(null);
                reverseForm.reset();
            },
        });
    };

    const rows = adjustments.data ?? [];

    return (
        <AppLayout title="Fund Adjustments">
            <PageHeader
                title="Fund adjustments"
                description="Opening balances, bank interest credits, bank charges, and audited ledger corrections."
                actions={
                    can_create && (
                        <Button
                            onClick={() => {
                                createForm.clearErrors();
                                setShowCreate(true);
                            }}
                            leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        >
                            New adjustment
                        </Button>
                    )
                }
            />

            {aiDraft && (
                <Alert variant="info" title="AI Assistant draft loaded" className="mb-5">
                    <span className="inline-flex items-center gap-1.5">
                        <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
                        Review the pre-filled adjustment details before posting.
                    </span>
                </Alert>
            )}

            {rows.length === 0 ? (
                <EmptyState
                    icon={<SlidersHorizontal className="h-5 w-5" aria-hidden="true" />}
                    title="No fund adjustments recorded"
                    description="Use positive amounts for credits or opening balances, and negative amounts for bank fees or corrections."
                    action={can_create && <Button onClick={() => setShowCreate(true)}>Record first adjustment</Button>}
                />
            ) : (
                <Card>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Effective date</TableHead>
                                <TableHead>Description</TableHead>
                                <TableHead>Recorded by</TableHead>
                                <TableHead className="text-right">Amount</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.map((adj) => (
                                <TableRow key={adj.id} className={adj.is_reversed ? 'opacity-70' : undefined}>
                                    <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                        {formatDate(adj.recorded_at)}
                                    </TableCell>
                                    <TableCell className="max-w-md">
                                        <p className="font-medium text-foreground">{adj.description}</p>
                                        {adj.is_reversed && adj.reversal_reason && (
                                            <p className="mt-0.5 text-xs text-destructive">
                                                Reversed: {adj.reversal_reason}
                                            </p>
                                        )}
                                    </TableCell>
                                    <TableCell className="text-muted-foreground">{adj.recorded_by ?? '—'}</TableCell>
                                    <TableCell
                                        className={`text-right font-semibold whitespace-nowrap tabular-money ${
                                            adj.is_reversed
                                                ? 'line-through text-muted-foreground'
                                                : adj.amount >= 0
                                                  ? 'text-success'
                                                  : 'text-destructive'
                                        }`}
                                    >
                                        {formatCurrency(adj.amount, currency, { signed: true })}
                                    </TableCell>
                                    <TableCell>
                                        <Badge variant={adj.is_reversed ? 'destructive' : 'success'}>
                                            {adj.is_reversed ? 'Reversed' : 'Posted'}
                                        </Badge>
                                    </TableCell>
                                    <TableCell className="text-right">
                                        {adj.can_reverse ? (
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                onClick={() => {
                                                    reverseForm.reset();
                                                    reverseForm.clearErrors();
                                                    setReversing(adj);
                                                }}
                                                leftIcon={<RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />}
                                            >
                                                Reverse
                                            </Button>
                                        ) : (
                                            <span className="text-xs text-muted-foreground">—</span>
                                        )}
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                    <div className="border-t border-border/70 px-4 pb-4">
                        <Pagination paginated={adjustments} />
                    </div>
                </Card>
            )}

            <Dialog
                open={showCreate}
                onClose={() => setShowCreate(false)}
                title="Record fund adjustment"
                description={`Use a positive integer to increase the balance or a negative integer to decrease it. Scope: ${idempotencyScope}`}
            >
                <form onSubmit={submitCreate} className="space-y-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="adj-amount" required>
                                Signed amount ({currency})
                            </Label>
                            <Input
                                id="adj-amount"
                                type="number"
                                min={-999999999}
                                max={999999999}
                                step={1}
                                value={createForm.data.amount}
                                onChange={(e) => createForm.setData('amount', e.target.value)}
                                placeholder="e.g. 50000 or -1500"
                                invalid={Boolean(createForm.errors.amount)}
                                required
                            />
                            <InputError message={createForm.errors.amount} />
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="adj-date" required>
                                Effective date
                            </Label>
                            <Input
                                id="adj-date"
                                type="date"
                                value={createForm.data.recorded_at}
                                onChange={(e) => createForm.setData('recorded_at', e.target.value)}
                                invalid={Boolean(createForm.errors.recorded_at)}
                                required
                            />
                            <InputError message={createForm.errors.recorded_at} />
                        </div>
                    </div>

                    {family?.branches_enabled && branches && branches.length > 0 && (
                        <div className="space-y-1.5">
                            <Label htmlFor="adj-branch">Branch</Label>
                            <Select
                                id="adj-branch"
                                value={createForm.data.branch_id}
                                onChange={(e) => createForm.setData('branch_id', e.target.value)}
                            >
                                <option value="">Default branch</option>
                                {branches.map((b) => (
                                    <option key={b.id} value={b.id}>
                                        {b.name}
                                    </option>
                                ))}
                            </Select>
                        </div>
                    )}

                    <div className="space-y-1.5">
                        <Label htmlFor="adj-description" required>
                            Description
                        </Label>
                        <Textarea
                            id="adj-description"
                            value={createForm.data.description}
                            onChange={(e) => createForm.setData('description', e.target.value)}
                            placeholder="Explain the source or reason for this balance adjustment"
                            maxLength={1000}
                            invalid={Boolean(createForm.errors.description)}
                            required
                        />
                        <InputError message={createForm.errors.description || createForm.errors.idempotency_key} />
                    </div>

                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCreate(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={createForm.processing}>
                            Post adjustment
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            <Dialog
                open={reversing !== null}
                onClose={() => setReversing(null)}
                title="Reverse fund adjustment"
                description={
                    reversing
                        ? `Append an immutable reversal for "${reversing.description}" (${formatCurrency(reversing.amount, currency, { signed: true })}).`
                        : undefined
                }
                size="sm"
            >
                <form onSubmit={submitReverse} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="adj-rev-reason" required>
                            Reason
                        </Label>
                        <Textarea
                            id="adj-rev-reason"
                            value={reverseForm.data.reason}
                            onChange={(e) => reverseForm.setData('reason', e.target.value)}
                            maxLength={500}
                            invalid={Boolean(reverseForm.errors.reason)}
                            required
                        />
                        <InputError message={reverseForm.errors.reason} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setReversing(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" variant="destructive" loading={reverseForm.processing}>
                            Confirm reversal
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
