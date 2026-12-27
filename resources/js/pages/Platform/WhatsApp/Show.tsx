import { Link } from '@inertiajs/react';
import { ArrowDownLeft, ArrowUpRight, Code2, MessageSquareText } from 'lucide-react';
import {
    Alert,
    Badge,
    type BadgeVariant,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    EmptyState,
    PageHeader,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';
import { formatDateTime } from '@/lib/utils';

interface WhatsAppMessageDetail {
    id: number;
    wa_message_id: string | null;
    direction: 'inbound' | 'outbound';
    from: string | null;
    from_masked: string;
    to: string | null;
    to_masked: string;
    type: string;
    body: string | null;
    template_name: string | null;
    template_label: string;
    status: string;
    status_label: string;
    status_color: string;
    error_code: string | null;
    error_message: string | null;
    family_id: number | null;
    family_name: string | null;
    user_id: number | null;
    user_name: string | null;
    user_email: string | null;
    wa_timestamp: string | null;
    read_at: string | null;
    created_at: string;
    updated_at: string;
    payload: Record<string, string>;
}

interface WhatsAppShowProps {
    message: WhatsAppMessageDetail;
}

function statusBadgeVariant(color: string): BadgeVariant {
    switch (color) {
        case 'success':
            return 'success';
        case 'danger':
            return 'destructive';
        case 'info':
            return 'info';
        default:
            return 'secondary';
    }
}

function formatPayloadValue(value: string): string {
    const trimmed = value.trim();
    if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
        try {
            return JSON.stringify(JSON.parse(trimmed), null, 2);
        } catch {
            return value;
        }
    }
    return value;
}

export default function WhatsAppShow({ message }: WhatsAppShowProps) {
    const payloadEntries = Object.entries(message.payload ?? {}).sort((a, b) => a[0].localeCompare(b[0]));

    return (
        <PlatformLayout title={`Message #${message.id}`}>
            <PageHeader
                backHref={routes.platform.whatsapp.index()}
                backLabel="Back to WhatsApp logs"
                title={message.template_label}
                description={message.wa_message_id ? `WhatsApp ID: ${message.wa_message_id}` : `Record #${message.id}`}
                badge={
                    <div className="flex flex-wrap items-center gap-1.5">
                        {message.direction === 'outbound' ? (
                            <Badge variant="info" icon={<ArrowUpRight className="h-3 w-3" />}>
                                Outbound
                            </Badge>
                        ) : (
                            <Badge variant="default" icon={<ArrowDownLeft className="h-3 w-3" />}>
                                Inbound
                            </Badge>
                        )}
                        <Badge variant={statusBadgeVariant(message.status_color)}>{message.status_label}</Badge>
                    </div>
                }
            />

            {(message.error_code || message.error_message) && (
                <Alert
                    variant="destructive"
                    title={message.error_code ? `Delivery error (${message.error_code})` : 'Delivery error'}
                    className="mb-6"
                >
                    <p>{message.error_message ?? 'The provider reported an error delivering this message.'}</p>
                </Alert>
            )}

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle>Message Metadata</CardTitle>
                        <CardDescription>
                            Full routing details, provider IDs, and linked workspace records.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <dl className="divide-y divide-border/70 text-sm">
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">From</dt>
                                <dd className="font-mono text-xs text-foreground">{message.from ?? '—'}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">To</dt>
                                <dd className="font-mono text-xs text-foreground">{message.to ?? '—'}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Type</dt>
                                <dd className="capitalize text-foreground">{message.type || '—'}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Template name</dt>
                                <dd className="font-mono text-xs text-foreground">{message.template_name ?? '—'}</dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">WA message ID</dt>
                                <dd className="max-w-[60%] break-all text-right font-mono text-xs text-foreground">
                                    {message.wa_message_id ?? '—'}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Family</dt>
                                <dd>
                                    {message.family_id && message.family_name ? (
                                        <Link
                                            href={routes.platform.families.show(message.family_id)}
                                            className="font-medium text-primary hover:underline"
                                        >
                                            {message.family_name}
                                        </Link>
                                    ) : (
                                        <span className="text-muted-foreground">—</span>
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">User</dt>
                                <dd className="text-right">
                                    {message.user_id && message.user_name ? (
                                        <>
                                            <Link
                                                href={routes.platform.users.show(message.user_id)}
                                                className="font-medium text-primary hover:underline"
                                            >
                                                {message.user_name}
                                            </Link>
                                            {message.user_email && (
                                                <span className="block text-xs text-muted-foreground">
                                                    {message.user_email}
                                                </span>
                                            )}
                                        </>
                                    ) : (
                                        <span className="text-muted-foreground">—</span>
                                    )}
                                </dd>
                            </div>
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Recorded at</dt>
                                <dd className="text-foreground">{formatDateTime(message.created_at)}</dd>
                            </div>
                            {message.wa_timestamp && (
                                <div className="flex items-start justify-between gap-4 py-2.5">
                                    <dt className="text-muted-foreground">Provider timestamp</dt>
                                    <dd className="text-foreground">{formatDateTime(message.wa_timestamp)}</dd>
                                </div>
                            )}
                            {message.read_at && (
                                <div className="flex items-start justify-between gap-4 py-2.5">
                                    <dt className="text-muted-foreground">Read at</dt>
                                    <dd className="text-foreground">{formatDateTime(message.read_at)}</dd>
                                </div>
                            )}
                            <div className="flex items-start justify-between gap-4 py-2.5">
                                <dt className="text-muted-foreground">Updated at</dt>
                                <dd className="text-foreground">{formatDateTime(message.updated_at)}</dd>
                            </div>
                        </dl>
                    </CardContent>
                </Card>

                <Card className="flex flex-col">
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <MessageSquareText className="h-4 w-4 text-primary" aria-hidden="true" />
                            <span>Message Body</span>
                        </CardTitle>
                        <CardDescription>Full rendered text content stored for this message.</CardDescription>
                    </CardHeader>
                    <CardContent className="flex-1">
                        {message.body ? (
                            <div className="rounded-lg border border-border bg-muted/30 p-4 text-sm leading-relaxed whitespace-pre-wrap text-foreground">
                                {message.body}
                            </div>
                        ) : (
                            <EmptyState
                                title="No text body stored"
                                description="This message may have been sent as a template or media payload without inline text."
                            />
                        )}
                    </CardContent>
                </Card>
            </div>

            <Card className="mt-6">
                <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                        <Code2 className="h-4 w-4 text-primary" aria-hidden="true" />
                        <span>Raw Payload</span>
                    </CardTitle>
                    <CardDescription>
                        Webhook or API metadata recorded with this message ({payloadEntries.length} keys).
                    </CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                    {payloadEntries.length === 0 ? (
                        <div className="p-5 pt-0 sm:p-6 sm:pt-0">
                            <EmptyState
                                title="No payload data"
                                description="No additional payload keys were stored for this message."
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead className="w-56">Key</TableHead>
                                    <TableHead>Value</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {payloadEntries.map(([key, value]) => (
                                    <TableRow key={key}>
                                        <TableCell className="align-top font-mono text-xs font-medium text-muted-foreground">
                                            {key}
                                        </TableCell>
                                        <TableCell>
                                            <pre className="max-h-72 overflow-x-auto rounded-md bg-muted/40 p-2.5 font-mono text-xs whitespace-pre-wrap text-foreground">
                                                {formatPayloadValue(value) || '—'}
                                            </pre>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>
        </PlatformLayout>
    );
}
