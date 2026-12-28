import { Head, Link } from '@inertiajs/react';
import {
    ArrowRight,
    Bell,
    Check,
    CheckCircle2,
    FileCheck2,
    Receipt,
    Scale,
    ShieldCheck,
    Sparkles,
    Users,
    Wallet,
} from 'lucide-react';
import { AppLogo } from '@/components/AppLogo';
import { PublicAnalytics } from '@/components/PublicAnalytics';
import { ThemeToggle } from '@/components/ThemeToggle';
import { Badge, buttonClasses } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';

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

interface WelcomeProps {
    canRegister?: boolean;
    pricingPreviewPlans?: SubscriptionCardData[];
    availableFeatures?: Record<string, string>;
}

const FEATURES = [
    {
        icon: Wallet,
        title: 'Monthly contributions',
        description:
            'Automatically track monthly dues by member category — Employed, Unemployed, Student, or custom tiers — with clear balances and due dates.',
    },
    {
        icon: Receipt,
        title: 'Payment recording & receipts',
        description:
            'Record cash, bank transfer, or Paystack payments in seconds. Every batch generates a transparent receipt and preserves an auditable history.',
    },
    {
        icon: FileCheck2,
        title: 'Proofs & disputes',
        description:
            'Members upload bank transfer receipts for approval, and raise calm, threaded disputes whenever a payment needs review.',
    },
    {
        icon: Scale,
        title: 'Expenses & reconciliation',
        description:
            'Log family disbursements with governance approvals, budgets, and bank statement reconciliation so every naira is accounted for.',
    },
    {
        icon: Bell,
        title: 'Gentle reminders',
        description:
            'Reach members where they are via email, WhatsApp, or browser push notifications — with quiet hours and digest controls.',
    },
    {
        icon: Sparkles,
        title: 'Reports & AI summaries',
        description:
            'Generate monthly and annual financial statements, export CSVs, and ask the AI assistant plain-language questions about your fund.',
    },
];

const STEPS = [
    {
        number: '01',
        title: 'Create your family fund',
        description: 'Set your currency, monthly due day, contribution categories, and optional bank account details.',
    },
    {
        number: '02',
        title: 'Invite your members',
        description: 'Send email or WhatsApp invitations with the right role — Admin, Financial Secretary, or Member.',
    },
    {
        number: '03',
        title: 'Track with calm clarity',
        description: 'Collect online or manual payments, review expenses, and share live totals everyone can trust.',
    },
];

const SAMPLE_ROWS = [
    { name: 'Adaeze Okafor', tier: 'Employed', amount: '₦10,000', status: 'Paid', variant: 'success' as const },
    { name: 'Chidi Balogun', tier: 'Employed', amount: '₦10,000', status: 'Paid', variant: 'success' as const },
    { name: 'Zainab Bello', tier: 'Student', amount: '₦2,500', status: 'Partial', variant: 'warning' as const },
    { name: 'Emeka Nwosu', tier: 'Employed', amount: '₦10,000', status: 'Due soon', variant: 'info' as const },
];

