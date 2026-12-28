import { Head, Link } from '@inertiajs/react';
import { ArrowRight, Check, Minus, ShieldCheck } from 'lucide-react';
import { AppLogo } from '@/components/AppLogo';
import { PublicAnalytics } from '@/components/PublicAnalytics';
import { ThemeToggle } from '@/components/ThemeToggle';
import { Badge, buttonClasses } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';
import { cn } from '@/lib/utils';

interface SubscriptionCardData {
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

interface PricingProps {
    plans: SubscriptionCardData[];
    available_features: Record<string, string>;
    canRegister: boolean;
    current_family_slug: string | null;
}

export default function Pricing({ plans, available_features, canRegister, current_family_slug }: PricingProps) {
    const { auth } = useAppProps();
    const isAuthenticated = Boolean(auth.user);
    const orderedPlans = [...plans].sort((a, b) => a.price - b.price);
    const featureEntries = Object.entries(available_features);

    const subscriptionHref = current_family_slug
        ? routes.family.subscription.index(current_family_slug)
        : routes.legacyDashboard();

    const ctaHref = isAuthenticated ? subscriptionHref : routes.register();

    return (
        <>
            <Head title="Pricing" />

            <div className="flex min-h-dvh flex-col bg-background text-foreground">
                <header className="sticky top-0 z-30 border-b border-border/70 bg-background/85 backdrop-blur-md">
                    <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6 lg:px-8">
                        <Link href={routes.home()} className="inline-flex items-center">
                            <AppLogo />
                        </Link>

                        <div className="flex items-center gap-2">
                            <ThemeToggle />
                            {isAuthenticated ? (
                                <Link
                                    href={
                                        current_family_slug
                                            ? routes.family.dashboard(current_family_slug)
                                            : routes.legacyDashboard()
                                    }
                                    className={buttonClasses({ variant: 'primary', size: 'sm' })}
                                >
                                    <span>Dashboard</span>
                                    <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                                </Link>
                            ) : (
                                <>
                                    <Link
                                        href={routes.login()}
                                        className={buttonClasses({ variant: 'ghost', size: 'sm' })}
                                    >
                                        Log in
                                    </Link>
                                    {canRegister && (
                                        <Link
                                            href={routes.register()}
                                            className={buttonClasses({ variant: 'primary', size: 'sm' })}
                                        >
                                            Get started
                                        </Link>
                                    )}
                                </>
                            )}
                        </div>
                    </div>
                </header>
                <PublicAnalytics />

                <main className="flex-1">
                    <section className="mx-auto max-w-6xl px-4 py-14 sm:px-6 sm:py-20 lg:px-8">
                        <div className="mx-auto max-w-2xl text-center">
                            <Badge variant="default" icon={<ShieldCheck className="h-3.5 w-3.5" />}>
                                6-month free trial on every new family
                            </Badge>
                            <h1 className="mt-4 font-serif text-4xl tracking-tight text-foreground sm:text-5xl">
                                Transparent pricing for every size of group.
                            </h1>
                            <p className="mt-3 text-base leading-relaxed text-muted-foreground">
                                Start free with core contribution tracking, or unlock every workflow — online payments,
                                WhatsApp reminders, reconciliation, branches, and AI assistance — as your group grows.
                            </p>
                        </div>

                        {orderedPlans.length === 0 ? (
                            <div className="mt-12 rounded-xl border border-border bg-card p-10 text-center text-sm text-muted-foreground">
                                Pricing plans are being updated. Please check back shortly.
                            </div>
                        ) : (
                            <div className="mt-12 grid gap-6 md:grid-cols-2 lg:grid-cols-4">
                                {orderedPlans.map((plan) => (
                                    <div
                                        key={plan.id}
                                        className={cn(
                                            'flex flex-col rounded-xl border bg-card p-6',
                                            plan.is_recommended
                                                ? 'border-primary shadow-sm ring-1 ring-primary/20'
                                                : 'border-border',
                                        )}
                                    >
                                        <div className="flex items-start justify-between gap-2">
                                            <div>
                                                <h2 className="text-lg font-semibold text-foreground">{plan.name}</h2>
                                                <p className="mt-1 text-xs leading-snug text-muted-foreground">
                                                    {plan.audience}
                                                </p>
                                            </div>
                                            {plan.is_recommended && <Badge variant="default">Recommended</Badge>}
                                        </div>

                                        <div className="mt-5">
                                            <p className="text-3xl font-semibold tracking-tight text-foreground tabular-money">
                                                {plan.formatted_price}
                                                {plan.price > 0 && (
                                                    <span className="text-xs font-normal text-muted-foreground">
                                                        {' '}
                                                        / month
                                                    </span>
                                                )}
                                            </p>
                                            <p className="mt-2 text-xs leading-relaxed text-muted-foreground">
                                                {plan.summary}
                                            </p>
                                        </div>

                                        <dl className="mt-5 space-y-2 border-t border-border pt-4 text-xs">
                                            <div className="flex items-center justify-between gap-2">
                                                <dt className="text-muted-foreground">Active members</dt>
                                                <dd className="font-medium text-foreground tabular-money">
                                                    {plan.max_members ?? 'Unlimited'}
                                                </dd>
                                            </div>
                                            <div className="flex items-center justify-between gap-2">
                                                <dt className="text-muted-foreground">AI requests / mo</dt>
                                                <dd className="font-medium text-foreground tabular-money">
                                                    {plan.monthly_ai_requests === null
                                                        ? 'Unlimited'
                                                        : plan.monthly_ai_requests.toLocaleString()}
                                                </dd>
                                            </div>
                                            <div className="flex items-center justify-between gap-2">
                                                <dt className="text-muted-foreground">WhatsApp msgs / mo</dt>
                                                <dd className="font-medium text-foreground tabular-money">
                                                    {plan.monthly_whatsapp_messages === null
                                                        ? 'Unlimited'
                                                        : plan.monthly_whatsapp_messages.toLocaleString()}
                                                </dd>
                                            </div>
                                        </dl>

                                        <Link
                                            href={ctaHref}
                                            className={buttonClasses({
                                                variant: plan.is_recommended ? 'primary' : 'outline',
                                                className: 'mt-6 w-full',
                                            })}
                                        >
                                            {isAuthenticated
                                                ? current_family_slug
                                                    ? 'Manage plan'
                                                    : 'Go to dashboard'
                                                : plan.price === 0
                                                  ? 'Start free'
                                                  : 'Start free trial'}
                                        </Link>
                                    </div>
                                ))}
                            </div>
                        )}

                        {orderedPlans.length > 0 && featureEntries.length > 0 && (
                            <div className="mt-16">
                                <h2 className="text-xl font-semibold tracking-tight text-foreground">
                                    Feature comparison
                                </h2>
                                <p className="mt-1 text-sm text-muted-foreground">
                                    Every feature available across FamilyFund plans.
                                </p>

                                <div className="mt-6 overflow-x-auto rounded-xl border border-border bg-card">
                                    <table className="w-full text-left text-sm">
                                        <thead>
                                            <tr className="border-b border-border bg-muted/40">
                                                <th className="px-4 py-3 text-xs font-medium tracking-wider text-muted-foreground uppercase">
                                                    Feature
                                                </th>
                                                {orderedPlans.map((plan) => (
                                                    <th
                                                        key={plan.id}
                                                        className="px-4 py-3 text-center text-xs font-semibold tracking-wider text-foreground uppercase"
                                                    >
                                                        {plan.name}
                                                    </th>
                                                ))}
                                            </tr>
                                        </thead>
                                        <tbody className="divide-y divide-border">
                                            {featureEntries.map(([key, label]) => (
                                                <tr key={key} className="hover:bg-muted/25">
                                                    <td className="px-4 py-3 font-medium text-foreground">{label}</td>
                                                    {orderedPlans.map((plan) => {
                                                        const included = plan.features.includes(key);
                                                        return (
                                                            <td key={plan.id} className="px-4 py-3 text-center">
                                                                {included ? (
                                                                    <Check
                                                                        className="mx-auto h-4 w-4 text-primary"
                                                                        aria-label="Included"
                                                                    />
                                                                ) : (
                                                                    <Minus
                                                                        className="mx-auto h-4 w-4 text-muted-foreground/50"
                                                                        aria-label="Not included"
                                                                    />
                                                                )}
                                                            </td>
                                                        );
                                                    })}
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        )}
                    </section>
                </main>

                <footer className="border-t border-border bg-card">
                    <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-4 py-6 text-xs text-muted-foreground sm:px-6 lg:px-8">
                        <Link href={routes.home()} className="hover:text-foreground">
                            ← Back to home
                        </Link>
                        <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
                            <Link href={routes.privacy()} className="hover:text-foreground">
                                Privacy Policy
                            </Link>
                            <Link href={routes.terms()} className="hover:text-foreground">
                                Terms of Service
                            </Link>
                            <Link href={routes.dataDeletion()} className="hover:text-foreground">
                                Data Deletion
                            </Link>
                        </div>
                    </div>
                </footer>
            </div>
        </>
    );
}
