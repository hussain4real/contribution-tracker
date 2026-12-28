export type AnalyticsIds = { google?: string; cloudflare?: string };
export type Consent = 'allow' | 'decline';
export const consentKey = 'familyfund-public-analytics-v1';
const lifetime = 180 * 24 * 60 * 60;
const pages = new Map([
    ['/', 'FamilyFund'],
    ['/pricing', 'Pricing'],
    ['/register', 'Start a family fund'],
]);

// Never pass arbitrary link text, query strings, or referral paths to a tag.
const campaign = new Map([
    ['utm_source', ['whatsapp', 'facebook', 'instagram']],
    ['utm_medium', ['social', 'referral']],
    ['utm_campaign', ['family_dues']],
    ['utm_content', ['status', 'post', 'intro', 'group', 'demo']],
]);

export function isPublicPage(path: string) {
    return pages.has(path);
}

function safeQuery(url: URL) {
    for (const [key, value] of url.searchParams) {
        if (url.searchParams.getAll(key).length !== 1 || !campaign.get(key)?.includes(value)) return false;
    }
    return true;
}

export function publicVisit(location: string, referrer: string) {
    const url = new URL(location);
    const title = pages.get(url.pathname);
    if (!title || !safeQuery(url) || !['', '#features', '#how-it-works'].includes(url.hash)) return null;
    let source = '';
    if (referrer) {
        if (!URL.canParse(referrer)) return null;
        const from = new URL(referrer);
        if (!['https:', 'http:'].includes(from.protocol)) return null;
        const ownPage = from.origin === url.origin && (pages.has(from.pathname) || from.pathname === '/privacy');
        if ((!ownPage && from.pathname !== '/') || !safeQuery(from) || from.hash) return null;
        if (!ownPage) source = from.origin + '/';
    }
    return { page_location: url.origin + url.pathname + url.search, page_title: title, page_referrer: source };
}

export function readConsent(): Consent | null {
    try {
        const value = JSON.parse(localStorage.getItem(consentKey) || 'null');
        if (
            Number.isSafeInteger(value?.expires) &&
            value.expires > Date.now() &&
            (value.choice === 'allow' || value.choice === 'decline')
        ) {
            return value.choice;
        }
    } catch {
        // Storage may be unavailable. Analytics stays off.
    }
    return null;
}

export function saveConsent(choice: Consent) {
    try {
        localStorage.setItem(consentKey, JSON.stringify({ choice, expires: Date.now() + lifetime * 1000 }));
    } catch {
        return false;
    }
    return true;
}

export function loadCloudflare(token?: string) {
    if (!token || !/^[a-f0-9]{32}$/.test(token) || document.querySelector('script[data-cf-beacon]')) return;
    if (!publicVisit(window.location.href, document.referrer)) return;
    const script = document.createElement('script');
    script.src = 'https://static.cloudflareinsights.com/beacon.min.js';
    script.async = true;
    script.dataset.cfBeacon = JSON.stringify({ token, spa: false });
    document.head.append(script);
}

declare global {
    interface Window {
        dataLayer?: IArguments[];
        [key: `ga-disable-${string}`]: boolean | undefined;
    }
}

let activeId: string | undefined;
let sentSignup = false;
function gtag(..._args: unknown[]) {
    (window.dataLayer ??= []).push(arguments);
}

export function pauseGoogle() {
    if (activeId) window[`ga-disable-${activeId}`] = true;
}

export function stopGoogle() {
    pauseGoogle();
    try {
        for (const cookie of document.cookie.split(';')) {
            const name = cookie.trim().split('=')[0];
            if (/^_ga(?:_[A-Z0-9]+)?$/.test(name)) document.cookie = name + '=; Max-Age=0; Path=/; SameSite=Lax';
        }
    } catch {
        // Cookie access can be blocked even on a first-party page.
    }
}

export function loadGoogle(id?: string) {
    if (!id || !/^G-[A-Z0-9]+$/.test(id) || readConsent() !== 'allow') return;
    const page = publicVisit(window.location.href, document.referrer);
    if (!page) return;
    window[`ga-disable-${id}`] = false;
    if (activeId) return;
    activeId = id;
    gtag('consent', 'default', {
        analytics_storage: 'granted',
        ad_storage: 'denied',
        ad_user_data: 'denied',
        ad_personalization: 'denied',
    });
    gtag('js', new Date());
    // Each eligible visit loads a fresh document. Let the tag send its one initial view.
    gtag('config', id, {
        ...page,
        allow_google_signals: false,
        allow_ad_personalization_signals: false,
        cookie_domain: 'none',
        cookie_expires: lifetime,
        cookie_update: false,
        cookie_flags: 'SameSite=Lax;Secure',
    });
    const script = document.createElement('script');
    script.src = 'https://www.googletagmanager.com/gtag/js?id=' + id;
    script.async = true;
    document.head.append(script);
}

export async function recordSignup() {
    if (
        !activeId ||
        sentSignup ||
        window.location.pathname !== '/register' ||
        readConsent() !== 'allow' ||
        !publicVisit(window.location.href, document.referrer)
    ) {
        return;
    }
    sentSignup = true;
    // A tag that never loads cannot run its own callback or timeout.
    await new Promise<void>((resolve) => {
        const maxWait = 1000;
        const timer = setTimeout(resolve, maxWait);
        const finish = () => {
            clearTimeout(timer);
            resolve();
        };
        try {
            gtag('event', 'sign_up', {
                method: 'email',
                send_to: activeId,
                event_callback: finish,
                event_timeout: maxWait,
            });
        } catch {
            finish();
        }
    });
}
