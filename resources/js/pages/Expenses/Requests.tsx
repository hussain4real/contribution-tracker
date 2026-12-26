import { Link, router, useForm } from '@inertiajs/react';
import { CheckCircle2, CheckSquare, Download, FileUp, Plus, Send, Wallet, XCircle } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    Dialog,
    DialogFooter,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Pagination,
    Select,
    Tabs,
    Textarea,
    type BadgeVariant,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';
import type { Paginated } from '@/types';

interface CategoryOption {
    id: number;
    name: string;
}

interface DecisionItem {
    by: string;
    decision: 'approved' | 'rejected' | (string & {});
    reason: string | null;
}

interface DocumentItem {
    id: number;
    filename: string;
}

interface BudgetAdvisory {
    category: string;
    budget: number;
    actual: number;
    committed: number;
    projected: number;
    remaining: number;
    over: boolean;
}

interface ExpenseRequestRow {
    id: number;
    amount: number;
    description: string;
    spent_at: string;
    requester: string;
    status: string;
    required: number;
    approved: number;
    can_decide: boolean;
    can_pay: boolean;
    can_submit_draft: boolean;
    category: string;
    budget_advisory: BudgetAdvisory | null;
    expense_id: number | null;
    is_reversed: boolean;
    decisions: DecisionItem[];
    documents: DocumentItem[];
}

interface ExpenseRequestsProps {
    requests: Paginated<ExpenseRequestRow>;
    can_submit: boolean;
    can_manage_templates: boolean;
    categories: CategoryOption[];
    idempotencyKey: string;
    idempotencyScope: string;
}

