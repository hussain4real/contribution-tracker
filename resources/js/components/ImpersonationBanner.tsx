import { router } from '@inertiajs/react';
import { ShieldAlert } from 'lucide-react';
import { useState } from 'react';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';

export function ImpersonationBanner() {
    const { impersonating, auth } = useAppProps();
    const [stopping, setStopping] = useState(false);

    if (!impersonating) return null;

    const handleStop = () => {
        setStopping(true);
        router.post(
            routes.platform.stopImpersonating(),
            {},
            {
                onFinish: () => setStopping(false),
            },
        );
    };

    return (
        <div
            role="status"
            className="flex flex-wrap items-center justify-between gap-2 border-b border-amber-300 bg-amber-100 px-4 py-2 text-xs font-medium text-amber-950 dark:border-amber-800/80 dark:bg-amber-950/80 dark:text-amber-100"
        >
            <div className="flex items-center gap-2">
                <ShieldAlert className="h-4 w-4 shrink-0 text-amber-700 dark:text-amber-300" aria-hidden="true" />
                <span>
                    Viewing as <strong>{auth.user?.name ?? 'user'}</strong>
                    {auth.user?.email ? ` (${auth.user.email})` : ''} via platform support access.
                </span>
            </div>

            <button
                type="button"
                disabled={stopping}
                onClick={handleStop}
                className="cursor-pointer rounded-md border border-amber-400 bg-amber-50 px-2.5 py-1 text-xs font-semibold text-amber-950 transition-colors hover:bg-white disabled:opacity-60 dark:border-amber-700 dark:bg-amber-900 dark:text-amber-50 dark:hover:bg-amber-800"
            >
                {stopping ? 'Returning...' : 'Return to admin'}
            </button>
        </div>
    );
}
