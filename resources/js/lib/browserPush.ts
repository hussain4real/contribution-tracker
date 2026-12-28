const workerScopes = ['/', '/web-push/', '/build/'];
const channelName = 'familyfund-browser-push';
const timeoutMs = 10000;

export function answerNotificationLocation(event: MessageEvent) {
    if (event.data?.type !== 'FAMILYFUND_NOTIFICATION_LOCATION' || event.origin !== window.location.origin) return;
    event.ports[0]?.postMessage(window.location.href);
}

export type BrowserPush =
    | { status: 'checking' | 'unsupported' | 'unavailable' | 'blocked' | 'unknown' | 'changed' }
    | { status: 'off' | 'unlinked'; publicKey: string }
    | { status: 'active'; subscriptions: PushSubscription[] };

interface PushSettings {
    userId: number;
    publicKey: string;
    endpointIds: string[];
}

function applicationKey(value: string) {
    const base64 = value.replace(/-/g, '+').replace(/_/g, '/');
    return Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
}

function canUseSubscription(subscription: PushSubscription, publicKey: string) {
    if (subscription.expirationTime != null && subscription.expirationTime <= Date.now()) return false;
    const key = subscription.options.applicationServerKey;
    if (!key) return true;
    const expected = applicationKey(publicKey);
    const actual = new Uint8Array(key);
    return actual.length === expected.length && actual.every((byte, i) => byte === expected[i]);
}

async function subscriptions() {
    // Existing installs can still receive push through an older worker.
    const registrations = await navigator.serviceWorker.getRegistrations();
    const current = await Promise.all(
        registrations
            .filter((registration) => workerScopes.includes(new URL(registration.scope).pathname))
            .map((registration) => registration.pushManager.getSubscription()),
    );
    return current.filter((sub): sub is PushSubscription => sub !== null);
}

async function endpointId(endpoint: string) {
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(endpoint));
    return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('');
}

export async function checkBrowserPush(url: string, userId: number, signal: AbortSignal): Promise<BrowserPush> {
    if (!('Notification' in window && 'serviceWorker' in navigator && 'PushManager' in window)) {
        return { status: 'unsupported' };
    }

    const response = await fetch(url, {
        cache: 'no-store',
        credentials: 'same-origin',
        redirect: 'error',
        headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
        signal,
    });
    if (response.status === 401) return { status: 'changed' };
    if (!response.ok) throw new Error('Unable to check browser notifications.');
    const { userId: owner, publicKey, endpointIds }: PushSettings = await response.json();
    if (userId !== owner) return { status: 'changed' };
    if (!publicKey) return { status: 'unavailable' };
    if (Notification.permission === 'denied') return { status: 'blocked' };
    if (Notification.permission !== 'granted') return { status: 'off', publicKey };

    const local = await subscriptions();
    const active: PushSubscription[] = [];
    for (const sub of local) {
        if (canUseSubscription(sub, publicKey) && endpointIds.includes(await endpointId(sub.endpoint)))
            active.push(sub);
    }
    if (active.length) return { status: 'active', subscriptions: active };
    return { status: local.length ? 'unlinked' : 'off', publicKey };
}

async function save(url: string, method: 'POST' | 'DELETE', body: Record<string, unknown>) {
    const token = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    const response = await fetch(url, {
        method,
        redirect: 'error',
        credentials: 'same-origin',
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'X-Requested-With': 'XMLHttpRequest',
            'X-XSRF-TOKEN': token ? decodeURIComponent(token[1]) : '',
        },
        body: JSON.stringify(body),
        signal: AbortSignal.timeout(timeoutMs),
    });
    if (response.status !== 204) throw new Error('Could not update browser notifications.');
}

async function subscribe(publicKey: string) {
    const current = await subscriptions();
    const existing = current.find((sub) => canUseSubscription(sub, publicKey));
    if (existing) return existing;

    const workers = navigator.serviceWorker;
    if (!(await workers.getRegistration('/'))) {
        await workers.register('/web-push-sw.js', { updateViaCache: 'none' });
    }
    let timer: number | undefined;
    const timeout = new Promise<never>((_, reject) => {
        timer = window.setTimeout(() => reject(new Error('Service worker unavailable.')), timeoutMs);
    });
    try {
        const registration = await Promise.race([workers.ready, timeout]);
        const previous = await registration.pushManager.getSubscription();
        if (previous && !canUseSubscription(previous, publicKey)) await previous.unsubscribe();
        return await registration.pushManager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: applicationKey(publicKey),
        });
    } finally {
        window.clearTimeout(timer);
    }
}

export async function updateBrowserPush(url: string, userId: number, state: BrowserPush) {
    if (state.status === 'active') {
        for (const subscription of state.subscriptions) {
            await save(url, 'DELETE', { userId, endpoint: subscription.endpoint });
            await subscription.unsubscribe();
        }
    } else if (state.status === 'off' || state.status === 'unlinked') {
        if (Notification.permission !== 'granted' && (await Notification.requestPermission()) !== 'granted') return;
        const subscription = await subscribe(state.publicKey);
        const { p256dh, auth } = subscription.toJSON().keys ?? {};
        if (!p256dh || !auth) throw new Error('Missing subscription keys.');
        await save(url, 'POST', {
            userId,
            endpoint: subscription.endpoint,
            keys: { p256dh, auth },
            contentEncoding: 'aes128gcm',
        });
    }
}

export function watchBrowserPush(refresh: () => void) {
    const listener = new AbortController();
    const { signal } = listener;
    const channel = typeof BroadcastChannel === 'function' ? new BroadcastChannel(channelName) : null;
    channel?.addEventListener('message', refresh, { signal });
    const onVisible = () => {
        if (!document.hidden) refresh();
    };
    for (const event of ['focus', 'pageshow', 'online', 'offline']) {
        window.addEventListener(event, onVisible, { signal });
    }
    document.addEventListener('visibilitychange', onVisible, { signal });
    navigator.serviceWorker?.addEventListener('controllerchange', onVisible, { signal });

    void navigator.permissions
        ?.query({ name: 'notifications' })
        .then((permission) => {
            permission.addEventListener('change', refresh, { signal });
        })
        .catch(() => undefined);

    return () => {
        listener.abort();
        channel?.close();
    };
}

export function notifyPushChange() {
    if (typeof BroadcastChannel !== 'function') return;
    const channel = new BroadcastChannel(channelName);
    channel.postMessage('refresh');
    channel.close();
}
