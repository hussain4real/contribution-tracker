import { Link, router } from '@inertiajs/react';
import { CheckCircle2, Eye, Search, Shield, ShieldCheck, UserCheck, Users, X } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import {
    Badge,
    Button,
    buttonClasses,
    Card,
    CardContent,
    ConfirmDialog,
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

interface UserListItem {
    id: number;
    name: string;
    email: string;
    role: string;
    role_label: string;
    category_label: string | null;
    family_id: number | null;
    family_name: string | null;
    family_slug: string | null;
    is_super_admin: boolean;
    is_active: boolean;
    is_verified: boolean;
    has_two_factor: boolean;
    whatsapp_phone: string | null;
    whatsapp_verified_at: string | null;
    email_verified_at: string | null;
    archived_at: string | null;
    created_at: string;
    can_impersonate: boolean;
}

interface UserFilters {
    search: string;
    role: string;
    active: string;
    super_admin: string;
}

interface SelectOption {
    value: string;
    label: string;
}

interface UsersIndexProps {
    users: Paginated<UserListItem>;
    filters: UserFilters;
    roles: SelectOption[];
}

export default function UsersIndex({ users, filters, roles }: UsersIndexProps) {
    const [search, setSearch] = useState(filters.search);
    const [role, setRole] = useState(filters.role);
    const [active, setActive] = useState(filters.active);
    const [superAdmin, setSuperAdmin] = useState(filters.super_admin);
    const [impersonateTarget, setImpersonateTarget] = useState<UserListItem | null>(null);
    const [impersonating, setImpersonating] = useState(false);

    const hasFilters = Boolean(filters.search || filters.role || filters.active || filters.super_admin);

    const applyFilters = (event: FormEvent) => {
        event.preventDefault();
        router.get(
            routes.withQuery(routes.platform.users.index(), {
                search: search.trim(),
                role,
                active,
                super_admin: superAdmin,
            }),
            {},
            { preserveState: true, preserveScroll: true, replace: true },
        );
    };

    const resetFilters = () => {
        setSearch('');
        setRole('');
        setActive('');
        setSuperAdmin('');
        router.get(routes.platform.users.index(), {}, { preserveState: true, preserveScroll: true, replace: true });
    };

    const confirmImpersonate = () => {
        if (!impersonateTarget) return;
        setImpersonating(true);
        router.post(
            routes.platform.users.impersonate(impersonateTarget.id),
            {},
            {
                onFinish: () => {
                    setImpersonating(false);
                    setImpersonateTarget(null);
                },
            },
        );
    };

    return (
        <PlatformLayout title="Users">
            <PageHeader
                title="Users"
                description="Inspect user accounts across all families, check verification and 2FA status, or impersonate a member for support."
                badge={<Badge variant="secondary">{users.total.toLocaleString()} total</Badge>}
            />

            <Card className="mb-6">
                <CardContent className="p-4 sm:p-5">
                    <form onSubmit={applyFilters} className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <div className="space-y-1.5 lg:col-span-2">
                            <Label htmlFor="user-search">Search</Label>
                            <div className="relative">
                                <Search
                                    className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                <Input
                                    id="user-search"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    placeholder="Name, email, or family name..."
                                    className="pl-9"
                                />
                            </div>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="user-role">Role</Label>
                            <Select id="user-role" value={role} onChange={(e) => setRole(e.target.value)}>
                                <option value="">All roles</option>
                                {roles.map((opt) => (
                                    <option key={opt.value} value={opt.value}>
                                        {opt.label}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="user-active">Account status</Label>
                            <Select id="user-active" value={active} onChange={(e) => setActive(e.target.value)}>
                                <option value="">All statuses</option>
                                <option value="1">Active</option>
                                <option value="0">Archived</option>
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="user-super">Platform admin</Label>
                            <Select id="user-super" value={superAdmin} onChange={(e) => setSuperAdmin(e.target.value)}>
                                <option value="">All users</option>
                                <option value="1">Super admins only</option>
                                <option value="0">Non-admins only</option>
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
                    {users.data.length === 0 ? (
                        <div className="p-6">
                            <EmptyState
                                icon={<Users className="h-5 w-5" />}
                                title="No users found"
                                description={
                                    hasFilters
                                        ? 'No accounts match your current filters. Try clearing or broadening them.'
                                        : 'User accounts will appear here once people register.'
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
                                    <TableHead>User</TableHead>
                                    <TableHead>Family</TableHead>
                                    <TableHead>Role</TableHead>
                                    <TableHead>Status &amp; Security</TableHead>
                                    <TableHead>Joined</TableHead>
                                    <TableHead className="text-right">Actions</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {users.data.map((user) => (
                                    <TableRow key={user.id}>
                                        <TableCell>
                                            <Link
                                                href={routes.platform.users.show(user.id)}
                                                className="group block min-w-0"
                                            >
                                                <div className="flex items-center gap-2">
                                                    <span className="truncate font-medium text-foreground group-hover:text-primary group-hover:underline">
                                                        {user.name}
                                                    </span>
                                                    {user.is_super_admin && (
                                                        <Badge variant="default" icon={<Shield className="h-3 w-3" />}>
                                                            Super Admin
                                                        </Badge>
                                                    )}
                                                </div>
                                                <span className="block truncate text-xs text-muted-foreground">
                                                    {user.email}
                                                </span>
                                            </Link>
                                        </TableCell>
                                        <TableCell>
                                            {user.family_id && user.family_name ? (
                                                <Link
                                                    href={routes.platform.families.show(user.family_id)}
                                                    className="text-sm font-medium text-foreground hover:text-primary hover:underline"
                                                >
                                                    {user.family_name}
                                                </Link>
                                            ) : (
                                                <span className="text-xs text-muted-foreground">—</span>
                                            )}
                                        </TableCell>
                                        <TableCell>
                                            <div className="flex flex-col gap-0.5">
                                                <span className="text-sm text-foreground">{user.role_label}</span>
                                                {user.category_label && (
                                                    <span className="text-xs text-muted-foreground">
                                                        {user.category_label}
                                                    </span>
                                                )}
                                            </div>
                                        </TableCell>
                                        <TableCell>
                                            <div className="flex flex-wrap items-center gap-1.5">
                                                {user.is_active ? (
                                                    <Badge variant="success">Active</Badge>
                                                ) : (
                                                    <Badge variant="secondary">Archived</Badge>
                                                )}
                                                {user.is_verified ? (
                                                    <Badge variant="info" icon={<CheckCircle2 className="h-3 w-3" />}>
                                                        Verified
                                                    </Badge>
                                                ) : (
                                                    <Badge variant="warning">Unverified</Badge>
                                                )}
                                                {user.has_two_factor && (
                                                    <Badge variant="outline" icon={<ShieldCheck className="h-3 w-3" />}>
                                                        2FA
                                                    </Badge>
                                                )}
                                            </div>
                                        </TableCell>
                                        <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                                            {formatDate(user.created_at)}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <div className="flex items-center justify-end gap-1.5">
                                                {user.can_impersonate && (
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        leftIcon={<UserCheck className="h-3.5 w-3.5" />}
                                                        onClick={() => setImpersonateTarget(user)}
                                                    >
                                                        Impersonate
                                                    </Button>
                                                )}
                                                <Link
                                                    href={routes.platform.users.show(user.id)}
                                                    className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                                                >
                                                    <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                                                    <span>View</span>
                                                </Link>
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <Pagination paginated={users} />

            <ConfirmDialog
                open={impersonateTarget !== null}
                onClose={() => setImpersonateTarget(null)}
                onConfirm={confirmImpersonate}
                loading={impersonating}
                title="Impersonate user"
                confirmLabel="Start impersonating"
                description={
                    impersonateTarget
                        ? `You are about to sign in as ${impersonateTarget.name} (${impersonateTarget.email}).`
                        : undefined
                }
            >
                <p className="text-sm text-muted-foreground">
                    Actions performed while impersonating affect this user&apos;s workspace directly. You can return to
                    your platform admin account at any time using the banner at the top of the screen.
                </p>
            </ConfirmDialog>
        </PlatformLayout>
    );
}
