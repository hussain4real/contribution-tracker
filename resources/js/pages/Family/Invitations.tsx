import { router } from '@inertiajs/react';
import { Mail, MessageCircle, Trash2, UserPlus } from 'lucide-react';
import { useEffect, useState } from 'react';
import { InvitationDialog, type InvitationOptions } from '@/components/InvitationDialog';
import {
    Badge,
    Button,
    Card,
    CardContent,
    ConfirmDialog,
    EmptyState,
    PageHeader,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatDate } from '@/lib/utils';

interface InvitationRow {
    id: number;
    email: string | null;
    delivery_method: 'email' | 'whatsapp' | (string & {});
    delivery_method_label: string;
    delivery_status: 'queued' | 'sending' | 'not_sent' | 'submitted' | 'unconfirmed' | null;
    whatsapp_phone: string | null;
    contact: string;
    role: string;
    role_label: string;
    family_category_id: number | null;
    category_label: string | null;
    invited_by: string | null;
    is_accepted: boolean;
    is_expired: boolean;
    is_pending: boolean;
    can_cancel: boolean;
    expires_at: string;
    created_at: string;
}

interface FamilyInvitationsProps extends InvitationOptions {
    invitations: InvitationRow[];
    family_name: string;
    open_invite_form: boolean;
}

export default function FamilyInvitations({
    invitations,
    family_name,
    open_invite_form,
    defaultCountry,
    roles,
    categories,
}: FamilyInvitationsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [inviteOpen, setInviteOpen] = useState(open_invite_form);
    const [cancelling, setCancelling] = useState<InvitationRow | null>(null);
    const [busy, setBusy] = useState(false);

    useEffect(() => {
        if (
            inviteOpen ||
            cancelling ||
            !invitations.some(
                (row) => row.is_pending && (row.delivery_status === 'queued' || row.delivery_status === 'sending'),
            )
        )
            return;
        const timer = window.setTimeout(() => router.reload({ only: ['invitations'] }), 5000);
        return () => window.clearTimeout(timer);
    }, [invitations, inviteOpen, cancelling]);

    const handleCancel = () => {
        if (!cancelling) return;
        setBusy(true);
        router.delete(routes.family.settings.invitationsDestroy(slug, cancelling.id), {
            preserveScroll: true,
            onFinish: () => {
                setBusy(false);
                setCancelling(null);
            },
        });
    };

    const statusBadge = (inv: InvitationRow) => {
        if (inv.is_accepted) return <Badge variant="success">Accepted</Badge>;
        if (inv.delivery_status === 'not_sent') return <Badge variant="destructive">Not sent</Badge>;
        if (inv.is_expired) return <Badge variant="secondary">Expired</Badge>;
        if (inv.delivery_status === 'queued') return <Badge variant="info">Queued</Badge>;
        if (inv.delivery_status === 'sending') return <Badge variant="info">Sending</Badge>;
        if (inv.delivery_status === 'unconfirmed') return <Badge variant="warning">Delivery unconfirmed</Badge>;
        if (inv.delivery_status === 'submitted') return <Badge variant="info">Awaiting acceptance</Badge>;
        return <Badge variant="warning">Pending</Badge>;
    };

    return (
        <AppLayout title="Invitations">
            <PageHeader
                title="Family Invitations"
                description={`Invite new members to join ${family_name} via email or WhatsApp.`}
                actions={
                    <Button
                        leftIcon={<UserPlus className="h-4 w-4" aria-hidden="true" />}
                        onClick={() => setInviteOpen(true)}
                    >
                        Send invitation
                    </Button>
                }
            />

            {invitations.length === 0 ? (
                <EmptyState
                    icon={<UserPlus className="h-5 w-5" />}
                    title="No invitations sent yet"
                    description="Invite relatives or group members so they can track their dues and download receipts."
                    action={<Button onClick={() => setInviteOpen(true)}>Send first invitation</Button>}
                />
            ) : (
                <Card className="overflow-hidden">
                    <CardContent className="p-0">
                        <Table stackBelow="register" aria-label="Family invitations">
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Contact</TableHead>
                                    <TableHead>Channel</TableHead>
                                    <TableHead>Role &amp; Tier</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Expires</TableHead>
                                    <TableHead className="text-right">Action</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {invitations.map((inv) => (
                                    <TableRow key={inv.id}>
                                        <TableCell stackFullWidth stackLabel="Contact">
                                            <p className="font-medium [overflow-wrap:anywhere]">
                                                <bdi>{inv.contact}</bdi>
                                            </p>
                                            {inv.invited_by && (
                                                <p className="text-xs text-muted-foreground">
                                                    Invited by {inv.invited_by}
                                                </p>
                                            )}
                                        </TableCell>
                                        <TableCell stackLabel="Channel">
                                            <span className="inline-flex items-center gap-1.5 text-sm">
                                                {inv.delivery_method === 'whatsapp' ? (
                                                    <MessageCircle
                                                        className="h-3.5 w-3.5 text-emerald-700"
                                                        aria-hidden="true"
                                                    />
                                                ) : (
                                                    <Mail
                                                        className="h-3.5 w-3.5 text-muted-foreground"
                                                        aria-hidden="true"
                                                    />
                                                )}
                                                {inv.delivery_method_label}
                                            </span>
                                        </TableCell>
                                        <TableCell stackLabel="Role & tier">
                                            <p className="text-sm font-medium">{inv.role_label}</p>
                                            <p className="text-xs text-muted-foreground">
                                                {inv.category_label ?? 'Unassigned'}
                                            </p>
                                        </TableCell>
                                        <TableCell stackFullWidth stackLabel="Status">
                                            {statusBadge(inv)}
                                        </TableCell>
                                        <TableCell stackLabel="Expires" className="text-sm text-muted-foreground">
                                            {formatDate(inv.expires_at)}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            {inv.is_pending && inv.can_cancel && (
                                                <Button
                                                    aria-label={`Cancel invitation to ${inv.contact}`}
                                                    variant="ghost"
                                                    size="sm"
                                                    leftIcon={
                                                        <Trash2
                                                            className="h-3.5 w-3.5 text-destructive"
                                                            aria-hidden="true"
                                                        />
                                                    }
                                                    onClick={() => setCancelling(inv)}
                                                >
                                                    Cancel
                                                </Button>
                                            )}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}

            {inviteOpen && (
                <InvitationDialog
                    key={slug}
                    defaultCountry={defaultCountry}
                    roles={roles}
                    categories={categories}
                    onClose={() => setInviteOpen(false)}
                />
            )}

            <ConfirmDialog
                open={Boolean(cancelling)}
                onClose={() => setCancelling(null)}
                onConfirm={handleCancel}
                title="Cancel invitation?"
                description={
                    cancelling
                        ? `The invite link sent to ${cancelling.contact} will stop working immediately.`
                        : undefined
                }
                confirmLabel="Cancel invitation"
                destructive
                loading={busy}
            />
        </AppLayout>
    );
}
