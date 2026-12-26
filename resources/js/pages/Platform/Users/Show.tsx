import { Link, router } from '@inertiajs/react';
import {
    Building2,
    CheckCircle2,
    KeyRound,
    Mail,
    MessageCircle,
    Shield,
    ShieldAlert,
    ShieldCheck,
    UserCheck,
} from 'lucide-react';
import { useState } from 'react';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    EmptyState,
    PageHeader,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate, formatDateTime } from '@/lib/utils';

interface UserDetail {
    id: number;
    name: string;
    email: string;
    role: string;
    role_label: string;
    category_label: string | null;
    family_id: number | null;
    family_name: string | null;
    family_slug: string | null;
    current_family_id: number | null;
    current_family_name: string | null;
    current_family_slug: string | null;
    is_super_admin: boolean;
    is_active: boolean;
    is_verified: boolean;
    has_two_factor: boolean;
    whatsapp_phone: string | null;
    whatsapp_verified_at: string | null;
    email_verified_at: string | null;
    two_factor_confirmed_at: string | null;
    archived_at: string | null;
    created_at: string;
    updated_at: string;
    can_impersonate: boolean;
}

interface UserMembershipItem {
    id: number;
    family_id: number;
    family_name: string;
    family_slug: string;
    family_status: string;
    display_name: string;
    role: string;
    role_label: string;
    category_label: string | null;
    monthly_amount: number | null;
    is_active: boolean;
    archived_at: string | null;
    created_at: string;
}

interface UsersShowProps {
    user: UserDetail;
    memberships: UserMembershipItem[];
}

function familyStatusBadge(status: string) {
    switch (status) {
        case 'legal_hold':
            return <Badge variant="warning">Legal Hold</Badge>;
        case 'archived':
            return <Badge variant="secondary">Archived</Badge>;
        case 'suspended':
            return <Badge variant="destructive">Suspended</Badge>;
        default:
            return <Badge variant="success">Active</Badge>;
    }
}

