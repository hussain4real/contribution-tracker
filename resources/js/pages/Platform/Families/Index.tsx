import { Link, router } from '@inertiajs/react';
import { Building2, Eye, Search, ShieldAlert, X } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import {
    Badge,
    Button,
    buttonClasses,
    Card,
    CardContent,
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
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';
import { formatDate } from '@/lib/utils';
import type { Paginated } from '@/types';

interface FamilyListItem {
    id: number;
    name: string;
    slug: string;
    owner_name: string | null;
    plan_name: string | null;
    plan_override_id: number | null;
    subscription_status: string;
    currency: string;
    due_day: number;
    members_count: number;
    status: string;
    is_suspended: boolean;
    is_archived: boolean;
    is_on_legal_hold: boolean;
    suspended_at: string | null;
    archived_at: string | null;
    trial_ends_at: string | null;
    created_at: string;
}

interface FamilyFilters {
    search: string;
    status: string;
    suspended: string;
    plan: string;
}

interface PlanOption {
    id: number;
    name: string;
    slug: string;
    is_active: boolean;
}

interface FamiliesIndexProps {
    families: Paginated<FamilyListItem>;
    filters: FamilyFilters;
    plans: PlanOption[];
}

function statusBadge(family: FamilyListItem) {
    if (family.is_on_legal_hold) {
        return (
            <Badge variant="warning" icon={<ShieldAlert className="h-3 w-3" />}>
                Legal Hold
            </Badge>
        );
    }
    if (family.is_archived) {
        return <Badge variant="secondary">Archived</Badge>;
    }
    if (family.is_suspended) {
        return <Badge variant="destructive">Suspended</Badge>;
    }
    return <Badge variant="success">Active</Badge>;
}

function subscriptionLabel(status: string): string {
    if (!status) return '—';
    return status
        .split('_')
        .map((part) => (part ? part[0].toUpperCase() + part.slice(1) : part))
        .join(' ');
}

export default function FamiliesIndex({ families, filters, plans }: FamiliesIndexProps) {
    const [search, setSearch] = useState(filters.search);
    const [status, setStatus] = useState(filters.status);
    const [suspended, setSuspended] = useState(filters.suspended);
    const [plan, setPlan] = useState(filters.plan);

    const hasFilters = Boolean(filters.search || filters.status || filters.suspended || filters.plan);

    const applyFilters = (event: FormEvent) => {
        event.preventDefault();
        router.get(
            routes.withQuery(routes.platform.families.index(), {
                search: search.trim(),
                status,
                suspended,
                plan,
            }),
            {},
            { preserveState: true, preserveScroll: true, replace: true },
        );
    };

    const resetFilters = () => {
        setSearch('');
        setStatus('');
        setSuspended('');
        setPlan('');
        router.get(routes.platform.families.index(), {}, { preserveState: true, preserveScroll: true, replace: true });
    };

    return (
        <PlatformLayout title="Families">
            <PageHeader
                title="Families"
                description="Browse workspaces, filter by lifecycle status or effective plan, and manage overrides or compliance holds."
                badge={<Badge variant="secondary">{families.total.toLocaleString()} total</Badge>}
            />

            <Card className="mb-6">
                <CardContent className="p-4 sm:p-5">
                    <form onSubmit={applyFilters} className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <div className="space-y-1.5 lg:col-span-2">
                            <Label htmlFor="family-search">Search</Label>
                            <div className="relative">
                                <Search
                                    className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                <Input
                                    id="family-search"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    placeholder="Family name, slug, or owner..."
                                    className="pl-9"
                                />
                            </div>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="family-status">Status</Label>
                            <Select id="family-status" value={status} onChange={(e) => setStatus(e.target.value)}>
                                <option value="">All statuses</option>
                                <option value="active">Active</option>
                                <option value="suspended">Suspended</option>
                                <option value="archived">Archived</option>
                                <option value="legal_hold">Legal Hold</option>
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="family-plan">Plan</Label>
                            <Select id="family-plan" value={plan} onChange={(e) => setPlan(e.target.value)}>
                                <option value="">All plans</option>
                                {plans.map((p) => (
                                    <option key={p.id} value={p.slug}>
                                        {p.name}
                                        {!p.is_active ? ' (Inactive)' : ''}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="family-suspended">Suspended</Label>
                            <Select
                                id="family-suspended"
                                value={suspended}
                                onChange={(e) => setSuspended(e.target.value)}
                            >
                                <option value="">Any</option>
                                <option value="1">Suspended only</option>
                                <option value="0">Not suspended</option>
                            </Select>
                        </div>

                        <div className="flex flex-wrap items-center gap-2 sm:col-span-2 lg:col-span-5">
                            <Button type="submit" size="sm">
                                Apply filters
                            </Button>
                            {hasFilters && (
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    leftIcon={<X className="h-3.5 w-3.5" />}
                                    onClick={resetFilters}
                                >
                                    Clear
                                </Button>
                            )}
                        </div>
                    </form>
                </CardContent>
            </Card>

            <Card>
                <CardContent className="p-0">
                    {families.data.length === 0 ? (
                        <div className="p-6">
                            <EmptyState
                                icon={<Building2 className="h-5 w-5" />}
                                title="No families found"
                                description={
                                    hasFilters
                                        ? 'No workspaces match your current filters.'
                                        : 'Workspaces will appear here once families are created.'
                                }
                                action={
                                    hasFilters ? (
                                        <Button variant="outline" size="sm" onClick={resetFilters}>
                                            Clear filters
                                        </Button>
                                    ) : undefined
                                }
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Family</TableHead>
                                    <TableHead>Owner</TableHead>
                                    <TableHead>Plan</TableHead>
                                    <TableHead>Subscription</TableHead>
                                    <TableHead>Members</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Created</TableHead>
                                    <TableHead className="text-right">Action</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {families.data.map((family) => (
                                    <TableRow key={family.id}>
                                        <TableCell>
                                            <Link
                                                href={routes.platform.families.show(family.id)}
                                                className="group block min-w-0"
                                            >
                                                <span className="block truncate font-medium text-foreground group-hover:text-primary group-hover:underline">
                                                    {family.name}
                                                </span>
                                                <span className="block truncate text-xs text-muted-foreground">
                                                    {family.slug} · {family.currency} · Due day {family.due_day}
                                                </span>
                                            </Link>
                                        </TableCell>
                                        <TableCell className="text-sm text-foreground">
                                            {family.owner_name ?? '—'}
                                        </TableCell>
                                        <TableCell>
                                            <div className="flex flex-wrap items-center gap-1.5">
                                                <span className="text-sm font-medium text-foreground">
                                                    {family.plan_name ?? 'Default'}
                                                </span>
                                                {family.plan_override_id !== null && (
                                                    <Badge variant="info">Override</Badge>
                                                )}
                                            </div>
                                        </TableCell>
                                        <TableCell className="text-xs text-muted-foreground">
                                            {subscriptionLabel(family.subscription_status)}
                                        </TableCell>
                                        <TableCell className="tabular-money">
                                            {family.members_count.toLocaleString()}
                                        </TableCell>
                                        <TableCell>{statusBadge(family)}</TableCell>
                                        <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                                            {formatDate(family.created_at)}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <Link
                                                href={routes.platform.families.show(family.id)}
                                                className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                                            >
                                                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                                                <span>Manage</span>
                                            </Link>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <Pagination paginated={families} />
        </PlatformLayout>
    );
}