function statusBadgeVariant(status: string): BadgeVariant {
    switch (status) {
        case 'approved':
            return 'success';
        case 'paid':
            return 'info';
        case 'rejected':
            return 'destructive';
        case 'submitted':
            return 'warning';
        default:
            return 'secondary';
    }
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

export default function ExpenseRequests({
    requests,
    can_submit,
    can_manage_templates,
    categories,
    idempotencyKey,
}: ExpenseRequestsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const today = new Date().toISOString().slice(0, 10);

    const [showCreate, setShowCreate] = useState(false);
    const [deciding, setDeciding] = useState<{ req: ExpenseRequestRow; decision: 'approved' | 'rejected' } | null>(
        null,
    );
    const [uploadingFor, setUploadingFor] = useState<ExpenseRequestRow | null>(null);

    const createForm = useForm({
        expense_category_id: '',
        amount: '',
        description: '',
        spent_at: today,
        idempotency_key: idempotencyKey,
    });

    const decisionForm = useForm({
        decision: 'approved' as 'approved' | 'rejected',
        reason: '',
    });

    const uploadForm = useForm<{
        expense_request_id: number | null;
        idempotency_key: string;
        document: File | null;
    }>({
        expense_request_id: null,
        idempotency_key: '',
        document: null,
    });

    const submitCreate = (e: FormEvent) => {
        e.preventDefault();
        createForm.transform((data) => ({
            expense_category_id: data.expense_category_id ? Number(data.expense_category_id) : null,
            amount: Number.parseInt(data.amount, 10) || 0,
            description: data.description,
            spent_at: data.spent_at,
            idempotency_key: data.idempotency_key,
        }));
        createForm.post(routes.family.expenseRequests.store(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowCreate(false);
                createForm.setData({
                    expense_category_id: '',
                    amount: '',
                    description: '',
                    spent_at: today,
                    idempotency_key: generateKey(),
                });
            },
        });
    };

    const openDecision = (req: ExpenseRequestRow, decision: 'approved' | 'rejected') => {
        decisionForm.clearErrors();
        decisionForm.setData({ decision, reason: '' });
        setDeciding({ req, decision });
    };

    const submitDecision = (e: FormEvent) => {
        e.preventDefault();
        if (!deciding) return;
        decisionForm.post(routes.family.expenseRequests.decision(slug, deciding.req.id), {
            preserveScroll: true,
            onSuccess: () => setDeciding(null),
        });
    };

    const submitUpload = (e: FormEvent) => {
        e.preventDefault();
        if (!uploadingFor) return;
        uploadForm.post(routes.family.expenseDocuments.store(slug), {
            forceFormData: true,
            preserveScroll: true,
            onSuccess: () => {
                setUploadingFor(null);
                uploadForm.reset();
            },
        });
    };

    const navTabs = [
        { id: 'expenses', label: 'Expenses', href: routes.family.expenses.index(slug) },
        { id: 'requests', label: 'Requests', href: routes.family.expenseRequests.index(slug) },
        { id: 'budgets', label: 'Budgets', href: routes.family.expenseBudgets.index(slug) },
        ...(can_manage_templates
            ? [{ id: 'templates', label: 'Templates', href: routes.family.expenseTemplates.index(slug) }]
            : []),
    ];

    const rows = requests.data ?? [];

    return (
        <AppLayout title="Expense Requests">
            <PageHeader
                title="Expense requests"
                description="Review and approve disbursements independently before posting them to the family ledger."
                actions={
                    can_submit && (
                        <Button
                            onClick={() => {
                                createForm.clearErrors();
                                setShowCreate(true);
                            }}
                            leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        >
                            New request
                        </Button>
                    )
                }
            />

            <Tabs tabs={navTabs} activeId="requests" ariaLabel="Expense sections" className="mb-6" />

            {rows.length === 0 ? (
                <EmptyState
                    icon={<CheckSquare className="h-5 w-5" aria-hidden="true" />}
                    title="No expense requests"
                    description="Submit an expense request when approval workflows are enabled on your Organization plan."
                    action={can_submit && <Button onClick={() => setShowCreate(true)}>Submit expense request</Button>}
                />
            ) : (
                <div className="space-y-4">
                    {rows.map((req) => (
                        <Card key={req.id}>
                            <CardContent className="p-5">
                                <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                                    <div className="min-w-0 flex-1 space-y-2">
                                        <div className="flex flex-wrap items-center gap-2">
                                            <h3 className="text-base font-semibold text-foreground">
                                                {req.description}
                                            </h3>
                                            <Badge variant={statusBadgeVariant(req.status)} className="capitalize">
                                                {req.status}
                                            </Badge>
                                            <Badge variant="outline">{req.category}</Badge>
                                            {req.is_reversed && <Badge variant="destructive">Reversed</Badge>}
                                        </div>

                                        <p className="text-xs text-muted-foreground">
                                            Requested by{' '}
                                            <span className="font-medium text-foreground">{req.requester}</span> · For{' '}
                                            <span className="tabular-money">{formatDate(req.spent_at)}</span>
                                            {req.required > 0 && (
                                                <>
                                                    {' '}
                                                    · Approvals:{' '}
                                                    <span className="font-medium text-foreground tabular-money">
                                                        {req.approved}/{req.required}
                                                    </span>
                                                </>
                                            )}
                                        </p>

                                        {req.budget_advisory && req.budget_advisory.over && (
                                            <Alert variant="warning" className="py-2 text-xs">
                                                Advisory budget notice: {req.budget_advisory.category} projected spend
                                                is{' '}
                                                <span className="font-semibold tabular-money">
                                                    {formatCurrency(req.budget_advisory.projected, currency)}
                                                </span>{' '}
                                                against a{' '}
                                                <span className="font-semibold tabular-money">
                                                    {formatCurrency(req.budget_advisory.budget, currency)}
                                                </span>{' '}
                                                budget.
                                            </Alert>
                                        )}

                                        {req.decisions.length > 0 && (
                                            <div className="flex flex-wrap gap-2 pt-1">
                                                {req.decisions.map((d, idx) => (
                                                    <span
                                                        key={`${d.by}-${idx}`}
                                                        className="inline-flex items-center gap-1 rounded-md border border-border bg-muted/40 px-2 py-1 text-xs text-muted-foreground"
                                                    >
                                                        <span className="font-medium text-foreground">{d.by}:</span>
                                                        <span className="capitalize">{d.decision}</span>
                                                        {d.reason && <span>— “{d.reason}”</span>}
                                                    </span>
                                                ))}
                                            </div>
                                        )}

                                        <div className="flex flex-wrap items-center gap-2 pt-1">
                                            {req.documents.map((doc) => (
                                                <a
                                                    key={doc.id}
                                                    href={routes.family.expenseDocuments.download(slug, doc.id)}
                                                    className="inline-flex items-center gap-1 rounded border border-border bg-muted/40 px-2 py-0.5 text-xs text-foreground hover:bg-muted"
                                                >
                                                    <Download className="h-3 w-3" aria-hidden="true" />
                                                    <span>{doc.filename}</span>
                                                </a>
                                            ))}
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                onClick={() => {
                                                    uploadForm.clearErrors();
                                                    uploadForm.setData({
                                                        expense_request_id: req.id,
                                                        idempotency_key: generateKey(),
                                                        document: null,
                                                    });
                                                    setUploadingFor(req);
                                                }}
                                                leftIcon={<FileUp className="h-3.5 w-3.5" aria-hidden="true" />}
                                            >
                                                Attach document
                                            </Button>
                                            {req.expense_id && (
                                                <Link
                                                    href={routes.withQuery(routes.family.expenses.index(slug), {
                                                        entry: req.expense_id,
                                                    })}
                                                    className="text-xs font-medium text-primary hover:underline"
                                                >
                                                    View posted expense #{req.expense_id}
                                                </Link>
                                            )}
                                        </div>
                                    </div>

                                    <div className="flex shrink-0 flex-col items-start gap-3 lg:items-end">
                                        <p className="text-xl font-semibold text-foreground tabular-money">
                                            {formatCurrency(req.amount, currency)}
                                        </p>

                                        <div className="flex flex-wrap items-center gap-2">
                                            {req.can_submit_draft && (
                                                <Button
                                                    size="sm"
                                                    onClick={() =>
                                                        router.post(
                                                            routes.family.expenseRequests.submit(slug, req.id),
                                                            {},
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                    leftIcon={<Send className="h-3.5 w-3.5" aria-hidden="true" />}
                                                >
                                                    Submit draft
                                                </Button>
                                            )}
                                            {req.can_decide && (
                                                <>
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        onClick={() => openDecision(req, 'approved')}
                                                        leftIcon={
                                                            <CheckCircle2
                                                                className="h-3.5 w-3.5 text-success"
                                                                aria-hidden="true"
                                                            />
                                                        }
                                                    >
                                                        Approve
                                                    </Button>
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        onClick={() => openDecision(req, 'rejected')}
                                                        leftIcon={
                                                            <XCircle
                                                                className="h-3.5 w-3.5 text-destructive"
                                                                aria-hidden="true"
                                                            />
                                                        }
                                                    >
                                                        Reject
                                                    </Button>
                                                </>
                                            )}
                                            {req.can_pay && (
                                                <Button
                                                    size="sm"
                                                    onClick={() =>
                                                        router.post(
                                                            routes.family.expenseRequests.pay(slug, req.id),
                                                            {},
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                    leftIcon={<Wallet className="h-3.5 w-3.5" aria-hidden="true" />}
                                                >
                                                    Record payment
                                                </Button>
                                            )}
                                        </div>
                                    </div>
                                </div>
                            </CardContent>
                        </Card>
                    ))}
                    <Pagination paginated={requests} />
                </div>
            )}

            {/* Create Request Dialog */}
            <Dialog
                open={showCreate}
                onClose={() => setShowCreate(false)}
                title="Submit expense request"
                description="The family fund balance changes only after required approvals are met and payment is recorded."
            >
                <form onSubmit={submitCreate} className="space-y-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="req-amount" required>
                                Amount ({currency})
                            </Label>
                            <Input
                                id="req-amount"
                                type="number"
                                min={1}
                                max={999999999}
                                value={createForm.data.amount}
                                onChange={(e) => createForm.setData('amount', e.target.value)}
                                invalid={Boolean(createForm.errors.amount)}
                                required
                            />
                            <InputError message={createForm.errors.amount} />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="req-date" required>
                                Target date
                            </Label>
                            <Input
                                id="req-date"
                                type="date"
                                value={createForm.data.spent_at}
                                onChange={(e) => createForm.setData('spent_at', e.target.value)}
                                invalid={Boolean(createForm.errors.spent_at)}
                                required
                            />
                            <InputError message={createForm.errors.spent_at} />
                        </div>
                    </div>

                    <div className="space-y-1.5">
                        <Label htmlFor="req-category">Category</Label>
                        <Select
                            id="req-category"
                            value={createForm.data.expense_category_id}
                            onChange={(e) => createForm.setData('expense_category_id', e.target.value)}
                        >
                            <option value="">Uncategorized</option>
                            {categories.map((c) => (
                                <option key={c.id} value={c.id}>
                                    {c.name}
                                </option>
                            ))}
                        </Select>
                    </div>

                    <div className="space-y-1.5">
                        <Label htmlFor="req-desc" required>
                            Description
                        </Label>
                        <Textarea
                            id="req-desc"
                            value={createForm.data.description}
                            onChange={(e) => createForm.setData('description', e.target.value)}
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
                            Submit request
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Approval / Rejection Decision Dialog */}
            <Dialog
                open={deciding !== null}
                onClose={() => setDeciding(null)}
                title={deciding?.decision === 'approved' ? 'Approve expense request' : 'Reject expense request'}
                description={
                    deciding
                        ? `${deciding.req.description} — ${formatCurrency(deciding.req.amount, currency)}`
                        : undefined
                }
                size="sm"
            >
                <form onSubmit={submitDecision} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="decision-reason">Note / reason (optional)</Label>
                        <Textarea
                            id="decision-reason"
                            value={decisionForm.data.reason}
                            onChange={(e) => decisionForm.setData('reason', e.target.value)}
                            maxLength={500}
                            invalid={Boolean(decisionForm.errors.reason || decisionForm.errors.decision)}
                        />
                        <InputError message={decisionForm.errors.reason || decisionForm.errors.decision} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setDeciding(null)}>
                            Cancel
                        </Button>
                        <Button
                            type="submit"
                            variant={deciding?.decision === 'rejected' ? 'destructive' : 'primary'}
                            loading={decisionForm.processing}
                        >
                            {deciding?.decision === 'approved' ? 'Confirm approval' : 'Confirm rejection'}
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Attach Document Dialog */}
            <Dialog
                open={uploadingFor !== null}
                onClose={() => setUploadingFor(null)}
                title="Attach supporting document"
                description="PDF, JPG, or PNG file up to 10 MB."
                size="sm"
            >
                <form onSubmit={submitUpload} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="req-doc" required>
                            Document file
                        </Label>
                        <input
                            id="req-doc"
                            type="file"
                            accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
                            onChange={(e) => uploadForm.setData('document', e.target.files?.[0] ?? null)}
                            className="block w-full cursor-pointer rounded-md border border-input bg-card px-3 py-2 text-sm text-foreground file:mr-3 file:rounded file:border-0 file:bg-muted file:px-2.5 file:py-1 file:text-xs file:font-medium file:text-foreground"
                            required
                        />
                        <InputError message={uploadForm.errors.document} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setUploadingFor(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={uploadForm.processing} disabled={!uploadForm.data.document}>
                            Upload
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
