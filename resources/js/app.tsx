import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import { answerNotificationLocation } from '@/lib/browserPush';
import { isPublicPage, pauseGoogle } from '@/lib/publicAnalytics';

const appName = import.meta.env.VITE_APP_NAME || 'FamilyFund';

void createInertiaApp({
    title: (title) => (title ? `${title} · ${appName}` : appName),
    serverHead: true,
    progress: {
        color: '#047857',
        showSpinner: false,
    },
});

if (typeof window !== 'undefined') {
    // A restored guest document may predate a login or a change to analytics consent.
    window.addEventListener('pageshow', (event) => {
        if (event.persisted && isPublicPage(window.location.pathname)) {
            pauseGoogle();
            window.location.reload();
        }
    });

    // Keep each measured page in a separate document so tags cannot follow an Inertia visit into the account.
    router.on('before', ({ detail: { visit } }) => {
        const offline = !navigator.onLine && navigator.serviceWorker?.controller;
        if (
            (offline || isPublicPage(window.location.pathname) || isPublicPage(visit.url.pathname)) &&
            visit.method === 'get' &&
            !visit.prefetch &&
            !visit.async &&
            !visit.only.length &&
            !visit.except.length &&
            visit.url.origin === window.location.origin &&
            visit.url.href !== window.location.href
        ) {
            window.location.assign(visit.url.href);
            return false;
        }
    });
}

if (typeof window !== 'undefined' && typeof navigator !== 'undefined' && 'serviceWorker' in navigator) {
    navigator.serviceWorker.addEventListener('message', answerNotificationLocation);

    const registerServiceWorker = () => {
        void navigator.serviceWorker.register('/web-push-sw.js', { updateViaCache: 'none' }).catch(() => undefined);
    };

    if (document.readyState === 'complete') {
        registerServiceWorker();
    } else {
        window.addEventListener('load', registerServiceWorker, { once: true });
    }
}