export default function Welcome({
    canRegister = true,
    pricingPreviewPlans = [],
    availableFeatures = {},
}: WelcomeProps) {
    const { auth, family } = useAppProps();
    const isAuthenticated = Boolean(auth.user);
    const dashboardHref = family?.slug ? routes.family.dashboard(family.slug) : routes.legacyDashboard();

    const orderedPlans = [...pricingPreviewPlans].sort((a, b) => a.price - b.price).slice(0, 4);

    return (
        <>
            <Head title="Calm, transparent family contribution tracking" />

            <div className="flex min-h-dvh flex-col bg-background text-foreground">
                <header className="sticky top-0 z-30 border-b border-border/70 bg-background/85 backdrop-blur-md">
                    <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6 lg:px-8">
                        <Link href={routes.home()} className="inline-flex items-center">
                            <AppLogo />
                        </Link>

                        <nav className="hidden items-center gap-6 text-sm font-medium text-muted-foreground md:flex">
                            <a href="#features" className="transition-colors hover:text-foreground">
                                Features
                            </a>
                            <a href="#how-it-works" className="transition-colors hover:text-foreground">
                                How it works
                            </a>
                            <Link href={routes.pricing()} className="transition-colors hover:text-foreground">
                                Pricing
                            </Link>
                        </nav>

                        <div className="flex items-center gap-2">
                            <ThemeToggle />
                            {isAuthenticated ? (
                                <Link
                                    href={dashboardHref}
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
                    {/* Hero */}
                    <section className="relative overflow-hidden border-b border-border/70">
                        <div
                            aria-hidden="true"
                            className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-96 bg-gradient-to-b from-emerald-50/70 via-transparent to-transparent dark:from-emerald-950/25"
                        />
                        <div className="mx-auto grid max-w-6xl items-center gap-12 px-4 py-16 sm:px-6 sm:py-24 lg:grid-cols-12 lg:px-8">
                            <div className="space-y-6 lg:col-span-6">
                                <Badge variant="default" icon={<ShieldCheck className="h-3.5 w-3.5" />}>
                                    Built for families, associations &amp; shared funds
                                </Badge>

                                <h1 className="font-serif text-4xl leading-[1.08] tracking-tight text-foreground sm:text-5xl lg:text-6xl">
                                    Family money, tracked with calm clarity.
                                </h1>

                                <p className="max-w-xl text-base leading-relaxed text-muted-foreground sm:text-lg">
                                    Replace scattered spreadsheets and group-chat screenshots with one trustworthy
                                    ledger. Track monthly contributions, verify transfers, log expenses, and keep every
                                    member aligned.
                                </p>

                                <div className="flex flex-wrap items-center gap-3 pt-1">
                                    {isAuthenticated ? (
                                        <Link
                                            href={dashboardHref}
                                            className={buttonClasses({ variant: 'primary', size: 'lg' })}
                                        >
                                            <span>Open dashboard</span>
                                            <ArrowRight className="h-4 w-4" aria-hidden="true" />
                                        </Link>
                                    ) : (
                                        <>
                                            {canRegister && (
                                                <Link
                                                    href={routes.register()}
                                                    className={buttonClasses({ variant: 'primary', size: 'lg' })}
                                                >
                                                    <span>Start free 6-month trial</span>
                                                    <ArrowRight className="h-4 w-4" aria-hidden="true" />
                                                </Link>
                                            )}
                                            <Link
                                                href={routes.pricing()}
                                                className={buttonClasses({ variant: 'outline', size: 'lg' })}
                                            >
                                                View pricing
                                            </Link>
                                        </>
                                    )}
                                </div>

                                <div className="flex flex-wrap items-center gap-x-6 gap-y-2 pt-2 text-xs text-muted-foreground">
                                    <span className="inline-flex items-center gap-1.5">
                                        <CheckCircle2 className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                                        No card required
                                    </span>
                                    <span className="inline-flex items-center gap-1.5">
                                        <CheckCircle2 className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                                        Full audit trail
                                    </span>
                                    <span className="inline-flex items-center gap-1.5">
                                        <CheckCircle2 className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                                        Role-based access
                                    </span>
                                </div>
                            </div>

                            {/* Calm ledger preview card */}
                            <div className="lg:col-span-6">
                                <div className="rounded-2xl border border-border bg-card p-5 shadow-sm sm:p-6">
                                    <div className="flex items-center justify-between border-b border-border pb-4">
                                        <div>
                                            <p className="text-xs font-medium tracking-wider text-muted-foreground uppercase">
                                                Okafor Family Fund
                                            </p>
                                            <p className="mt-1 text-2xl font-semibold tracking-tight text-foreground tabular-money">
                                                ₦1,485,000
                                            </p>
                                        </div>
                                        <Badge variant="success">92% collected</Badge>
                                    </div>

                                    <div className="mt-4 grid grid-cols-3 gap-3">
                                        <div className="rounded-lg bg-muted/60 p-3">
                                            <p className="text-[11px] font-medium text-muted-foreground">This month</p>
                                            <p className="mt-1 text-sm font-semibold text-foreground tabular-money">
                                                ₦142,500
                                            </p>
                                        </div>
                                        <div className="rounded-lg bg-muted/60 p-3">
                                            <p className="text-[11px] font-medium text-muted-foreground">Expenses</p>
                                            <p className="mt-1 text-sm font-semibold text-foreground tabular-money">
                                                ₦38,000
                                            </p>
                                        </div>
                                        <div className="rounded-lg bg-muted/60 p-3">
                                            <p className="text-[11px] font-medium text-muted-foreground">Members</p>
                                            <p className="mt-1 text-sm font-semibold text-foreground tabular-money">
                                                18 active
                                            </p>
                                        </div>
                                    </div>

                                    <div className="mt-4 divide-y divide-border rounded-lg border border-border">
                                        {SAMPLE_ROWS.map((row) => (
                                            <div
                                                key={row.name}
                                                className="flex items-center justify-between gap-3 px-3.5 py-2.5 text-sm"
                                            >
                                                <div className="min-w-0">
                                                    <p className="truncate font-medium text-foreground">{row.name}</p>
                                                    <p className="text-xs text-muted-foreground">{row.tier}</p>
                                                </div>
                                                <div className="flex items-center gap-3">
                                                    <span className="font-medium text-foreground tabular-money">
                                                        {row.amount}
                                                    </span>
                                                    <Badge variant={row.variant} className="w-18 justify-center">
                                                        {row.status}
                                                    </Badge>
                                                </div>
                                            </div>
                                        ))}
                                    </div>

                                    <div className="mt-4 flex items-center justify-between text-xs text-muted-foreground">
                                        <span className="inline-flex items-center gap-1.5">
                                            <Users className="h-3.5 w-3.5" aria-hidden="true" />
                                            Shared live ledger · Illustrative preview
                                        </span>
                                        <span className="font-medium text-primary">2FA &amp; Passkey ready</span>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </section>

                    {/* Features */}
                    <section id="features" className="mx-auto max-w-6xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
                        <div className="max-w-2xl space-y-3">
                            <p className="text-xs font-semibold tracking-widest text-primary uppercase">Capabilities</p>
                            <h2 className="font-serif text-3xl tracking-tight text-foreground sm:text-4xl">
                                Everything a family treasurer needs, without the noise.
                            </h2>
                            <p className="text-sm leading-relaxed text-muted-foreground sm:text-base">
                                Thoughtfully designed for extended families, community unions, and alumni groups who
                                value accuracy, accountability, and peace of mind.
                            </p>
                        </div>

                        <div className="mt-12 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
                            {FEATURES.map(({ icon: Icon, title, description }) => (
                                <div
                                    key={title}
                                    className="rounded-xl border border-border bg-card p-6 transition-colors hover:border-primary/30"
                                >
                                    <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-lg bg-accent text-accent-foreground">
                                        <Icon className="h-5 w-5" aria-hidden="true" />
                                    </div>
                                    <h3 className="text-base font-semibold text-foreground">{title}</h3>
                                    <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{description}</p>
                                </div>
                            ))}
                        </div>
                    </section>

                    {/* How it works */}
                    <section id="how-it-works" className="border-y border-border/70 bg-muted/40">
                        <div className="mx-auto max-w-6xl px-4 py-16 sm:px-6 sm:py-20 lg:px-8">
                            <div className="max-w-2xl space-y-2">
                                <p className="text-xs font-semibold tracking-widest text-primary uppercase">
                                    How it works
                                </p>
                                <h2 className="font-serif text-3xl tracking-tight text-foreground sm:text-4xl">
                                    Up and running in minutes.
                                </h2>
                            </div>

                            <div className="mt-10 grid gap-8 md:grid-cols-3">
                                {STEPS.map((step) => (
                                    <div key={step.number} className="space-y-3">
                                        <span className="text-xs font-semibold tracking-widest text-primary tabular-money">
                                            STEP {step.number}
                                        </span>
                                        <h3 className="text-lg font-semibold text-foreground">{step.title}</h3>
                                        <p className="text-sm leading-relaxed text-muted-foreground">
                                            {step.description}
                                        </p>
                                    </div>
                                ))}
                            </div>
                        </div>
                    </section>

                    {/* Pricing preview */}
                    {orderedPlans.length > 0 && (
                        <section className="mx-auto max-w-6xl px-4 py-16 sm:px-6 sm:py-24 lg:px-8">
                            <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
                                <div className="max-w-2xl space-y-2">
                                    <p className="text-xs font-semibold tracking-widest text-primary uppercase">
                                        Simple pricing
                                    </p>
                                    <h2 className="font-serif text-3xl tracking-tight text-foreground sm:text-4xl">
                                        Grow at your family’s pace.
                                    </h2>
                                    <p className="text-sm text-muted-foreground">
                                        Every new family starts with a 6-month free trial of the Family plan.
                                    </p>
                                </div>
                                <Link
                                    href={routes.pricing()}
                                    className={buttonClasses({ variant: 'outline', size: 'sm' })}
                                >
                                    <span>Compare all plans</span>
                                    <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                                </Link>
                            </div>

                            <div className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
                                {orderedPlans.map((plan) => (
                                    <div
                                        key={plan.id}
                                        className={`flex flex-col rounded-xl border bg-card p-5 ${
                                            plan.is_recommended
                                                ? 'border-primary shadow-sm ring-1 ring-primary/20'
                                                : 'border-border'
                                        }`}
                                    >
                                        <div className="flex items-center justify-between gap-2">
                                            <h3 className="text-base font-semibold text-foreground">{plan.name}</h3>
                                            {plan.is_recommended && <Badge variant="default">Popular</Badge>}
                                        </div>

                                        <p className="mt-3 text-2xl font-semibold tracking-tight text-foreground tabular-money">
                                            {plan.formatted_price}
                                            {plan.price > 0 && (
                                                <span className="text-xs font-normal text-muted-foreground"> / mo</span>
                                            )}
                                        </p>

                                        <p className="mt-2 text-xs leading-relaxed text-muted-foreground">
                                            {plan.audience}
                                        </p>

                                        <ul className="mt-4 flex-1 space-y-2 border-t border-border pt-4 text-xs text-muted-foreground">
                                            <li className="flex items-start gap-2">
                                                <Check
                                                    className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary"
                                                    aria-hidden="true"
                                                />
                                                <span>
                                                    {plan.max_members
                                                        ? `Up to ${plan.max_members} members`
                                                        : 'Unlimited members'}
                                                </span>
                                            </li>
                                            {plan.features.slice(0, 4).map((featureKey) => (
                                                <li key={featureKey} className="flex items-start gap-2">
                                                    <Check
                                                        className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary"
                                                        aria-hidden="true"
                                                    />
                                                    <span>{availableFeatures[featureKey] ?? featureKey}</span>
                                                </li>
                                            ))}
                                        </ul>

                                        <Link
                                            href={isAuthenticated ? dashboardHref : routes.register()}
                                            className={buttonClasses({
                                                variant: plan.is_recommended ? 'primary' : 'outline',
                                                size: 'sm',
                                                className: 'mt-5 w-full',
                                            })}
                                        >
                                            {plan.price === 0 ? 'Start free' : 'Get started'}
                                        </Link>
                                    </div>
                                ))}
                            </div>
                        </section>
                    )}

                    {/* Closing CTA */}
                    <section className="border-t border-border/70 bg-muted/40">
                        <div className="mx-auto flex max-w-4xl flex-col items-center px-4 py-16 text-center sm:px-6">
                            <h2 className="font-serif text-3xl tracking-tight text-foreground sm:text-4xl">
                                Bring calm clarity to your next family meeting.
                            </h2>
                            <p className="mt-3 max-w-xl text-sm leading-relaxed text-muted-foreground sm:text-base">
                                Set up your ledger in minutes, invite your members, and always know where your family
                                fund stands.
                            </p>
                            <div className="mt-6 flex flex-wrap justify-center gap-3">
                                <Link
                                    href={isAuthenticated ? dashboardHref : routes.register()}
                                    className={buttonClasses({ variant: 'primary', size: 'lg' })}
                                >
                                    <span>{isAuthenticated ? 'Go to dashboard' : 'Create your family fund'}</span>
                                    <ArrowRight className="h-4 w-4" aria-hidden="true" />
                                </Link>
                            </div>
                        </div>
                    </section>
                </main>

                <footer className="border-t border-border bg-card">
                    <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 py-8 text-xs text-muted-foreground sm:flex-row sm:px-6 lg:px-8">
                        <div className="flex items-center gap-3">
                            <AppLogo compact />
                            <span>© {new Date().getFullYear()} FamilyFund</span>
                        </div>
                        <div className="flex flex-wrap items-center justify-center gap-x-5 gap-y-2">
                            <Link href={routes.pricing()} className="hover:text-foreground">
                                Pricing
                            </Link>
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
