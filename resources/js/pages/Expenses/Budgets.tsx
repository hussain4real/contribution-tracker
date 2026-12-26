import { Link, router, useForm } from '@inertiajs/react';
import { FolderPlus, Plus, Scale } from 'lucide-react';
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
    Input,
    Label,
    PageHeader,
    StatCard,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Tabs,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface BudgetRow {
    category_id: number | null;
    category: string;
    budget: number | null;
    actual: number;
    committed: number;
    remaining: number | null;
}

interface ExpensesBudgetsProps {
    month: string;
    rows: BudgetRow[];
    can_manage: boolean;
    can_manage_templates: boolean;
}

export default function ExpensesBudgets({ month, rows, can_manage, can_manage_templates }: ExpensesBudgetsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [editingRow, setEditingRow] = useState<BudgetRow | null>(null);
    const [showCategoryDialog, setShowCategoryDialog] = useState(false);

    const budgetForm = useForm({
        expense_category_id: 0,
        month,
        amount: '',
    });

    const categoryForm = useForm({
        name: '',
    });

    const handleMonthChange = (nextMonth: string) => {
        if (!nextMonth) return;
        router.get(routes.family.expenseBudgets.index(slug), { month: nextMonth }, { preserveState: true });
    };

    const openBudgetDialog = (row: BudgetRow) => {
        if (row.category_id === null) return;
        budgetForm.clearErrors();
        budgetForm.setData({
            expense_category_id: row.category_id,
            month,
            amount: row.budget !== null ? String(row.budget) : '',
        });
        setEditingRow(row);
    };

    const submitBudget = (e: FormEvent) => {
        e.preventDefault();
        budgetForm.transform((data) => ({
            expense_category_id: data.expense_category_id,
            month: data.month,
            amount: Number.parseInt(data.amount, 10) || 0,
        }));
        budgetForm.post(routes.family.expenseBudgets.store(slug), {
            preserveScroll: true,
            onSuccess: () => setEditingRow(null),
        });
    };

    const submitCategory = (e: FormEvent) => {
        e.preventDefault();
        categoryForm.post(routes.family.expenseCategories.store(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowCategoryDialog(false);
                categoryForm.reset();
            },
        });
    };

    const totalBudget = rows.reduce((sum, r) => sum + (r.budget ?? 0), 0);
    const totalActual = rows.reduce((sum, r) => sum + r.actual, 0);
    const totalCommitted = rows.reduce((sum, r) => sum + r.committed, 0);
    const totalTrackedRemaining = totalBudget - totalActual - totalCommitted;

    const navTabs = [
        { id: 'expenses', label: 'Expenses', href: routes.family.expenses.index(slug) },
        { id: 'requests', label: 'Requests', href: routes.family.expenseRequests.index(slug) },
        { id: 'budgets', label: 'Budgets', href: routes.family.expenseBudgets.index(slug) },
        ...(can_manage_templates
            ? [{ id: 'templates', label: 'Templates', href: routes.family.expenseTemplates.index(slug) }]
            : []),
    ];

    return (
        <AppLayout title="Expense Budgets">
            <PageHeader
                title="Expense budgets"
                description="Advisory monthly spending targets compared against actual posted expenses and approved requests."
                actions={
                    <div className="flex flex-wrap items-center gap-2">
                        <Input
                            type="month"
                            value={month}
                            aria-label="Budget month"
                            onChange={(e) => handleMonthChange(e.target.value)}
                            className="w-40"
                        />
                        <Button
                            variant="outline"
                            onClick={() => {
                                categoryForm.reset();
                                categoryForm.clearErrors();
                                setShowCategoryDialog(true);
                            }}
                            leftIcon={<FolderPlus className="h-4 w-4" aria-hidden="true" />}
                        >
                            Add category
                        </Button>
                    </div>
                }
            />

            <Tabs tabs={navTabs} activeId="budgets" ariaLabel="Expense sections" className="mb-6" />

            <Alert variant="info" className="mb-6">
                Budget limits are advisory guidelines to help officers plan cash flow. They never block recording
                expenses or paying approved requests.
            </Alert>

            <div className="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <StatCard
                    label="Total budgeted"
                    value={formatCurrency(totalBudget, currency)}
                    icon={<Scale className="h-4 w-4" aria-hidden="true" />}
                />
                <StatCard label="Actual spent" value={formatCurrency(totalActual, currency)} />
                <StatCard label="Committed" value={formatCurrency(totalCommitted, currency)} tone="info" />
                <StatCard
                    label="Remaining"
                    value={formatCurrency(totalTrackedRemaining, currency)}
                    tone={totalTrackedRemaining < 0 ? 'warning' : 'success'}
                />
            </div>

            <Card>
                <CardContent className="p-0">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Category</TableHead>
                                <TableHead className="text-right">Monthly budget</TableHead>
                                <TableHead className="text-right">Actual</TableHead>
                                <TableHead className="text-right">Committed</TableHead>
                                <TableHead className="text-right">Remaining</TableHead>
                                <TableHead>Status</TableHead>
                                {can_manage && <TableHead className="text-right">Action</TableHead>}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.map((row) => {
                                const used = row.actual + row.committed;
                                const isOver = row.budget !== null && used > row.budget;
                                const detailsQuery = {
                                    month,
                                    ...(row.category_id !== null ? { category: row.category_id } : {}),
                                };

                                return (
                                    <TableRow key={row.category_id ?? 'uncategorized'}>
                                        <TableCell className="font-medium text-foreground">{row.category}</TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {row.budget !== null ? formatCurrency(row.budget, currency) : '—'}
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {row.actual > 0 ? (
                                                <Link
                                                    href={routes.withQuery(routes.family.expenseBudgets.details(slug), {
                                                        ...detailsQuery,
                                                        kind: 'actual',
                                                    })}
                                                    className="font-medium text-primary hover:underline"
                                                >
                                                    {formatCurrency(row.actual, currency)}
                                                </Link>
                                            ) : (
                                                <span className="text-muted-foreground">
                                                    {formatCurrency(0, currency)}
                                                </span>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">
                                            {row.committed > 0 ? (
                                                <Link
                                                    href={routes.withQuery(routes.family.expenseBudgets.details(slug), {
                                                        ...detailsQuery,
                                                        kind: 'committed',
                                                    })}
                                                    className="font-medium text-primary hover:underline"
                                                >
                                                    {formatCurrency(row.committed, currency)}
                                                </Link>
                                            ) : (
                                                <span className="text-muted-foreground">
                                                    {formatCurrency(0, currency)}
                                                </span>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-right font-medium tabular-money">
                                            {row.remaining !== null ? (
                                                <span
                                                    className={row.remaining < 0 ? 'text-warning' : 'text-foreground'}
                                                >
                                                    {formatCurrency(row.remaining, currency)}
                                                </span>
                                            ) : (
                                                '—'
                                            )}
                                        </TableCell>
                                        <TableCell>
                                            {row.budget === null ? (
                                                <Badge variant="outline">Unbudgeted</Badge>
                                            ) : isOver ? (
                                                <Badge variant="warning">Over target</Badge>
                                            ) : (
                                                <Badge variant="success">Within target</Badge>
                                            )}
                                        </TableCell>
                                        {can_manage && (
                                            <TableCell className="text-right">
                                                {row.category_id !== null ? (
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        onClick={() => openBudgetDialog(row)}
                                                        leftIcon={<Plus className="h-3.5 w-3.5" aria-hidden="true" />}
                                                    >
                                                        {row.budget !== null ? 'Edit' : 'Set budget'}
                                                    </Button>
                                                ) : (
                                                    <span className="text-xs text-muted-foreground">—</span>
                                                )}
                                            </TableCell>
                                        )}
                                    </TableRow>
                                );
                            })}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>

            {/* Set Budget Dialog */}
            <Dialog
                open={editingRow !== null}
                onClose={() => setEditingRow(null)}
                title={editingRow ? `Set budget for ${editingRow.category}` : 'Set budget'}
                description={`Advisory monthly target for ${month}. Set to 0 to clear the target amount.`}
                size="sm"
            >
                <form onSubmit={submitBudget} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="budget-amount" required>
                            Amount ({currency})
                        </Label>
                        <Input
                            id="budget-amount"
                            type="number"
                            min={0}
                            max={999999999}
                            step={1}
                            value={budgetForm.data.amount}
                            onChange={(e) => budgetForm.setData('amount', e.target.value)}
                            invalid={Boolean(budgetForm.errors.amount)}
                            required
                        />
                        <InputError message={budgetForm.errors.amount || budgetForm.errors.month} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setEditingRow(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={budgetForm.processing}>
                            Save budget
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Create Category Dialog */}
            <Dialog
                open={showCategoryDialog}
                onClose={() => setShowCategoryDialog(false)}
                title="Add expense category"
                description="Create a category to group expenses and assign optional monthly budget targets."
                size="sm"
            >
                <form onSubmit={submitCategory} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="category-name" required>
                            Category name
                        </Label>
                        <Input
                            id="category-name"
                            value={categoryForm.data.name}
                            onChange={(e) => categoryForm.setData('name', e.target.value)}
                            placeholder="e.g. Utilities, Events, Maintenance"
                            maxLength={100}
                            invalid={Boolean(categoryForm.errors.name)}
                            required
                        />
                        <InputError message={categoryForm.errors.name} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCategoryDialog(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={categoryForm.processing}>
                            Create category
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
