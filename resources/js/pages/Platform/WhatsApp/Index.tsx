import { Link, router } from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowDownLeft,
    ArrowUpRight,
    CheckCircle2,
    Eye,
    MessageCircle,
    Search,
    Send,
    X,
} from 'lucide-react';
import { useState, type FormEvent } from 'react';
import {
    Badge,
    type BadgeVariant,
    Button,
    buttonClasses,
    Card,
    CardContent,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Pagination,
    Select,
    StatCard,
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
import type { Paginated } from '@/types';

interface WhatsAppDeliveryStats {
    attempts_today: number;
    confirmed_today: number;
    failed_today: number;
    last_7_days_total: number;
    last_7_days_confirmed: number;
    last_7_days_failed: number;
    confirmation_rate_7d: number;
}

interface WhatsAppMessageItem {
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
    wa_timestamp: string | null;
    read_at: string | null;
    created_at: string;
    updated_at: string;
}

interface WhatsAppFilters {
    direction: string;
    status: string;
    template: string;
    family_id: string;
    search: string;
    from: string;
    until: string;
}

interface SelectOption {
    value: string;
    label: string;
}

interface FamilyOptionRow {
    ID: number;
    Name: string;
}

interface WhatsAppIndexProps {
    messages: Paginated<WhatsAppMessageItem>;
    stats: WhatsAppDeliveryStats;
    filters: WhatsAppFilters;
    templates: SelectOption[];
    families: FamilyOptionRow[];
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

export default function WhatsAppIndex({ messages, stats, filters, templates, families }: WhatsAppIndexProps) {
    const [direction, setDirection] = useState(filters.direction);
    const [status, setStatus] = useState(filters.status);
    const [template, setTemplate] = useState(filters.template);
    const [familyId, setFamilyId] = useState(filters.family_id);
    const [search, setSearch] = useState(filters.search);
    const [from, setFrom] = useState(filters.from);
    const [until, setUntil] = useState(filters.until);

    const hasFilters = Boolean(
        filters.direction ||
        filters.status ||
        filters.template ||
        filters.family_id ||
        filters.search ||
        filters.from ||
        filters.until,
    );

    const applyFilters = (event: FormEvent) => {
        event.preventDefault();
        router.get(
            routes.withQuery(routes.platform.whatsapp.index(), {
                direction,
                status,
                template,
                family_id: familyId,
                search: search.trim(),
                from,
                until,
            }),
            {},
            { preserveState: true, preserveScroll: true, replace: true },
        );
    };

    const resetFilters = () => {
        setDirection('');
        setStatus('');
        setTemplate('');
        setFamilyId('');
        setSearch('');
        setFrom('');
        setUntil('');
        router.get(routes.platform.whatsapp.index(), {}, { preserveState: true, preserveScroll: true, replace: true });
    };

    return (
        <PlatformLayout title="WhatsApp Logs">
            <PageHeader
                title="WhatsApp Delivery Log"
                description="Track outbound templates, inbound replies, and Meta delivery confirmation rates across all workspaces. Phone numbers are masked in the list view."
                badge={<Badge variant="secondary">{messages.total.toLocaleString()} messages</Badge>}
            />

            <section
                aria-label="WhatsApp delivery statistics"
                className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4"
            >
                <StatCard
                    label="Attempts Today"
                    value={stats.attempts_today.toLocaleString()}
                    description={`${stats.confirmed_today.toLocaleString()} confirmed · ${stats.failed_today.toLocaleString()} failed`}
                    icon={<Send className="h-4 w-4" />}
                    tone="info"
                />
                <StatCard
                    label="Confirmed Today"
                    value={stats.confirmed_today.toLocaleString()}
                    description="Delivered, read or played today"
                    icon={<CheckCircle2 className="h-4 w-4" />}
                    tone="success"
                />
                <StatCard
                    label="Failed Today"
                    value={stats.failed_today.toLocaleString()}
                    description={`${stats.last_7_days_failed.toLocaleString()} failed in last 7 days`}
                    icon={<AlertTriangle className="h-4 w-4" />}
                    tone={stats.failed_today > 0 ? 'destructive' : 'default'}
                />
                <StatCard
                    label="7-Day Delivery Rate"
                    value={`${stats.confirmation_rate_7d.toFixed(1)}%`}
                    description={`${stats.last_7_days_confirmed.toLocaleString()} of ${stats.last_7_days_total.toLocaleString()} confirmed`}
                    icon={<MessageCircle className="h-4 w-4" />}
                    tone={
                        stats.confirmation_rate_7d >= 90
                            ? 'success'
                            : stats.last_7_days_total === 0
                              ? 'default'
                              : 'warning'
                    }
                />
            </section>

            <Card className="mb-6">
                <CardContent className="p-4 sm:p-5">
                    <form onSubmit={applyFilters} className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        <div className="space-y-1.5 sm:col-span-2">
                            <Label htmlFor="wa-search">Search</Label>
                            <div className="relative">
                                <Search
                                    className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                <Input
                                    id="wa-search"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    placeholder="Phone, message ID, body, error, user, or family..."
                                    className="pl-9"
                                />
                            </div>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="wa-direction">Direction</Label>
                            <Select id="wa-direction" value={direction} onChange={(e) => setDirection(e.target.value)}>
                                <option value="">All directions</option>
                                <option value="outbound">Outbound</option>
                                <option value="inbound">Inbound</option>
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="wa-status">Status</Label>
                            <Select id="wa-status" value={status} onChange={(e) => setStatus(e.target.value)}>
                                <option value="">All statuses</option>
                                <option value="pending">Pending</option>
                                <option value="sent">Sent</option>
                                <option value="delivered">Delivered</option>
                                <option value="read">Read</option>
                                <option value="played">Played</option>
                                <option value="failed">Failed</option>
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="wa-template">Template</Label>
                            <Select id="wa-template" value={template} onChange={(e) => setTemplate(e.target.value)}>
                                <option value="">All templates</option>
                                {templates.map((t) => (
                                    <option key={t.value} value={t.value}>
                                        {t.label}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="wa-family">Family</Label>
                            <Select id="wa-family" value={familyId} onChange={(e) => setFamilyId(e.target.value)}>
                                <option value="">All families</option>
                                {families.map((f) => (
                                    <option key={f.ID} value={String(f.ID)}>
                                        {f.Name}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="wa-from">From date</Label>
                            <Input id="wa-from" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="wa-until">Until date</Label>
                            <Input id="wa-until" type="date" value={until} onChange={(e) => setUntil(e.target.value)} />
                        </div>

                        <div className="flex flex-wrap items-center gap-2 sm:col-span-2 lg:col-span-4">
                            <Button type="submit" size="sm">
                                Apply filters
                            </Button>
                            {hasFilters && (
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    leftIcon={<X className="h-3.5 w-3.5" />}
                                    onClick={resetFilters}
                                >
                                    Clear
                                </Button>
                            )}
                        </div>
                    </form>
                </CardContent>
            </Card>

            <Card>
                <CardContent className="p-0">
                    {messages.data.length === 0 ? (
                        <div className="p-6">
                            <EmptyState
                                icon={<MessageCircle className="h-5 w-5" />}
                                title="No WhatsApp messages found"
                                description={
                                    hasFilters
                                        ? 'No messages match the current filters.'
                                        : 'WhatsApp traffic will appear here once messages are sent or received.'
                                }
                                action={
                                    hasFilters ? (
                                        <Button variant="outline" size="sm" onClick={resetFilters}>
                                            Clear filters
                                        </Button>
                                    ) : undefined
                                }
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Direction</TableHead>
                                    <TableHead>Recipient / Sender</TableHead>
                                    <TableHead>Template / Message</TableHead>
                                    <TableHead>Workspace</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Timestamp</TableHead>
                                    <TableHead className="text-right">Action</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {messages.data.map((msg) => {
                                    const counterparty = msg.direction === 'outbound' ? msg.to_masked : msg.from_masked;
                                    return (
                                        <TableRow key={msg.id}>
                                            <TableCell>
                                                {msg.direction === 'outbound' ? (
                                                    <Badge variant="info" icon={<ArrowUpRight className="h-3 w-3" />}>
                                                        Outbound
                                                    </Badge>
                                                ) : (
                                                    <Badge
                                                        variant="default"
                                                        icon={<ArrowDownLeft className="h-3 w-3" />}
                                                    >
                                                        Inbound
                                                    </Badge>
                                                )}
                                            </TableCell>
                                            <TableCell>
                                                <span className="block font-mono text-xs text-foreground">
                                                    {counterparty || '—'}
                                                </span>
                                                {msg.user_name && (
                                                    <span className="block text-xs text-muted-foreground">
                                                        {msg.user_name}
                                                    </span>
                                                )}
                                            </TableCell>
                                            <TableCell className="max-w-xs">
                                                <p className="truncate text-sm font-medium text-foreground">
                                                    {msg.template_label}
                                                </p>
                                                {msg.body && (
                                                    <p className="truncate text-xs text-muted-foreground">{msg.body}</p>
                                                )}
                                                {msg.error_message && (
                                                    <p className="truncate text-xs text-destructive">
                                                        {msg.error_code ? `${msg.error_code}: ` : ''}
                                                        {msg.error_message}
                                                    </p>
                                                )}
                                            </TableCell>
                                            <TableCell>
                                                {msg.family_id && msg.family_name ? (
                                                    <Link
                                                        href={routes.platform.families.show(msg.family_id)}
                                                        className="text-sm font-medium text-foreground hover:text-primary hover:underline"
                                                    >
                                                        {msg.family_name}
                                                    </Link>
                                                ) : (
                                                    <span className="text-xs text-muted-foreground">—</span>
                                                )}
                                            </TableCell>
                                            <TableCell>
                                                <Badge variant={statusBadgeVariant(msg.status_color)}>
                                                    {msg.status_label}
                                                </Badge>
                                            </TableCell>
                                            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                                                {formatDateTime(msg.created_at)}
                                            </TableCell>
                                            <TableCell className="text-right">
                                                <Link
                                                    href={routes.platform.whatsapp.show(msg.id)}
                                                    className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                                                >
                                                    <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                                                    <span>Inspect</span>
                                                </Link>
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <Pagination paginated={messages} />
        </PlatformLayout>
    );
}
