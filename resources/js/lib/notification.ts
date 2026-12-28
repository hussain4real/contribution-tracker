import type { NotificationItem } from '@/types';

function text(value: unknown) {
    return typeof value === 'string' ? value.trim() : '';
}

export function notificationContent({ data, type }: NotificationItem) {
    const title = text(data?.title);
    const href = text(data?.action_url) || text(data?.url);
    return {
        title: title && title !== type ? title : 'FamilyFund update',
        body: text(data?.message) || text(data?.body),
        href: href.startsWith('/') && !href.startsWith('//') && !href.includes('\\') ? href : undefined,
    };
}