export default function UsersShow({ user, memberships }: UsersShowProps) {
    const [resetOpen, setResetOpen] = useState(false);
    const [sendingReset, setSendingReset] = useState(false);
    const [impersonateOpen, setImpersonateOpen] = useState(false);
    const [impersonating, setImpersonating] = useState(false);

    const handleSendPasswordReset = () => {
        setSendingReset(true);
        router.post(
            routes.platform.users.passwordReset(user.id),
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setSendingReset(false);
                    setResetOpen(false);
                },
            },
        );
    };

    const handleImpersonate = () => {
        setImpersonating(true);
        router.post(
            routes.platform.users.impersonate(user.id),
            {},
            {
                onFinish: () => {
                    setImpersonating(false);
                    setImpersonateOpen(false);
                },
            },
        );
    };

    return (
        <PlatformLayout title={user.name}>
            <PageHeader
                backHref={routes.platform.users.index()}
                backLabel="Back to users"
                title={user.name}
                description={user.email}
                badge={
                    <div className="flex flex-wrap items-center gap-1.5">
                        {user.is_active ? (
                            <Badge variant="success">Active</Badge>
                        ) : (
                            <Badge variant="secondary">Archived</Badge>
                        )}
                        {user.is_super_admin && (
                            <Badge variant="default" icon={<Shield className="h-3 w-3" />}>
                                Super Admin
                            </Badge>
                        )}
                    </div>
                }
                actions={
                    <>
                        <Button
                            variant="outline"
                            leftIcon={<KeyRound className="h-4 w-4" />}
                            onClick={() => setResetOpen(true)}
                        >
                            Send password reset
                        </Button>
                        {user.can_impersonate && (
                            <Button
                                variant="primary"
                                leftIcon={<UserCheck className="h-4 w-4" />}
                                onClick={() => setImpersonateOpen(true)}
                            >
                                Impersonate user
                            </Button>
                        )}
                    </>
                }
            />

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle>Account Details</CardTitle>
                        <CardDescription>Profile metadata and workspace assignment.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <dl className="divide-y divide-border/70 text-sm">
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">User ID</dt>
                                <dd className="font-mono text-xs text-foreground">#{user.id}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Default role</dt>
                                <dd className="font-medium text-foreground">{user.role_label}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Member category</dt>
                                <dd className="text-foreground">{user.category_label ?? '—'}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Primary family</dt>
                                <dd>
                                    {user.family_id && user.family_name ? (
                                        <Link
                                            href={routes.platform.families.show(user.family_id)}
                                            className="font-medium text-primary hover:underline"
                                        >
                                            {user.family_name}
                                        </Link>
                                    ) : (
                                        <span className="text-muted-foreground">—</span>
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Active family</dt>
                                <dd>
                                    {user.current_family_id && user.current_family_name ? (
                                        <Link
                                            href={routes.platform.families.show(user.current_family_id)}
                                            className="font-medium text-primary hover:underline"
                                        >
                                            {user.current_family_name}
                                        </Link>
                                    ) : (
                                        <span className="text-muted-foreground">—</span>
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Joined</dt>
                                <dd className="text-foreground">{formatDateTime(user.created_at)}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Last updated</dt>
                                <dd className="text-foreground">{formatDateTime(user.updated_at)}</dd>
                            </div>
                            {user.archived_at && (
                                <div className="flex items-start justify-between gap-4 py-2.5">
                                    <dt className="text-muted-foreground">Archived at</dt>
                                    <dd className="text-foreground">{formatDateTime(user.archived_at)}</dd>
                                </div>
                            )}
                        </dl>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Verification &amp; Security</CardTitle>
                        <CardDescription>Email, two-factor authentication, and WhatsApp verification.</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="flex items-start justify-between gap-3 rounded-lg border border-border bg-muted/30 p-4">
                            <div className="flex items-start gap-3">
                                <Mail className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                                <div>
                                    <p className="text-sm font-medium text-foreground">Email verification</p>
                                    <p className="text-xs text-muted-foreground">
                                        {user.email_verified_at
                                            ? `Verified ${formatDateTime(user.email_verified_at)}`
                                            : 'Email address has not been verified yet.'}
                                    </p>
                                </div>
                            </div>
                            {user.is_verified ? (
                                <Badge variant="success" icon={<CheckCircle2 className="h-3 w-3" />}>
                                    Verified
                                </Badge>
                            ) : (
                                <Badge variant="warning">Unverified</Badge>
                            )}
                        </div>

                        <div className="flex items-start justify-between gap-3 rounded-lg border border-border bg-muted/30 p-4">
                            <div className="flex items-start gap-3">
                                {user.has_two_factor ? (
                                    <ShieldCheck
                                        className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400"
                                        aria-hidden="true"
                                    />
                                ) : (
                                    <ShieldAlert
                                        className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground"
                                        aria-hidden="true"
                                    />
                                )}
                                <div>
                                    <p className="text-sm font-medium text-foreground">Two-factor authentication</p>
                                    <p className="text-xs text-muted-foreground">
                                        {user.two_factor_confirmed_at
                                            ? `Confirmed ${formatDateTime(user.two_factor_confirmed_at)}`
                                            : '2FA is not enabled on this account.'}
                                    </p>
                                </div>
                            </div>
                            {user.has_two_factor ? (
                                <Badge variant="success">Enabled</Badge>
                            ) : (
                                <Badge variant="secondary">Disabled</Badge>
                            )}
                        </div>

                        <div className="flex items-start justify-between gap-3 rounded-lg border border-border bg-muted/30 p-4">
                            <div className="flex items-start gap-3">
                                <MessageCircle
                                    className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                <div>
                                    <p className="text-sm font-medium text-foreground">WhatsApp</p>
                                    <p className="text-xs text-muted-foreground">
                                        {user.whatsapp_phone ? (
                                            <>
                                                <span className="font-mono">{user.whatsapp_phone}</span>
                                                {user.whatsapp_verified_at
                                                    ? ` · Verified ${formatDateTime(user.whatsapp_verified_at)}`
                                                    : ' · Pending verification'}
                                            </>
                                        ) : (
                                            'No WhatsApp phone linked.'
                                        )}
                                    </p>
                                </div>
                            </div>
                            {user.whatsapp_verified_at ? (
                                <Badge variant="success">Verified</Badge>
                            ) : user.whatsapp_phone ? (
                                <Badge variant="warning">Pending</Badge>
                            ) : (
                                <Badge variant="outline">Not linked</Badge>
                            )}
                        </div>
                    </CardContent>
                </Card>
            </div>

            <Card className="mt-6">
                <CardHeader>
                    <CardTitle>Family Memberships</CardTitle>
                    <CardDescription>
                        All workspace memberships associated with this user ({memberships.length}).
                    </CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                    {memberships.length === 0 ? (
                        <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                            <EmptyState
                                icon={<Building2 className="h-5 w-5" />}
                                title="No family memberships"
                                description="This user does not belong to any family workspaces yet."
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Family</TableHead>
                                    <TableHead>Workspace status</TableHead>
                                    <TableHead>Display name</TableHead>
                                    <TableHead>Role</TableHead>
                                    <TableHead>Category</TableHead>
                                    <TableHead className="text-right">Monthly due</TableHead>
                                    <TableHead>Membership</TableHead>
                                    <TableHead className="text-right">Joined</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {memberships.map((m) => (
                                    <TableRow key={m.id}>
                                        <TableCell>
                                            <Link
                                                href={routes.platform.families.show(m.family_id)}
                                                className="font-medium text-foreground hover:text-primary hover:underline"
                                            >
                                                {m.family_name || `Family #${m.family_id}`}
                                            </Link>
                                            {m.family_slug && (
                                                <span className="block text-xs text-muted-foreground">
                                                    {m.family_slug}
                                                </span>
                                            )}
                                        </TableCell>
                                        <TableCell>{familyStatusBadge(m.family_status)}</TableCell>
                                        <TableCell className="text-sm text-foreground">
                                            {m.display_name || '—'}
                                        </TableCell>
                                        <TableCell className="text-sm text-foreground">{m.role_label}</TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {m.category_label ?? '—'}
                                        </TableCell>
                                        <TableCell className="text-right text-sm tabular-money">
                                            {m.monthly_amount !== null ? formatCurrency(m.monthly_amount) : '—'}
                                        </TableCell>
                                        <TableCell>
                                            {m.is_active ? (
                                                <Badge variant="success">Active</Badge>
                                            ) : (
                                                <Badge variant="secondary">Archived</Badge>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                                            {formatDate(m.created_at)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <ConfirmDialog
                open={resetOpen}
                onClose={() => setResetOpen(false)}
                onConfirm={handleSendPasswordReset}
                loading={sendingReset}
                title="Send password reset email"
                confirmLabel="Send reset link"
                description={`Send a password reset link to ${user.email}.`}
            >
                <p className="text-sm text-muted-foreground">
                    The user will receive an email with a link to choose a new password. Their existing password remains
                    valid until they complete the reset.
                </p>
            </ConfirmDialog>

            <ConfirmDialog
                open={impersonateOpen}
                onClose={() => setImpersonateOpen(false)}
                onConfirm={handleImpersonate}
                loading={impersonating}
                title="Impersonate user"
                confirmLabel="Start impersonating"
                description={`Sign in temporarily as ${user.name} (${user.email})?`}
            >
                <p className="text-sm text-muted-foreground">
                    You will be redirected to their workspace home page. Actions taken during impersonation affect their
                    account. Use the banner at the top of the screen to stop impersonating and return here.
                </p>
            </ConfirmDialog>
        </PlatformLayout>
    );
}
