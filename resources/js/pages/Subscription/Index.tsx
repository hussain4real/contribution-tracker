import { router } from '@inertiajs/react';
import { Check, CreditCard, ExternalLink, ShieldCheck, Users } from 'lucide-react';
import { useState } from 'react';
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
    ConfirmDialog,
    PageHeader,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatDate } from '@/lib/utils';

interface PlanCard {
    id: number;
    name: string;
    slug: string;
    price: number;
    formatted_price: string;
    max_members: number | null;
    monthly_ai_requests: number | null;
    monthly_whatsapp_messages: number | null;
    features: string[];
    is_current: boolean;
    audience: string;
    summary: string;
    is_recommended: boolean;
}

interface SubscriptionProps {
    plans: PlanCard[];
    trial: {
        active: boolean;
        ends_at: string;
        fallback_plan: string;
    } | null;
    current_plan: {
        id: number;
        name: string;
        slug: string;
        price: number;
    } | null;
    admin_assigned_plan: boolean;
    billed_plan_name: string | null;
    can_cancel_subscription: boolean;
    subscription_status: string;
    current_period_end: string | null;
    member_count: number;
    is_admin: boolean;
    paystack_public_key: string;
    available_features: Record<string, string>;
}

function readXsrfToken(): string {
    if (typeof document === 'undefined') return '';
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : '';
}

