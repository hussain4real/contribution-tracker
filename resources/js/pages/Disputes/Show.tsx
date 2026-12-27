import { Form, router } from '@inertiajs/react';
import { CheckCircle2, Send, Shield, XCircle } from 'lucide-react';
import { useState } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    Label,
    PageHeader,
    Textarea,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatDate, formatDateTime } from '@/lib/utils';

interface DisputeMessage {
    id: number;
    author_name: string;
    is_officer: boolean;
    body: string;
    created_at: string;
}

interface DisputeShowProps {
    dispute: {
        id: number;
        subject: string;
        description: string;
        disputable_type: string;
        disputable_id: number;
        status: string;
        status_label: string;
        is_closed: boolean;
        opened_by_name: string;
        resolution_note: string | null;
        resolved_by_name: string | null;
        resolved_at: string | null;
        created_at: string;
    };
    messages: DisputeMessage[];
    can: {
        reply: boolean;
        resolve: boolean;
    };
}

function statusVariant(status: string): 'warning' | 'info' | 'success' | 'destructive' | 'secondary' {
    switch (status) {
        case 'open':
            return 'warning';
        case 'responded':
            return 'info';
        case 'resolved':
            return 'success';
        case 'rejected':
            return 'destructive';
        default:
            return 'secondary';
    }
}

export default function DisputesShow({ dispute, messages, can }: DisputeShowProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [decision, setDecision] = useState<'resolve' | 'reject' | null>(null);
    const [note, setNote] = useState('');
    const [busy, setBusy] = useState(false);

    const handleDecision = () => {
        if (!decision || note.trim().length < 3) return;
        const url =
            decision === 'resolve'
                ? routes.family.disputes.resolve(slug, dispute.id)
                : routes.family.disputes.reject(slug, dispute.id);

        setBusy(true);
        router.post(
            url,
            { resolution_note: note.trim() },
            {
                preserveScroll: true,
                onFinish: () => {
                    setBusy(false);
                    setDecision(null);
                    setNote('');
                },
            },
        );
    };

    return (
        <AppLayout title={dispute.subject}>
            <PageHeader
                title={dispute.subject}
                description={`Opened by ${dispute.opened_by_name} on ${formatDate(dispute.created_at)} · ${dispute.disputable_type.replaceAll('_', ' ')} #${dispute.disputable_id}`}
                backHref={routes.family.disputes.index(slug)}
                backLabel="Back to disputes"
                badge={<Badge variant={statusVariant(dispute.status)}>{dispute.status_label}</Badge>}
                actions={
                    can.resolve && !dispute.is_closed ? (
                        <>
                            <Button
                                variant="outline"
                                leftIcon={<XCircle className="h-4 w-4 text-destructive" aria-hidden="true" />}
                                onClick={() => {
                                    setDecision('reject');
                                    setNote('');
                                }}
                            >
                                Reject
                            </Button>
                            <Button
                                leftIcon={<CheckCircle2 className="h-4 w-4" aria-hidden="true" />}
                                onClick={() => {
                                    setDecision('resolve');
                                    setNote('');
                                }}
                            >
                                Resolve
                            </Button>
                        </>
                    ) : undefined
                }
            />

            <div className="max-w-3xl space-y-6">
                {dispute.is_closed && dispute.resolution_note && (
                    <Alert
                        variant={dispute.status === 'resolved' ? 'success' : 'destructive'}
                        title={`${dispute.status_label}${dispute.resolved_by_name ? ` by ${dispute.resolved_by_name}` : ''}${dispute.resolved_at ? ` on ${formatDate(dispute.resolved_at)}` : ''}`}
                    >
                        {dispute.resolution_note}
                    </Alert>
                )}

                <Card>
                    <CardHeader>
                        <CardTitle>Original Report</CardTitle>
                        <CardDescription>Submitted by {dispute.opened_by_name}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <p className="text-sm leading-relaxed whitespace-pre-wrap text-foreground">
                            {dispute.description}
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Discussion Thread</CardTitle>
                        <CardDescription>{messages.length} message(s)</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {messages.length === 0 ? (
                            <p className="text-sm text-muted-foreground">No replies yet.</p>
                        ) : (
                            <ul className="space-y-3">
                                {messages.map((msg) => (
                                    <li
                                        key={msg.id}
                                        className={`rounded-lg border p-4 ${
                                            msg.is_officer ? 'border-primary/25 bg-accent/25' : 'border-border bg-card'
                                        }`}
                                    >
                                        <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
                                            <div className="flex items-center gap-2">
                                                <span className="text-sm font-semibold text-foreground">
                                                    {msg.author_name}
                                                </span>
                                                {msg.is_officer && (
                                                    <Badge
                                                        variant="default"
                                                        icon={<Shield className="h-3 w-3" aria-hidden="true" />}
                                                    >
                                                        Officer
                                                    </Badge>
                                                )}
                                            </div>
                                            <span className="text-xs text-muted-foreground">
                                                {formatDateTime(msg.created_at)}
                                            </span>
                                        </div>
                                        <p className="text-sm leading-relaxed whitespace-pre-wrap text-foreground">
                                            {msg.body}
                                        </p>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </CardContent>

                    {can.reply && !dispute.is_closed && (
                        <Form action={routes.family.disputes.reply(slug, dispute.id)} method="post" resetOnSuccess>
                            {({ errors, processing }) => (
                                <>
                                    <CardContent className="border-t border-border/70 pt-4">
                                        <div className="space-y-1.5">
                                            <Label htmlFor="reply-body" required>
                                                Add a reply
                                            </Label>
                                            <Textarea
                                                id="reply-body"
                                                name="body"
                                                required
                                                minLength={2}
                                                placeholder="Write a clear update or follow-up question..."
                                                invalid={Boolean(errors.body)}
                                            />
                                            <InputError message={errors.body} />
                                        </div>
                                    </CardContent>
                                    <CardFooter className="justify-end">
                                        <Button
                                            type="submit"
                                            loading={processing}
                                            leftIcon={<Send className="h-4 w-4" aria-hidden="true" />}
                                        >
                                            Send reply
                                        </Button>
                                    </CardFooter>
                                </>
                            )}
                        </Form>
                    )}
                </Card>
            </div>

            <ConfirmDialog
                open={Boolean(decision)}
                onClose={() => setDecision(null)}
                onConfirm={handleDecision}
                title={decision === 'resolve' ? 'Resolve this dispute?' : 'Reject this dispute?'}
                description="Closing a dispute records your decision note in the audit trail."
                confirmLabel={decision === 'resolve' ? 'Mark resolved' : 'Reject dispute'}
                destructive={decision === 'reject'}
                loading={busy}
            >
                <div className="space-y-1.5">
                    <Label htmlFor="resolution-note" required>
                        Resolution note
                    </Label>
                    <Textarea
                        id="resolution-note"
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                        placeholder="Summarize the verification outcome or next step"
                        required
                    />
                </div>
            </ConfirmDialog>
        </AppLayout>
    );
}
