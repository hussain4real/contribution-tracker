import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import { answerNotificationLocation } from '@/lib/browserPush';

const appName = import.meta.env.VITE_APP_NAME || 'FamilyFund';

void createInertiaApp({
    title: (title) => (title ? `${title} · ${appName}` : appName),
    serverHead: true,
    progress: {
        color: '#047857',
        showSpinner: false,
    },
});

if (typeof window !== 'undefined' && typeof navigator !== 'undefined' && 'serviceWorker' in navigator) {
    navigator.serviceWorker.addEventListener('message', answerNotificationLocation);

    // Let the worker serve the offline document for link visits. Inertia expects JSON.
    router.on('before', ({ detail: { visit } }) => {
        if (
            !navigator.onLine &&
            navigator.serviceWorker.controller &&
            visit.method === 'get' &&
            !visit.prefetch &&
            !visit.async &&
            !visit.only.length &&
            !visit.except.length &&
            visit.url.origin === window.location.origin &&
            visit.url.pathname !== window.location.pathname
        ) {
            window.location.assign(visit.url.href);
            return false;
        }
    });

    const registerServiceWorker = () => {
        void navigator.serviceWorker.register('/web-push-sw.js', { updateViaCache: 'none' }).catch(() => undefined);
    };

    if (document.readyState === 'complete') {
        registerServiceWorker();
    } else {
        window.addEventListener('load', registerServiceWorker, { once: true });
    }
}
