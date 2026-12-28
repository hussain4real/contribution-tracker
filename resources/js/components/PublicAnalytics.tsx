import { Link } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import { Button } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import {
    type AnalyticsIds,
    type Consent,
    consentKey,
    loadCloudflare,
    loadGoogle,
    publicVisit,
    readConsent,
    saveConsent,
    stopGoogle,
} from '@/lib/publicAnalytics';
import { routes } from '@/lib/routes';

function useAnalyticsChoice() {
    const [choice, setChoice] = useState<Consent | null>(null);
    const [storageError, setStorageError] = useState(false);
    useEffect(() => {
        function refresh() {
            const current = readConsent();
            if (current !== 'allow') stopGoogle();
            setChoice(current);
        }
        function changed(event: StorageEvent) {
            if (event.key === consentKey || event.key === null) refresh();
        }
        refresh();
        window.addEventListener('storage', changed);
        window.addEventListener('pageshow', refresh);
        return () => {
            window.removeEventListener('storage', changed);
            window.removeEventListener('pageshow', refresh);
        };
    }, []);

    function choose(next: Consent) {
        const saved = saveConsent(next);
        if (!saved || next === 'decline') stopGoogle();
        setChoice(saved ? next : 'decline');
        setStorageError(!saved);
    }
    return { choice, choose, storageError };
}

function Choices({ choose }: { choose: (next: Consent) => void }) {
    return (
        <div className="flex shrink-0 flex-wrap gap-2">
            <Button variant="outline" size="sm" onClick={() => choose('decline')}>
                No thanks
            </Button>
            <Button variant="outline" size="sm" onClick={() => choose('allow')}>
                Allow analytics
            </Button>
        </div>
    );
}

export function AnalyticsPreferences() {
    const { choice, choose, storageError } = useAnalyticsChoice();
    return (
        <div className="space-y-3 rounded-lg border border-border bg-card p-4">
            <p role="status">
                {storageError
                    ? 'This browser could not save your choice. Google Analytics is off on this page.'
                    : 'Google Analytics on this browser is ' + (choice === 'allow' ? 'on.' : 'off.')}
            </p>
            <Choices choose={choose} />
        </div>
    );
}

export function PublicAnalytics() {
    const { auth, publicAnalytics, family, impersonating } = useAppProps<{ publicAnalytics?: AnalyticsIds }>();
    if (!publicAnalytics || auth.user !== null || family !== null || impersonating) return null;
    return <GuestAnalytics ids={publicAnalytics} />;
}

function GuestAnalytics({ ids }: { ids: AnalyticsIds }) {
    const { choice, choose, storageError } = useAnalyticsChoice();
    const [visible, setVisible] = useState(false);
    useEffect(() => {
        if (!publicVisit(window.location.href, document.referrer)) return;
        loadCloudflare(ids.cloudflare);
        setVisible(Boolean(ids.google));
        if (choice === 'allow') loadGoogle(ids.google);
    }, [choice, ids.cloudflare, ids.google]);

    if (!visible || (choice && !storageError)) return null;
    return (
        <aside aria-label="Analytics preferences" className="border-y border-border/70 bg-muted/50">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm sm:px-6 lg:px-8">
                {storageError ? (
                    <p role="status">Your browser could not save your choice. Google Analytics stays off.</p>
                ) : (
                    <>
                        <p className="max-w-2xl flex-1 basis-80 text-muted-foreground">
                            May we use Google Analytics cookies to see which public pages lead to new family signups?{' '}
                            Change your choice anytime in{' '}
                            <Link
                                className="font-medium text-primary underline underline-offset-2"
                                href={routes.privacy()}
                            >
                                Privacy
                            </Link>
                            .
                        </p>
                        <Choices choose={choose} />
                    </>
                )}
            </div>
        </aside>
    );
}
