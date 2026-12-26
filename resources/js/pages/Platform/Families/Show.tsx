import { Link, router, useForm } from '@inertiajs/react';
import {
    Archive,
    ArchiveRestore,
    Ban,
    CheckCircle2,
    CreditCard,
    Lock,
    Percent,
    Receipt,
    Scale,
    ShieldAlert,
    Unlock,
    Users,
    Wallet,
} from 'lucide-react';
import { useState, type FormEvent } from 'react';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    Dialog,
    EmptyState,
    Label,
    PageHeader,
    Select,
    StatCard,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Textarea,
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';
import { formatDate, formatDateTime } from '@/lib/utils';

interface FamilyDetail {
    id: number;
    name: string;
    slug: string;
    currency: string;
    due_day: number;
    owner_id: number | null;
    owner_name: string | null;
    subscription_status: string;
    current_period_end: string | null;
    platform_plan_id: number | null;
    platform_plan_name: string | null;
    platform_plan_override_id: number | null;
    platform_plan_override_name: string | null;
    effective_plan_name: string | null;
    trial_started_at: string | null;
    trial_ends_at: string | null;
    max_members: number | null;
    status: string;
    is_suspended: boolean;
    is_archived: boolean;
    is_on_legal_hold: boolean;
    suspended_at: string | null;
    archived_at: string | null;
    archive_reason: string | null;
    purge_after: string | null;
    legal_hold_at: string | null;
    legal_hold_reason: string | null;
    created_at: string;
    updated_at: string;
}

interface FamilySummary {
    total_contributions: number;
    total_collected: number;
    formatted_collected: string;
    total_expected: number;
    formatted_expected: string;
    collection_rate: number;
    active_members: number;
    archived_members: number;
}

interface TrialInfo {
    active: boolean;
    ends_at: string;
    fallback_plan: string;
}

interface Entitlements {
    plan: {
        id: number;
        name: string;
        slug: string;
    } | null;
    features: string[];
    max_members: number | null;
    inactive: boolean;
    configured: boolean;
    effective_slug: string | null;
    trial: TrialInfo | null;
}

interface PlanOption {
    id: number;
    name: string;
    slug: string;
    is_active: boolean;
}

interface FamilyCategoryItem {
    id: number;
    name: string;
    monthly_amount: number;
    formatted_amount: string;
}

interface FamilyMemberItem {
    id: number;
    user_id: number;
    name: string;
    email: string;
    role: string;
    role_label: string;
    category_label: string | null;
    is_active: boolean;
    archived_at: string | null;
}

interface FamiliesShowProps {
    family: FamilyDetail;
    summary: FamilySummary;
    entitlements: Entitlements;
    activePlans: PlanOption[];
    categories: FamilyCategoryItem[];
    members: FamilyMemberItem[];
}

