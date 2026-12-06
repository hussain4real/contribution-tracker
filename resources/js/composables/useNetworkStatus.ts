import { INERTIA_PAGES_CACHE } from '@/lib/offlineStorage';
import { router } from '@inertiajs/vue3';
import { ref } from 'vue';

const CACHE_NAME = INERTIA_PAGES_CACHE;

function getInitialOnlineStatus(): boolean {
    if (typeof window === 'undefined' || typeof navigator === 'undefined') {
        return true;
    }

    return navigator.onLine !== false;
}

const isOnline = ref(getInitialOnlineStatus());
const cachedAt = ref<Date | null>(null);
const justReconnected = ref(false);

let reconnectedTimer: ReturnType<typeof setTimeout> | undefined;
let offlineSince: number | null = null;

// Minimum time spent offline before showing the "Back online" banner.
// Suppresses flashes from sub-second network blips (e.g. mobile tower switching).
const RECONNECT_THRESHOLD_MS = 2000;

function updateOnlineStatus(): void {
    const wasOffline = !isOnline.value;
    isOnline.value = navigator.onLine !== false;

    if (isOnline.value) {
        cachedAt.value = null;

        const offlineDuration =
            offlineSince !== null ? Date.now() - offlineSince : 0;

        if (wasOffline && offlineDuration > RECONNECT_THRESHOLD_MS) {
            justReconnected.value = true;
            clearTimeout(reconnectedTimer);
            reconnectedTimer = setTimeout(() => {
                justReconnected.value = false;
            }, 3000);
        }

        offlineSince = null;
    } else {
        offlineSince = Date.now();
        lookupCacheDate();
    }
}

async function lookupCacheDate(): Promise<void> {
    if (typeof caches === 'undefined') return;

    try {
        const cache = await caches.open(CACHE_NAME);
        const response = await cache.match(window.location.href);

        if (response) {
            const dateHeader = response.headers.get('date');
            cachedAt.value = dateHeader ? new Date(dateHeader) : null;
        } else {
            cachedAt.value = null;
        }
    } catch {
        cachedAt.value = null;
    }
}

// Initialize listeners once at the module level so the singleton state stays
// in sync regardless of how many components consume the composable.
if (typeof window !== 'undefined') {
    window.addEventListener('online', updateOnlineStatus);
    window.addEventListener('offline', updateOnlineStatus);

    router.on('navigate', () => {
        if (!isOnline.value) {
            lookupCacheDate();
        }
    });

    if (!getInitialOnlineStatus()) {
        lookupCacheDate();
    }
}

export function useNetworkStatus() {
    return {
        isOnline,
        cachedAt,
        justReconnected,
    };
}
