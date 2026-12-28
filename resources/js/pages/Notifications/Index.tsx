import { Link, router, useForm } from '@inertiajs/react';
import { Bell, CheckCheck, CheckCircle2, Clock, MailCheck, Settings2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { BrowserPushCard } from '@/components/BrowserPushCard';
import { InputError } from '@/components/InputError';
import {
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Checkbox,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Pagination,
    Select,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { notificationContent } from '@/lib/notification';
import { routes } from '@/lib/routes';
import { cn, formatDateTime, formatRelativeTime } from '@/lib/utils';
import type { NotificationItem } from '@/types';

interface NotificationFeed {
    data: NotificationItem[];
    current_page: number;
    last_page: number;
    per_page: number;
    total: number;
    from: number;
    to: number;
}

interface NotificationSummary {
    total: number;
    unread: number;
    read: number;
    reminders: number;
    follow_ups: number;
}

interface NotificationFilters {
    status: string;
    type: string;
}

interface NotificationPreferences {
    channels: string[];
    reminder_types: string[];
    digest_frequency: string;
    quiet_hours: {
        enabled: boolean;
        start: string;
        end: string;
        timezone: string;
    };
}

interface NotificationsIndexProps {
    notificationFeed: NotificationFeed;
    notificationSummary: NotificationSummary;
    notificationFilters: NotificationFilters;
    reminderChannels: string[];
    notificationPreferences: NotificationPreferences;
}

const CHANNEL_OPTIONS = [
    { value: 'mail', label: 'Email', description: 'Receipts, reminders, and summaries' },
    { value: 'whatsapp', label: 'WhatsApp', description: 'Requires verified WhatsApp number' },
    { value: 'webpush', label: 'Browser push', description: 'Send reminders to browsers you’ve connected' },
];

const TYPE_OPTIONS = [
    { value: 'contribution_due', label: 'Contribution due' },
    { value: 'contribution_follow_up', label: 'Contribution follow-up' },
    { value: 'campaign_due', label: 'Campaign due' },
    { value: 'receipt', label: 'Payment receipts' },
    { value: 'proof_update', label: 'Payment proof updates' },
    { value: 'dispute_update', label: 'Dispute updates' },
    { value: 'autopay_notice', label: 'Autopay notices' },
];

export default function NotificationsIndex({
    notificationFeed,
    notificationSummary,
    notificationFilters,
    notificationPreferences,
}: NotificationsIndexProps) {
    const { family, auth } = useAppProps();
    const slug = family?.slug ?? '';

    const [markingAll, setMarkingAll] = useState(false);
    const [markingId, setMarkingId] = useState<string | null>(null);
    const [prefsOpen, setPrefsOpen] = useState(false);

    const prefsForm = useForm({
        channels: notificationPreferences.channels ?? [],
        reminder_types: notificationPreferences.reminder_types ?? [],
        digest_frequency: notificationPreferences.digest_frequency ?? 'immediate',
        quiet_hours_enabled: notificationPreferences.quiet_hours?.enabled ?? false,
        quiet_hours_start: notificationPreferences.quiet_hours?.start ?? '22:00',
        quiet_hours_end: notificationPreferences.quiet_hours?.end ?? '07:00',
        timezone: notificationPreferences.quiet_hours?.timezone ?? 'UTC',
    });

    const toggleArrayItem = (field: 'channels' | 'reminder_types', value: string) => {
        const current = prefsForm.data[field];
        const next = current.includes(value) ? current.filter((item) => item !== value) : [...current, value];
        prefsForm.setData(field, next);
    };

    const handleSavePreferences = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (!slug) return;
        prefsForm.put(routes.family.notifications.reminderPreferences(slug), {
            preserveScroll: true,
        });
    };

    const handleFilter = (next: Partial<NotificationFilters>) => {
        if (!slug) return;
        const merged = { ...notificationFilters, ...next };
        router.get(
            routes.withQuery(routes.family.notifications.index(slug), {
                status: merged.status === 'all' ? undefined : merged.status,
                type: merged.type === 'all' ? undefined : merged.type,
            }),
            {},
            { preserveScroll: true, preserveState: true },
        );
    };

    const handleMarkRead = (id: string) => {
        if (!slug) return;
        setMarkingId(id);
        router.patch(
            routes.family.notifications.read(slug, id),
            {},
            {
                preserveScroll: true,
                onFinish: () => setMarkingId(null),
            },
        );
    };

    const handleMarkAllRead = () => {
        if (!slug) return;
        setMarkingAll(true);
        router.post(
            routes.family.notifications.markAllRead(slug),
            {},
            {
                preserveScroll: true,
                onFinish: () => setMarkingAll(false),
            },
        );
    };

    const pageUrl = (page: number) =>
        routes.withQuery(routes.family.notifications.index(slug), {
            status: notificationFilters.status === 'all' ? undefined : notificationFilters.status,
            type: notificationFilters.type === 'all' ? undefined : notificationFilters.type,
            page,
        });

    const paginatedProps = {
        current_page: notificationFeed.current_page,
        last_page: notificationFeed.last_page,
        total: notificationFeed.total,
        from: notificationFeed.total > 0 ? notificationFeed.from : null,
        to: notificationFeed.total > 0 ? notificationFeed.to : null,
        prev_page_url: notificationFeed.current_page > 1 ? pageUrl(notificationFeed.current_page - 1) : null,
        next_page_url:
            notificationFeed.current_page < notificationFeed.last_page
                ? pageUrl(notificationFeed.current_page + 1)
                : null,
    };

    const filtered = notificationFilters.status !== 'all' || notificationFilters.type !== 'all';
    const { from, to, total } = notificationFeed;
    const feedCount = total === 1 ? '1 notification' : `${total} notifications`;
    const stats = [
        { label: 'Total', value: notificationSummary.total, icon: Bell },
        { label: 'Unread', value: notificationSummary.unread, icon: MailCheck },
        { label: 'Reminders', value: notificationSummary.reminders, icon: Clock },
        { label: 'Follow-ups', value: notificationSummary.follow_ups, icon: CheckCircle2 },
    ];

    return (
        <AppLayout title="Notifications">
            <div className="space-y-4 sm:space-y-5">
                <PageHeader
                    title="Notifications"
                    description="Review contribution reminders and payment updates."
                    className="pb-0!"
                    actions={
                        <div className="flex flex-wrap items-center gap-2">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                leftIcon={<Settings2 className="h-3.5 w-3.5" />}
                                aria-expanded={prefsOpen}
                                aria-controls={prefsOpen ? 'notification-preferences' : undefined}
                                onClick={() => setPrefsOpen((prev) => !prev)}
                            >
                                {prefsOpen ? 'Hide preferences' : 'Preferences'}
                            </Button>
                            {notificationSummary.unread > 0 && (
                                <Button
                                    type="button"
                                    size="sm"
                                    loading={markingAll}
                                    leftIcon={<CheckCheck className="h-3.5 w-3.5" />}
                                    onClick={handleMarkAllRead}
                                >
                                    Mark all read
                                </Button>
                            )}
                        </div>
                    }
                />

                <dl
                    aria-label="Notification summary"
                    className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border shadow-xs sm:grid-cols-4"
                >
                    {stats.map(({ label, value, icon: Icon }) => (
                        <div
                            key={label}
                            className="flex flex-wrap items-center justify-between gap-x-1 bg-card px-3 py-2.5 sm:px-4 sm:py-4"
                        >
                            <dt className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground sm:text-sm">
                                <Icon aria-hidden="true" className="hidden size-4 lg:block" />
                                {label}
                            </dt>
                            <dd
                                className={cn(
                                    'text-lg font-semibold tabular-nums sm:text-xl',
                                    label === 'Unread' && value > 0 && 'text-primary',
                                )}
                            >
                                {value}
                            </dd>
                        </div>
                    ))}
                </dl>

                {auth.user && <BrowserPushCard key={auth.user.id} userId={auth.user.id} />}

                {/* Reminder preferences */}
                {prefsOpen && (
                    <Card id="notification-preferences">
                        <CardHeader>
                            <CardTitle as="h2">Reminder preferences</CardTitle>
                            <CardDescription>
                                Choose your preferred channels, notification types, digest frequency, and quiet hours.
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <form onSubmit={handleSavePreferences} className="space-y-6">
                                <div className="space-y-3">
                                    <p className="text-sm font-medium text-foreground">Delivery channels</p>
                                    <div className="grid gap-3 sm:grid-cols-3">
                                        {CHANNEL_OPTIONS.map((ch) => (
                                            <div key={ch.value} className="rounded-lg border border-border p-3">
                                                <Checkbox
                                                    checked={prefsForm.data.channels.includes(ch.value)}
                                                    onChange={() => toggleArrayItem('channels', ch.value)}
                                                    label={ch.label}
                                                    description={ch.description}
                                                />
                                            </div>
                                        ))}
                                    </div>
                                    <InputError message={prefsForm.errors.channels} />
                                </div>

                                <div className="space-y-3">
                                    <p className="text-sm font-medium text-foreground">Notification types</p>
                                    <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
                                        {TYPE_OPTIONS.map((item) => (
                                            <Checkbox
                                                key={item.value}
                                                checked={prefsForm.data.reminder_types.includes(item.value)}
                                                onChange={() => toggleArrayItem('reminder_types', item.value)}
                                                label={item.label}
                                            />
                                        ))}
                                    </div>
                                    <InputError message={prefsForm.errors.reminder_types} />
                                </div>

                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div>
                                        <Label htmlFor="digest_frequency">Digest frequency</Label>
                                        <Select
                                            id="digest_frequency"
                                            value={prefsForm.data.digest_frequency}
                                            onChange={(e) => prefsForm.setData('digest_frequency', e.target.value)}
                                            className="mt-1.5"
                                        >
                                            <option value="immediate">Immediate</option>
                                            <option value="daily">Daily digest</option>
                                            <option value="weekly">Weekly digest</option>
                                        </Select>
                                        <InputError message={prefsForm.errors.digest_frequency} />
                                    </div>

                                    <div>
                                        <Label htmlFor="timezone">Timezone</Label>
                                        <Input
                                            id="timezone"
                                            type="text"
                                            placeholder="Africa/Lagos"
                                            value={prefsForm.data.timezone}
                                            onChange={(e) => prefsForm.setData('timezone', e.target.value)}
                                            invalid={Boolean(prefsForm.errors.timezone)}
                                            className="mt-1.5"
                                        />
                                        <InputError message={prefsForm.errors.timezone} />
                                    </div>
                                </div>

                                <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-4">
                                    <Checkbox
                                        checked={prefsForm.data.quiet_hours_enabled}
                                        onChange={(e) => prefsForm.setData('quiet_hours_enabled', e.target.checked)}
                                        label="Enable quiet hours"
                                        description="Pause non-urgent reminders overnight during the window below."
                                    />

                                    {prefsForm.data.quiet_hours_enabled && (
                                        <div className="grid gap-4 pt-2 sm:grid-cols-2">
                                            <div>
                                                <Label htmlFor="quiet_hours_start">Start time</Label>
                                                <Input
                                                    id="quiet_hours_start"
                                                    type="time"
                                                    value={prefsForm.data.quiet_hours_start}
                                                    onChange={(e) =>
                                                        prefsForm.setData('quiet_hours_start', e.target.value)
                                                    }
                                                    invalid={Boolean(prefsForm.errors.quiet_hours_start)}
                                                    className="mt-1.5"
                                                />
                                                <InputError message={prefsForm.errors.quiet_hours_start} />
                                            </div>
                                            <div>
                                                <Label htmlFor="quiet_hours_end">End time</Label>
                                                <Input
                                                    id="quiet_hours_end"
                                                    type="time"
                                                    value={prefsForm.data.quiet_hours_end}
                                                    onChange={(e) =>
                                                        prefsForm.setData('quiet_hours_end', e.target.value)
                                                    }
                                                    invalid={Boolean(prefsForm.errors.quiet_hours_end)}
                                                    className="mt-1.5"
                                                />
                                                <InputError message={prefsForm.errors.quiet_hours_end} />
                                            </div>
                                        </div>
                                    )}
                                </div>

                                <div className="flex items-center gap-3">
                                    <Button type="submit" loading={prefsForm.processing}>
                                        Save preferences
                                    </Button>
                                    {prefsForm.recentlySuccessful && (
                                        <span className="inline-flex items-center gap-1 text-xs font-medium text-primary">
                                            <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                                            Saved
                                        </span>
                                    )}
                                </div>
                            </form>
                        </CardContent>
                    </Card>
                )}

                {/* Feed */}
                <Card>
                    <CardHeader>
                        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                            <div>
                                <CardTitle as="h2">Activity feed</CardTitle>
                                <CardDescription role="status">
                                    {from > 0 && total > notificationFeed.data.length
                                        ? `Showing ${from}–${to} of ${feedCount}`
                                        : feedCount}
                                </CardDescription>
                            </div>
                            <div className="grid grid-cols-1 gap-2 min-[380px]:grid-cols-2 sm:w-72">
                                <Select
                                    aria-label="Filter by status"
                                    value={notificationFilters.status}
                                    onChange={(e) => handleFilter({ status: e.target.value })}
                                    className="min-w-0"
                                >
                                    <option value="all">All statuses</option>
                                    <option value="unread">Unread</option>
                                    <option value="read">Read</option>
                                </Select>
                                <Select
                                    aria-label="Filter by type"
                                    value={notificationFilters.type}
                                    onChange={(e) => handleFilter({ type: e.target.value })}
                                    className="min-w-0"
                                >
                                    <option value="all">All types</option>
                                    <option value="reminder">Reminders</option>
                                    <option value="follow_up">Follow-ups</option>
                                </Select>
                            </div>
                        </div>
                    </CardHeader>

                    <CardContent>
                        {notificationFeed.data.length === 0 ? (
                            <EmptyState
                                icon={<Bell className="h-5 w-5" />}
                                title={filtered ? 'No matching notifications' : 'No notifications yet'}
                                description={
                                    filtered
                                        ? 'Try a different status or type.'
                                        : 'Your reminders, receipts and updates will appear here.'
                                }
                                action={
                                    filtered && (
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            onClick={() => handleFilter({ status: 'all', type: 'all' })}
                                        >
                                            Clear filters
                                        </Button>
                                    )
                                }
                            />
                        ) : (
                            <ul className="divide-y divide-border overflow-hidden rounded-lg border border-border">
                                {notificationFeed.data.map((item) => {
                                    const isUnread = !item.read_at;
                                    const { title, body, href } = notificationContent(item);

                                    return (
                                        <li
                                            key={item.id}
                                            className={cn(
                                                'flex flex-col gap-2 p-3 sm:flex-row sm:items-start sm:justify-between sm:gap-3 sm:p-4',
                                                isUnread ? 'bg-accent/25' : 'bg-card',
                                            )}
                                        >
                                            <div className="min-w-0 space-y-1 [overflow-wrap:anywhere]">
                                                <h3 className="flex items-baseline gap-2 text-sm font-semibold text-foreground">
                                                    {isUnread && (
                                                        <span className="size-2 shrink-0 rounded-full bg-primary">
                                                            <span className="sr-only">Unread</span>
                                                        </span>
                                                    )}
                                                    {title}
                                                </h3>
                                                {body && (
                                                    <p className="text-sm leading-relaxed text-muted-foreground">
                                                        {body}
                                                    </p>
                                                )}
                                                <div className="flex flex-wrap items-center gap-3 pt-1 text-xs text-muted-foreground">
                                                    <time
                                                        dateTime={item.created_at}
                                                        title={formatDateTime(item.created_at)}
                                                    >
                                                        {formatRelativeTime(item.created_at)}
                                                    </time>
                                                    {href && (
                                                        <Link
                                                            href={href}
                                                            aria-label={`View details for ${title}`}
                                                            className="inline-flex min-h-7 items-center font-medium text-primary hover:underline"
                                                        >
                                                            View details →
                                                        </Link>
                                                    )}
                                                </div>
                                            </div>

                                            {isUnread && (
                                                <Button
                                                    type="button"
                                                    variant="ghost"
                                                    size="sm"
                                                    loading={markingId === item.id}
                                                    aria-label={`Mark read — ${title}`}
                                                    onClick={() => handleMarkRead(item.id)}
                                                    className="shrink-0"
                                                >
                                                    Mark read
                                                </Button>
                                            )}
                                        </li>
                                    );
                                })}
                            </ul>
                        )}

                        <Pagination paginated={paginatedProps} />
                    </CardContent>
                </Card>
            </div>
        </AppLayout>
    );
}
