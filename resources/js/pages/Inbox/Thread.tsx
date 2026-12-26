import { useForm } from '@inertiajs/react';
import { Clock, MessageCircle, Send } from 'lucide-react';
import { useEffect, useRef, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Alert, Badge, Button, Card, CardContent, EmptyState, PageHeader, Textarea } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { cn, formatDateTime } from '@/lib/utils';

interface ThreadMessage {
    id: number;
    direction: 'inbound' | 'outbound' | (string & {});
    body: string | null;
    template_name: string | null;
    status: string;
    created_at: string;
}

interface ThreadMember {
    id: number;
    name: string;
}

interface InboxThreadProps {
    phone: string;
    messages: ThreadMessage[];
    canReply: boolean;
    replyWindowHours: number;
    member: ThreadMember | null;
}

export default function InboxThread({ phone, messages, canReply, replyWindowHours, member }: InboxThreadProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const endRef = useRef<HTMLDivElement>(null);

    const form = useForm({ body: '' });

    useEffect(() => {
        endRef.current?.scrollIntoView({ behavior: 'smooth' });
    }, [messages.length]);

    const submit = (e: FormEvent) => {
        e.preventDefault();
        if (!canReply || !form.data.body.trim()) return;
        form.post(routes.family.inbox.whatsapp.reply(slug, phone), {
            preserveScroll: true,
            onSuccess: () => form.reset(),
        });
    };

    const title = member ? member.name : `+${phone}`;

    return (
        <AppLayout title={`WhatsApp — ${title}`}>
            <PageHeader
                title={title}
                description={member ? `WhatsApp number: +${phone}` : 'Unlinked WhatsApp contact'}
                backHref={routes.family.inbox.whatsapp.index(slug)}
                backLabel="Back to inbox"
                badge={
                    <Badge variant={canReply ? 'success' : 'secondary'}>
                        <Clock className="h-3 w-3" aria-hidden="true" />
                        {canReply ? 'Reply window open' : 'Window closed'}
                    </Badge>
                }
            />

            <Card className="flex min-h-[480px] flex-col overflow-hidden">
                <CardContent className="flex-1 space-y-3 overflow-y-auto bg-muted/20 p-4 sm:p-5">
                    {messages.length === 0 ? (
                        <EmptyState
                            icon={<MessageCircle className="h-5 w-5" aria-hidden="true" />}
                            title="No messages in this thread"
                            description="Messages exchanged with this WhatsApp number will appear chronologically here."
                        />
                    ) : (
                        messages.map((msg) => {
                            const outbound = msg.direction === 'outbound';
                            return (
                                <div
                                    key={msg.id}
                                    className={cn('flex flex-col', outbound ? 'items-end' : 'items-start')}
                                >
                                    <div
                                        className={cn(
                                            'max-w-[82%] rounded-2xl px-3.5 py-2.5 text-sm leading-relaxed shadow-xs sm:max-w-[70%]',
                                            outbound
                                                ? 'rounded-br-sm bg-primary text-primary-foreground'
                                                : 'rounded-bl-sm border border-border bg-card text-foreground',
                                        )}
                                    >
                                        {msg.template_name && !msg.body && (
                                            <p className="text-xs font-medium italic opacity-85">
                                                Template: {msg.template_name}
                                            </p>
                                        )}
                                        {msg.body && <p className="whitespace-pre-wrap break-words">{msg.body}</p>}
                                        {msg.template_name && msg.body && (
                                            <p className="mt-1 text-[11px] opacity-75">Template: {msg.template_name}</p>
                                        )}
                                    </div>
                                    <span className="mt-1 px-1 text-[11px] text-muted-foreground">
                                        {formatDateTime(msg.created_at)}
                                        {outbound && msg.status ? ` · ${msg.status}` : ''}
                                    </span>
                                </div>
                            );
                        })
                    )}
                    <div ref={endRef} />
                </CardContent>

                <div className="border-t border-border bg-card p-4">
                    {canReply ? (
                        <form onSubmit={submit} className="space-y-2.5">
                            <div className="flex items-end gap-2.5">
                                <Textarea
                                    value={form.data.body}
                                    onChange={(e) => form.setData('body', e.target.value)}
                                    onKeyDown={(e) => {
                                        if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
                                            submit(e);
                                        }
                                    }}
                                    placeholder="Write a reply on WhatsApp… (Ctrl/Cmd + Enter to send)"
                                    maxLength={4096}
                                    rows={2}
                                    invalid={Boolean(form.errors.body)}
                                    className="min-h-[56px] flex-1"
                                />
                                <Button
                                    type="submit"
                                    loading={form.processing}
                                    disabled={!form.data.body.trim()}
                                    leftIcon={<Send className="h-4 w-4" aria-hidden="true" />}
                                >
                                    Send
                                </Button>
                            </div>
                            <InputError message={form.errors.body} />
                        </form>
                    ) : (
                        <Alert variant="info">
                            Free-form WhatsApp replies are only allowed within {replyWindowHours} hours of the
                            member&apos;s last inbound message.
                        </Alert>
                    )}
                </div>
            </Card>
        </AppLayout>
    );
}
