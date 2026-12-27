import { Link } from '@inertiajs/react';
import { CheckCircle2, CreditCard, ExternalLink, Repeat, ShieldCheck } from 'lucide-react';
import { useMemo, useState, type FormEvent } from 'react';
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
    EmptyState,
    Input,
    Label,
    PageHeader,
    Tabs,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';

interface PendingContribution {
    id: number;
    year: number;
    month: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: string;
    period_label: string;
    can_pay_online: boolean;
}

interface PendingCampaignObligation {
    id: number;
    campaign_id: number;
    campaign_name: string;
    installment_number: number;
    subject_type: string;
    subject_name: string;
    expected_amount: number;
    paid_amount: number;
    waived_amount: number;
    remaining_amount: number;
    due_date: string;
}

interface FeeConfig {
    policy: string;
    basis_points: number;
    fixed_kobo: number;
    waiver_threshold_kobo: number;
    cap_kobo: number;
}

interface PayIndexProps {
    pending_contributions: PendingContribution[];
    pending_campaign_obligations: PendingCampaignObligation[];
    formatted_amount: string;
    has_paystack: boolean;
    bank_setup_status:
        | 'ready'
        | 'missing_bank_details'
        | 'incomplete_bank_details'
        | 'missing_paystack_key'
        | (string & {});
    paystack_public_key: string;
    paystack_fee: FeeConfig;
    can_save_card: boolean;
}

function readXsrfToken(): string {
    if (typeof document === 'undefined') return '';
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : '';
}

function ceilDiv(n: number, d: number): number {
    return Math.floor((n + d - 1) / d);
}

function feeForGrossKobo(grossKobo: number, cfg: FeeConfig): number {
    if (grossKobo <= 0) return 0;
    const pct = ceilDiv(grossKobo * cfg.basis_points, 10_000);
    const fixed = grossKobo >= cfg.waiver_threshold_kobo ? cfg.fixed_kobo : 0;
    return Math.min(pct + fixed, cfg.cap_kobo);
}

function estimatePaystackFee(amountMajor: number, cfg: FeeConfig) {
    const targetKobo = Math.max(0, Math.round(amountMajor) * 100);
    if (targetKobo === 0) {
        return { contributionKobo: 0, grossKobo: 0, feeKobo: 0 };
    }
    let low = targetKobo;
    let high = targetKobo + Math.max(feeForGrossKobo(targetKobo, cfg), cfg.fixed_kobo, cfg.cap_kobo);
    while (low < high) {
        const mid = Math.floor((low + high) / 2);
        if (mid - feeForGrossKobo(mid, cfg) >= targetKobo) {
            high = mid;
        } else {
            low = mid + 1;
        }
    }
    return {
        contributionKobo: targetKobo,
        grossKobo: low,
        feeKobo: feeForGrossKobo(low, cfg),
    };
}

