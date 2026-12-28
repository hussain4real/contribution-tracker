import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import test from 'node:test';

import {
    answerNotificationLocation,
    checkBrowserPush,
    notifyPushChange,
    updateBrowserPush,
    watchBrowserPush,
} from '../resources/js/lib/browserPush.ts';

const path = '/settings/web-push/subscription';
const userId = 42;
const publicKey = 'AQID';
const id = (url) => createHash('sha256').update(url).digest('hex');
const check = () => checkBrowserPush(path, userId, new AbortController().signal);

function subscription(name, key = [1, 2, 3]) {
    return {
        endpoint: 'https://push.example.test/' + name,
        options: { applicationServerKey: new Uint8Array(key).buffer },
        toJSON: () => ({ keys: { p256dh: 'public', auth: 'auth' } }),
        async unsubscribe() {
            this.removed = true;
            return true;
        },
    };
}

function browser(t) {
    const settings = { userId, publicKey, endpointIds: [] };
    const writes = [];
    const registrations = [];
    const permission = new EventTarget();
    const worker = Object.assign(new EventTarget(), {
        getRegistrations: async () => registrations,
        getRegistration: async () => registrations.find((item) => item.scope === 'https://familyfund.test/'),
    });
    const notifications = {
        permission: 'granted',
        requestPermission: () => assert.fail('unexpected permission prompt'),
    };
    const globals = {
        window: Object.assign(new EventTarget(), {
            Notification: notifications,
            PushManager: {},
            setTimeout,
            clearTimeout,
        }),
        document: Object.assign(new EventTarget(), { cookie: '', hidden: false }),
        navigator: { serviceWorker: worker, permissions: { query: async () => permission } },
        Notification: notifications,
        fetch: async (url, options) => {
            assert.equal(url, path);
            assert.equal(options.credentials, 'same-origin');
            if (!options.method) {
                assert.equal(options.cache, 'no-store');
                return Response.json(settings);
            }
            const body = JSON.parse(options.body);
            writes.push([options.method, body]);
            if (options.method === 'POST') settings.endpointIds.push(id(body.endpoint));
            if (options.method === 'DELETE')
                settings.endpointIds = settings.endpointIds.filter((key) => key !== id(body.endpoint));
            return new Response(null, { status: 204 });
        },
    };
    for (const [key, value] of Object.entries(globals)) {
        const previous = Object.getOwnPropertyDescriptor(globalThis, key);
        Object.defineProperty(globalThis, key, { value, configurable: true, writable: true });
        t.after(() => {
            if (previous) Object.defineProperty(globalThis, key, previous);
            else delete globalThis[key];
        });
    }
    function register(scope, sub) {
        const registration = {
            scope: 'https://familyfund.test' + scope,
            pushManager: { getSubscription: async () => (sub?.removed ? null : sub) },
        };
        registrations.push(registration);
        return registration;
    }
    return { settings, writes, register, permission, worker };
}

test('only the worker requesting a location receives the current page after an Inertia visit', (t) => {
    browser(t);
    const origin = 'https://familyfund.test';
    const data = { type: 'FAMILYFUND_NOTIFICATION_LOCATION' };
    const replies = [];
    const ports = [{ postMessage: (url) => replies.push(url) }];
    window.location = new URL('/f/demo/notifications', origin);
    answerNotificationLocation({ data, origin, ports });
    window.location = new URL('/f/demo/dashboard', origin);
    answerNotificationLocation({ data, origin, ports });
    answerNotificationLocation({ data, origin: 'https://other.example', ports });
    answerNotificationLocation({ data: { type: 'FAMILYFUND_SYNC_REQUEST' }, origin, ports });
    answerNotificationLocation({ data, origin, ports: [] });
    assert.deepEqual(replies, [origin + '/f/demo/notifications', origin + '/f/demo/dashboard']);
});

test('a subscription elsewhere or an unmatched local endpoint cannot make this browser active', async (t) => {
    const { settings, register, writes } = browser(t);
    const other = subscription('other');
    settings.endpointIds = [id(other.endpoint)];
    register('/other-app/', other);
    assert.equal((await check()).status, 'off');
    register('/', subscription('different'));
    assert.equal((await check()).status, 'unlinked');
    register('/build/', other);
    assert.deepEqual(await check(), { status: 'active', subscriptions: [other] });
    settings.endpointIds = [];
    assert.equal((await check()).status, 'unlinked');
    assert.deepEqual(writes, []);
});

