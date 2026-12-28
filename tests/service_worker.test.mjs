import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const source = readFileSync(new URL('../public/web-push-sw.js', import.meta.url), 'utf8');
const origin = 'https://familyfund.example';
const asset = '/build/assets/app-1234aBCD.js';

function worker() {
    const listeners = new Map();
    const files = new Map();
    const names = new Set();
    const opened = [];
    const cache = {
        match: async (path) => files.get(path)?.clone(),
        put: async (path, response) => files.set(path, response),
        keys: async () => [...files.keys()].map((path) => new Request(origin + path)),
        delete: async (request) => files.delete(new URL(request.url).pathname),
    };
    const sandbox = {
        self: {
            location: new URL(origin),
            addEventListener: (type, listener) => listeners.set(type, listener),
            skipWaiting: async () => {},
            clients: { claim: async () => {}, matchAll: async () => [], openWindow: async (url) => opened.push(url) },
        },
        URL,
        Response,
        MessageChannel,
        setTimeout,
        clearTimeout,
        caches: {
            open: async (name) => {
                names.add(name);
                return cache;
            },
            match: cache.match,
            keys: async () => [...names],
            delete: async (name) => names.delete(name),
        },
        fetch: async () => { throw new TypeError('Offline'); },
    };
    vm.runInNewContext(source, sandbox);

    async function dispatch(type, data = {}) {
        const pending = [];
        let response;
        listeners.get(type)({
            ...data,
            waitUntil: (task) => pending.push(task),
            respondWith: (task) => { response = task; },
        });
        const result = await response;
        await Promise.all(pending);
        return result;
    }

    function request(path, { headers = {}, mode = 'cors', method = 'GET' } = {}) {
        return dispatch('fetch', { request: { url: new URL(path, origin).href, method, mode, headers: new Headers(headers) } });
    }
    return { dispatch, request, sandbox, files, names, opened };
}

test('install saves the public shell without credentials and tolerates unavailable optional assets', async () => {
    const { sandbox, dispatch, files } = worker();
    sandbox.fetch = async (path, options) => {
        assert.equal(options.credentials, 'omit');
        if (path === '/offline.html') return new Response('offline', { headers: { 'Content-Type': 'text/html' } });
        if (path === '/build/manifest.json') {
            return Response.json({
                'resources/js/app.tsx': { file: 'assets/app-1234aBCD.js' },
                'resources/css/app.css': { file: '../dashboard' },
            });
        }
        if (path === asset) return new Response('script', { headers: { 'Content-Type': 'text/javascript' } });
        throw new TypeError('Optional asset unavailable');
    };
    await dispatch('install');
    assert.deepEqual([...files.keys()], ['/offline.html', asset]);
});

test('navigation uses the network and falls back only on disconnection', async () => {
    const { request, files, sandbox } = worker();
    const nav = { mode: 'navigate' };
    files.set('/offline.html', new Response('offline'));
    const offline = sandbox.fetch;
    sandbox.fetch = async () => new Response('account');
    assert.equal(await (await request('/dashboard', nav)).text(), 'account');
    sandbox.fetch = async () => new Response('expired', { status: 403 });
    assert.equal((await request('/dashboard', nav)).status, 403);
    sandbox.fetch = offline;
    assert.equal(await (await request('/dashboard', nav)).text(), 'offline');
    assert.deepEqual([...files.keys()], ['/offline.html']);
    files.clear();
    assert.equal((await request('/dashboard', nav)).status, 503);
});

test('sensitive requests bypass the worker, even with a static-looking URL', async () => {
    const { request } = worker();
    for (const path of ['/api/payments', '/up', '/storage/proof.pdf', '/build/sw.js']) {
        assert.equal(await request(path, { mode: 'navigate' }), undefined);
    }
    for (const path of ['/f/test/contributions/7', asset + '?token=test', 'https://other.example' + asset, '/build/assets/app.js']) {
        assert.equal(await request(path), undefined);
    }
    for (const header of ['Authorization', 'Range', 'X-Inertia', 'X-Requested-With']) {
        assert.equal(await request(asset, { headers: { [header]: 'test' } }), undefined);
    }
    assert.equal(await request('/payments', { mode: 'navigate', method: 'POST' }), undefined);
});

