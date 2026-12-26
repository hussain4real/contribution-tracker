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
