import { Form, router } from '@inertiajs/react';
import { Archive, Edit, Plus, RotateCcw, Target } from 'lucide-react';
import { useState } from 'react';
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
    Dialog,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Select,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';

interface GoalRecord {
    id: number;
    name: string;
    measure: 'net_savings' | 'contributions' | (string & {});
    target_amount: number;
    starts_on: string;
    deadline: string;
    archived_at: string | null;
}

interface GoalProgressRow {
    goal: GoalRecord;
    current_amount: number;
    progress_pct: number;
}

interface FamilyGoalsProps {
    goals: { data: GoalProgressRow[] };
    can_manage: boolean;
    show_archived: boolean;
    measures: Array<{ value: string; label: string }>;
    idempotencyKey: string;
    today: string;
    defaultDeadline: string;
}

export default function FamilyGoals({
    goals,
    can_manage,
    show_archived,
    measures,
    idempotencyKey,
    today,
    defaultDeadline,
}: FamilyGoalsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [createOpen, setCreateOpen] = useState(false);
    const [editingGoal, setEditingGoal] = useState<GoalRecord | null>(null);
    const [togglingGoal, setTogglingGoal] = useState<GoalRecord | null>(null);
    const [busy, setBusy] = useState(false);

    const toggleArchivedView = () => {
        router.visit(
            routes.withQuery(routes.family.goals.index(slug), {
                archived: show_archived ? undefined : 1,
            }),
            { preserveScroll: true },
        );
    };

    const handleArchiveToggle = () => {
        if (!togglingGoal) return;
        const willArchive = !togglingGoal.archived_at;
        setBusy(true);
        router.patch(
            routes.family.goals.archive(slug, togglingGoal.id),
            { archived: willArchive },
            {
                preserveScroll: true,
                onFinish: () => {
                    setBusy(false);
                    setTogglingGoal(null);
                },
            },
        );
    };

    const measureLabel = (value: string) => measures.find((m) => m.value === value)?.label ?? value;

    return (
        <AppLayout title="Family Goals">
            <PageHeader
                title="Family Goals"
                description="Track shared savings targets and contribution milestones directly from your family ledger."
                actions={
                    <>
                        <Button variant="outline" onClick={toggleArchivedView}>
                            {show_archived ? 'Hide archived' : 'Show archived'}
                        </Button>
                        {can_manage && (
                            <Button
                                leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                                onClick={() => setCreateOpen(true)}
                            >
                                New goal
                            </Button>
                        )}
                    </>
                }
            />

            {goals.data.length === 0 ? (
                <EmptyState
                    icon={<Target className="h-5 w-5" />}
                    title="No financial goals yet"
                    description="Create a shared savings or contribution target so every member can follow progress."
                    action={
                        can_manage ? <Button onClick={() => setCreateOpen(true)}>Create first goal</Button> : undefined
                    }
                />
            ) : (
                <div className="grid gap-4 md:grid-cols-2">
                    {goals.data.map(({ goal, current_amount, progress_pct }) => {
                        const isArchived = Boolean(goal.archived_at);
                        const pct = Math.max(0, Math.min(100, Math.round(progress_pct * 10) / 10));
                        return (
                            <Card key={goal.id} className={isArchived ? 'opacity-75' : undefined}>
                                <CardHeader className="flex flex-row items-start justify-between gap-3">
                                    <div className="space-y-1">
                                        <div className="flex flex-wrap items-center gap-2">
                                            <CardTitle>{goal.name}</CardTitle>
                                            <Badge variant={isArchived ? 'secondary' : pct >= 100 ? 'success' : 'info'}>
                                                {isArchived ? 'Archived' : pct >= 100 ? 'Reached' : 'Active'}
                                            </Badge>
                                        </div>
                                        <CardDescription>
                                            {measureLabel(goal.measure)} · {formatDate(goal.starts_on)} to{' '}
                                            {formatDate(goal.deadline)}
                                        </CardDescription>
                                    </div>
                                </CardHeader>

                                <CardContent className="space-y-3">
                                    <div className="flex items-baseline justify-between gap-2">
                                        <span className="text-2xl font-semibold text-foreground tabular-money">
                                            {formatCurrency(current_amount, currency)}
                                        </span>
                                        <span className="text-sm text-muted-foreground tabular-money">
                                            of {formatCurrency(goal.target_amount, currency)}
                                        </span>
                                    </div>
                                    <div
                                        role="progressbar"
                                        aria-valuenow={pct}
                                        aria-valuemin={0}
                                        aria-valuemax={100}
                                        aria-label={`${goal.name} progress`}
                                        className="h-2.5 w-full overflow-hidden rounded-full bg-muted"
                                    >
                                        <div
                                            className="h-full rounded-full bg-primary transition-[width] duration-300"
                                            style={{ width: `${pct}%` }}
                                        />
                                    </div>
                                    <p className="text-xs font-medium text-muted-foreground tabular-money">
                                        {pct}% funded
                                    </p>
                                </CardContent>

                                {can_manage && (
                                    <CardFooter className="justify-end gap-2">
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            leftIcon={<Edit className="h-3.5 w-3.5" aria-hidden="true" />}
                                            onClick={() => setEditingGoal(goal)}
                                        >
                                            Edit
                                        </Button>
                                        <Button
                                            variant="ghost"
                                            size="sm"
                                            leftIcon={
                                                isArchived ? (
                                                    <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                                                ) : (
                                                    <Archive className="h-3.5 w-3.5" aria-hidden="true" />
                                                )
                                            }
                                            onClick={() => setTogglingGoal(goal)}
                                        >
                                            {isArchived ? 'Restore' : 'Archive'}
                                        </Button>
                                    </CardFooter>
                                )}
                            </Card>
                        );
                    })}
                </div>
            )}

            <Dialog
                open={createOpen}
                onClose={() => setCreateOpen(false)}
                title="Create Family Goal"
                description="Progress updates automatically from verified contributions and ledger balance."
                size="md"
            >
                <Form action={routes.family.goals.store(slug)} method="post" onSuccess={() => setCreateOpen(false)}>
                    {({ errors, processing }) => (
                        <div className="space-y-4">
                            <input type="hidden" name="idempotency_key" value={idempotencyKey} />

                            <div className="space-y-1.5">
                                <Label htmlFor="goal-name" required>
                                    Goal name
                                </Label>
                                <Input
                                    id="goal-name"
                                    name="name"
                                    required
                                    placeholder="e.g. Annual Reunion Fund"
                                    invalid={Boolean(errors.name)}
                                />
                                <InputError message={errors.name} />
                            </div>

                            <div className="grid gap-4 sm:grid-cols-2">
                                <div className="space-y-1.5">
                                    <Label htmlFor="goal-measure" required>
                                        Progress measure
                                    </Label>
                                    <Select
                                        id="goal-measure"
                                        name="measure"
                                        defaultValue={measures[0]?.value ?? 'net_savings'}
                                    >
                                        {measures.map((m) => (
                                            <option key={m.value} value={m.value}>
                                                {m.label}
                                            </option>
                                        ))}
                                    </Select>
                                    <InputError message={errors.measure} />
                                </div>

                                <div className="space-y-1.5">
                                    <Label htmlFor="goal-target" required>
                                        Target amount ({currency})
                                    </Label>
                                    <Input
                                        id="goal-target"
                                        name="target_amount"
                                        type="number"
                                        min={1}
                                        required
                                        invalid={Boolean(errors.target_amount)}
                                    />
                                    <InputError message={errors.target_amount} />
                                </div>
                            </div>

                            <div className="grid gap-4 sm:grid-cols-2">
                                <div className="space-y-1.5">
                                    <Label htmlFor="goal-start" required>
                                        Start date
                                    </Label>
                                    <Input id="goal-start" name="starts_on" type="date" defaultValue={today} required />
                                    <InputError message={errors.starts_on} />
                                </div>
                                <div className="space-y-1.5">
                                    <Label htmlFor="goal-deadline" required>
                                        Target deadline
                                    </Label>
                                    <Input
                                        id="goal-deadline"
                                        name="deadline"
                                        type="date"
                                        defaultValue={defaultDeadline}
                                        required
                                    />
                                    <InputError message={errors.deadline} />
                                </div>
                            </div>

                            <div className="flex justify-end gap-2 pt-2">
                                <Button variant="outline" onClick={() => setCreateOpen(false)}>
                                    Cancel
                                </Button>
                                <Button type="submit" loading={processing}>
                                    Create goal
                                </Button>
                            </div>
                        </div>
                    )}
                </Form>
            </Dialog>

            <Dialog open={Boolean(editingGoal)} onClose={() => setEditingGoal(null)} title="Edit Family Goal" size="md">
                {editingGoal && (
                    <Form
                        action={routes.family.goals.update(slug, editingGoal.id)}
                        method="put"
                        onSuccess={() => setEditingGoal(null)}
                    >
                        {({ errors, processing }) => (
                            <div className="space-y-4">
                                <div className="space-y-1.5">
                                    <Label htmlFor="edit-goal-name" required>
                                        Goal name
                                    </Label>
                                    <Input
                                        id="edit-goal-name"
                                        name="name"
                                        defaultValue={editingGoal.name}
                                        required
                                        invalid={Boolean(errors.name)}
                                    />
                                    <InputError message={errors.name} />
                                </div>

                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="edit-goal-measure" required>
                                            Progress measure
                                        </Label>
                                        <Select
                                            id="edit-goal-measure"
                                            name="measure"
                                            defaultValue={editingGoal.measure}
                                        >
                                            {measures.map((m) => (
                                                <option key={m.value} value={m.value}>
                                                    {m.label}
                                                </option>
                                            ))}
                                        </Select>
                                        <InputError message={errors.measure} />
                                    </div>

                                    <div className="space-y-1.5">
                                        <Label htmlFor="edit-goal-target" required>
                                            Target amount ({currency})
                                        </Label>
                                        <Input
                                            id="edit-goal-target"
                                            name="target_amount"
                                            type="number"
                                            min={1}
                                            defaultValue={editingGoal.target_amount}
                                            required
                                            invalid={Boolean(errors.target_amount)}
                                        />
                                        <InputError message={errors.target_amount} />
                                    </div>
                                </div>

                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="edit-goal-start" required>
                                            Start date
                                        </Label>
                                        <Input
                                            id="edit-goal-start"
                                            name="starts_on"
                                            type="date"
                                            defaultValue={editingGoal.starts_on}
                                            required
                                        />
                                        <InputError message={errors.starts_on} />
                                    </div>
                                    <div className="space-y-1.5">
                                        <Label htmlFor="edit-goal-deadline" required>
                                            Target deadline
                                        </Label>
                                        <Input
                                            id="edit-goal-deadline"
                                            name="deadline"
                                            type="date"
                                            defaultValue={editingGoal.deadline}
                                            required
                                        />
                                        <InputError message={errors.deadline} />
                                    </div>
                                </div>

                                <div className="flex justify-end gap-2 pt-2">
                                    <Button variant="outline" onClick={() => setEditingGoal(null)}>
                                        Cancel
                                    </Button>
                                    <Button type="submit" loading={processing}>
                                        Save changes
                                    </Button>
                                </div>
                            </div>
                        )}
                    </Form>
                )}
            </Dialog>

            <ConfirmDialog
                open={Boolean(togglingGoal)}
                onClose={() => setTogglingGoal(null)}
                onConfirm={handleArchiveToggle}
                title={togglingGoal?.archived_at ? 'Restore this goal?' : 'Archive this goal?'}
                description={
                    togglingGoal?.archived_at
                        ? 'This goal will reappear on the active goals view.'
                        : 'Archived goals are hidden from the default view but can be restored anytime.'
                }
                confirmLabel={togglingGoal?.archived_at ? 'Restore goal' : 'Archive goal'}
                loading={busy}
            />
        </AppLayout>
    );
}
