import { Link, router } from '@inertiajs/react';
import { Bell, CheckCheck } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';
import { cn, formatRelativeTime } from '@/lib/utils';

export interface NotificationBellProps {
    className?: string;
}

export function NotificationBell({ className }: NotificationBellProps) {
    const { family, notifications } = useAppProps();
    const [open, setOpen] = useState(false);
    const [markingAll, setMarkingAll] = useState(false);
    const containerRef = useRef<HTMLDivElement>(null);

    const unreadCount = notifications?.unread_count ?? 0;
    const recent = notifications?.recent ?? [];

    useEffect(() => {
        if (!open) return;
        const onClickOutside = (event: MouseEvent) => {
            if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
                setOpen(false);
            }
        };
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') setOpen(false);
        };
        document.addEventListener('mousedown', onClickOutside);
        document.addEventListener('keydown', onKeyDown);
        return () => {
            document.removeEventListener('mousedown', onClickOutside);
            document.removeEventListener('keydown', onKeyDown);
        };
    }, [open]);

    if (!family) return null;

    const handleMarkAllRead = () => {
        setMarkingAll(true);
        router.post(
            routes.family.notifications.markAllRead(family.slug),
            {},
            {
                preserveScroll: true,
                onFinish: () => setMarkingAll(false),
            },
        );
    };

    return (
        <div ref={containerRef} className={cn('relative', className)}>
            <button
                type="button"
                aria-label={unreadCount > 0 ? `Notifications (${unreadCount} unread)` : 'Notifications'}
                aria-expanded={open}
                aria-haspopup="menu"
                onClick={() => setOpen((prev) => !prev)}
                className="relative inline-flex h-9 w-9 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            >
                <Bell className="h-4 w-4" aria-hidden="true" />
                {unreadCount > 0 && (
                    <span className="absolute top-1 right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] leading-none font-semibold text-primary-foreground tabular-money">
                        {unreadCount > 99 ? '99+' : unreadCount}
                    </span>
                )}
            </button>

            {open && (
                <div
                    role="menu"
                    aria-label="Recent notifications"
                    className="absolute right-0 z-40 mt-2 w-80 max-w-[calc(100vw-2rem)] overflow-hidden rounded-lg border border-border bg-popover shadow-lg"
                >
                    <div className="flex items-center justify-between border-b border-border px-4 py-2.5">
                        <span className="text-sm font-semibold text-foreground">Notifications</span>
                        {unreadCount > 0 && (
                            <button
                                type="button"
                                disabled={markingAll}
                                onClick={handleMarkAllRead}
                                className="inline-flex cursor-pointer items-center gap-1 text-xs font-medium text-primary hover:underline disabled:opacity-50"
                            >
                                <CheckCheck className="h-3.5 w-3.5" aria-hidden="true" />
                                <span>Mark all read</span>
                            </button>
                        )}
                    </div>

                    <div className="max-h-80 divide-y divide-border/70 overflow-y-auto">
                        {recent.length === 0 ? (
                            <div className="px-4 py-8 text-center text-sm text-muted-foreground">
                                You&apos;re all caught up.
                            </div>
                        ) : (
                            recent.map((item) => {
                                const title =
                                    typeof item.data.title === 'string'
                                        ? item.data.title
                                        : typeof item.data.message === 'string'
                                          ? item.data.message
                                          : 'Notification';
                                const body =
                                    typeof item.data.body === 'string'
                                        ? item.data.body
                                        : typeof item.data.title === 'string' && typeof item.data.message === 'string'
                                          ? item.data.message
                                          : null;
                                const href =
                                    typeof item.data.url === 'string'
                                        ? item.data.url
                                        : typeof item.data.action_url === 'string'
                                          ? item.data.action_url
                                          : routes.family.notifications.index(family.slug);

                                return (
                                    <Link
                                        key={item.id}
                                        href={href}
                                        onClick={() => setOpen(false)}
                                        className="block px-4 py-3 transition-colors hover:bg-muted/60"
                                    >
                                        <p className="text-sm leading-snug font-medium text-foreground">{title}</p>
                                        {body && (
                                            <p className="mt-0.5 line-clamp-2 text-xs leading-relaxed text-muted-foreground">
                                                {body}
                                            </p>
                                        )}
                                        <p className="mt-1 text-[11px] text-muted-foreground">
                                            {formatRelativeTime(item.created_at)}
                                        </p>
                                    </Link>
                                );
                            })
                        )}
                    </div>

                    <div className="border-t border-border bg-muted/30 px-4 py-2 text-center">
                        <Link
                            href={routes.family.notifications.index(family.slug)}
                            onClick={() => setOpen(false)}
                            className="text-xs font-medium text-primary hover:underline"
                        >
                            View all notifications
                        </Link>
                    </div>
                </div>
            )}
        </div>
    );
}
