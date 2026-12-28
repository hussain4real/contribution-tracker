import { Bell, BellOff } from 'lucide-react';
import { useEffect, useReducer, useState } from 'react';
import { Alert, Badge, Button, Card } from '@/components/ui';
import {
    checkBrowserPush,
    notifyPushChange,
    updateBrowserPush,
    watchBrowserPush,
    type BrowserPush,
} from '@/lib/browserPush';
import { routes } from '@/lib/routes';

const url = routes.settings.webPush.subscription();
const states = {
    checking: { label: 'Checking…', hint: 'Checking this browser’s notification settings.', action: '' },
    active: {
        label: 'Active',
        hint: 'This browser can receive notifications for your account.',
        action: 'Disable push',
    },
    off: { label: 'Off', hint: 'Get reminders on this device even when the tab is closed.', action: 'Enable push' },
    unlinked: {
        label: 'Not connected',
        hint: 'Connect this browser to receive notifications for your account.',
        action: 'Connect push',
    },
    blocked: {
        label: 'Blocked',
        hint: 'Allow notifications for this site in your browser settings, then check again.',
        action: 'Check again',
    },
    unavailable: { label: 'Unavailable', hint: 'Browser notifications are turned off on this server.', action: '' },
    unsupported: { label: 'Unsupported', hint: 'This browser does not support push notifications.', action: '' },
    unknown: { label: 'Check failed', hint: 'Check your connection and try again.', action: 'Retry' },
    changed: {
        label: 'Session changed',
        hint: 'Reload the page to check the signed-in account.',
        action: 'Reload page',
    },
};

export function BrowserPushCard({ userId }: { userId: number }) {
    const [state, setState] = useState<BrowserPush>({ status: 'checking' });
    const [version, refresh] = useReducer((value: number) => value + 1, 0);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState(false);

    useEffect(() => watchBrowserPush(refresh), []);

    useEffect(() => {
        if (saving) return;
        const controller = new AbortController();
        const timeout = window.setTimeout(() => {
            controller.abort();
            setState({ status: 'unknown' });
        }, 10000);

        void checkBrowserPush(url, userId, controller.signal)
            .then((next) => {
                if (!controller.signal.aborted) setState(next);
            })
            .catch(() => {
                if (!controller.signal.aborted) setState({ status: 'unknown' });
            })
            .finally(() => window.clearTimeout(timeout));

        return () => {
            controller.abort();
            window.clearTimeout(timeout);
        };
    }, [saving, userId, version]);

    const handleClick = async () => {
        setError(false);
        if (state.status === 'changed') {
            window.location.reload();
            return;
        }
        if (state.status === 'unknown' || state.status === 'blocked') {
            setState({ status: 'checking' });
            refresh();
            return;
        }

        setSaving(true);
        try {
            await updateBrowserPush(url, userId, state);
        } catch {
            setError(true);
        } finally {
            setState({ status: 'checking' });
            setSaving(false);
            notifyPushChange();
        }
    };

    const { label, hint, action } = states[state.status];
    const active = state.status === 'active';
    const Icon = active ? Bell : BellOff;
    return (
        <Card>
            <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
                <div className="flex items-start gap-3">
                    <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-foreground">
                        <Icon className="size-4" aria-hidden="true" />
                    </div>
                    <div>
                        <div className="flex flex-wrap items-center gap-2">
                            <h2 className="text-sm font-semibold text-foreground">Browser notifications</h2>
                            <Badge role="status" variant={active ? 'success' : 'secondary'}>
                                {saving ? 'Updating…' : label}
                            </Badge>
                        </div>
                        <p className="mt-0.5 text-xs text-muted-foreground">{hint}</p>
                    </div>
                </div>
                {action && (
                    <Button size="sm" variant={active ? 'outline' : 'primary'} loading={saving} onClick={handleClick}>
                        {action}
                    </Button>
                )}
            </div>
            {error && (
                <div className="px-4 pb-4 sm:px-6">
                    <Alert variant="warning" onDismiss={() => setError(false)}>
                        The change could not be completed. Check this browser’s status and try again.
                    </Alert>
                </div>
            )}
        </Card>
    );
}
