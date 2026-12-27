import { Link } from '@inertiajs/react';
import { ChevronRight, MessageCircle } from 'lucide-react';
import { Badge, Card, EmptyState, PageHeader } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatRelativeTime, getInitials } from '@/lib/utils';

interface ThreadSummary {
    phone: string;
    member_id: number | null;
    member_name: string | null;
    last_at: string;
    last_body: string | null;
    message_count: number;
}

interface InboxIndexProps {
    threads: ThreadSummary[];
}

export default function InboxIndex({ threads }: InboxIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    return (
        <AppLayout title="WhatsApp Inbox">
            <PageHeader
                title="WhatsApp inbox"
                description="Conversations exchanged with family members on WhatsApp. Replies are available within 24 hours of a member's last message."
            />

            {threads.length === 0 ? (
                <EmptyState
                    icon={<MessageCircle className="h-5 w-5" aria-hidden="true" />}
                    title="No WhatsApp messages yet"
                    description="Inbound and outbound WhatsApp notifications and replies for this family will appear here."
                />
            ) : (
                <Card className="divide-y divide-border/70 overflow-hidden">
                    {threads.map((thread) => (
                        <Link
                            key={thread.phone}
                            href={routes.family.inbox.whatsapp.show(slug, thread.phone)}
                            className="flex items-center gap-3.5 px-4 py-3.5 transition-colors hover:bg-muted/50 sm:px-5"
                        >
                            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
                                {thread.member_name ? (
                                    getInitials(thread.member_name)
                                ) : (
                                    <MessageCircle className="h-4 w-4" aria-hidden="true" />
                                )}
                            </div>

                            <div className="min-w-0 flex-1">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <p className="truncate text-sm font-semibold text-foreground">
                                        {thread.member_name ?? `+${thread.phone}`}
                                    </p>
                                    <span className="shrink-0 text-xs text-muted-foreground">
                                        {formatRelativeTime(thread.last_at)}
                                    </span>
                                </div>
                                <div className="mt-0.5 flex items-center gap-2">
                                    <p className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
                                        {thread.last_body || 'Template message'}
                                    </p>
                                    <Badge variant="secondary" className="shrink-0 text-[11px] tabular-money">
                                        {thread.message_count}
                                    </Badge>
                                </div>
                                {thread.member_name && (
                                    <p className="mt-0.5 font-mono text-[11px] text-muted-foreground">
                                        +{thread.phone}
                                    </p>
                                )}
                            </div>

                            <ChevronRight className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                        </Link>
                    ))}
                </Card>
            )}
        </AppLayout>
    );
}