test('permission, configuration and session changes are distinct from being off', async (t) => {
    const { settings, register, writes } = browser(t);
    const sub = subscription('active');
    register('/', sub);
    settings.endpointIds = [id(sub.endpoint)];
    Notification.permission = 'denied';
    assert.equal((await check()).status, 'blocked');
    Notification.permission = 'default';
    assert.equal((await check()).status, 'off');
    Notification.permission = 'granted';
    assert.equal((await check()).status, 'active');
    settings.publicKey = 'AQIE';
    assert.equal((await check()).status, 'unlinked');
    settings.publicKey = '';
    assert.equal((await check()).status, 'unavailable');
    settings.userId++;
    assert.equal((await check()).status, 'changed');
    delete window.PushManager;
    assert.equal((await check()).status, 'unsupported');
    assert.deepEqual(writes, []);
});

test('enabling saves the device, and disabling removes only matching browser registrations', async (t) => {
    const { settings, writes, register, worker } = browser(t);
    const sub = subscription('current');
    const legacy = subscription('old');
    const unrelated = subscription('other-user');
    const root = register('/', null);
    worker.ready = Promise.resolve(root);
    root.pushManager.subscribe = async (options) => {
        assert.equal(options.userVisibleOnly, true);
        assert.deepEqual([...options.applicationServerKey], [1, 2, 3]);
        root.pushManager.getSubscription = async () => (sub.removed ? null : sub);
        return sub;
    };
    Notification.permission = 'default';
    Notification.requestPermission = async () => (Notification.permission = 'granted');
    await updateBrowserPush(path, userId, await check());
    assert.deepEqual(writes[0], [
        'POST',
        { userId, endpoint: sub.endpoint, keys: sub.toJSON().keys, contentEncoding: 'aes128gcm' },
    ]);
    register('/web-push/', legacy);
    register('/build/', unrelated);
    const otherId = id('https://push.example.test/other-device');
    settings.endpointIds.push(id(legacy.endpoint), otherId);
    const state = await check();
    assert.deepEqual(state.subscriptions, [sub, legacy]);
    await updateBrowserPush(path, userId, state);
    assert.deepEqual(settings.endpointIds, [otherId]);
    assert.ok(sub.removed && legacy.removed);
    assert.equal(unrelated.removed, undefined);
    assert.notEqual((await check()).status, 'active');
});

test('disconnect is not optimistic when the server fails and checks do not mutate the device', async (t) => {
    const { settings, register } = browser(t);
    const sub = subscription('retained');
    register('/', sub);
    settings.endpointIds.push(id(sub.endpoint));
    const active = await check();
    globalThis.fetch = async () => new Response(null, { status: 503 });
    await assert.rejects(updateBrowserPush(path, userId, active));
    assert.equal(sub.removed, undefined);
    await assert.rejects(check());
    globalThis.fetch = async () => new Response(null, { status: 401 });
    assert.equal((await check()).status, 'changed');
});

test('expired registrations need a new subscription even if the server remembers the endpoint', async (t) => {
    const { register, settings, writes } = browser(t);
    const sub = subscription('expired');
    sub.expirationTime = Date.now() - 1000;
    register('/', sub);
    settings.endpointIds.push(id(sub.endpoint));
    assert.equal((await check()).status, 'unlinked');
    assert.deepEqual(writes, []);
    assert.equal(sub.removed, undefined);
});

test('declining permission never writes and reconnect requires an explicit action', async (t) => {
    const { register, writes } = browser(t);
    Notification.permission = 'default';
    Notification.requestPermission = async () => (Notification.permission = 'denied');
    await updateBrowserPush(path, userId, await check());
    assert.equal((await check()).status, 'blocked');

    const sub = subscription('pending');
    register('/', sub);
    Notification.permission = 'granted';
    const state = await check();
    assert.equal(state.status, 'unlinked');
    assert.deepEqual(writes, []);
    await updateBrowserPush(path, userId, state);
    assert.equal((await check()).status, 'active');
    assert.equal(writes.length, 1);
    assert.equal(writes[0][1].endpoint, sub.endpoint);
});

test(
    'two tabs recheck after a change, permission updates, focus, restoration and reconnect',
    { timeout: 3000 },
    async (t) => {
        const { permission, worker } = browser(t);
        const tabs = [0, 0];
        const both = Promise.withResolvers();
        const stop = tabs.map((_, i) =>
            watchBrowserPush(() => {
                tabs[i]++;
                if (tabs.every(Boolean)) both.resolve();
            }),
        );
        try {
            notifyPushChange();
            await both.promise;
            assert.deepEqual(tabs, [1, 1]);
            stop[0]();
            for (const type of ['pageshow', 'focus', 'online', 'offline']) window.dispatchEvent(new Event(type));
            document.dispatchEvent(new Event('visibilitychange'));
            permission.dispatchEvent(new Event('change'));
            worker.dispatchEvent(new Event('controllerchange'));
            assert.deepEqual(tabs, [1, 8]);
        } finally {
            stop.forEach((dispose) => dispose());
        }
    },
);
