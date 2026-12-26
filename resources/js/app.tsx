import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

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
    const registerServiceWorker = () => {
        void navigator.serviceWorker.register('/web-push-sw.js').catch(() => undefined);
    };

    if (document.readyState === 'complete') {
        registerServiceWorker();
    } else {
        window.addEventListener('load', registerServiceWorker, { once: true });
    }
}
