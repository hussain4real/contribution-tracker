export type ClassValue = string | number | boolean | null | undefined | ClassValue[];

/**
 * Pure TypeScript class name joiner (no clsx dependency).
 */
export function cn(...inputs: ClassValue[]): string {
    const classes: string[] = [];

    for (const input of inputs) {
        if (!input) continue;

        if (typeof input === 'string' || typeof input === 'number') {
            const trimmed = String(input).trim();
            if (trimmed) classes.push(trimmed);
        } else if (Array.isArray(input)) {
            const nested = cn(...input);
            if (nested) classes.push(nested);
        }
    }

    return classes.join(' ');
}

const CURRENCY_LOCALES: Record<string, string> = {
    NGN: 'en-NG',
    USD: 'en-US',
    GBP: 'en-GB',
    EUR: 'en-IE',
    GHS: 'en-GH',
    KES: 'en-KE',
    ZAR: 'en-ZA',
    CAD: 'en-CA',
};

const CURRENCY_SYMBOLS: Record<string, string> = {
    NGN: '₦',
    USD: '$',
    GBP: '£',
    EUR: '€',
    GHS: '₵',
    KES: 'KSh',
    ZAR: 'R',
    CAD: 'CA$',
};

export interface FormatCurrencyOptions {
    /** Treat numeric input as minor units (kobo/cents) and divide by 100. Default false. */
    fromMinorUnits?: boolean;
    /** Maximum fraction digits. Defaults to 0 for whole amounts, 2 when fractional. */
    maximumFractionDigits?: number;
    /** Minimum fraction digits. Defaults to 0. */
    minimumFractionDigits?: number;
    /** Display explicit + sign for positive amounts. */
    signed?: boolean;
}

/**
 * Formats a numeric or numeric-string financial amount cleanly with tabular precision.
 */
export function formatCurrency(
    amount: number | string | null | undefined,
    currency = 'NGN',
    options: FormatCurrencyOptions = {},
): string {
    const code = (currency || 'NGN').toUpperCase();
    const raw = typeof amount === 'string' ? Number.parseFloat(amount) : (amount ?? 0);
    const value = Number.isFinite(raw) ? (options.fromMinorUnits ? raw / 100 : raw) : 0;

    const hasFraction = Math.abs(value % 1) > 0.0001;
    const minDigits = options.minimumFractionDigits ?? 0;
    const maxDigits = options.maximumFractionDigits ?? (hasFraction ? 2 : 0);
    const locale = CURRENCY_LOCALES[code] ?? 'en-NG';

    try {
        const formatted = new Intl.NumberFormat(locale, {
            style: 'currency',
            currency: code,
            minimumFractionDigits: minDigits,
            maximumFractionDigits: maxDigits,
            signDisplay: options.signed ? 'exceptZero' : 'auto',
        }).format(value);
        return formatted;
    } catch {
        const symbol = CURRENCY_SYMBOLS[code] ?? `${code} `;
        const sign = options.signed && value > 0 ? '+' : value < 0 ? '-' : '';
        return `${sign}${symbol}${Math.abs(value).toLocaleString('en-US', {
            minimumFractionDigits: minDigits,
            maximumFractionDigits: maxDigits,
        })}`;
    }
}

function parseDate(value: string | number | Date | null | undefined): Date | null {
    if (value === null || value === undefined || value === '') return null;
    if (value instanceof Date) {
        return Number.isNaN(value.getTime()) ? null : value;
    }
    const parsed = new Date(value);
    return Number.isNaN(parsed.getTime()) ? null : parsed;
}

/**
 * Formats an ISO date string or Date into a concise readable date (e.g. "26 Dec 2026").
 */
export function formatDate(
    value: string | number | Date | null | undefined,
    options: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', year: 'numeric' },
): string {
    const date = parseDate(value);
    if (!date) return '—';

    return new Intl.DateTimeFormat('en-GB', options).format(date);
}

/**
 * Formats an ISO timestamp or Date into date + time (e.g. "26 Dec 2026, 14:30").
 */
export function formatDateTime(value: string | number | Date | null | undefined): string {
    const date = parseDate(value);
    if (!date) return '—';

    return new Intl.DateTimeFormat('en-GB', {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
    }).format(date);
}

/**
 * Formats a timestamp relative to now (e.g. "2h ago", "in 3d", "just now").
 */
export function formatRelativeTime(value: string | number | Date | null | undefined): string {
    const date = parseDate(value);
    if (!date) return '—';

    const diffSeconds = Math.round((date.getTime() - Date.now()) / 1000);
    const absSeconds = Math.abs(diffSeconds);

    if (absSeconds < 45) {
        return 'just now';
    }

    const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });

    if (absSeconds < 3600) {
        return rtf.format(Math.round(diffSeconds / 60), 'minute');
    }
    if (absSeconds < 86400) {
        return rtf.format(Math.round(diffSeconds / 3600), 'hour');
    }
    if (absSeconds < 2592000) {
        return rtf.format(Math.round(diffSeconds / 86400), 'day');
    }
    if (absSeconds < 31536000) {
        return rtf.format(Math.round(diffSeconds / 2592000), 'month');
    }

    return rtf.format(Math.round(diffSeconds / 31536000), 'year');
}

/**
 * Returns up to two uppercase initials for a person's name.
 */
export function getInitials(name: string | null | undefined): string {
    if (!name) return '?';
    const parts = name.trim().split(/\s+/).filter(Boolean);
    if (parts.length === 0) return '?';
    if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
    return `${parts[0][0]}${parts[parts.length - 1][0]}`.toUpperCase();
}
