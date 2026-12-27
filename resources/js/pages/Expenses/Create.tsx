import { Link, useForm } from '@inertiajs/react';
import { Sparkles } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Input,
    Label,
    PageHeader,
    Select,
    Textarea,
    buttonClasses,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface CategoryOption {
    id: number;
    name: string;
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

interface ExpensesCreateProps {
    aiDraft: Record<string, unknown> | null;
    categories: CategoryOption[];
    idempotencyKey: string;
    idempotencyScope: string;
}

function readDraftString(draft: Record<string, unknown> | null, key: string): string {
    const val = draft?.[key];
    if (typeof val === 'string') return val;
    if (typeof val === 'number' || typeof val === 'boolean') return String(val);
    return '';
}

export default function ExpensesCreate({ aiDraft, categories, idempotencyKey, idempotencyScope }: ExpensesCreateProps) {
    const { family, branches } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const today = new Date().toISOString().slice(0, 10);

    const form = useForm({
        expense_category_id: readDraftString(aiDraft, 'expense_category_id'),
        amount: readDraftString(aiDraft, 'amount'),
        description: readDraftString(aiDraft, 'description'),
        spent_at: readDraftString(aiDraft, 'spent_at') || today,
        idempotency_key: idempotencyKey,
        branch_id: readDraftString(aiDraft, 'branch_id'),
    });

    const [advisory, setAdvisory] = useState<BudgetAdvisory | null>(null);
    const [loadingAdvisory, setLoadingAdvisory] = useState(false);

    useEffect(() => {
        const categoryId = form.data.expense_category_id;
        const amount = Number.parseInt(form.data.amount, 10);
        const spentAt = form.data.spent_at;

        if (!slug || !categoryId || !Number.isFinite(amount) || amount <= 0 || spentAt.length < 7) {
            setAdvisory(null);
            return;
        }

        const controller = new AbortController();
        const timer = window.setTimeout(async () => {
            setLoadingAdvisory(true);
            try {
                const url = routes.withQuery(routes.family.expenseBudgets.preview(slug), {
                    category: categoryId,
                    amount,
                    month: spentAt.slice(0, 7),
                });
                const res = await fetch(url, {
                    headers: { Accept: 'application/json' },
                    credentials: 'same-origin',
                    signal: controller.signal,
                });
                if (!res.ok) return;
                const payload = (await res.json()) as { advisory: BudgetAdvisory | null };
                setAdvisory(payload.advisory ?? null);
            } catch {
                // Ignore abort or preview network errors; budget preview is advisory only.
            } finally {
                setLoadingAdvisory(false);
            }
        }, 250);

        return () => {
            window.clearTimeout(timer);
            controller.abort();
        };
    }, [slug, form.data.expense_category_id, form.data.amount, form.data.spent_at]);

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        form.transform((data) => ({
            expense_category_id: data.expense_category_id ? Number(data.expense_category_id) : null,
            amount: Number.parseInt(data.amount, 10) || 0,
            description: data.description,
            spent_at: data.spent_at,
            idempotency_key: data.idempotency_key,
            branch_id: data.branch_id ? Number(data.branch_id) : null,
        }));
        form.post(routes.family.expenses.store(slug));
    };

    return (
        <AppLayout title="Record Expense">
            <PageHeader
                title="Record expense"
                description="Post an immutable disbursement to the family fund ledger."
                backHref={routes.family.expenses.index(slug)}
                backLabel="Back to expenses"
            />

            <div className="max-w-2xl space-y-5">
                {aiDraft && (
                    <Alert variant="info" title="Pre-filled from AI Assistant draft">
                        <span className="inline-flex items-center gap-1.5">
                            <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
                            Review every detail below before posting this expense to the ledger.
                        </span>
                    </Alert>
                )}

                <Card>
                    <CardHeader>
                        <CardTitle>Expense details</CardTitle>
                        <CardDescription>
                            All amounts are recorded in {currency}. Submission is protected by idempotency key{' '}
                            <span className="font-mono text-xs">{idempotencyScope}</span>.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form onSubmit={handleSubmit} className="space-y-5">
                            <div className="grid gap-5 sm:grid-cols-2">
                                <div className="space-y-1.5">
                                    <Label htmlFor="amount" required>
                                        Amount ({currency})
                                    </Label>
                                    <Input
                                        id="amount"
                                        type="number"
                                        min={1}
                                        max={999999999}
                                        step={1}
                                        value={form.data.amount}
                                        onChange={(e) => form.setData('amount', e.target.value)}
                                        placeholder="e.g. 25000"
                                        invalid={Boolean(form.errors.amount)}
                                        required
                                    />
                                    <InputError message={form.errors.amount} />
                                </div>

                                <div className="space-y-1.5">
                                    <Label htmlFor="spent_at" required>
                                        Expense date
                                    </Label>
                                    <Input
                                        id="spent_at"
                                        type="date"
                                        value={form.data.spent_at}
                                        onChange={(e) => form.setData('spent_at', e.target.value)}
                                        invalid={Boolean(form.errors.spent_at)}
                                        required
                                    />
                                    <InputError message={form.errors.spent_at} />
                                </div>
                            </div>

                            <div className="grid gap-5 sm:grid-cols-2">
                                <div className="space-y-1.5">
                                    <Label htmlFor="expense_category_id">Category</Label>
                                    <Select
                                        id="expense_category_id"
                                        value={form.data.expense_category_id}
                                        onChange={(e) => form.setData('expense_category_id', e.target.value)}
                                        invalid={Boolean(form.errors.expense_category_id)}
                                    >
                                        <option value="">Uncategorized</option>
                                        {categories.map((cat) => (
                                            <option key={cat.id} value={cat.id}>
                                                {cat.name}
                                            </option>
                                        ))}
                                    </Select>
                                    <InputError message={form.errors.expense_category_id} />
                                </div>

                                {family?.branches_enabled && branches && branches.length > 0 && (
                                    <div className="space-y-1.5">
                                        <Label htmlFor="branch_id">Branch</Label>
                                        <Select
                                            id="branch_id"
                                            value={form.data.branch_id}
                                            onChange={(e) => form.setData('branch_id', e.target.value)}
                                            invalid={Boolean(form.errors.branch_id)}
                                        >
                                            <option value="">Default branch</option>
                                            {branches.map((branch) => (
                                                <option key={branch.id} value={branch.id}>
                                                    {branch.name}
                                                </option>
                                            ))}
                                        </Select>
                                        <InputError message={form.errors.branch_id} />
                                    </div>
                                )}
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="description" required>
                                    Description
                                </Label>
                                <Textarea
                                    id="description"
                                    value={form.data.description}
                                    onChange={(e) => form.setData('description', e.target.value)}
                                    placeholder="Describe what this expense covers and who was paid"
                                    maxLength={1000}
                                    invalid={Boolean(form.errors.description)}
                                    required
                                />
                                <InputError message={form.errors.description} />
                            </div>

                            {loadingAdvisory && (
                                <p className="text-xs text-muted-foreground">Checking advisory monthly budget…</p>
                            )}

                            {advisory && (
                                <Alert
                                    variant={advisory.over ? 'warning' : 'info'}
                                    title={
                                        advisory.over
                                            ? `Advisory: ${advisory.category} will exceed its monthly budget`
                                            : `Advisory: ${advisory.category} budget check`
                                    }
                                >
                                    <div className="mt-1 grid grid-cols-2 gap-x-4 gap-y-1 text-xs tabular-money sm:grid-cols-4">
                                        <div>
                                            <span className="opacity-75">Budget:</span>{' '}
                                            <span className="font-semibold">
                                                {formatCurrency(advisory.budget, currency)}
                                            </span>
                                        </div>
                                        <div>
                                            <span className="opacity-75">Actual:</span>{' '}
                                            <span className="font-semibold">
                                                {formatCurrency(advisory.actual, currency)}
                                            </span>
                                        </div>
                                        <div>
                                            <span className="opacity-75">Projected:</span>{' '}
                                            <span className="font-semibold">
                                                {formatCurrency(advisory.projected, currency)}
                                            </span>
                                        </div>
                                        <div>
                                            <span className="opacity-75">Remaining:</span>{' '}
                                            <span className="font-semibold">
                                                {formatCurrency(advisory.remaining, currency)}
                                            </span>
                                        </div>
                                    </div>
                                    <p className="mt-1.5 text-xs opacity-80">
                                        Budgets are advisory only and never block recording legitimate expenses.
                                    </p>
                                </Alert>
                            )}

                            <InputError message={form.errors.idempotency_key} />

                            <div className="flex flex-col-reverse gap-2 pt-2 sm:flex-row sm:justify-end">
                                <Link
                                    href={routes.family.expenses.index(slug)}
                                    className={buttonClasses({ variant: 'outline' })}
                                >
                                    Cancel
                                </Link>
                                <Button type="submit" loading={form.processing}>
                                    Post expense
                                </Button>
                            </div>
                        </form>
                    </CardContent>
                </Card>
            </div>
        </AppLayout>
    );
}