test('only successful public versioned assets with matching types are reused', async () => {
    const { sandbox, files, request } = worker();
    const js = { 'Content-Type': 'text/javascript' };
    for (const response of [
        new Response('login', { headers: { 'Content-Type': 'text/html' } }),
        new Response('error', { status: 503, headers: js }),
        new Response('private', { headers: { ...js, 'Cache-Control': 'private' } }),
        new Response('no-store', { headers: { ...js, 'Cache-Control': 'no-store' } }),
        new Response('page', { headers: { ...js, 'X-Inertia': 'true' } }),
    ]) {
        sandbox.fetch = async () => response;
        assert.equal(await request(asset), response);
        assert.equal(files.size, 0);
    }
    sandbox.fetch = async (_, options) => {
        assert.equal(options.credentials, 'omit');
        return new Response('script', { headers: js });
    };
    await request(asset);
    sandbox.fetch = async () => { throw new Error('network unavailable'); };
    assert.equal(await (await request(asset)).text(), 'script');
});

test('activation retires old FamilyFund caches without erasing other caches', async () => {
    const { names, dispatch } = worker();
    names.add('unrelated');
    names.add('inertia-pages-v4');
    names.add('images-cache-v3');
    names.add('workbox-precache-v2-' + origin + '/build/');
    names.add('workbox-precache-v2-' + origin + '/other/');
    await dispatch('activate');
    assert.deepEqual([...names], ['unrelated', 'workbox-precache-v2-' + origin + '/other/']);
});

test('notification clicks stay on FamilyFund and fall back to the dashboard', async () => {
    const { opened, dispatch } = worker();
    for (const url of ['/f/demo/contributions/1', 'https://other.example/', 'http://[', 'blob:' + origin + '/test', undefined]) {
        await dispatch('notificationclick', { notification: { data: { url }, close() {} } });
    }
    assert.deepEqual(opened, [origin + '/f/demo/contributions/1', ...Array(4).fill(origin + '/dashboard')]);
});

const inbox = origin + '/f/demo/notifications';
const dashboard = origin + '/f/demo/dashboard';

function tab(url, current, focus) {
    return {
        url,
        focus,
        postMessage(message, [reply]) {
            if (message.type === 'FAMILYFUND_NOTIFICATION_LOCATION' && current) reply.postMessage(current);
            reply.close();
        },
    };
}

async function clickNotification(windows) {
    const { sandbox, dispatch, opened } = worker();
    sandbox.self.clients.matchAll = async () => windows;
    let closed = false;
    await dispatch('notificationclick', {
        notification: { data: { url: inbox }, close() { closed = true; } },
    });
    assert.equal(closed, true);
    return opened;
}

test('a tab that left Notifications through Inertia must not swallow the click', async (t) => {
    const focus = t.mock.fn();
    assert.deepEqual(await clickNotification([tab(inbox, dashboard, focus)]), [inbox]);
    assert.equal(focus.mock.callCount(), 0);
});

test('reuse the tab currently showing the destination even when it loaded another URL', async (t) => {
    const stale = t.mock.fn();
    const active = t.mock.fn();
    const opened = await clickNotification([tab(inbox, dashboard, stale), tab(dashboard, inbox, active)]);
    assert.deepEqual(opened, []);
    assert.equal(stale.mock.callCount(), 0);
    assert.equal(active.mock.callCount(), 1);
});

test('a previous app version or a tab closing mid-click falls back to opening the target', async () => {
    const silent = tab(inbox, null, () => {});
    const closing = tab(inbox, inbox, async () => { throw new Error('Tab closed'); });
    const gone = { url: inbox, postMessage() { throw new Error('Tab gone'); } };
    for (const client of [silent, closing, gone]) {
        assert.deepEqual(await clickNotification([client]), [inbox]);
    }
});