function statusBadge(family: FamilyDetail) {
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

function formatFeatureKey(key: string): string {
    return key
        .split('_')
        .map((part) => (part ? part[0].toUpperCase() + part.slice(1) : part))
        .join(' ');
}

export default function FamiliesShow({
    family,
    summary,
    entitlements,
    activePlans,
    categories,
    members,
}: FamiliesShowProps) {
    const [suspendOpen, setSuspendOpen] = useState(false);
    const [suspendBusy, setSuspendBusy] = useState(false);
    const [restoreOpen, setRestoreOpen] = useState(false);
    const [restoreBusy, setRestoreBusy] = useState(false);
    const [releaseHoldOpen, setReleaseHoldOpen] = useState(false);
    const [releaseHoldBusy, setReleaseHoldBusy] = useState(false);
    const [archiveOpen, setArchiveOpen] = useState(false);
    const [legalHoldOpen, setLegalHoldOpen] = useState(false);

    const planForm = useForm({
        plan: family.platform_plan_override_id ? String(family.platform_plan_override_id) : 'subscription',
    });

    const archiveForm = useForm({
        reason: '',
    });

    const legalHoldForm = useForm({
        reason: '',
    });

    const submitPlanOverride = (event: FormEvent) => {
        event.preventDefault();
        planForm.patch(routes.platform.families.planOverride(family.id), {
            preserveScroll: true,
        });
    };

    const handleSuspendToggle = () => {
        setSuspendBusy(true);
        const url = family.is_suspended
            ? routes.platform.families.unsuspend(family.id)
            : routes.platform.families.suspend(family.id);
        router.post(
            url,
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setSuspendBusy(false);
                    setSuspendOpen(false);
                },
            },
        );
    };

    const submitArchive = (event: FormEvent) => {
        event.preventDefault();
        archiveForm.post(routes.platform.families.archive(family.id), {
            preserveScroll: true,
            onSuccess: () => {
                setArchiveOpen(false);
                archiveForm.reset();
            },
        });
    };

    const handleRestore = () => {
        setRestoreBusy(true);
        router.post(
            routes.platform.families.restore(family.id),
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setRestoreBusy(false);
                    setRestoreOpen(false);
                },
            },
        );
    };

    const submitLegalHold = (event: FormEvent) => {
        event.preventDefault();
        legalHoldForm.post(routes.platform.families.legalHoldPlace(family.id), {
            preserveScroll: true,
            onSuccess: () => {
                setLegalHoldOpen(false);
                legalHoldForm.reset();
            },
        });
    };

    const handleReleaseLegalHold = () => {
        setReleaseHoldBusy(true);
        router.delete(routes.platform.families.legalHoldRelease(family.id), {
            preserveScroll: true,
            onFinish: () => {
                setReleaseHoldBusy(false);
                setReleaseHoldOpen(false);
            },
        });
    };

    return (
        <PlatformLayout title={family.name}>
            <PageHeader
                backHref={routes.platform.families.index()}
                backLabel="Back to families"
                title={family.name}
                description={`${family.slug} · ${family.currency} · Due day ${family.due_day}`}
                badge={statusBadge(family)}
            />

            <div className="space-y-3">
                {family.is_on_legal_hold && (
                    <Alert variant="warning" title="Legal hold is active">
                        <p>
                            {family.legal_hold_reason || 'This workspace is frozen under a legal hold.'}
                            {family.legal_hold_at && (
                                <span className="ml-1 opacity-80">(Placed {formatDateTime(family.legal_hold_at)})</span>
                            )}
                        </p>
                    </Alert>
                )}
                {family.is_archived && (
                    <Alert variant="info" title="Workspace archived">
                        <p>
                            {family.archive_reason || 'This family has been archived.'}
                            {family.archived_at && ` · Archived ${formatDateTime(family.archived_at)}`}
                            {family.purge_after && ` · Scheduled purge after ${formatDate(family.purge_after)}`}
                        </p>
                    </Alert>
                )}
                {family.is_suspended && (
                    <Alert variant="destructive" title="Workspace suspended">
                        <p>
                            Member access is currently blocked.
                            {family.suspended_at && ` Suspended ${formatDateTime(family.suspended_at)}.`}
                        </p>
                    </Alert>
                )}
            </div>

            <section
                aria-label="Family financial summary"
                className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4"
            >
                <StatCard
                    label="Total Collected"
                    value={summary.formatted_collected}
                    description={`of ${summary.formatted_expected} expected`}
                    icon={<Wallet className="h-4 w-4" />}
                    tone="success"
                />
                <StatCard
                    label="Collection Rate"
                    value={`${summary.collection_rate.toFixed(1)}%`}
                    description="Collected vs expected total"
                    icon={<Percent className="h-4 w-4" />}
                    tone="info"
                />
                <StatCard
                    label="Contributions"
                    value={summary.total_contributions.toLocaleString()}
                    description="Total contribution rows"
                    icon={<Receipt className="h-4 w-4" />}
                />
                <StatCard
                    label="Members"
                    value={summary.active_members.toLocaleString()}
                    description={`${summary.archived_members.toLocaleString()} archived`}
                    icon={<Users className="h-4 w-4" />}
                />
            </section>

            <div className="mt-6 grid grid-cols-1 gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <CreditCard className="h-4 w-4 text-primary" aria-hidden="true" />
                            <span>Plan &amp; Entitlements</span>
                        </CardTitle>
                        <CardDescription>
                            Inspect resolved entitlements or override the workspace plan independently of billing.
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-5">
                        <dl className="divide-y divide-border/70 text-sm">
                            <div className="flex items-start justify-between gap-4 py-2">
                                <dt className="text-muted-foreground">Owner</dt>
                                <dd className="text-foreground">
                                    {family.owner_id && family.owner_name ? (
                                        <Link
                                            href={routes.platform.users.show(family.owner_id)}
                                            className="font-medium text-primary hover:underline"
                                        >
                                            {family.owner_name}
                                        </Link>
                                    ) : (
                                        '—'
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2">
                                <dt className="text-muted-foreground">Subscription plan</dt>
                                <dd className="font-medium text-foreground">{family.platform_plan_name ?? 'None'}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2">
                                <dt className="text-muted-foreground">Plan override</dt>
                                <dd className="font-medium text-foreground">
                                    {family.platform_plan_override_name ? (
                                        <Badge variant="info">{family.platform_plan_override_name}</Badge>
                                    ) : (
                                        <span className="text-muted-foreground">Follows subscription</span>
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2">
                                <dt className="text-muted-foreground">Effective plan</dt>
                                <dd className="font-medium text-foreground">
                                    {family.effective_plan_name ?? entitlements.effective_slug ?? 'None'}
                                    {entitlements.inactive && (
                                        <Badge variant="destructive" className="ml-2">
                                            Inactive
                                        </Badge>
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2">
                                <dt className="text-muted-foreground">Subscription status</dt>
                                <dd className="capitalize text-foreground">
                                    {family.subscription_status ? family.subscription_status.replace(/_/g, ' ') : '—'}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2">
                                <dt className="text-muted-foreground">Member limit</dt>
                                <dd className="tabular-money text-foreground">
                                    {entitlements.max_members !== null
                                        ? entitlements.max_members.toLocaleString()
                                        : 'Unlimited'}
                                </dd>
                            </div>
                            {entitlements.trial && (
                                <div className="flex items-start justify-between gap-4 py-2">
                                    <dt className="text-muted-foreground">Trial</dt>
                                    <dd className="text-right text-foreground">
                                        {entitlements.trial.active ? (
                                            <Badge variant="info">
                                                Active until {formatDate(entitlements.trial.ends_at)}
                                            </Badge>
                                        ) : (
                                            <span className="text-xs text-muted-foreground">
                                                Ended {formatDate(entitlements.trial.ends_at)} (fallback:{' '}
                                                {entitlements.trial.fallback_plan})
                                            </span>
                                        )}
                                    </dd>
                                </div>
                            )}
                            {family.current_period_end && (
                                <div className="flex items-start justify-between gap-4 py-2">
                                    <dt className="text-muted-foreground">Current period ends</dt>
                                    <dd className="text-foreground">{formatDate(family.current_period_end)}</dd>
                                </div>
                            )}
                        </dl>

                        <form
                            onSubmit={submitPlanOverride}
                            className="space-y-3 rounded-lg border border-border bg-muted/20 p-4"
                        >
                            <div className="space-y-1.5">
                                <Label htmlFor="plan-override-select">Override plan</Label>
                                <div className="flex flex-col gap-2 sm:flex-row">
                                    <Select
                                        id="plan-override-select"
                                        value={planForm.data.plan}
                                        onChange={(e) => planForm.setData('plan', e.target.value)}
                                        invalid={Boolean(planForm.errors.plan)}
                                    >
                                        <option value="subscription">Follow subscription (clear override)</option>
                                        {activePlans.map((p) => (
                                            <option key={p.id} value={String(p.id)}>
                                                {p.name}
                                            </option>
                                        ))}
                                    </Select>
                                    <Button type="submit" loading={planForm.processing}>
                                        Save plan
                                    </Button>
                                </div>
                                {planForm.errors.plan && (
                                    <p className="text-xs text-destructive">{planForm.errors.plan}</p>
                                )}
                            </div>
                        </form>

                        <div className="space-y-2">
                            <p className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
                                Effective features ({entitlements.features.length})
                            </p>
                            {entitlements.features.length === 0 ? (
                                <p className="text-xs text-muted-foreground">No features enabled.</p>
                            ) : (
                                <div className="flex flex-wrap gap-1.5">
                                    {entitlements.features.map((feat) => (
                                        <Badge key={feat} variant="outline">
                                            {formatFeatureKey(feat)}
                                        </Badge>
                                    ))}
                                </div>
                            )}
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <Scale className="h-4 w-4 text-primary" aria-hidden="true" />
                            <span>Lifecycle &amp; Compliance Controls</span>
                        </CardTitle>
                        <CardDescription>
                            All lifecycle actions are audited. Created {formatDateTime(family.created_at)}.
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="flex flex-col justify-between gap-3 rounded-lg border border-border p-4 sm:flex-row sm:items-center">
                            <div>
                                <p className="text-sm font-medium text-foreground">
                                    {family.is_suspended ? 'Unsuspend workspace' : 'Suspend workspace'}
                                </p>
                                <p className="text-xs text-muted-foreground">
                                    {family.is_suspended
                                        ? 'Restore access for members immediately.'
                                        : 'Temporarily block member access without archiving data.'}
                                </p>
                            </div>
                            <Button
                                variant={family.is_suspended ? 'primary' : 'destructive'}
                                size="sm"
                                leftIcon={
                                    family.is_suspended ? (
                                        <CheckCircle2 className="h-3.5 w-3.5" />
                                    ) : (
                                        <Ban className="h-3.5 w-3.5" />
                                    )
                                }
                                onClick={() => setSuspendOpen(true)}
                            >
                                {family.is_suspended ? 'Unsuspend' : 'Suspend'}
                            </Button>
                        </div>

                        <div className="flex flex-col justify-between gap-3 rounded-lg border border-border p-4 sm:flex-row sm:items-center">
                            <div>
                                <p className="text-sm font-medium text-foreground">
                                    {family.is_archived ? 'Restore archived family' : 'Archive family'}
                                </p>
                                <p className="text-xs text-muted-foreground">
                                    {family.is_archived
                                        ? 'Reactivate the workspace and cancel the purge schedule.'
                                        : 'Deactivate workspace and start the retention countdown.'}
                                </p>
                            </div>
                            {family.is_archived ? (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    leftIcon={<ArchiveRestore className="h-3.5 w-3.5" />}
                                    onClick={() => setRestoreOpen(true)}
                                >
                                    Restore
                                </Button>
                            ) : (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    leftIcon={<Archive className="h-3.5 w-3.5" />}
                                    onClick={() => setArchiveOpen(true)}
                                >
                                    Archive
                                </Button>
                            )}
                        </div>

                        <div className="flex flex-col justify-between gap-3 rounded-lg border border-border p-4 sm:flex-row sm:items-center">
                            <div>
                                <p className="text-sm font-medium text-foreground">Legal hold</p>
                                <p className="text-xs text-muted-foreground">
                                    {family.is_on_legal_hold
                                        ? 'Releasing allows normal retention and purge rules to resume.'
                                        : family.is_archived
                                          ? 'Prevent automatic purging while retaining records for review.'
                                          : 'Archive the family first before placing a legal hold.'}
                                </p>
                            </div>
                            {family.is_on_legal_hold ? (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    leftIcon={<Unlock className="h-3.5 w-3.5" />}
                                    onClick={() => setReleaseHoldOpen(true)}
                                >
                                    Release hold
                                </Button>
                            ) : (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    disabled={!family.is_archived}
                                    leftIcon={<Lock className="h-3.5 w-3.5" />}
                                    onClick={() => setLegalHoldOpen(true)}
                                >
                                    Place hold
                                </Button>
                            )}
                        </div>
                    </CardContent>
                </Card>
            </div>

            <div className="mt-6 grid grid-cols-1 gap-6 xl:grid-cols-3">
                <Card className="xl:col-span-1">
                    <CardHeader>
                        <CardTitle>Contribution Categories</CardTitle>
                        <CardDescription>{categories.length} configured tiers.</CardDescription>
                    </CardHeader>
                    <CardContent className="p-0">
                        {categories.length === 0 ? (
                            <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                                <EmptyState
                                    title="No categories"
                                    description="This family has not configured custom categories yet."
                                />
                            </div>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Category</TableHead>
                                        <TableHead className="text-right">Monthly due</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {categories.map((cat) => (
                                        <TableRow key={cat.id}>
                                            <TableCell className="font-medium text-foreground">{cat.name}</TableCell>
                                            <TableCell className="text-right tabular-money">
                                                {cat.formatted_amount}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>

                <Card className="xl:col-span-2">
                    <CardHeader>
                        <CardTitle>Members</CardTitle>
                        <CardDescription>{members.length} total memberships in this family workspace.</CardDescription>
                    </CardHeader>
                    <CardContent className="p-0">
                        {members.length === 0 ? (
                            <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                                <EmptyState
                                    icon={<Users className="h-5 w-5" />}
                                    title="No members"
                                    description="No members have been added to this workspace."
                                />
                            </div>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Member</TableHead>
                                        <TableHead>Role</TableHead>
                                        <TableHead>Category</TableHead>
                                        <TableHead>Status</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {members.map((member) => (
                                        <TableRow key={member.id}>
                                            <TableCell>
                                                <Link
                                                    href={routes.platform.users.show(member.user_id)}
                                                    className="group block min-w-0"
                                                >
                                                    <span className="block truncate font-medium text-foreground group-hover:text-primary group-hover:underline">
                                                        {member.name}
                                                    </span>
                                                    <span className="block truncate text-xs text-muted-foreground">
                                                        {member.email || `User #${member.user_id}`}
                                                    </span>
                                                </Link>
                                            </TableCell>
                                            <TableCell className="text-sm text-foreground">
                                                {member.role_label}
                                            </TableCell>
                                            <TableCell className="text-sm text-muted-foreground">
                                                {member.category_label ?? '—'}
                                            </TableCell>
                                            <TableCell>
                                                {member.is_active ? (
                                                    <Badge variant="success">Active</Badge>
                                                ) : (
                                                    <Badge variant="secondary">Archived</Badge>
                                                )}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
            </div>

            <ConfirmDialog
                open={suspendOpen}
                onClose={() => setSuspendOpen(false)}
                onConfirm={handleSuspendToggle}
                loading={suspendBusy}
                destructive={!family.is_suspended}
                title={family.is_suspended ? 'Unsuspend family' : 'Suspend family'}
                confirmLabel={family.is_suspended ? 'Unsuspend' : 'Suspend family'}
                description={
                    family.is_suspended
                        ? `Allow members of "${family.name}" to access the workspace again.`
                        : `Block access to "${family.name}" for all members until unsuspended.`
                }
            />

            <ConfirmDialog
                open={restoreOpen}
                onClose={() => setRestoreOpen(false)}
                onConfirm={handleRestore}
                loading={restoreBusy}
                title="Restore family"
                confirmLabel="Restore family"
                description={`Restore "${family.name}" back to active status?`}
            />

            <ConfirmDialog
                open={releaseHoldOpen}
                onClose={() => setReleaseHoldOpen(false)}
                onConfirm={handleReleaseLegalHold}
                loading={releaseHoldBusy}
                title="Release legal hold"
                confirmLabel="Release hold"
                description={`Remove the legal hold from "${family.name}"? Normal retention rules will resume.`}
            />

            <Dialog
                open={archiveOpen}
                onClose={() => setArchiveOpen(false)}
                title="Archive family"
                description={`Archive "${family.name}" and record an optional audit reason.`}
                size="sm"
                footer={
                    <>
                        <Button
                            variant="outline"
                            onClick={() => setArchiveOpen(false)}
                            disabled={archiveForm.processing}
                        >
                            Cancel
                        </Button>
                        <Button
                            type="submit"
                            form="archive-family-form"
                            variant="destructive"
                            loading={archiveForm.processing}
                        >
                            Archive family
                        </Button>
                    </>
                }
            >
                <form id="archive-family-form" onSubmit={submitArchive} className="space-y-3">
                    <div className="space-y-1.5">
                        <Label htmlFor="archive-reason">Reason (optional)</Label>
                        <Textarea
                            id="archive-reason"
                            value={archiveForm.data.reason}
                            onChange={(e) => archiveForm.setData('reason', e.target.value)}
                            maxLength={1000}
                            placeholder="Archived by platform administrator."
                            invalid={Boolean(archiveForm.errors.reason)}
                        />
                        {archiveForm.errors.reason && (
                            <p className="text-xs text-destructive">{archiveForm.errors.reason}</p>
                        )}
                    </div>
                </form>
            </Dialog>

            <Dialog
                open={legalHoldOpen}
                onClose={() => setLegalHoldOpen(false)}
                title="Place legal hold"
                description={`Freeze "${family.name}" to prevent automatic data purging.`}
                size="sm"
                footer={
                    <>
                        <Button
                            variant="outline"
                            onClick={() => setLegalHoldOpen(false)}
                            disabled={legalHoldForm.processing}
                        >
                            Cancel
                        </Button>
                        <Button type="submit" form="legal-hold-form" loading={legalHoldForm.processing}>
                            Place legal hold
                        </Button>
                    </>
                }
            >
                <form id="legal-hold-form" onSubmit={submitLegalHold} className="space-y-3">
                    <div className="space-y-1.5">
                        <Label htmlFor="legal-hold-reason" required>
                            Reason
                        </Label>
                        <Textarea
                            id="legal-hold-reason"
                            value={legalHoldForm.data.reason}
                            onChange={(e) => legalHoldForm.setData('reason', e.target.value)}
                            maxLength={1000}
                            required
                            placeholder="Provide the compliance or investigation reference..."
                            invalid={Boolean(legalHoldForm.errors.reason)}
                        />
                        {legalHoldForm.errors.reason && (
                            <p className="text-xs text-destructive">{legalHoldForm.errors.reason}</p>
                        )}
                    </div>
                </form>
            </Dialog>
        </PlatformLayout>
    );
}
