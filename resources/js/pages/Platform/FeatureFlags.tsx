import { router } from '@inertiajs/react';
import { Globe, Power, PowerOff, RefreshCw, ToggleRight } from 'lucide-react';
import { useState } from 'react';
import { Alert, Badge, Button, Card, CardContent, EmptyState, PageHeader } from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';

interface FeatureFlagItem {
    key: string;
    name: string;
    description: string;
    active: boolean;
    status: string;
    scope: string;
}

interface FeatureFlagsProps {
    flags: FeatureFlagItem[];
    scopeMode: string;
    scopeNote: string;
}

export default function FeatureFlags({ flags, scopeMode, scopeNote }: FeatureFlagsProps) {
    const [busyKey, setBusyKey] = useState<string | null>(null);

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

    const activeCount = flags.filter((f) => f.active).length;

    return (
        <PlatformLayout title="Feature Flags">
            <PageHeader
                title="Feature Flags"
                description="Control rollout availability for platform capabilities."
                badge={
                    <div className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="info" icon={<Globe className="h-3 w-3" />}>
                            Scope: {scopeMode}
                        </Badge>
                        <Badge variant="secondary">
                            {activeCount} / {flags.length} active
                        </Badge>
                    </div>
                }
            />

            <Alert variant="warning" title="Global scope active" className="mb-6">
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
                        return (
                            <Card key={flag.key}>
                                <CardContent className="flex flex-col gap-4 p-5 lg:flex-row lg:items-center lg:justify-between">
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
                                            Activate
                                        </Button>
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            leftIcon={<PowerOff className="h-3.5 w-3.5" />}
                                            disabled={!flag.active || isBusy}
                                            loading={busyKey === `${flag.key}:deactivate`}
                                            onClick={() => runAction(flag.key, 'deactivate')}
                                        >
                                            Deactivate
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
                                </CardContent>
                            </Card>
                        );
                    })}
                </div>
            )}
        </PlatformLayout>
    );
}