export default function PayIndex({
    pending_contributions,
    pending_campaign_obligations,
    has_paystack,
    bank_setup_status,
    paystack_fee,
    can_save_card,
}: PayIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const payableContribs = useMemo(
        () => pending_contributions.filter((c) => c.can_pay_online),
        [pending_contributions],
    );

    const [mode, setMode] = useState<'contributions' | 'campaign'>(
        payableContribs.length > 0 || pending_campaign_obligations.length === 0 ? 'contributions' : 'campaign',
    );
    const [selectedIds, setSelectedIds] = useState<number[]>(payableContribs.length > 0 ? [payableContribs[0].id] : []);
    const [selectedCampaignId, setSelectedCampaignId] = useState<number | null>(
        pending_campaign_obligations[0]?.id ?? null,
    );
    const [usePartial, setUsePartial] = useState(false);
    const [customAmount, setCustomAmount] = useState('');
    const [saveAuth, setSaveAuth] = useState(false);

    const [loading, setLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [checkoutFallback, setCheckoutFallback] = useState<{ url: string; reference: string } | null>(null);

    const selectedBalance = useMemo(() => {
        if (mode === 'campaign') {
            return pending_campaign_obligations.find((o) => o.id === selectedCampaignId)?.remaining_amount ?? 0;
        }
        return payableContribs.filter((c) => selectedIds.includes(c.id)).reduce((sum, c) => sum + c.balance, 0);
    }, [mode, selectedIds, payableContribs, pending_campaign_obligations, selectedCampaignId]);

    const chargeAmount = useMemo(() => {
        if (usePartial && customAmount) {
            const parsed = Number.parseInt(customAmount, 10);
            if (Number.isFinite(parsed) && parsed > 0) {
                return parsed;
            }
        }
        return selectedBalance;
    }, [usePartial, customAmount, selectedBalance]);

    const estimate = useMemo(() => estimatePaystackFee(chargeAmount, paystack_fee), [chargeAmount, paystack_fee]);

    const toggleContribution = (id: number) => {
        setSelectedIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
        setCheckoutFallback(null);
        setError(null);
    };

    const handlePay = async (event: FormEvent) => {
        event.preventDefault();
        setError(null);
        setCheckoutFallback(null);

        if (chargeAmount <= 0 || selectedBalance <= 0) {
            setError('Select at least one unpaid item to pay.');
            return;
        }

        const minPartial = Math.min(100, selectedBalance);
        if (usePartial && (chargeAmount < minPartial || chargeAmount > selectedBalance)) {
            setError(`Partial amount must be between ${minPartial} and ${selectedBalance}.`);
            return;
        }

        setLoading(true);
        try {
            const body =
                mode === 'campaign'
                    ? {
                          campaign_obligation_id: selectedCampaignId,
                          custom_amount: usePartial ? chargeAmount : null,
                          expected_contribution_amount_kobo: estimate.contributionKobo,
                          expected_gross_amount_kobo: estimate.grossKobo,
                          save_authorization: saveAuth,
                      }
                    : {
                          contribution_ids: selectedIds,
                          custom_amount: usePartial ? chargeAmount : null,
                          expected_contribution_amount_kobo: estimate.contributionKobo,
                          expected_gross_amount_kobo: estimate.grossKobo,
                          save_authorization: saveAuth,
                      };

            const res = await fetch(routes.family.pay.initiate(slug), {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: JSON.stringify(body),
            });

            const data = (await res.json()) as {
                authorization_url?: string;
                reference?: string;
                message?: string;
            };
            if (!res.ok || !data.authorization_url) {
                setError(data.message || 'Unable to start Paystack checkout. Please try again.');
                return;
            }

            setCheckoutFallback({ url: data.authorization_url, reference: data.reference ?? '' });
            window.location.assign(data.authorization_url);
        } catch {
            setError('Could not connect to the payment server. Please check your connection and try again.');
        } finally {
            setLoading(false);
        }
    };

    const setupMessage =
        bank_setup_status === 'missing_bank_details'
            ? 'Your family admin has not added payout bank details yet.'
            : bank_setup_status === 'incomplete_bank_details'
              ? 'Your family payout bank details are incomplete. Ask your admin to update Family Settings.'
              : 'Online payments are temporarily unavailable. You can still upload a bank transfer proof.';

    return (
        <AppLayout title="Self-Pay">
            <PageHeader
                title="Pay Online"
                description="Settle monthly dues or campaign obligations securely via Paystack."
                actions={
                    can_save_card ? (
                        <Link
                            href={routes.family.pay.autopay.index(slug)}
                            className={buttonClasses({ variant: 'outline' })}
                        >
                            <Repeat className="h-4 w-4" aria-hidden="true" />
                            Manage autopay
                        </Link>
                    ) : undefined
                }
            />

            <div className="space-y-6">
                {!has_paystack && (
                    <Alert variant="warning" title="Online checkout not available">
                        {setupMessage}{' '}
                        <Link href={routes.family.proofs.index(slug)} className="font-medium underline">
                            Upload payment proof instead
                        </Link>
                        .
                    </Alert>
                )}

                {error && <Alert variant="destructive">{error}</Alert>}

                {checkoutFallback && (
                    <Alert variant="success" title="Checkout initialized">
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <span>
                                Reference: <strong className="tabular-money">{checkoutFallback.reference}</strong>. If
                                you were not redirected automatically, continue to Paystack below.
                            </span>
                            <a href={checkoutFallback.url} className={buttonClasses({ size: 'sm' })}>
                                Continue to Paystack
                                <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
                            </a>
                        </div>
                    </Alert>
                )}

                {payableContribs.length === 0 && pending_campaign_obligations.length === 0 ? (
                    <EmptyState
                        icon={<CheckCircle2 className="h-5 w-5 text-emerald-600" />}
                        title="You are all caught up"
                        description="There are no unpaid dues or campaign obligations eligible for online payment right now."
                        action={
                            <Link
                                href={routes.family.contributions.my(slug)}
                                className={buttonClasses({ variant: 'outline' })}
                            >
                                View my contributions
                            </Link>
                        }
                    />
                ) : (
                    <form onSubmit={handlePay} className="grid gap-6 lg:grid-cols-3">
                        <div className="space-y-4 lg:col-span-2">
                            {pending_campaign_obligations.length > 0 && (
                                <Tabs
                                    ariaLabel="Payment type"
                                    activeId={mode}
                                    onChange={(id) => {
                                        setMode(id as 'contributions' | 'campaign');
                                        setUsePartial(false);
                                        setCustomAmount('');
                                        setError(null);
                                        setCheckoutFallback(null);
                                    }}
                                    tabs={[
                                        { id: 'contributions', label: 'Monthly Dues', count: payableContribs.length },
                                        {
                                            id: 'campaign',
                                            label: 'Campaigns',
                                            count: pending_campaign_obligations.length,
                                        },
                                    ]}
                                />
                            )}

                            {mode === 'contributions' ? (
                                <Card>
                                    <CardHeader>
                                        <CardTitle>Select Monthly Contributions</CardTitle>
                                        <CardDescription>
                                            Pick one or more unpaid months to pay together in a single transaction.
                                        </CardDescription>
                                    </CardHeader>
                                    <CardContent className="space-y-2.5">
                                        {payableContribs.length === 0 ? (
                                            <p className="text-sm text-muted-foreground">
                                                No monthly contributions are due for online payment.
                                            </p>
                                        ) : (
                                            payableContribs.map((c) => {
                                                const checked = selectedIds.includes(c.id);
                                                return (
                                                    <label
                                                        key={c.id}
                                                        className={`flex cursor-pointer items-center justify-between gap-4 rounded-lg border p-3.5 transition-colors ${
                                                            checked
                                                                ? 'border-primary bg-accent/40'
                                                                : 'border-border hover:bg-muted/40'
                                                        }`}
                                                    >
                                                        <div className="flex items-center gap-3">
                                                            <Checkbox
                                                                checked={checked}
                                                                onChange={() => toggleContribution(c.id)}
                                                            />
                                                            <div>
                                                                <p className="font-medium text-foreground">
                                                                    {c.period_label}
                                                                </p>
                                                                <p className="text-xs text-muted-foreground">
                                                                    Paid {formatCurrency(c.total_paid, currency)} of{' '}
                                                                    {formatCurrency(c.expected_amount, currency)}
                                                                </p>
                                                            </div>
                                                        </div>
                                                        <div className="text-right">
                                                            <p className="font-semibold text-foreground tabular-money">
                                                                {formatCurrency(c.balance, currency)}
                                                            </p>
                                                            <Badge
                                                                variant={
                                                                    c.status === 'overdue'
                                                                        ? 'destructive'
                                                                        : c.status === 'partial'
                                                                          ? 'warning'
                                                                          : 'secondary'
                                                                }
                                                            >
                                                                {c.status}
                                                            </Badge>
                                                        </div>
                                                    </label>
                                                );
                                            })
                                        )}
                                    </CardContent>
                                </Card>
                            ) : (
                                <Card>
                                    <CardHeader>
                                        <CardTitle>Select Campaign Obligation</CardTitle>
                                        <CardDescription>
                                            Choose one active campaign installment to pay.
                                        </CardDescription>
                                    </CardHeader>
                                    <CardContent className="space-y-2.5">
                                        {pending_campaign_obligations.map((ob) => {
                                            const active = selectedCampaignId === ob.id;
                                            return (
                                                <button
                                                    key={ob.id}
                                                    type="button"
                                                    onClick={() => {
                                                        setSelectedCampaignId(ob.id);
                                                        setError(null);
                                                        setCheckoutFallback(null);
                                                    }}
                                                    className={`flex w-full cursor-pointer items-center justify-between gap-4 rounded-lg border p-3.5 text-left transition-colors ${
                                                        active
                                                            ? 'border-primary bg-accent/40'
                                                            : 'border-border hover:bg-muted/40'
                                                    }`}
                                                >
                                                    <div>
                                                        <p className="font-medium text-foreground">
                                                            {ob.campaign_name} (#{ob.installment_number})
                                                        </p>
                                                        <p className="text-xs text-muted-foreground">
                                                            {ob.subject_name} · Due {formatDate(ob.due_date)}
                                                        </p>
                                                    </div>
                                                    <span className="font-semibold tabular-money">
                                                        {formatCurrency(ob.remaining_amount, currency)}
                                                    </span>
                                                </button>
                                            );
                                        })}
                                    </CardContent>
                                </Card>
                            )}

                            {selectedBalance > 0 && (
                                <Card>
                                    <CardContent className="space-y-4 p-5">
                                        <Checkbox
                                            id="use-partial"
                                            checked={usePartial}
                                            onChange={(e) => {
                                                setUsePartial(e.target.checked);
                                                if (e.target.checked && !customAmount) {
                                                    setCustomAmount(String(selectedBalance));
                                                }
                                            }}
                                            label="Pay a custom partial amount"
                                            description={`Minimum ${formatCurrency(Math.min(100, selectedBalance), currency)}, up to ${formatCurrency(selectedBalance, currency)}.`}
                                        />

                                        {usePartial && (
                                            <div className="max-w-xs space-y-1.5">
                                                <Label htmlFor="custom-amount" required>
                                                    Amount ({currency})
                                                </Label>
                                                <Input
                                                    id="custom-amount"
                                                    type="number"
                                                    min={Math.min(100, selectedBalance)}
                                                    max={selectedBalance}
                                                    value={customAmount}
                                                    onChange={(e) => setCustomAmount(e.target.value)}
                                                    required
                                                />
                                            </div>
                                        )}

                                        {can_save_card && (
                                            <Checkbox
                                                id="save-auth"
                                                checked={saveAuth}
                                                onChange={(e) => setSaveAuth(e.target.checked)}
                                                label="Save this card for optional autopay"
                                                description="You can revoke your saved card or disable autopay at any time."
                                            />
                                        )}
                                    </CardContent>
                                </Card>
                            )}
                        </div>

                        <Card className="h-fit">
                            <CardHeader>
                                <CardTitle>Payment Summary</CardTitle>
                                <CardDescription>Transparent fee estimate before checkout.</CardDescription>
                            </CardHeader>
                            <CardContent className="space-y-3 text-sm">
                                <div className="flex justify-between gap-2">
                                    <span className="text-muted-foreground">Contribution amount</span>
                                    <span className="font-medium tabular-money">
                                        {formatCurrency(estimate.contributionKobo, currency, { fromMinorUnits: true })}
                                    </span>
                                </div>
                                <div className="flex justify-between gap-2">
                                    <span className="text-muted-foreground">Estimated Paystack fee</span>
                                    <span className="font-medium tabular-money">
                                        {formatCurrency(estimate.feeKobo, currency, { fromMinorUnits: true })}
                                    </span>
                                </div>
                                <div className="flex justify-between gap-2 border-t border-border pt-3 text-base font-semibold">
                                    <span>Total to pay</span>
                                    <span className="tabular-money">
                                        {formatCurrency(estimate.grossKobo, currency, { fromMinorUnits: true })}
                                    </span>
                                </div>
                                <p className="flex items-start gap-2 pt-1 text-xs text-muted-foreground">
                                    <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                                    Secured by Paystack. Your receipt is issued automatically once confirmed.
                                </p>
                            </CardContent>
                            <CardFooter>
                                <Button
                                    type="submit"
                                    className="w-full"
                                    disabled={!has_paystack || chargeAmount <= 0}
                                    loading={loading}
                                    leftIcon={<CreditCard className="h-4 w-4" aria-hidden="true" />}
                                >
                                    Pay{' '}
                                    {chargeAmount > 0
                                        ? formatCurrency(estimate.grossKobo, currency, { fromMinorUnits: true })
                                        : ''}
                                </Button>
                            </CardFooter>
                        </Card>
                    </form>
                )}
            </div>
        </AppLayout>
    );
}
