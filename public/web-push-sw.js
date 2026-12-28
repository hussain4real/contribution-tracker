const STATIC_CACHE = 'familyfund-static-v1';
const OFFLINE_PAGE = '/offline.html';
const SHELL = new Map([
    [OFFLINE_PAGE, /^text\/html$/],
    ['/manifest.webmanifest', /^application\/manifest\+json$/],
    ['/pwa-192x192.png', /^image\/png$/],
    ['/pwa-512x512.png', /^image\/png$/],
    ['/pwa-512x512-maskable.png', /^image\/png$/],
]);
const BUILD_ASSET = /^\/build\/assets\/[\w.-]+-[\w-]{8,}\.(js|css|woff2?)$/;
const MAX_ASSETS = 64;

function assetType(path) {
    const extension = BUILD_ASSET.exec(path)?.[1];
    if (extension === 'js') return /^(?:application|text)\/javascript$/;
    if (extension === 'css') return /^text\/css$/;
    if (extension) return /^font\/woff2?$/;
    return SHELL.get(path);
}

function cacheable(response, type) {
    const mime = response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase();
    return response.status === 200 && !response.redirected && type.test(mime) &&
        !response.headers.has('X-Inertia') &&
        !/private|no-store/i.test(response.headers.get('Cache-Control'));
}

async function saveAsset(cache, path, response) {
    await cache.put(path, response);
    const entries = await cache.keys();
    const assets = entries.filter((item) => BUILD_ASSET.test(new URL(item.url).pathname));
    await Promise.all(assets.slice(0, -MAX_ASSETS).map((item) => cache.delete(item)));
}

async function install() {
    const cache = await caches.open(STATIC_CACHE);
    const options = { credentials: 'omit', cache: 'reload', redirect: 'error' };
    async function download(path) {
        const response = await fetch(path, options);
        if (!cacheable(response, assetType(path))) throw new Error('Unexpected static asset response');
        await cache.put(path, response);
    }
    async function cacheEntrypoints() {
        const response = await fetch('/build/manifest.json', options);
        if (!response.ok) return;
        const manifest = await response.json();
        const entrypoints = ['resources/js/app.tsx', 'resources/css/app.css'];
        const paths = entrypoints.map((name) => '/build/' + manifest[name]?.file);
        await Promise.all(paths.filter((path) => BUILD_ASSET.test(path)).map(download));
    }
    await download(OFFLINE_PAGE);
    // Keep the offline page available even if an optional icon or the Vite build is unavailable.
    const optional = [...SHELL.keys()].filter((path) => path !== OFFLINE_PAGE);
    await Promise.allSettled([cacheEntrypoints(), ...optional.map(download)]);
    await self.skipWaiting();
}

function obsoleteCache(name) {
    return (name.startsWith('familyfund-static-') && name !== STATIC_CACHE) ||
        /^(?:inertia-pages|static-resources|bunny-fonts-cache|images-cache)(?:-v\d+)?$/.test(name) ||
        ['/', '/build/'].some((scope) => name === 'workbox-precache-v2-' + self.location.origin + scope);
}

async function clearOldCaches() {
    const names = await caches.keys();
    await Promise.all(names.filter(obsoleteCache).map((name) => caches.delete(name)));
}

self.addEventListener('install', (event) => event.waitUntil(install()));
self.addEventListener('activate', (event) => {
    event.waitUntil(clearOldCaches().then(() => self.clients.claim()));
});

async function navigation(request) {
    try {
        return await fetch(request, { cache: 'no-store' });
    } catch {
        const fallback = await caches.match(OFFLINE_PAGE, { cacheName: STATIC_CACHE }).catch(() => null);
        return fallback || new Response('You are offline. Reconnect and try again.', {
            status: 503,
            headers: { 'Content-Type': 'text/plain', 'Cache-Control': 'no-store' },
        });
    }
}

async function staticAsset(event, path, type) {
    const cache = await caches.open(STATIC_CACHE).catch(() => null);
    const cached = await cache?.match(path).catch(() => null);
    if (cached && BUILD_ASSET.test(path)) return cached;

    let response;
    try {
        response = await fetch(event.request, { credentials: 'omit' });
    } catch (error) {
        if (cached) return cached;
        throw error;
    }
    if (cache && cacheable(response, type)) {
        event.waitUntil(saveAsset(cache, path, response.clone()).catch(() => undefined));
    }
    return response;
}

self.addEventListener('fetch', (event) => {
    const { request } = event;
    const url = new URL(request.url);
    if (request.method !== 'GET' || url.origin !== self.location.origin ||
        request.headers.has('Authorization') || request.headers.has('X-Inertia') ||
        request.headers.has('Range') || request.headers.has('X-Requested-With')) return;

    if (request.mode === 'navigate') {
        if (!/^\/(?:api|build|up|webhooks|storage)(?:\/|$)/.test(url.pathname)) {
            event.respondWith(navigation(request));
        }
        return;
    }

    // Never write a navigation, an account URL or a signed query string to Cache Storage.
    const type = assetType(url.pathname);
    if (type && !url.search) event.respondWith(staticAsset(event, url.pathname, type));
});

self.addEventListener('push', (event) => {
    let payload = {};

    if (event.data) {
        try {
            payload = event.data.json();
        } catch {
            payload = { body: event.data.text() };
        }
    }

    const { title = 'FamilyFund', ...options } = payload ?? {};

    event.waitUntil(self.registration.showNotification(title, options));
});

function notificationTarget(url) {
    const dashboard = self.location.origin + '/dashboard';
    try {
        const target = new URL(url || dashboard, self.location.origin);
        if (target.origin !== self.location.origin || target.protocol !== self.location.protocol) return dashboard;
        return target.username || target.password ? dashboard : target.href;
    } catch {
        return dashboard;
    }
}

// Client.url is the original document URL, which can be stale after an Inertia visit.
function tabAtDestination(client, targetUrl) {
    return new Promise((resolve) => {
        const { port1, port2 } = new MessageChannel();
        const timeout = setTimeout(finish, 250);
        function finish(reply) {
            clearTimeout(timeout);
            port1.close();
            resolve(reply?.data === targetUrl ? client : null);
        }
        port1.onmessage = finish;
        try {
            client.postMessage({ type: 'FAMILYFUND_NOTIFICATION_LOCATION' }, [port2]);
        } catch {
            finish();
        }
    });
}

async function openNotification(targetUrl) {
    try {
        const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
        const tabs = windows.filter((client) => client.frameType !== 'nested');
        const matches = await Promise.all(tabs.map((client) => tabAtDestination(client, targetUrl)));
        const current = matches.find(Boolean);
        if (current) {
            await current.focus();
            return;
        }
    } catch {
        // A tab can disappear between replying and receiving focus.
    }
    return self.clients.openWindow(targetUrl);
}

self.addEventListener('notificationclick', (event) => {
    event.notification.close();
    event.waitUntil(openNotification(notificationTarget(event.notification.data?.url)));
});

self.addEventListener('message', (event) => {
    if (event.data?.type === 'CLEAR_FAMILYFUND_CACHES') {
        event.waitUntil(clearOldCaches());
    }
});

self.addEventListener('sync', (event) => {
    if (event.tag === 'familyfund-offline-sync') {
        event.waitUntil(
            self.clients
                .matchAll({ type: 'window', includeUncontrolled: true })
                .then((clients) => {
                    clients.forEach((client) =>
                        client.postMessage({ type: 'FAMILYFUND_SYNC_REQUEST' }),
                    );
                }),
        );
    }
});
