import { Link, router } from '@inertiajs/react';
import { Bell, CheckCheck } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useAppProps } from '@/hooks/useAppProps';
import { notificationContent } from '@/lib/notification';
import { routes } from '@/lib/routes';
import { cn, formatRelativeTime } from '@/lib/utils';

export interface NotificationBellProps {
    className?: string;
}

export function NotificationBell({ className }: NotificationBellProps) {
    const { family, notifications } = useAppProps();
    const [open, setOpen] = useState(false);
    const [markingAll, setMarkingAll] = useState(false);
    const panelId = useId();
    const trigger = useRef<HTMLButtonElement>(null);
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
            if (event.key === 'Escape') {
                setOpen(false);
                trigger.current?.focus();
            }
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
        trigger.current?.focus({ preventScroll: true });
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
        <div
            ref={containerRef}
            className={cn('sm:relative', className)}
            onBlur={(event) => {
                if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) setOpen(false);
            }}
        >
            <button
                type="button"
                aria-label={unreadCount > 0 ? `Notifications (${unreadCount} unread)` : 'Notifications'}
                aria-expanded={open}
                ref={trigger}
                aria-controls={open ? panelId : undefined}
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
                    id={panelId}
                    role="region"
                    aria-label="Recent notifications"
                    className="absolute top-full right-4 z-40 mt-1 flex max-h-[calc(100dvh-9rem)] w-80 max-w-[calc(100vw-2rem)] flex-col overflow-hidden rounded-lg border border-border bg-popover shadow-lg sm:right-0 sm:mt-2"
                >
                    <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
                        <span className="text-sm font-semibold text-foreground">Notifications</span>
                        {unreadCount > 0 && (
                            <button
                                type="button"
                                disabled={markingAll}
                                onClick={handleMarkAllRead}
                                className="inline-flex min-h-7 cursor-pointer items-center gap-1 text-xs font-medium text-primary hover:underline disabled:opacity-50"
                            >
                                <CheckCheck className="h-3.5 w-3.5" aria-hidden="true" />
                                <span>Mark all read</span>
                            </button>
                        )}
                    </div>

                    <div className="min-h-0 max-h-80 divide-y divide-border/70 overflow-y-auto">
                        {recent.length === 0 ? (
                            <div role="status" className="px-4 py-8 text-center text-sm text-muted-foreground">
                                You&apos;re all caught up.
                            </div>
                        ) : (
                            recent.map((item) => {
                                const { title, body, href } = notificationContent(item);

                                return (
                                    <Link
                                        key={item.id}
                                        href={href ?? routes.family.notifications.index(family.slug)}
                                        onClick={() => setOpen(false)}
                                        className="block px-4 py-3 [overflow-wrap:anywhere] transition-colors hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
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

                    <div className="shrink-0 border-t border-border bg-muted/30 px-4 py-2 text-center">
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
