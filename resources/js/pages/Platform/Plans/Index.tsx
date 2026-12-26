import { Link, router } from '@inertiajs/react';
import { CreditCard, Pencil, Plus, Power, PowerOff, Trash2 } from 'lucide-react';
import { useState } from 'react';
import {
    Badge,
    Button,
    buttonClasses,
    Card,
    CardContent,
    ConfirmDialog,
    EmptyState,
    Label,
    PageHeader,
    Select,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';

interface PlanItem {
    id: number;
    name: string;
    slug: string;
    price: number;
    formatted_price: string;
    max_members: number | null;
    paystack_plan_code: string | null;
    features: string[];
    feature_labels: string[];
    is_active: boolean;
    sort_order: number;
    families_count: number;
    plan_overrides_count: number;
    is_assigned: boolean;
    created_at: string;
    updated_at: string;
}

interface PlanFilters {
    active: string;
}

interface PlansIndexProps {
    plans: PlanItem[];
    featureLabels: Record<string, string>;
    filters: PlanFilters;
}

export default function PlansIndex({ plans, featureLabels, filters }: PlansIndexProps) {
    const [activeFilter, setActiveFilter] = useState(filters.active);
    const [busyId, setBusyId] = useState<number | null>(null);
    const [deleteTarget, setDeleteTarget] = useState<PlanItem | null>(null);
    const [deleting, setDeleting] = useState(false);

    const totalKnownFeatures = Object.keys(featureLabels).length;

    const handleFilterChange = (value: string) => {
        setActiveFilter(value);
        router.get(
            routes.withQuery(routes.platform.plans.index(), { active: value }),
            {},
            { preserveState: true, preserveScroll: true, replace: true },
        );
    };

    const handleToggleActive = (plan: PlanItem) => {
        setBusyId(plan.id);
        router.post(
            routes.platform.plans.toggleActive(plan.id),
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyId(null),
            },
        );
    };

    const confirmDelete = () => {
        if (!deleteTarget) return;
        setDeleting(true);
        router.delete(routes.platform.plans.destroy(deleteTarget.id), {
            preserveScroll: true,
            onFinish: () => {
                setDeleting(false);
                setDeleteTarget(null);
            },
        });
    };

    return (
        <PlatformLayout title="Plans">
            <PageHeader
                title="Subscription Plans"
                description="Manage pricing tiers, member limits, Paystack plan codes, and included platform features."
                badge={<Badge variant="secondary">{plans.length} plans</Badge>}
                actions={
                    <Link href={routes.platform.plans.create()} className={buttonClasses({ variant: 'primary' })}>
                        <Plus className="h-4 w-4" aria-hidden="true" />
                        <span>New plan</span>
                    </Link>
                }
            />

            <Card className="mb-6">
                <CardContent className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
                    <div className="flex items-center gap-3">
                        <Label htmlFor="plan-active-filter" className="shrink-0">
                            Status
                        </Label>
                        <div className="w-48">
                            <Select
                                id="plan-active-filter"
                                value={activeFilter}
                                onChange={(e) => handleFilterChange(e.target.value)}
                            >
                                <option value="">All plans</option>
                                <option value="1">Active only</option>
                                <option value="0">Inactive only</option>
                            </Select>
                        </div>
                    </div>
                    <p className="text-xs text-muted-foreground">
                        Plans assigned to families or overrides cannot be deleted.
                    </p>
                </CardContent>
            </Card>

            <Card>
                <CardContent className="p-0">
                    {plans.length === 0 ? (
                        <div className="p-6">
                            <EmptyState
                                icon={<CreditCard className="h-5 w-5" />}
                                title="No plans found"
                                description={
                                    activeFilter
                                        ? 'No plans match the selected status filter.'
                                        : 'Create your first subscription plan to configure pricing and entitlements.'
                                }
                                action={
                                    activeFilter ? (
                                        <Button variant="outline" size="sm" onClick={() => handleFilterChange('')}>
                                            Show all plans
                                        </Button>
                                    ) : (
                                        <Link
                                            href={routes.platform.plans.create()}
                                            className={buttonClasses({ variant: 'primary', size: 'sm' })}
                                        >
                                            Create plan
                                        </Link>
                                    )
                                }
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Plan</TableHead>
                                    <TableHead>Price</TableHead>
                                    <TableHead>Member limit</TableHead>
                                    <TableHead>Features</TableHead>
                                    <TableHead>Assigned</TableHead>
                                    <TableHead>Order</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Actions</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {plans.map((plan) => (
                                    <TableRow key={plan.id}>
                                        <TableCell>
                                            <div className="min-w-0">
                                                <p className="font-medium text-foreground">{plan.name}</p>
                                                <p className="font-mono text-xs text-muted-foreground">
                                                    {plan.slug}
                                                    {plan.paystack_plan_code ? ` · ${plan.paystack_plan_code}` : ''}
                                                </p>
                                            </div>
                                        </TableCell>
                                        <TableCell className="font-medium tabular-money">
                                            {plan.formatted_price}
                                        </TableCell>
                                        <TableCell className="tabular-money">
                                            {plan.max_members !== null
                                                ? plan.max_members.toLocaleString()
                                                : 'Unlimited'}
                                        </TableCell>
                                        <TableCell>
                                            <div className="flex flex-wrap items-center gap-1">
                                                <Badge variant="outline">
                                                    {plan.features.length} / {totalKnownFeatures}
                                                </Badge>
                                                {plan.feature_labels.slice(0, 2).map((label) => (
                                                    <span
                                                        key={label}
                                                        className="hidden text-xs text-muted-foreground xl:inline"
                                                    >
                                                        {label}
                                                    </span>
                                                ))}
                                                {plan.feature_labels.length > 2 && (
                                                    <span className="hidden text-xs text-muted-foreground xl:inline">
                                                        +{plan.feature_labels.length - 2} more
                                                    </span>
                                                )}
                                            </div>
                                        </TableCell>
                                        <TableCell className="text-xs text-muted-foreground tabular-money">
                                            <span className="block text-foreground">
                                                {plan.families_count.toLocaleString()} families
                                            </span>
                                            {plan.plan_overrides_count > 0 && (
                                                <span className="block">
                                                    {plan.plan_overrides_count.toLocaleString()} overrides
                                                </span>
                                            )}
                                        </TableCell>
                                        <TableCell className="tabular-money text-muted-foreground">
                                            {plan.sort_order}
                                        </TableCell>
                                        <TableCell>
                                            {plan.is_active ? (
                                                <Badge variant="success">Active</Badge>
                                            ) : (
                                                <Badge variant="secondary">Inactive</Badge>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <div className="flex items-center justify-end gap-1.5">
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    loading={busyId === plan.id}
                                                    leftIcon={
                                                        plan.is_active ? (
                                                            <PowerOff className="h-3.5 w-3.5" />
                                                        ) : (
                                                            <Power className="h-3.5 w-3.5" />
                                                        )
                                                    }
                                                    onClick={() => handleToggleActive(plan)}
                                                >
                                                    {plan.is_active ? 'Deactivate' : 'Activate'}
                                                </Button>
                                                <Link
                                                    href={routes.platform.plans.edit(plan.id)}
                                                    className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                                                >
                                                    <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                                                    <span>Edit</span>
                                                </Link>
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    disabled={plan.is_assigned}
                                                    title={
                                                        plan.is_assigned
                                                            ? 'Cannot delete a plan assigned to families or overrides'
                                                            : 'Delete plan'
                                                    }
                                                    aria-label={
                                                        plan.is_assigned
                                                            ? `Cannot delete ${plan.name} because families are assigned`
                                                            : `Delete ${plan.name}`
                                                    }
                                                    className="text-destructive hover:bg-destructive/10 hover:text-destructive disabled:text-muted-foreground"
                                                    onClick={() => setDeleteTarget(plan)}
                                                >
                                                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                                                </Button>
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <ConfirmDialog
                open={deleteTarget !== null}
                onClose={() => setDeleteTarget(null)}
                onConfirm={confirmDelete}
                loading={deleting}
                destructive
                title="Delete plan"
                confirmLabel="Delete plan"
                description={
                    deleteTarget
                        ? `Permanently delete "${deleteTarget.name}" (${deleteTarget.slug})? This cannot be undone.`
                        : undefined
                }
            />
        </PlatformLayout>
    );
}
