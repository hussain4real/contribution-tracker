import { Link, router, useForm } from '@inertiajs/react';
import { ArrowLeftRight, Download, FileUp, Plus, Repeat, RotateCcw, Scale, CheckSquare } from 'lucide-react';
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
    Label,
    PageHeader,
    Pagination,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Tabs,
    Textarea,
    buttonClasses,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';
import type { Paginated } from '@/types';

interface ExpenseDocumentItem {
    id: number;
    filename: string;
}

interface ExpenseRow {
    id: number;
    documents: ExpenseDocumentItem[];
    can_upload: boolean;
    amount: number;
    description: string;
    category: string;
    spent_at: string;
    recorded_by: string | null;
    created_at: string;
    is_reversed: boolean;
    reversal_reason: string | null;
    can_reverse: boolean;
}

interface ExpensesIndexProps {
    expenses: Paginated<ExpenseRow>;
    can_create: boolean;
    can_manage_templates: boolean;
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

export default function ExpensesIndex({ expenses, can_create, can_manage_templates }: ExpensesIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [reversingExpense, setReversingExpense] = useState<ExpenseRow | null>(null);
    const [uploadingExpense, setUploadingExpense] = useState<ExpenseRow | null>(null);

    const reverseForm = useForm({ reason: '' });
    const uploadForm = useForm<{
        expense_id: number | null;
        idempotency_key: string;
        document: File | null;
    }>({
        expense_id: null,
        idempotency_key: '',
        document: null,
    });

    const openReverse = (expense: ExpenseRow) => {
        reverseForm.reset();
        reverseForm.clearErrors();
        setReversingExpense(expense);
    };

    const submitReverse = (e: FormEvent) => {
        e.preventDefault();
        if (!reversingExpense || !slug) return;
        reverseForm.post(routes.family.expenses.reverse(slug, reversingExpense.id), {
            preserveScroll: true,
            onSuccess: () => {
                setReversingExpense(null);
                reverseForm.reset();
            },
        });
    };

    const openUpload = (expense: ExpenseRow) => {
        uploadForm.clearErrors();
        uploadForm.setData({
            expense_id: expense.id,
            idempotency_key: generateIdempotencyKey(),
            document: null,
        });
        setUploadingExpense(expense);
    };

    const submitUpload = (e: FormEvent) => {
        e.preventDefault();
        if (!uploadingExpense || !slug) return;
        uploadForm.post(routes.family.expenseDocuments.store(slug), {
            forceFormData: true,
            preserveScroll: true,
            onSuccess: () => {
                setUploadingExpense(null);
                uploadForm.reset();
                router.reload({ only: ['expenses'] });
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

    const rows = expenses.data ?? [];

    return (
        <AppLayout title="Expenses">
            <PageHeader
                title="Expenses"
                description="Immutable ledger of family disbursements with supporting documents and auditable reversals."
                actions={
                    can_create && (
                        <Link
                            href={routes.family.expenses.create(slug)}
                            className={buttonClasses({ variant: 'primary' })}
                        >
                            <Plus className="h-4 w-4" aria-hidden="true" />
                            <span>Record expense</span>
                        </Link>
                    )
                }
            />

            <Tabs tabs={navTabs} activeId="expenses" ariaLabel="Expense sections" className="mb-6" />

            <div className="mb-5 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <Link
                    href={routes.family.expenseRequests.index(slug)}
                    className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1.5 hover:bg-muted"
                >
                    <CheckSquare className="h-3.5 w-3.5" aria-hidden="true" />
                    Approval requests
                </Link>
                <Link
                    href={routes.family.expenseBudgets.index(slug)}
                    className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1.5 hover:bg-muted"
                >
                    <Scale className="h-3.5 w-3.5" aria-hidden="true" />
                    Monthly budgets
                </Link>
                {can_manage_templates && (
                    <Link
                        href={routes.family.expenseTemplates.index(slug)}
                        className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1.5 hover:bg-muted"
                    >
                        <Repeat className="h-3.5 w-3.5" aria-hidden="true" />
                        Recurring templates
                    </Link>
                )}
            </div>

            {rows.length === 0 ? (
                <EmptyState
                    icon={<ArrowLeftRight className="h-5 w-5" aria-hidden="true" />}
                    title="No expenses recorded yet"
                    description="Posted family expenses will appear here along with receipts, documents, and reversal history."
                    action={
                        can_create && (
                            <Link
                                href={routes.family.expenses.create(slug)}
                                className={buttonClasses({ variant: 'primary' })}
                            >
                                <Plus className="h-4 w-4" aria-hidden="true" />
                                Record first expense
                            </Link>
                        )
                    }
                />
            ) : (
                <Card>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Date</TableHead>
                                <TableHead>Description</TableHead>
                                <TableHead>Category</TableHead>
                                <TableHead>Recorded by</TableHead>
                                <TableHead>Documents</TableHead>
                                <TableHead className="text-right">Amount</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.map((expense) => (
                                <TableRow key={expense.id} className={expense.is_reversed ? 'opacity-70' : undefined}>
                                    <TableCell className="whitespace-nowrap text-muted-foreground tabular-money">
                                        {formatDate(expense.spent_at)}
                                    </TableCell>
                                    <TableCell className="max-w-xs">
                                        <p className="font-medium text-foreground">{expense.description}</p>
                                        {expense.is_reversed && expense.reversal_reason && (
                                            <p className="mt-0.5 text-xs text-destructive">
                                                Reversed: {expense.reversal_reason}
                                            </p>
                                        )}
                                    </TableCell>
                                    <TableCell>
                                        <Badge variant="outline">{expense.category}</Badge>
                                    </TableCell>
                                    <TableCell className="text-sm text-muted-foreground">
                                        {expense.recorded_by ?? '—'}
                                    </TableCell>
                                    <TableCell>
                                        <div className="flex flex-wrap items-center gap-1.5">
                                            {expense.documents.map((doc) => (
                                                <a
                                                    key={doc.id}
                                                    href={routes.family.expenseDocuments.download(slug, doc.id)}
                                                    className="inline-flex items-center gap-1 rounded border border-border bg-muted/50 px-2 py-0.5 text-xs text-foreground hover:bg-muted"
                                                    title={doc.filename}
                                                >
                                                    <Download className="h-3 w-3 shrink-0" aria-hidden="true" />
                                                    <span className="max-w-[110px] truncate">{doc.filename}</span>
                                                </a>
                                            ))}
                                            {expense.documents.length === 0 && !expense.can_upload && (
                                                <span className="text-xs text-muted-foreground">—</span>
                                            )}
                                            {expense.can_upload && (
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    onClick={() => openUpload(expense)}
                                                    leftIcon={<FileUp className="h-3.5 w-3.5" aria-hidden="true" />}
                                                >
                                                    Attach
                                                </Button>
                                            )}
                                        </div>
                                    </TableCell>
                                    <TableCell className="text-right font-semibold whitespace-nowrap tabular-money">
                                        <span
                                            className={expense.is_reversed ? 'line-through text-muted-foreground' : ''}
                                        >
                                            {formatCurrency(expense.amount, currency)}
                                        </span>
                                    </TableCell>
                                    <TableCell>
                                        {expense.is_reversed ? (
                                            <Badge variant="destructive">Reversed</Badge>
                                        ) : (
                                            <Badge variant="success">Posted</Badge>
                                        )}
                                    </TableCell>
                                    <TableCell className="text-right">
                                        {expense.can_reverse ? (
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                onClick={() => openReverse(expense)}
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
                        <Pagination paginated={expenses} />
                    </div>
                </Card>
            )}

            {/* Reverse Expense Dialog */}
            <Dialog
                open={reversingExpense !== null}
                onClose={() => setReversingExpense(null)}
                title="Reverse expense"
                description={
                    reversingExpense
                        ? `Append an immutable reversal for "${reversingExpense.description}" (${formatCurrency(reversingExpense.amount, currency)}). The original entry stays in the audit trail.`
                        : undefined
                }
            >
                <form onSubmit={submitReverse} className="space-y-4">
                    <Alert variant="warning">
                        Reversals cannot be deleted. Provide a clear audit reason for the family ledger.
                    </Alert>
                    <div className="space-y-1.5">
                        <Label htmlFor="reverse-reason" required>
                            Reason for reversal
                        </Label>
                        <Textarea
                            id="reverse-reason"
                            value={reverseForm.data.reason}
                            onChange={(e) => reverseForm.setData('reason', e.target.value)}
                            placeholder="e.g. Duplicate entry or vendor refund received"
                            maxLength={500}
                            invalid={Boolean(reverseForm.errors.reason)}
                            required
                        />
                        <InputError message={reverseForm.errors.reason} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setReversingExpense(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" variant="destructive" loading={reverseForm.processing}>
                            Confirm reversal
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Attach Supporting Document Dialog */}
            <Dialog
                open={uploadingExpense !== null}
                onClose={() => setUploadingExpense(null)}
                title="Attach supporting document"
                description="Upload a private PDF, JPG, or PNG receipt or invoice (max 10 MB)."
            >
                <form onSubmit={submitUpload} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="expense-document" required>
                            Document file
                        </Label>
                        <input
                            id="expense-document"
                            type="file"
                            accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
                            onChange={(e) => uploadForm.setData('document', e.target.files?.[0] ?? null)}
                            className="block w-full cursor-pointer rounded-md border border-input bg-card px-3 py-2 text-sm text-foreground file:mr-3 file:rounded file:border-0 file:bg-muted file:px-2.5 file:py-1 file:text-xs file:font-medium file:text-foreground"
                            required
                        />
                        <InputError message={uploadForm.errors.document || uploadForm.errors.idempotency_key} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setUploadingExpense(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={uploadForm.processing} disabled={!uploadForm.data.document}>
                            Upload document
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
