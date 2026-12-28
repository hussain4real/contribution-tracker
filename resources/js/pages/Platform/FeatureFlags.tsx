import { router } from '@inertiajs/react';
import { Globe, Power, PowerOff, RefreshCw, ToggleRight, UserPlus, Users, X } from 'lucide-react';
import { useState } from 'react';
import { Alert, Badge, Button, Card, CardContent, EmptyState, PageHeader, Select } from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';

interface FeatureFlagUser {
    id: number;
    name: string;
    email: string;
}

interface FeatureFlagItem {
    key: string;
    name: string;
    description: string;
    active: boolean;
    status: string;
    scope: string;
    activated_count?: number;
    activated_users?: FeatureFlagUser[];
}

interface FeatureFlagsProps {
    flags: FeatureFlagItem[];
    scopeMode: string;
    scopeNote: string;
    users?: FeatureFlagUser[];
}

export default function FeatureFlags({ flags, scopeMode, scopeNote, users }: FeatureFlagsProps) {
    const [busyKey, setBusyKey] = useState<string | null>(null);
    const [selectedUsers, setSelectedUsers] = useState<Record<string, string>>({});

    const runAction = (flagKey: string, action: 'activate' | 'deactivate' | 'toggle') => {
        setBusyKey(`${flagKey}:${action}`);
        const url =
            action === 'activate'
                ? routes.platform.featureFlags.activate(flagKey)
                : action === 'deactivate'
                  ? routes.platform.featureFlags.deactivate(flagKey)
                  : routes.platform.featureFlags.toggle(flagKey);

        router.post(
            url,
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyKey(null),
            },
        );
    };

    const handleActivateUser = (flagKey: string) => {
        const rawUserId = selectedUsers[flagKey];
        if (!rawUserId) return;

        const parsedUserId = Number(rawUserId);
        const userId = Number.isNaN(parsedUserId) ? rawUserId : parsedUserId;

        setBusyKey(`${flagKey}:activate-user`);
        router.post(
            routes.platform.featureFlags.activateUser(flagKey),
            { user_id: userId },
            {
                preserveScroll: true,
                onSuccess: () => {
                    setSelectedUsers((prev) => ({ ...prev, [flagKey]: '' }));
                },
                onFinish: () => setBusyKey(null),
            },
        );
    };

    const handleDeactivateUser = (flagKey: string, userId: number) => {
        setBusyKey(`${flagKey}:deactivate-user:${userId}`);
        router.delete(routes.platform.featureFlags.deactivateUser(flagKey, userId), {
            preserveScroll: true,
            onFinish: () => setBusyKey(null),
        });
    };

    const activeCount = flags.filter((f) => f.active).length;
    const totalUserOverrides = flags.reduce(
        (sum, flag) => sum + (flag.activated_count ?? flag.activated_users?.length ?? 0),
        0,
    );
    const availableUsersList = users ?? [];

    return (
        <PlatformLayout title="Feature Flags">
            <PageHeader
                title="Feature Flags"
                description="Control global rollout availability and per-user overrides for platform capabilities."
                badge={
                    <div className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="info" icon={<Globe className="h-3 w-3" />}>
                            Scope: {scopeMode}
                        </Badge>
                        <Badge variant="secondary">
                            {activeCount} / {flags.length} global active
                        </Badge>
                        {totalUserOverrides > 0 && (
                            <Badge variant="outline" icon={<Users className="h-3 w-3" />}>
                                {totalUserOverrides} user {totalUserOverrides === 1 ? 'override' : 'overrides'}
                            </Badge>
                        )}
                    </div>
                }
            />

            <Alert variant="warning" title="Rollout scope" className="mb-6">
                <p>{scopeNote}</p>
            </Alert>

            {flags.length === 0 ? (
                <EmptyState
                    icon={<ToggleRight className="h-5 w-5" />}
                    title="No feature flags registered"
                    description="Flags defined in the platform registry will appear here."
                />
            ) : (
                <div className="grid grid-cols-1 gap-4">
                    {flags.map((flag) => {
                        const isBusy = busyKey?.startsWith(`${flag.key}:`) ?? false;
                        const activatedUsers = flag.activated_users ?? [];
                        const activatedCount = flag.activated_count ?? activatedUsers.length;
                        const activatedUserIds = new Set(activatedUsers.map((user) => user.id));
                        const eligibleUsers = availableUsersList.filter((user) => !activatedUserIds.has(user.id));
                        const selectedUserId = selectedUsers[flag.key] ?? '';

                        return (
                            <Card key={flag.key}>
                                <CardContent className="space-y-5 p-5">
                                    <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
                                        <div className="min-w-0 space-y-1.5">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <h2 className="text-base font-semibold text-foreground">{flag.name}</h2>
                                                {flag.active ? (
                                                    <Badge variant="success">Active</Badge>
                                                ) : (
                                                    <Badge variant="secondary">Inactive</Badge>
                                                )}
                                                <Badge variant="outline" icon={<Globe className="h-3 w-3" />}>
                                                    {flag.scope}
                                                </Badge>
                                                {activatedCount > 0 && (
                                                    <Badge variant="info" icon={<Users className="h-3 w-3" />}>
                                                        {activatedCount} {activatedCount === 1 ? 'user' : 'users'}
                                                    </Badge>
                                                )}
                                            </div>
                                            <p className="font-mono text-xs text-muted-foreground">{flag.key}</p>
                                            <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
                                                {flag.description}
                                            </p>
                                        </div>

                                        <div className="flex shrink-0 flex-wrap items-center gap-2">
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                leftIcon={<Power className="h-3.5 w-3.5" />}
                                                disabled={flag.active || isBusy}
                                                loading={busyKey === `${flag.key}:activate`}
                                                onClick={() => runAction(flag.key, 'activate')}
                                            >
                                                Activate for everyone
                                            </Button>
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                leftIcon={<PowerOff className="h-3.5 w-3.5" />}
                                                disabled={!flag.active || isBusy}
                                                loading={busyKey === `${flag.key}:deactivate`}
                                                onClick={() => runAction(flag.key, 'deactivate')}
                                            >
                                                Deactivate for everyone
                                            </Button>
                                            <Button
                                                variant={flag.active ? 'secondary' : 'primary'}
                                                size="sm"
                                                leftIcon={<RefreshCw className="h-3.5 w-3.5" />}
                                                disabled={isBusy}
                                                loading={busyKey === `${flag.key}:toggle`}
                                                onClick={() => runAction(flag.key, 'toggle')}
                                            >
                                                Toggle
                                            </Button>
                                        </div>
                                    </div>

                                    <div className="space-y-3 border-t border-border pt-4">
                                        <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
                                            <div className="min-w-0 space-y-0.5">
                                                <h3 className="text-sm font-medium text-foreground">
                                                    Per-user overrides
                                                </h3>
                                                <p className="text-xs text-muted-foreground">
                                                    {activatedCount === 0
                                                        ? 'No individual users currently have this flag activated.'
                                                        : activatedCount > activatedUsers.length
                                                          ? `Showing ${activatedUsers.length} of ${activatedCount} activated users.`
                                                          : `${activatedCount} ${activatedCount === 1 ? 'user has' : 'users have'} this flag activated.`}
                                                </p>
                                            </div>

                                            <div className="flex min-w-0 flex-wrap items-center gap-2">
                                                <div className="min-w-0 flex-1 sm:w-64 sm:flex-none">
                                                    <Select
                                                        aria-label={`Select user to activate ${flag.name}`}
                                                        value={selectedUserId}
                                                        disabled={eligibleUsers.length === 0 || isBusy}
                                                        onChange={(e) =>
                                                            setSelectedUsers((prev) => ({
                                                                ...prev,
                                                                [flag.key]: e.target.value,
                                                            }))
                                                        }
                                                    >
                                                        <option value="">
                                                            {eligibleUsers.length === 0
                                                                ? 'No additional users available'
                                                                : 'Select a user…'}
                                                        </option>
                                                        {eligibleUsers.map((user) => (
                                                            <option key={user.id} value={String(user.id)}>
                                                                {user.name} ({user.email})
                                                            </option>
                                                        ))}
                                                    </Select>
                                                </div>
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    leftIcon={<UserPlus className="h-3.5 w-3.5" />}
                                                    disabled={!selectedUserId || isBusy}
                                                    loading={busyKey === `${flag.key}:activate-user`}
                                                    onClick={() => handleActivateUser(flag.key)}
                                                >
                                                    Activate for user
                                                </Button>
                                            </div>
                                        </div>

                                        {activatedUsers.length > 0 && (
                                            <ul className="divide-y divide-border rounded-lg border border-border bg-muted/20">
                                                {activatedUsers.map((user) => (
                                                    <li
                                                        key={user.id}
                                                        className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm"
                                                    >
                                                        <div className="min-w-0">
                                                            <span className="font-medium text-foreground">
                                                                {user.name}
                                                            </span>
                                                            <span className="ml-2 text-xs text-muted-foreground">
                                                                {user.email}
                                                            </span>
                                                        </div>
                                                        <Button
                                                            variant="ghost"
                                                            size="sm"
                                                            leftIcon={<X className="h-3.5 w-3.5" />}
                                                            disabled={isBusy}
                                                            loading={
                                                                busyKey === `${flag.key}:deactivate-user:${user.id}`
                                                            }
                                                            onClick={() => handleDeactivateUser(flag.key, user.id)}
                                                            aria-label={`Deactivate ${flag.name} for ${user.name}`}
                                                        >
                                                            Remove
                                                        </Button>
                                                    </li>
                                                ))}
                                            </ul>
                                        )}
                                    </div>
                                </CardContent>
                            </Card>
                        );
                    })}
                </div>
            )}
        </PlatformLayout>
    );
}
