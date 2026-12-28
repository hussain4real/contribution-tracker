import { Form, Link, router } from '@inertiajs/react';
import { CreditCard, Pause, Play, Repeat, ShieldOff, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    Checkbox,
    ConfirmDialog,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Select,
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
import { formatCurrency, formatDate, formatDateTime } from '@/lib/utils';

interface SavedAuthorization {
    id: number;
    card_type: string | null;
    last4: string | null;
    exp_month: string | null;
    exp_year: string | null;
    bank: string | null;
    authorization_email: string | null;
    last_used_at: string | null;
}

interface Mandate {
    id: number;
    paystack_authorization_id: number;
    status: 'active' | 'paused' | 'cancelled' | (string & {});
    status_label: string;
    amount_policy: string;
    amount_policy_label: string;
    fixed_amount: number | null;
    max_charge_amount: number;
    charge_day_of_month: number;
    next_attempt_at: string | null;
    consecutive_failures: number;
    consented_at: string;
}

interface AttemptRow {
    id: number;
    billing_period: string;
    attempt_number: number;
    reference: string;
    amount: number;
    status: string;
    status_label: string;
    challenge_url: string | null;
    failure_reason: string | null;
    attempted_at: string | null;
}

interface ConsentEventRow {
    id: number;
    event_type: string;
    metadata: Record<string, unknown> | null;
    created_at: string;
}

interface AutopayProps {
    authorizations: SavedAuthorization[];
    mandate: Mandate | null;
    attempts: AttemptRow[];
    consent_events: ConsentEventRow[];
    policies: Array<{ value: string; label: string }>;
    monthly_amount: number;
}

export default function PayAutopay({
    authorizations,
    mandate,
    attempts,
    consent_events,
    policies,
    monthly_amount,
}: AutopayProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [selectedPolicy, setSelectedPolicy] = useState(policies[0]?.value ?? 'monthly_due');
    const [revokeMandateOpen, setRevokeMandateOpen] = useState(false);
    const [removingAuth, setRemovingAuth] = useState<SavedAuthorization | null>(null);
    const [busy, setBusy] = useState(false);

    const handleMandateAction = (action: 'pause' | 'resume' | 'revoke') => {
        if (!mandate) return;
        const url =
            action === 'pause'
                ? routes.family.pay.autopay.pause(slug, mandate.id)
                : action === 'resume'
                  ? routes.family.pay.autopay.resume(slug, mandate.id)
                  : routes.family.pay.autopay.revoke(slug, mandate.id);

        setBusy(true);
        router.post(
            url,
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setBusy(false);
                    setRevokeMandateOpen(false);
                },
            },
        );
    };

    const handleRemoveAuth = () => {
        if (!removingAuth) return;
        setBusy(true);
        router.delete(routes.family.pay.autopay.revokeAuthorization(slug, removingAuth.id), {
            preserveScroll: true,
            onFinish: () => {
                setBusy(false);
                setRemovingAuth(null);
            },
        });
    };

    const mandateVariant =
        mandate?.status === 'active' ? 'success' : mandate?.status === 'paused' ? 'warning' : 'secondary';

    return (
        <AppLayout title="Autopay">
            <PageHeader
                title="Autopay Settings"
                description="Manage saved cards and automatic monthly contribution payments with full consent control."
                backHref={routes.family.pay.index(slug)}
                backLabel="Back to Self-Pay"
            />

            <div className="space-y-6">
                {mandate && (
                    <Card className="border-primary/25">
                        <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
                            <div>
                                <div className="flex items-center gap-2">
                                    <CardTitle>Active Autopay Mandate</CardTitle>
                                    <Badge variant={mandateVariant}>{mandate.status_label}</Badge>
                                </div>
                                <CardDescription>
                                    Policy: {mandate.amount_policy_label} · Charge day: {mandate.charge_day_of_month} of
                                    each month
                                </CardDescription>
                            </div>
                            <div className="flex flex-wrap gap-2">
                                {mandate.status === 'active' ? (
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        loading={busy}
                                        leftIcon={<Pause className="h-3.5 w-3.5" aria-hidden="true" />}
                                        onClick={() => handleMandateAction('pause')}
                                    >
                                        Pause
                                    </Button>
                                ) : (
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        loading={busy}
                                        leftIcon={<Play className="h-3.5 w-3.5" aria-hidden="true" />}
                                        onClick={() => handleMandateAction('resume')}
                                    >
                                        Resume
                                    </Button>
                                )}
                                <Button
                                    variant="destructive"
                                    size="sm"
                                    leftIcon={<ShieldOff className="h-3.5 w-3.5" aria-hidden="true" />}
                                    onClick={() => setRevokeMandateOpen(true)}
                                >
                                    Revoke
                                </Button>
                            </div>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-4">
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Max Charge Cap</p>
                                <p className="mt-1 text-base font-semibold tabular-money">
                                    {formatCurrency(mandate.max_charge_amount, currency)}
                                </p>
                            </div>
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Fixed Amount</p>
                                <p className="mt-1 text-base font-semibold tabular-money">
                                    {mandate.fixed_amount ? formatCurrency(mandate.fixed_amount, currency) : '—'}
                                </p>
                            </div>
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Next Attempt</p>
                                <p className="mt-1 text-base font-semibold">{formatDate(mandate.next_attempt_at)}</p>
                            </div>
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Consented On</p>
                                <p className="mt-1 text-sm">{formatDateTime(mandate.consented_at)}</p>
                            </div>
                        </CardContent>
                        {mandate.consecutive_failures > 0 && (
                            <div className="px-5 pb-5">
                                <Alert variant="warning">
                                    {mandate.consecutive_failures} consecutive charge failure(s). Check your saved card
                                    or update your bank details.
                                </Alert>
                            </div>
                        )}
                    </Card>
                )}

                <Card>
                    <CardHeader>
                        <CardTitle>Saved Cards</CardTitle>
                        <CardDescription>Cards tokenized securely by Paystack during checkout.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        {authorizations.length === 0 ? (
                            <EmptyState
                                icon={<CreditCard className="h-5 w-5" />}
                                title="No saved cards yet"
                                description="Make a payment on Self-Pay and check 'Save this card for optional autopay' to enable automatic dues."
                                action={
                                    <Link href={routes.family.pay.index(slug)} className={buttonClasses()}>
                                        Go to Self-Pay
                                    </Link>
                                }
                            />
                        ) : (
                            <div className="grid gap-3 sm:grid-cols-2">
                                {authorizations.map((auth) => (
                                    <div
                                        key={auth.id}
                                        className="flex items-center justify-between gap-3 rounded-lg border border-border p-4"
                                    >
                                        <div className="min-w-0">
                                            <p className="font-semibold text-foreground">
                                                {(auth.card_type ?? 'Card').toUpperCase()} •••• {auth.last4 ?? '—'}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {auth.bank ?? 'Bank'} · Exp {auth.exp_month}/{auth.exp_year}
                                                {auth.last_used_at ? ` · Used ${formatDate(auth.last_used_at)}` : ''}
                                            </p>
                                        </div>
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            leftIcon={
                                                <Trash2 className="h-3.5 w-3.5 text-destructive" aria-hidden="true" />
                                            }
                                            onClick={() => setRemovingAuth(auth)}
                                        >
                                            Remove
                                        </Button>
                                    </div>
                                ))}
                            </div>
                        )}
                    </CardContent>
                </Card>

                {authorizations.length > 0 && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{mandate ? 'Replace Autopay Mandate' : 'Enable Autopay'}</CardTitle>
                            <CardDescription>
                                Choose how much to charge and set a hard maximum per charge for peace of mind.
                            </CardDescription>
                        </CardHeader>

                        <Form action={routes.family.pay.autopay.store(slug)} method="post">
                            {({ errors, processing }) => (
                                <>
                                    <CardContent className="space-y-4">
                                        <div className="grid gap-4 sm:grid-cols-2">
                                            <div className="space-y-1.5">
                                                <Label htmlFor="ap-auth" required>
                                                    Card to charge
                                                </Label>
                                                <Select
                                                    id="ap-auth"
                                                    name="paystack_authorization_id"
                                                    defaultValue={String(authorizations[0].id)}
                                                    required
                                                >
                                                    {authorizations.map((a) => (
                                                        <option key={a.id} value={String(a.id)}>
                                                            {(a.card_type ?? 'Card').toUpperCase()} •••• {a.last4} (
                                                            {a.bank})
                                                        </option>
                                                    ))}
                                                </Select>
                                                <InputError message={errors.paystack_authorization_id} />
                                            </div>

                                            <div className="space-y-1.5">
                                                <Label htmlFor="ap-policy" required>
                                                    Amount policy
                                                </Label>
                                                <Select
                                                    id="ap-policy"
                                                    name="amount_policy"
                                                    value={selectedPolicy}
                                                    onChange={(e) => setSelectedPolicy(e.target.value)}
                                                    required
                                                >
                                                    {policies.map((p) => (
                                                        <option key={p.value} value={p.value}>
                                                            {p.label}
                                                        </option>
                                                    ))}
                                                </Select>
                                                <InputError message={errors.amount_policy} />
                                            </div>

                                            {selectedPolicy === 'fixed_amount' && (
                                                <div className="space-y-1.5">
                                                    <Label htmlFor="ap-fixed" required>
                                                        Fixed amount ({currency})
                                                    </Label>
                                                    <Input
                                                        id="ap-fixed"
                                                        name="fixed_amount"
                                                        type="number"
                                                        min={100}
                                                        defaultValue={monthly_amount || 1000}
                                                        required
                                                        invalid={Boolean(errors.fixed_amount)}
                                                    />
                                                    <InputError message={errors.fixed_amount} />
                                                </div>
                                            )}

                                            <div className="space-y-1.5">
                                                <Label htmlFor="ap-max" required>
                                                    Maximum charge cap ({currency})
                                                </Label>
                                                <Input
                                                    id="ap-max"
                                                    name="max_charge_amount"
                                                    type="number"
                                                    min={100}
                                                    defaultValue={Math.max(100, monthly_amount || 1000)}
                                                    required
                                                    invalid={Boolean(errors.max_charge_amount)}
                                                />
                                                <InputError message={errors.max_charge_amount} />
                                            </div>

                                            <div className="space-y-1.5">
                                                <Label htmlFor="ap-day" required>
                                                    Charge day of month (1–28)
                                                </Label>
                                                <Input
                                                    id="ap-day"
                                                    name="charge_day_of_month"
                                                    type="number"
                                                    min={1}
                                                    max={28}
                                                    defaultValue={family?.due_day ? Math.min(28, family.due_day) : 1}
                                                    required
                                                    invalid={Boolean(errors.charge_day_of_month)}
                                                />
                                                <InputError message={errors.charge_day_of_month} />
                                            </div>
                                        </div>

                                        <div className="rounded-md border border-border/70 bg-muted/30 p-3.5">
                                            <Checkbox
                                                id="ap-consent"
                                                name="consent_accepted"
                                                value="1"
                                                required
                                                label="I authorize Paystack to automatically charge my selected card according to these limits."
                                                description="You can pause or revoke this mandate immediately at any time."
                                            />
                                            <InputError message={errors.consent_accepted} />
                                        </div>
                                    </CardContent>
                                    <CardFooter className="justify-end">
                                        <Button
                                            type="submit"
                                            loading={processing}
                                            leftIcon={<Repeat className="h-4 w-4" aria-hidden="true" />}
                                        >
                                            {mandate ? 'Update autopay' : 'Enable autopay'}
                                        </Button>
                                    </CardFooter>
                                </>
                            )}
                        </Form>
                    </Card>
                )}

                {attempts.length > 0 && (
                    <Card className="overflow-hidden">
                        <CardHeader>
                            <CardTitle>Recent Charge Attempts</CardTitle>
                        </CardHeader>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Period</TableHead>
                                    <TableHead>Reference</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Attempted</TableHead>
                                    <TableHead className="text-right">Amount</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {attempts.map((att) => (
                                    <TableRow key={att.id}>
                                        <TableCell className="font-medium">
                                            {att.billing_period} (#{att.attempt_number})
                                        </TableCell>
                                        <TableCell className="text-xs text-muted-foreground tabular-money">
                                            {att.reference}
                                        </TableCell>
                                        <TableCell>
                                            <Badge
                                                variant={
                                                    att.status === 'succeeded'
                                                        ? 'success'
                                                        : att.status === 'failed'
                                                          ? 'destructive'
                                                          : 'warning'
                                                }
                                            >
                                                {att.status_label}
                                            </Badge>
                                            {att.failure_reason && (
                                                <p className="mt-1 text-xs text-destructive">{att.failure_reason}</p>
                                            )}
                                        </TableCell>
                                        <TableCell className="text-xs text-muted-foreground">
                                            {formatDateTime(att.attempted_at)}
                                        </TableCell>
                                        <TableCell className="text-right font-semibold tabular-money">
                                            {formatCurrency(att.amount, currency)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </Card>
                )}

                {consent_events.length > 0 && (
                    <Card className="overflow-hidden">
                        <CardHeader>
                            <CardTitle>Consent History</CardTitle>
                            <CardDescription>
                                Immutable audit trail of autopay opt-in, pause, and revocation events.
                            </CardDescription>
                        </CardHeader>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Event</TableHead>
                                    <TableHead>Timestamp</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {consent_events.map((ev) => (
                                    <TableRow key={ev.id}>
                                        <TableCell className="capitalize">
                                            {ev.event_type.replaceAll('_', ' ')}
                                        </TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {formatDateTime(ev.created_at)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </Card>
                )}
            </div>

            <ConfirmDialog
                open={revokeMandateOpen}
                onClose={() => setRevokeMandateOpen(false)}
                onConfirm={() => handleMandateAction('revoke')}
                title="Revoke autopay consent?"
                description="Future automatic charges will stop immediately. You can re-enable autopay anytime."
                confirmLabel="Revoke autopay"
                destructive
                loading={busy}
            />

            <ConfirmDialog
                open={Boolean(removingAuth)}
                onClose={() => setRemovingAuth(null)}
                onConfirm={handleRemoveAuth}
                title="Remove saved card?"
                description={
                    removingAuth
                        ? `Removing •••• ${removingAuth.last4 ?? ''} will also cancel any linked autopay mandate.`
                        : undefined
                }
                confirmLabel="Remove card"
                destructive
                loading={busy}
            />
        </AppLayout>
    );
}
