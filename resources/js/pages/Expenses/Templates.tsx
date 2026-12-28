import { router, useForm } from '@inertiajs/react';
import { Pause, Play, Plus, Repeat } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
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
    Tabs,
    Textarea,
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

interface ExpenseTemplateRow {
    id: number;
    description: string;
    amount: number;
    category: string;
    day_of_month: number;
    next_run_on: string | null;
}

interface ExpenseTemplatesProps {
    templates: Paginated<ExpenseTemplateRow>;
    categories: CategoryOption[];
    idempotencyKey: string;
    idempotencyScope: string;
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

export default function ExpenseTemplates({ templates, categories, idempotencyKey }: ExpenseTemplatesProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [showCreate, setShowCreate] = useState(false);

    const form = useForm({
        description: '',
        amount: '',
        expense_category_id: '',
        day_of_month: '1',
        idempotency_key: idempotencyKey,
    });

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.transform((data) => ({
            description: data.description,
            amount: Number.parseInt(data.amount, 10) || 0,
            expense_category_id: data.expense_category_id ? Number(data.expense_category_id) : null,
            day_of_month: Number.parseInt(data.day_of_month, 10) || 1,
            idempotency_key: data.idempotency_key,
        }));
        form.post(routes.family.expenseTemplates.store(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowCreate(false);
                form.setData({
                    description: '',
                    amount: '',
                    expense_category_id: '',
                    day_of_month: '1',
                    idempotency_key: generateKey(),
                });
            },
        });
    };

    const navTabs = [
        { id: 'expenses', label: 'Expenses', href: routes.family.expenses.index(slug) },
        { id: 'requests', label: 'Requests', href: routes.family.expenseRequests.index(slug) },
        { id: 'budgets', label: 'Budgets', href: routes.family.expenseBudgets.index(slug) },
        { id: 'templates', label: 'Templates', href: routes.family.expenseTemplates.index(slug) },
    ];

    const rows = templates.data ?? [];

    return (
        <AppLayout title="Recurring Expense Templates">
            <PageHeader
                title="Recurring templates"
                description="Generate monthly draft expense requests automatically for review before any funds move."
                actions={
                    <Button
                        onClick={() => {
                            form.clearErrors();
                            setShowCreate(true);
                        }}
                        leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                    >
                        New template
                    </Button>
                }
            />

            <Tabs tabs={navTabs} activeId="templates" ariaLabel="Expense sections" className="mb-6" />

            {rows.length === 0 ? (
                <EmptyState
                    icon={<Repeat className="h-5 w-5" aria-hidden="true" />}
                    title="No recurring templates"
                    description="Create templates for predictable monthly costs such as utilities, upkeep, or stipends."
                    action={<Button onClick={() => setShowCreate(true)}>Create first template</Button>}
                />
            ) : (
                <Card>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Description</TableHead>
                                <TableHead>Category</TableHead>
                                <TableHead>Schedule</TableHead>
                                <TableHead>Next draft</TableHead>
                                <TableHead className="text-right">Amount</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.map((tmpl) => {
                                const active = tmpl.next_run_on !== null;
                                return (
                                    <TableRow key={tmpl.id}>
                                        <TableCell className="font-medium text-foreground">
                                            {tmpl.description}
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant="outline">{tmpl.category}</Badge>
                                        </TableCell>
                                        <TableCell className="text-muted-foreground tabular-money">
                                            Day {tmpl.day_of_month} monthly
                                        </TableCell>
                                        <TableCell className="text-muted-foreground tabular-money">
                                            {tmpl.next_run_on ? formatDate(tmpl.next_run_on) : '—'}
                                        </TableCell>
                                        <TableCell className="text-right font-semibold tabular-money">
                                            {formatCurrency(tmpl.amount, currency)}
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant={active ? 'success' : 'secondary'}>
                                                {active ? 'Active' : 'Paused'}
                                            </Badge>
                                        </TableCell>
                                        <TableCell className="text-right">
                                            {active ? (
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() =>
                                                        router.post(
                                                            routes.family.expenseTemplates.pause(slug, tmpl.id),
                                                            {},
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                    leftIcon={<Pause className="h-3.5 w-3.5" aria-hidden="true" />}
                                                >
                                                    Pause
                                                </Button>
                                            ) : (
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() =>
                                                        router.post(
                                                            routes.family.expenseTemplates.resume(slug, tmpl.id),
                                                            {},
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                    leftIcon={<Play className="h-3.5 w-3.5" aria-hidden="true" />}
                                                >
                                                    Resume
                                                </Button>
                                            )}
                                        </TableCell>
                                    </TableRow>
                                );
                            })}
                        </TableBody>
                    </Table>
                    <div className="border-t border-border/70 px-4 pb-4">
                        <Pagination paginated={templates} />
                    </div>
                </Card>
            )}

            <Dialog
                open={showCreate}
                onClose={() => setShowCreate(false)}
                title="Create recurring expense template"
                description="Drafts are generated on the chosen day of each month and always require officer review before posting."
            >
                <form onSubmit={submit} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="tmpl-desc" required>
                            Description
                        </Label>
                        <Textarea
                            id="tmpl-desc"
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            placeholder="e.g. Monthly compound security levy"
                            maxLength={1000}
                            invalid={Boolean(form.errors.description)}
                            required
                        />
                        <InputError message={form.errors.description} />
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="tmpl-amount" required>
                                Amount ({currency})
                            </Label>
                            <Input
                                id="tmpl-amount"
                                type="number"
                                min={1}
                                max={999999999}
                                value={form.data.amount}
                                onChange={(e) => form.setData('amount', e.target.value)}
                                invalid={Boolean(form.errors.amount)}
                                required
                            />
                            <InputError message={form.errors.amount} />
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="tmpl-day" required>
                                Day of month (1–31)
                            </Label>
                            <Input
                                id="tmpl-day"
                                type="number"
                                min={1}
                                max={31}
                                value={form.data.day_of_month}
                                onChange={(e) => form.setData('day_of_month', e.target.value)}
                                invalid={Boolean(form.errors.day_of_month)}
                                required
                            />
                            <InputError message={form.errors.day_of_month} />
                        </div>
                    </div>

                    <div className="space-y-1.5">
                        <Label htmlFor="tmpl-category">Category</Label>
                        <Select
                            id="tmpl-category"
                            value={form.data.expense_category_id}
                            onChange={(e) => form.setData('expense_category_id', e.target.value)}
                        >
                            <option value="">Uncategorized</option>
                            {categories.map((c) => (
                                <option key={c.id} value={c.id}>
                                    {c.name}
                                </option>
                            ))}
                        </Select>
                        <InputError message={form.errors.idempotency_key} />
                    </div>

                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCreate(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={form.processing}>
                            Save template
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