export default function SubscriptionIndex({
    plans,
    trial,
    current_plan,
    admin_assigned_plan,
    billed_plan_name,
    can_cancel_subscription,
    subscription_status,
    current_period_end,
    member_count,
    is_admin,
    available_features,
}: SubscriptionProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [subscribingId, setSubscribingId] = useState<number | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [fallback, setFallback] = useState<{ url: string; planName: string } | null>(null);
    const [cancelOpen, setCancelOpen] = useState(false);
    const [cancelling, setCancelling] = useState(false);

    const handleSubscribe = async (plan: PlanCard) => {
        setError(null);
        setFallback(null);
        setSubscribingId(plan.id);
        try {
            const res = await fetch(routes.family.subscription.subscribe(slug), {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: JSON.stringify({ plan_id: plan.id }),
            });
            const data = (await res.json()) as {
                authorization_url?: string;
                message?: string;
            };
            if (!res.ok || !data.authorization_url) {
                setError(data.message || 'Unable to start subscription checkout. Please try again.');
                return;
            }
            setFallback({ url: data.authorization_url, planName: plan.name });
            window.location.assign(data.authorization_url);
        } catch {
            setError('Could not reach the billing server. Please try again.');
        } finally {
            setSubscribingId(null);
        }
    };

    const handleCancel = () => {
        setCancelling(true);
        router.post(
            routes.family.subscription.cancel(slug),
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setCancelling(false);
                    setCancelOpen(false);
                },
            },
        );
    };

    const statusBadge =
        subscription_status === 'active' ? 'success' : subscription_status === 'cancelled' ? 'warning' : 'secondary';

    return (
        <AppLayout title="Subscription">
            <PageHeader
                title="Subscription & Billing"
                description="Choose the plan that fits your family or organization size and feature needs."
                badge={<Badge variant={statusBadge}>{subscription_status}</Badge>}
            />

            <div className="space-y-6">
                {error && <Alert variant="destructive">{error}</Alert>}

                {fallback && (
                    <Alert variant="success" title={`Checkout ready for ${fallback.planName}`}>
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <span>If you were not redirected automatically, continue to Paystack below.</span>
                            <a href={fallback.url} className={buttonClasses({ size: 'sm' })}>
                                Continue to Paystack
                                <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
                            </a>
                        </div>
                    </Alert>
                )}

                {trial?.active && (
                    <Alert variant="info" title="Free trial active">
                        Your full-feature trial runs until <strong>{formatDate(trial.ends_at)}</strong>. After that,
                        your workspace continues on the <strong>{trial.fallback_plan}</strong> plan unless upgraded.
                    </Alert>
                )}

                {admin_assigned_plan && (
                    <Alert variant="info" title="Plan assigned by platform team">
                        Your current access is managed by the platform team
                        {billed_plan_name ? ` (billed plan: ${billed_plan_name})` : ''}. Contact support to change
                        tiers.
                    </Alert>
                )}

                <Card>
                    <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-4">
                        <div>
                            <CardTitle>{current_plan?.name ?? 'Free Plan'}</CardTitle>
                            <CardDescription>
                                <span className="inline-flex items-center gap-1.5">
                                    <Users className="h-3.5 w-3.5" aria-hidden="true" />
                                    <span className="tabular-money">{member_count}</span> active member(s)
                                    {current_period_end && ` · Renews / ends ${formatDate(current_period_end)}`}
                                </span>
                            </CardDescription>
                        </div>
                        {can_cancel_subscription && (
                            <Button variant="outline" onClick={() => setCancelOpen(true)}>
                                Cancel subscription
                            </Button>
                        )}
                    </CardHeader>
                </Card>

                <div className="grid gap-5 lg:grid-cols-3">
                    {plans.map((plan) => (
                        <Card
                            key={plan.id}
                            className={`flex flex-col ${plan.is_recommended ? 'border-primary/50 shadow-sm' : ''}`}
                        >
                            <CardHeader>
                                <div className="flex items-center justify-between gap-2">
                                    <CardTitle>{plan.name}</CardTitle>
                                    {plan.is_current ? (
                                        <Badge variant="success">Current</Badge>
                                    ) : plan.is_recommended ? (
                                        <Badge variant="default">Recommended</Badge>
                                    ) : null}
                                </div>
                                <CardDescription>{plan.audience}</CardDescription>
                                <div className="pt-2">
                                    <span className="text-3xl font-semibold text-foreground tabular-money">
                                        {plan.formatted_price}
                                    </span>
                                    {plan.price > 0 && <span className="text-sm text-muted-foreground"> / month</span>}
                                </div>
                                <p className="pt-1 text-sm text-muted-foreground">{plan.summary}</p>
                            </CardHeader>

                            <CardContent className="flex-1 space-y-2.5 text-sm">
                                <p className="font-medium text-foreground tabular-money">
                                    {plan.max_members ? `Up to ${plan.max_members} members` : 'Unlimited members'}
                                </p>
                                {plan.monthly_ai_requests !== null && (
                                    <p className="text-xs text-muted-foreground tabular-money">
                                        {plan.monthly_ai_requests.toLocaleString()} AI requests / month
                                    </p>
                                )}
                                {plan.monthly_whatsapp_messages !== null && (
                                    <p className="text-xs text-muted-foreground tabular-money">
                                        {plan.monthly_whatsapp_messages.toLocaleString()} WhatsApp messages / month
                                    </p>
                                )}
                                <ul className="space-y-1.5 pt-2">
                                    {plan.features.map((feat) => (
                                        <li key={feat} className="flex items-start gap-2 text-muted-foreground">
                                            <Check
                                                className="mt-0.5 h-4 w-4 shrink-0 text-primary"
                                                aria-hidden="true"
                                            />
                                            <span>{available_features[feat] ?? feat.replaceAll('_', ' ')}</span>
                                        </li>
                                    ))}
                                </ul>
                            </CardContent>

                            <CardFooter>
                                {plan.is_current ? (
                                    <Button variant="outline" className="w-full" disabled>
                                        Active plan
                                    </Button>
                                ) : plan.price === 0 ? (
                                    <Button variant="secondary" className="w-full" disabled>
                                        Free tier
                                    </Button>
                                ) : (
                                    <Button
                                        className="w-full"
                                        disabled={!is_admin || admin_assigned_plan}
                                        loading={subscribingId === plan.id}
                                        leftIcon={<CreditCard className="h-4 w-4" aria-hidden="true" />}
                                        onClick={() => handleSubscribe(plan)}
                                    >
                                        {is_admin ? `Upgrade to ${plan.name}` : 'Admin required'}
                                    </Button>
                                )}
                            </CardFooter>
                        </Card>
                    ))}
                </div>

                <p className="flex items-center gap-2 text-xs text-muted-foreground">
                    <ShieldCheck className="h-4 w-4 text-primary" aria-hidden="true" />
                    Payments are processed securely through Paystack. You can cancel anytime from this page.
                </p>
            </div>

            <ConfirmDialog
                open={cancelOpen}
                onClose={() => setCancelOpen(false)}
                onConfirm={handleCancel}
                title="Cancel subscription?"
                description="Your family keeps paid features until the end of the current billing period, then moves to the free plan."
                confirmLabel="Cancel subscription"
                destructive
                loading={cancelling}
            />
        </AppLayout>
    );
}
