import assert from 'node:assert/strict';
import test from 'node:test';

import { publicVisit } from '../resources/js/lib/publicAnalytics.ts';

const origin = 'https://familyfunds.app';
const register = origin + '/register';
const id = 'G-TESTONLY01';
const campaign = '?utm_source=whatsapp&utm_medium=social&utm_campaign=family_dues&utm_content=status';

test('only vetted public campaign URLs reach the tags', () => {
    for (const path of ['/', '/pricing', '/register']) {
        const page = publicVisit(origin + path + campaign, 'https://www.google.com/');
        assert.equal(page.page_location, origin + path + campaign);
        assert.equal(page.page_referrer, 'https://www.google.com/');
    }
    assert.equal(publicVisit(register, origin + '/pricing').page_referrer, '');
    for (const path of [
        '/login',
        '/email/verify',
        '/settings/profile',
        '/dashboard',
        '/f/demo/payments',
        '/register/complete',
        '/register?invitation_token=secret',
        '/register?invitation=secret',
        '/register?email=person@example.test',
        '/register?utm_content=person@example.test',
        '/register?utm_source=whatsapp&utm_source=instagram',
        '/register#token',
        '/?gclid=unique',
    ]) {
        assert.equal(publicVisit(origin + path, ''), null, path);
        assert.equal(publicVisit(register, origin + path), null, 'referrer ' + path);
    }
});

async function environment(t) {
    const scripts = [];
    const storage = new Map();
    const cleared = [];
    const globals = {
        window: { location: new URL(register + campaign) },
        localStorage: {
            getItem: (k) => storage.get(k) ?? null,
            setItem: (k, v) => storage.set(k, v),
        },
        document: {
            referrer: '',
            get cookie() {
                return '_ga=qa; _ga_TESTONLY01=qa; session=untouched';
            },
            set cookie(value) {
                cleared.push(value.split('=')[0]);
            },
            head: { append: (script) => scripts.push(script) },
            createElement: () => ({ dataset: {} }),
            querySelector: () => scripts.find((script) => script.dataset.cfBeacon),
        },
    };
    for (const [key, value] of Object.entries(globals)) {
        const old = Object.getOwnPropertyDescriptor(globalThis, key);
        Object.defineProperty(globalThis, key, { configurable: true, value });
        t.after(() => (old ? Object.defineProperty(globalThis, key, old) : delete globalThis[key]));
    }
    const analytics = await import('../resources/js/lib/publicAnalytics.ts?test=' + encodeURIComponent(t.name));
    const calls = () => (window.dataLayer ?? []).map((command) => Array.from(command));
    const events = () =>
        calls()
            .filter(([command]) => command === 'event')
            .map(([, name]) => name);
    return { analytics, scripts, storage, cleared, calls, events };
}

test('Cloudflare loads once without SPA tracking, Google is opt-in and fails closed', async (t) => {
    const { analytics, scripts, storage, calls } = await environment(t);
    const token = 'a'.repeat(32);
    analytics.loadCloudflare(token);
    analytics.loadCloudflare(token);
    for (const pref of ['', 'not JSON', JSON.stringify({ choice: 'allow', expires: Date.now() - 1 })]) {
        storage.set(analytics.consentKey, pref);
        analytics.loadGoogle(id);
    }
    analytics.saveConsent('decline');
    analytics.loadGoogle(id);
    localStorage.getItem = () => {
        throw new Error('storage denied');
    };
    analytics.loadGoogle(id);
    assert.equal(scripts.length, 1);
    assert.equal(scripts[0].src, 'https://static.cloudflareinsights.com/beacon.min.js');
    assert.deepEqual(JSON.parse(scripts[0].dataset.cfBeacon), { token, spa: false });
    assert.deepEqual(calls(), []);
});

test('consent measures one public view and one successful family creation with no account fields', async (t) => {
    const { analytics, scripts, calls, events } = await environment(t);
    analytics.saveConsent('allow');
    analytics.loadGoogle(id);
    analytics.loadGoogle(id);
    assert.equal(scripts.length, 1);
    assert.equal(calls()[0][2].ad_storage, 'denied');
    const configs = calls().filter(([kind]) => kind === 'config');
    assert.equal(configs.length, 1);
    assert.equal(configs[0][1], id);
    assert.equal(configs[0][2].page_location, register + campaign);
    assert.notEqual(configs[0][2].send_page_view, false);
    assert.equal(configs[0][2].allow_google_signals, false);
    assert.equal(configs[0][2].allow_ad_personalization_signals, false);
    window.location = new URL(origin + '/pricing');
    await analytics.recordSignup();
    assert.deepEqual(events(), []);
    window.location = new URL(register + campaign);
    let done = false;
    const delivery = analytics.recordSignup().then(() => (done = true));
    await analytics.recordSignup();
    assert.deepEqual(events(), ['sign_up']);
    assert.equal(done, false);
    const { event_callback, event_timeout, ...payload } = calls().at(-1)[2];
    assert.deepEqual(payload, { method: 'email', send_to: id });
    assert.equal(event_timeout, 1000);
    event_callback();
    await delivery;
    assert.equal(done, true);
});

test('a missing or slow tag can delay signup navigation by at most one second', async (t) => {
    const { analytics, calls } = await environment(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    analytics.saveConsent('allow');
    analytics.loadGoogle(id);
    let completions = 0;
    const delivery = analytics.recordSignup().then(() => completions++);
    t.mock.timers.tick(999);
    await Promise.resolve();
    assert.equal(completions, 0);
    t.mock.timers.tick(1);
    await delivery;
    calls().at(-1)[2].event_callback();
    assert.equal(completions, 1);
});

test('a broken tag cannot interrupt an already saved registration', async (t) => {
    const { analytics } = await environment(t);
    analytics.saveConsent('allow');
    analytics.loadGoogle(id);
    window.dataLayer.push = () => {
        throw new Error('Tag unavailable');
    };
    await analytics.recordSignup();
});

test('a restored document can pause analytics without losing the visitor choice', async (t) => {
    const { analytics, cleared } = await environment(t);
    analytics.saveConsent('allow');
    analytics.loadGoogle(id);
    analytics.pauseGoogle();
    assert.equal(window['ga-disable-' + id], true);
    assert.equal(analytics.readConsent(), 'allow');
    assert.deepEqual(cleared, []);
});

test('revocation prevents signup, removes analytics cookies and preserves the session', async (t) => {
    const { analytics, events, cleared } = await environment(t);
    analytics.saveConsent('allow');
    analytics.loadGoogle(id);
    analytics.saveConsent('decline');
    analytics.stopGoogle();
    await analytics.recordSignup();
    assert.deepEqual(events(), []);
    assert.equal(window['ga-disable-' + id], true);
    assert.deepEqual(cleared, ['_ga', '_ga_TESTONLY01']);
});

test('existing consent never permits tags on an invitation or private referrer', async (t) => {
    const { analytics, scripts } = await environment(t);
    analytics.saveConsent('allow');
    window.location = new URL(register + '?invitation=secret');
    analytics.loadGoogle(id);
    analytics.loadCloudflare('a'.repeat(32));
    window.location = new URL(register);
    document.referrer = origin + '/f/demo/dashboard';
    analytics.loadGoogle(id);
    analytics.loadCloudflare('a'.repeat(32));
    assert.deepEqual(scripts, []);
});
