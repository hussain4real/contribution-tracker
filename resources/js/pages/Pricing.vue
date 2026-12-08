<script setup lang="ts">
import { index as subscriptionIndex } from '@/actions/App/Http/Controllers/SubscriptionController';
import AppLogoIcon from '@/components/AppLogoIcon.vue';
import ThemeToggle from '@/components/ThemeToggle.vue';
import { Button } from '@/components/ui/button';
import { useGsapPublicPageAnimations } from '@/composables/useGsapPublicPageAnimations';
import { dashboard, home, login, register } from '@/routes';
import { Head, Link, usePage } from '@inertiajs/vue3';
import {
    ArrowRight,
    Check,
    CheckCircle2,
    ClipboardCheck,
    CreditCard,
    FileText,
    Minus,
    ShieldCheck,
    Users,
} from '@lucide/vue';
import { computed, ref, type Component } from 'vue';

interface Plan {
    id: number;
    name: string;
    slug: string;
    price: number;
    formatted_price: string;
    max_members: number | null;
    monthly_ai_requests?: number | null;
    monthly_whatsapp_messages?: number | null;
    features: string[];
    is_current: boolean;
    audience: string;
    summary: string;
    is_recommended: boolean;
}

interface Props {
    plans?: Plan[];
    available_features?: Record<string, string>;
    canRegister?: boolean;
    current_family_slug?: string | null;
}

interface ComparisonRow {
    label: string;
    description: string;
    feature?: string;
    value?: 'member_limit' | 'ai_limit' | 'whatsapp_limit';
    includedSlugs?: string[];
}

interface ComparisonGroup {
    title: string;
    rows: ComparisonRow[];
}

interface PlanCopy {
    fit: string;
    decision: string;
    action: string;
    highlights: string[];
}

interface DecisionStep {
    prompt: string;
    answer: string;
    planSlug: string;
}

interface TrustItem {
    icon: Component;
    title: string;
    description: string;
}

const props = withDefaults(defineProps<Props>(), {
    plans: () => [],
    available_features: () => ({}),
    canRegister: true,
    current_family_slug: null,
});

const page = usePage();
const pageRoot = ref<HTMLElement | null>(null);
const featureLabels = computed(() => props.available_features);
const isAuthenticated = computed(() => Boolean(page.props.auth?.user));
const recommendedPlan = computed(
    () => props.plans.find((plan) => plan.is_recommended) ?? null,
);
const primaryPlan = computed(
    () => recommendedPlan.value ?? props.plans[0] ?? null,
);
const organizationPlan = computed(
    () => props.plans.find((plan) => plan.slug === 'organization') ?? null,
);

useGsapPublicPageAnimations(pageRoot);

const planCopy: Record<string, PlanCopy> = {
    free: {
        fit: 'Manual ledger for a very small group.',
        decision:
            'Use it when you only need manual contribution records for up to 5 members.',
        action: 'Start Free',
        highlights: [
            'Up to 5 active members',
            'Contribution categories & schedules',
            'Manual payment recording',
        ],
    },
    family: {
        fit: 'Every feature unlocked — free for 6 months for every new family.',
        decision:
            'Ideal for active family funds up to 25 members. Start free for 6 months with no card required.',
        action: 'Start 6-Month Free Trial',
        highlights: [
            'Up to 25 members · All 19 features',
            '100 AI requests & 100 WhatsApp messages/mo',
            'Online self-pay, Autopay, Campaigns & Reports',
        ],
    },
    growth: {
        fit: 'Same complete feature set, sized for extended families up to 75 members.',
        decision:
            'Move here when your active member list grows past 25 or you send more monthly reminders and AI queries.',
        action: 'Choose Growth',
        highlights: [
            'Up to 75 members · All 19 features',
            '300 AI requests & 300 WhatsApp messages/mo',
            'Campaigns, Proofs, Disputes, Reconciliation & AI',
        ],
    },
    organization: {
        fit: 'Full platform capacity for associations, churches, NGOs, and alumni groups.',
        decision:
            'Choose Organization when your group supports up to 250 members across branches and roles.',
        action: 'Choose Organization',
        highlights: [
            'Up to 250 members · All 19 features',
            '1,000 AI requests & 1,000 WhatsApp messages/mo',
            'Branches, Custom Roles, Approvals & Priority Support',
        ],
    },
};

const fallbackPlanCopy: PlanCopy = {
    fit: 'A plan for this FamilyFund workspace.',
    decision: 'Choose it when the capacity and quotas match your group.',
    action: 'Choose plan',
    highlights: ['All paid features', 'Member capacity', 'Plan support'],
};

const decisionSteps: DecisionStep[] = [
    {
        prompt: 'Under 5 members and manual ledger only?',
        answer: 'Use Free after your 6-month trial.',
        planSlug: 'free',
    },
    {
        prompt: 'Up to 25 members (all features)?',
        answer: 'Start with 6 months free on Family.',
        planSlug: 'family',
    },
    {
        prompt: '26–75 members?',
        answer: 'Choose Growth.',
        planSlug: 'growth',
    },
    {
        prompt: '76–250 members?',
        answer: 'Choose Organization.',
        planSlug: 'organization',
    },
];

const comparisonGroups: ComparisonGroup[] = [
    {
        title: 'Capacity and monthly quotas',
        rows: [
            {
                label: 'Member cap',
                description: 'Maximum members covered by the self-serve plan.',
                value: 'member_limit',
            },
            {
                label: 'Monthly AI requests',
                description:
                    'Included AI chat and voice transcription requests per month.',
                value: 'ai_limit',
            },
            {
                label: 'Monthly WhatsApp messages',
                description:
                    'Included outbound WhatsApp reminders and replies per month.',
                value: 'whatsapp_limit',
            },
            {
                label: 'Monthly contributions',
                description: 'Set categories and generate member obligations.',
                feature: 'basic_contributions',
            },
            {
                label: 'Manual payment recording',
                description:
                    'Record cash, transfer, and other offline payments.',
                feature: 'manual_payments',
            },
            {
                label: 'Campaigns & special contributions',
                description:
                    'Run one-time or installment campaigns by member, category, or household.',
                feature: 'campaigns',
            },
        ],
    },
    {
        title: 'Payments and reminders',
        rows: [
            {
                label: 'Online payments',
                description:
                    'Let members pay full, partial, or campaign obligations online.',
                feature: 'online_payments',
            },
            {
                label: 'Payment proofs',
                description:
                    'Submit transfer receipts for officer approval into canonical batches.',
                feature: 'payment_proofs',
            },
            {
                label: 'Member disputes',
                description:
                    'Raise and resolve private contribution or receipt disputes.',
                feature: 'disputes',
            },
            {
                label: 'Scheduled Autopay',
                description:
                    'Opt-in recurring card charges with consent caps and instant revocation.',
                feature: 'autopay',
            },
            {
                label: 'Notification center',
                description:
                    'In-app feed for reminders and contribution updates.',
                includedSlugs: ['free', 'family', 'growth', 'organization'],
            },
            {
                label: 'Email reminders',
                description: 'Send contribution reminders through email.',
                feature: 'email_reminders',
            },
            {
                label: 'Browser push reminders',
                description: 'Send browser alerts to members who enable them.',
                feature: 'web_push_reminders',
            },
            {
                label: 'WhatsApp reminders',
                description: 'Send WhatsApp contribution reminders to members.',
                feature: 'whatsapp_reminders',
            },
        ],
    },
    {
        title: 'Reports and support',
        rows: [
            {
                label: 'Financial reports',
                description:
                    'Generate monthly and annual reports from records.',
                feature: 'reports',
            },
            {
                label: 'CSV exports',
                description: 'Export contribution data for offline review.',
                feature: 'exports',
            },
            {
                label: 'Bank reconciliation',
                description:
                    'Import statements, match ledger entries, and close periods.',
                feature: 'reconciliation',
            },
            {
                label: 'Expense approvals & templates',
                description:
                    'Require configurable multi-approver sign-off and recurring drafts.',
                feature: 'expense_approvals',
            },
            {
                label: 'Organization branches',
                description:
                    'Separate Head Office and chapter branches with isolated ledgers and officers.',
                feature: 'branches',
            },
            {
                label: 'Custom roles & permissions',
                description:
                    'Define custom permission sets and branch-scoped access beyond built-in templates.',
                feature: 'custom_roles',
            },
            {
                label: 'AI summaries',
                description:
                    'Use AI assistance when it is enabled for the workspace.',
                feature: 'ai_assistant',
            },
            {
                label: 'WhatsApp inbox',
                description: 'Manage incoming WhatsApp messages and replies.',
                feature: 'whatsapp_messaging',
            },
            {
                label: 'Priority support',
                description: 'Faster support and assisted onboarding help.',
                feature: 'priority_support',
            },
        ],
    },
];

const trustItems: TrustItem[] = [
    {
        icon: CreditCard,
        title: 'Online payments stay synced with your ledger',
        description:
            'FamilyFund records the obligation, verifies the online checkout, and updates the member balance automatically.',
    },
    {
        icon: ClipboardCheck,
        title: 'Every paid tier unlocks all features',
        description:
            'No feature gating between Family, Growth, and Organization — upgrade strictly when your member headcount or monthly AI/WhatsApp volume grows.',
    },
    {
        icon: FileText,
        title: 'Exports do not lock you in',
        description:
            'All paid plans include CSV & PDF exports, reconciliation, campaigns, branches, and approvals from day one.',
    },
    {
        icon: ShieldCheck,
        title: '6 months free on the Family plan',
        description:
            'Every new family automatically starts with the full-featured Family plan for 6 months without entering a card.',
    },
];

function planCopyFor(plan: Plan): PlanCopy {
    return planCopy[plan.slug] ?? fallbackPlanCopy;
}

function planForSlug(slug: string): Plan | null {
    return props.plans.find((plan) => plan.slug === slug) ?? null;
}

function memberLimitLabel(plan: Plan): string {
    if (plan.max_members) {
        return `Up to ${plan.max_members} members`;
    }

    return 'Custom member limit';
}

function featureLabel(feature: string): string {
    return featureLabels.value[feature] || feature;
}

function comparisonRowLabel(row: ComparisonRow): string {
    return row.feature ? featureLabel(row.feature) : row.label;
}

function comparisonRowIncluded(plan: Plan, row: ComparisonRow): boolean {
    if (row.value === 'member_limit') {
        return true;
    }

    if (row.value === 'ai_limit') {
        return (plan.monthly_ai_requests ?? 1) > 0;
    }

    if (row.value === 'whatsapp_limit') {
        return (plan.monthly_whatsapp_messages ?? 1) > 0;
    }

    if (row.feature) {
        return plan.features.includes(row.feature);
    }

    return row.includedSlugs?.includes(plan.slug) ?? false;
}

function comparisonCellLabel(plan: Plan, row: ComparisonRow): string {
    if (row.value === 'member_limit') {
        return memberLimitLabel(plan);
    }

    if (row.value === 'ai_limit') {
        if (plan.monthly_ai_requests === 0) {
            return 'Not included';
        }

        return plan.monthly_ai_requests === null ||
            plan.monthly_ai_requests === undefined
            ? 'Unlimited'
            : `${plan.monthly_ai_requests}/mo`;
    }

    if (row.value === 'whatsapp_limit') {
        if (plan.monthly_whatsapp_messages === 0) {
            return 'Not included';
        }

        return plan.monthly_whatsapp_messages === null ||
            plan.monthly_whatsapp_messages === undefined
            ? 'Unlimited'
            : `${plan.monthly_whatsapp_messages}/mo`;
    }

    return comparisonRowIncluded(plan, row) ? 'Included' : 'Not included';
}

function planActionLabel(plan: Plan): string {
    if (plan.is_current) {
        return 'Current plan';
    }

    if (isAuthenticated.value) {
        return `Review ${plan.name}`;
    }

    if (!props.canRegister) {
        return `Log in for ${plan.name}`;
    }

    return planCopyFor(plan).action;
}

function planHref(plan: Plan): ReturnType<typeof register> {
    const options = { query: { plan: plan.slug } };

    if (isAuthenticated.value) {
        if (props.current_family_slug) {
            return subscriptionIndex(
                { current_family: props.current_family_slug },
                options,
            );
        }

        return dashboard(undefined, options);
    }

    if (props.canRegister) {
        return register(options);
    }

    return login(options);
}
</script>

<template>
    <Head title="Pricing | FamilyFund" />

    <div
        ref="pageRoot"
        class="min-h-screen bg-white text-slate-950 dark:bg-slate-950 dark:text-white"
    >
        <header
            class="sticky top-0 z-50 border-b border-slate-200 bg-white/90 backdrop-blur-md dark:border-slate-800 dark:bg-slate-950/90"
        >
            <div
                class="mx-auto flex h-16 max-w-7xl items-center justify-between px-4 sm:px-6 lg:px-8"
            >
                <Link :href="home()" class="flex items-center gap-2">
                    <span
                        class="flex size-9 items-center justify-center rounded-lg bg-emerald-700 text-white dark:bg-emerald-500 dark:text-emerald-950"
                    >
                        <AppLogoIcon class-name="size-5" />
                    </span>
                    <span class="text-lg font-bold">FamilyFund</span>
                </Link>

                <nav class="flex items-center gap-1 sm:gap-3">
                    <Link
                        :href="home()"
                        class="inline-flex rounded-md px-2 py-1.5 text-xs font-medium text-slate-600 transition-colors hover:text-slate-950 sm:px-3 sm:py-2 sm:text-sm dark:text-slate-300 dark:hover:text-white"
                    >
                        Overview
                    </Link>
                    <ThemeToggle />
                    <Button v-if="isAuthenticated" as-child size="sm">
                        <Link :href="dashboard()">
                            Dashboard
                            <ArrowRight class="size-4" />
                        </Link>
                    </Button>
                    <template v-else>
                        <Button
                            as-child
                            variant="ghost"
                            size="sm"
                            class="px-2 text-xs sm:px-3 sm:text-sm"
                        >
                            <Link :href="login()">Log in</Link>
                        </Button>
                        <Button
                            v-if="props.canRegister"
                            as-child
                            size="sm"
                            class="px-2.5 text-xs sm:px-3 sm:text-sm"
                        >
                            <Link
                                :href="
                                    primaryPlan
                                        ? planHref(primaryPlan)
                                        : register()
                                "
                            >
                                Get started
                            </Link>
                        </Button>
                    </template>
                </nav>
            </div>
        </header>

        <main>
            <section
                class="border-b border-slate-200 bg-slate-50 py-14 sm:py-20 dark:border-slate-800 dark:bg-slate-950"
            >
                <div
                    class="mx-auto grid max-w-7xl gap-10 px-4 sm:px-6 lg:grid-cols-[minmax(0,0.95fr)_minmax(320px,0.65fr)] lg:px-8"
                >
                    <div class="max-w-3xl">
                        <p
                            class="text-sm font-semibold text-emerald-700 dark:text-emerald-400"
                        >
                            Monthly pricing in NGN
                        </p>
                        <h1
                            class="mt-4 max-w-4xl text-4xl leading-tight font-bold tracking-tight text-balance text-slate-950 sm:text-5xl dark:text-white"
                        >
                            Every feature on every paid plan. Pay only for
                            member capacity.
                        </h1>
                        <p
                            class="mt-5 max-w-2xl text-base leading-7 text-pretty text-slate-600 sm:text-lg dark:text-slate-400"
                        >
                            Every new family automatically receives the
                            full-featured Family plan free for 6 months (up to
                            25 members). Only member caps and monthly AI or
                            WhatsApp quotas scale as you grow.
                        </p>

                        <div
                            class="mt-8 flex flex-col gap-3 sm:flex-row sm:items-center"
                        >
                            <Link
                                v-if="primaryPlan"
                                :href="planHref(primaryPlan)"
                            >
                                <Button
                                    size="lg"
                                    class="w-full bg-emerald-700 text-white hover:bg-emerald-800 sm:w-auto dark:bg-emerald-500 dark:text-emerald-950 dark:hover:bg-emerald-400"
                                >
                                    {{ planActionLabel(primaryPlan) }}
                                    <ArrowRight class="size-4" />
                                </Button>
                            </Link>
                            <a href="#plan-details">
                                <Button
                                    variant="outline"
                                    size="lg"
                                    class="w-full border-slate-300 bg-white sm:w-auto dark:border-slate-700 dark:bg-slate-950 dark:text-slate-200 dark:hover:bg-slate-900"
                                >
                                    Compare details
                                </Button>
                            </a>
                        </div>

                        <dl
                            class="mt-10 grid max-w-2xl gap-0 divide-y divide-slate-200 border-y border-slate-200 text-sm sm:grid-cols-3 sm:divide-x sm:divide-y-0 dark:divide-slate-800 dark:border-slate-800"
                        >
                            <div class="py-4 sm:px-4 sm:first:pl-0">
                                <dt
                                    class="font-semibold text-slate-950 dark:text-white"
                                >
                                    6 months free
                                </dt>
                                <dd
                                    class="mt-1 leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    Every new family gets the Family plan free.
                                </dd>
                            </div>
                            <div class="py-4 sm:px-4">
                                <dt
                                    class="font-semibold text-slate-950 dark:text-white"
                                >
                                    All features included
                                </dt>
                                <dd
                                    class="mt-1 leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    Paid plans never lock away tools.
                                </dd>
                            </div>
                            <div class="py-4 sm:px-4 sm:last:pr-0">
                                <dt
                                    class="font-semibold text-slate-950 dark:text-white"
                                >
                                    Scale by size
                                </dt>
                                <dd
                                    class="mt-1 leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    25, 75, or 250 members as you grow.
                                </dd>
                            </div>
                        </dl>
                    </div>

                    <aside
                        class="self-start border-y border-slate-200 py-2 lg:rounded-lg lg:border lg:bg-white lg:p-6 dark:border-slate-800 lg:dark:bg-slate-900/40"
                        data-testid="pricing-decision-guide"
                    >
                        <div class="flex items-center gap-3 px-0 py-4 lg:p-0">
                            <span
                                class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-800 dark:bg-slate-800 dark:text-slate-100"
                            >
                                <Users class="size-5" />
                            </span>
                            <div>
                                <h2
                                    class="text-base font-semibold text-slate-950 dark:text-white"
                                >
                                    The quick answer
                                </h2>
                                <p
                                    class="mt-1 text-sm leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    Match the plan to the workflow you actually
                                    run.
                                </p>
                            </div>
                        </div>

                        <div
                            class="divide-y divide-slate-200 border-t border-slate-200 lg:mt-5 dark:divide-slate-800 dark:border-slate-800"
                        >
                            <div
                                v-for="step in decisionSteps"
                                :key="step.planSlug"
                                class="grid gap-3 py-4 sm:grid-cols-[1fr_auto] sm:items-center"
                            >
                                <div>
                                    <p
                                        class="text-sm font-medium text-slate-950 dark:text-white"
                                    >
                                        {{ step.prompt }}
                                    </p>
                                    <p
                                        class="mt-1 text-sm text-slate-600 dark:text-slate-400"
                                    >
                                        {{ step.answer }}
                                    </p>
                                </div>
                                <Link
                                    v-if="planForSlug(step.planSlug)"
                                    :href="
                                        planHref(planForSlug(step.planSlug)!)
                                    "
                                    class="text-sm font-semibold text-emerald-700 hover:text-emerald-800 dark:text-emerald-400 dark:hover:text-emerald-300"
                                >
                                    Select
                                </Link>
                            </div>
                        </div>
                    </aside>
                </div>
            </section>

            <section
                id="plans"
                class="py-14 sm:py-20"
                data-gsap-section
                data-testid="pricing-plan-card-animation"
            >
                <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                    <div
                        class="flex flex-col justify-between gap-5 md:flex-row md:items-end"
                        data-gsap-reveal
                    >
                        <div class="max-w-2xl">
                            <h2
                                class="text-3xl font-bold tracking-tight text-balance text-slate-950 sm:text-4xl dark:text-white"
                            >
                                Pick the member limit that fits your group.
                            </h2>
                            <p
                                class="mt-4 text-base leading-7 text-pretty text-slate-600 dark:text-slate-400"
                            >
                                Family, Growth, and Organization all include
                                every workflow — upgrade only when your member
                                count or monthly AI/WhatsApp volume grows.
                            </p>
                        </div>
                        <p
                            v-if="recommendedPlan"
                            class="max-w-sm text-sm leading-6 text-slate-600 dark:text-slate-400"
                        >
                            Most active family funds start with
                            <span
                                class="font-semibold text-slate-950 dark:text-white"
                                >{{ recommendedPlan.name }}</span
                            >
                            because it adds online payments and reminders
                            without requiring an organization setup.
                        </p>
                    </div>

                    <div
                        class="mt-10 divide-y divide-slate-200 border-y border-slate-200 dark:divide-slate-800 dark:border-slate-800"
                        data-testid="pricing-plan-grid"
                    >
                        <article
                            v-for="plan in props.plans"
                            :key="plan.id"
                            data-gsap-row
                            data-gsap-hover
                            data-testid="pricing-plan-row"
                            :data-plan-slug="plan.slug"
                            :data-plan-name="plan.name"
                            :data-plan-amount="plan.formatted_price"
                            :data-plan-member-limit="plan.max_members"
                            :data-gsap-highlight="
                                plan.is_recommended ? 'true' : undefined
                            "
                            :class="[
                                'grid gap-6 py-7 transition-colors md:grid-cols-[minmax(0,1.35fr)_minmax(10rem,0.45fr)_minmax(0,1fr)_auto] md:items-center',
                                plan.is_recommended
                                    ? 'bg-emerald-50/70 px-4 sm:px-5 dark:bg-emerald-950/20'
                                    : '',
                            ]"
                        >
                            <div>
                                <div
                                    class="flex flex-wrap items-center gap-2 text-sm"
                                >
                                    <h3
                                        class="text-xl font-semibold text-slate-950 dark:text-white"
                                    >
                                        {{ plan.name }}
                                    </h3>
                                    <span
                                        v-if="plan.is_recommended"
                                        class="rounded-full bg-emerald-700 px-2.5 py-1 text-xs font-semibold text-white dark:bg-emerald-500 dark:text-emerald-950"
                                    >
                                        Recommended
                                    </span>
                                    <span
                                        v-if="plan.is_current"
                                        class="rounded-full bg-slate-900 px-2.5 py-1 text-xs font-semibold text-white dark:bg-white dark:text-slate-950"
                                    >
                                        Current
                                    </span>
                                </div>
                                <p
                                    class="mt-2 max-w-2xl text-sm leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    {{ planCopyFor(plan).fit }}
                                </p>
                                <p
                                    class="mt-2 max-w-2xl text-sm leading-6 text-slate-700 dark:text-slate-300"
                                >
                                    {{ planCopyFor(plan).decision }}
                                </p>
                            </div>

                            <div>
                                <p
                                    class="text-2xl font-bold text-slate-950 dark:text-white"
                                >
                                    {{ plan.formatted_price }}
                                </p>
                                <p
                                    class="mt-1 text-sm text-slate-600 dark:text-slate-400"
                                >
                                    <template v-if="plan.price > 0">
                                        per month
                                    </template>
                                    <template v-else>no monthly fee</template>
                                </p>
                                <p
                                    class="mt-3 flex items-center gap-2 text-sm font-medium text-slate-800 dark:text-slate-200"
                                >
                                    <Users
                                        class="size-4 text-emerald-700 dark:text-emerald-400"
                                    />
                                    {{ memberLimitLabel(plan) }}
                                </p>
                            </div>

                            <ul class="space-y-2">
                                <li
                                    v-for="highlight in planCopyFor(plan)
                                        .highlights"
                                    :key="highlight"
                                    class="flex gap-2 text-sm leading-5 text-slate-700 dark:text-slate-300"
                                >
                                    <CheckCircle2
                                        class="mt-0.5 size-4 shrink-0 text-emerald-700 dark:text-emerald-400"
                                    />
                                    <span>{{ highlight }}</span>
                                </li>
                            </ul>

                            <div class="md:min-w-40">
                                <Button
                                    v-if="plan.is_current"
                                    disabled
                                    class="w-full"
                                >
                                    {{ planActionLabel(plan) }}
                                </Button>
                                <Link v-else :href="planHref(plan)">
                                    <Button
                                        class="w-full"
                                        :variant="
                                            plan.is_recommended
                                                ? 'default'
                                                : 'outline'
                                        "
                                    >
                                        {{ planActionLabel(plan) }}
                                        <ArrowRight class="size-4" />
                                    </Button>
                                </Link>
                            </div>
                        </article>
                    </div>

                    <div
                        v-if="organizationPlan"
                        class="mt-8 flex flex-col gap-4 border-y border-slate-200 py-5 text-sm leading-6 text-slate-600 md:flex-row md:items-center md:justify-between dark:border-slate-800 dark:text-slate-400"
                        data-gsap-reveal
                    >
                        <p class="max-w-3xl">
                            More than 250 members? Start with
                            <span
                                class="font-semibold text-slate-950 dark:text-white"
                                >{{ organizationPlan.name }}</span>. The
                            onboarding review confirms support load, payment
                            volume, and migration needs before the group scales
                            further.
                        </p>
                        <Link :href="planHref(organizationPlan)">
                            <Button variant="outline" class="w-full sm:w-auto">
                                Start onboarding review
                                <ArrowRight class="size-4" />
                            </Button>
                        </Link>
                    </div>
                </div>
            </section>

            <section
                id="plan-details"
                class="border-y border-slate-200 bg-slate-50 py-14 sm:py-20 dark:border-slate-800 dark:bg-slate-900/40"
                data-gsap-section
                data-testid="pricing-comparison-animation"
            >
                <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                    <div class="max-w-3xl" data-gsap-reveal>
                        <h2
                            class="text-3xl font-bold tracking-tight text-balance text-slate-950 sm:text-4xl dark:text-white"
                        >
                            Plan details without the spreadsheet scroll.
                        </h2>
                        <p
                            class="mt-4 text-base leading-7 text-pretty text-slate-600 dark:text-slate-400"
                        >
                            On small screens, open one plan at a time. On wider
                            screens, compare the same details side by side.
                        </p>
                    </div>

                    <div class="mt-8 space-y-3 lg:hidden" data-gsap-reveal>
                        <details
                            v-for="plan in props.plans"
                            :key="plan.id"
                            class="group rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-950"
                            :open="plan.is_recommended"
                        >
                            <summary
                                class="flex cursor-pointer list-none items-center justify-between gap-4 p-4"
                            >
                                <span>
                                    <span
                                        class="block text-base font-semibold text-slate-950 dark:text-white"
                                    >
                                        {{ plan.name }}
                                    </span>
                                    <span
                                        class="mt-1 block text-sm text-slate-600 dark:text-slate-400"
                                    >
                                        {{ plan.formatted_price
                                        }}<template v-if="plan.price > 0">
                                            per month</template
                                        >
                                    </span>
                                </span>
                                <ArrowRight
                                    class="size-4 text-slate-500 transition-transform group-open:rotate-90"
                                />
                            </summary>

                            <div
                                class="border-t border-slate-200 px-4 py-2 dark:border-slate-800"
                            >
                                <div
                                    v-for="group in comparisonGroups"
                                    :key="`${plan.slug}-${group.title}`"
                                    class="py-4"
                                >
                                    <h3
                                        class="text-sm font-semibold text-slate-950 dark:text-white"
                                    >
                                        {{ group.title }}
                                    </h3>
                                    <dl class="mt-3 space-y-3">
                                        <div
                                            v-for="row in group.rows"
                                            :key="`${plan.slug}-${row.label}`"
                                            class="grid gap-2 text-sm"
                                        >
                                            <dt
                                                class="text-slate-600 dark:text-slate-400"
                                            >
                                                {{ comparisonRowLabel(row) }}
                                            </dt>
                                            <dd
                                                class="flex items-center gap-2 font-medium text-slate-950 dark:text-white"
                                            >
                                                <Check
                                                    v-if="
                                                        comparisonRowIncluded(
                                                            plan,
                                                            row,
                                                        )
                                                    "
                                                    class="size-4 text-emerald-700 dark:text-emerald-400"
                                                />
                                                <Minus
                                                    v-else
                                                    class="size-4 text-slate-400"
                                                />
                                                {{
                                                    comparisonCellLabel(
                                                        plan,
                                                        row,
                                                    )
                                                }}
                                            </dd>
                                        </div>
                                    </dl>
                                </div>
                            </div>
                        </details>
                    </div>

                    <div class="mt-10 hidden lg:block" data-gsap-reveal>
                        <div
                            v-for="group in comparisonGroups"
                            :key="group.title"
                            class="mb-8 overflow-hidden rounded-lg border border-slate-200 bg-white last:mb-0 dark:border-slate-800 dark:bg-slate-950"
                        >
                            <h3
                                class="border-b border-slate-200 px-5 py-4 text-base font-semibold text-slate-950 dark:border-slate-800 dark:text-white"
                            >
                                {{ group.title }}
                            </h3>
                            <table class="w-full table-fixed text-sm">
                                <thead
                                    class="border-b border-slate-200 bg-slate-50/80 dark:border-slate-800 dark:bg-slate-900/60"
                                >
                                    <tr>
                                        <th
                                            scope="col"
                                            class="w-[30%] px-5 py-3 text-left text-xs font-semibold text-slate-600 dark:text-slate-400"
                                        >
                                            Feature
                                        </th>
                                        <th
                                            v-for="plan in props.plans"
                                            :key="`${group.title}-${plan.id}`"
                                            scope="col"
                                            class="px-4 py-3 text-center"
                                        >
                                            <span
                                                class="block font-semibold text-slate-950 dark:text-white"
                                            >
                                                {{ plan.name }}
                                            </span>
                                            <span
                                                class="mt-1 block text-xs font-normal text-slate-500 dark:text-slate-400"
                                            >
                                                {{ plan.formatted_price }}
                                            </span>
                                        </th>
                                    </tr>
                                </thead>
                                <tbody
                                    class="divide-y divide-slate-200 dark:divide-slate-800"
                                >
                                    <tr
                                        v-for="row in group.rows"
                                        :key="`${group.title}-${row.label}`"
                                        data-gsap-row
                                        class="align-top"
                                    >
                                        <th
                                            scope="row"
                                            class="w-[30%] px-5 py-4 text-left"
                                        >
                                            <span
                                                class="block font-semibold text-slate-950 dark:text-white"
                                            >
                                                {{ comparisonRowLabel(row) }}
                                            </span>
                                            <span
                                                class="mt-1 block text-xs leading-5 text-slate-600 dark:text-slate-400"
                                            >
                                                {{ row.description }}
                                            </span>
                                        </th>
                                        <td
                                            v-for="plan in props.plans"
                                            :key="`${group.title}-${row.label}-${plan.id}`"
                                            class="px-4 py-4 text-center"
                                        >
                                            <span
                                                v-if="
                                                    row.value ===
                                                        'member_limit' ||
                                                    ((row.value ===
                                                        'ai_limit' ||
                                                        row.value ===
                                                            'whatsapp_limit') &&
                                                        comparisonRowIncluded(
                                                            plan,
                                                            row,
                                                        ))
                                                "
                                                class="font-medium text-slate-950 dark:text-white"
                                            >
                                                {{
                                                    comparisonCellLabel(
                                                        plan,
                                                        row,
                                                    )
                                                }}
                                            </span>
                                            <span
                                                v-else-if="
                                                    comparisonRowIncluded(
                                                        plan,
                                                        row,
                                                    )
                                                "
                                                class="inline-flex items-center justify-center gap-1.5 font-medium text-emerald-700 dark:text-emerald-400"
                                            >
                                                <Check class="size-4" />
                                                Included
                                            </span>
                                            <span
                                                v-else
                                                class="inline-flex items-center justify-center gap-1.5 text-slate-500 dark:text-slate-400"
                                            >
                                                <Minus class="size-4" />
                                                Not included
                                            </span>
                                        </td>
                                    </tr>
                                </tbody>
                            </table>
                        </div>
                    </div>
                </div>
            </section>

            <section class="py-14 sm:py-20" data-gsap-section>
                <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                    <div
                        class="grid gap-10 lg:grid-cols-[0.72fr_1.28fr]"
                        data-gsap-reveal
                    >
                        <div class="max-w-xl">
                            <div
                                class="mb-5 flex size-11 items-center justify-center rounded-lg bg-slate-100 text-slate-800 dark:bg-slate-900 dark:text-slate-200"
                            >
                                <ShieldCheck class="size-5" />
                            </div>
                            <h2
                                class="text-3xl font-bold tracking-tight text-balance text-slate-950 sm:text-4xl dark:text-white"
                            >
                                What stays true after you upgrade.
                            </h2>
                            <p
                                class="mt-4 text-base leading-7 text-pretty text-slate-600 dark:text-slate-400"
                            >
                                Paid plans add workflows. They do not change the
                                basic rule: contribution records remain the
                                source of truth.
                            </p>
                        </div>

                        <div
                            class="divide-y divide-slate-200 border-y border-slate-200 dark:divide-slate-800 dark:border-slate-800"
                        >
                            <div
                                v-for="item in trustItems"
                                :key="item.title"
                                class="grid gap-4 py-6 sm:grid-cols-[2.75rem_1fr]"
                                data-gsap-row
                            >
                                <span
                                    class="flex size-10 items-center justify-center rounded-lg bg-slate-100 text-slate-800 dark:bg-slate-900 dark:text-slate-200"
                                >
                                    <component :is="item.icon" class="size-5" />
                                </span>
                                <div>
                                    <h3
                                        class="text-base font-semibold text-slate-950 dark:text-white"
                                    >
                                        {{ item.title }}
                                    </h3>
                                    <p
                                        class="mt-2 max-w-2xl text-sm leading-6 text-slate-600 dark:text-slate-400"
                                    >
                                        {{ item.description }}
                                    </p>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>

            <section
                v-if="primaryPlan"
                class="border-t border-slate-800 bg-slate-950 py-12 text-white"
            >
                <div
                    class="mx-auto flex max-w-7xl flex-col gap-6 px-4 sm:px-6 md:flex-row md:items-center md:justify-between lg:px-8"
                >
                    <div class="max-w-2xl">
                        <p class="text-sm font-semibold text-emerald-300">
                            Ready when the group is
                        </p>
                        <h2 class="mt-2 text-2xl font-bold tracking-tight">
                            Most active family funds can start with
                            {{ primaryPlan.name }}.
                        </h2>
                        <p class="mt-3 text-sm leading-6 text-slate-300">
                            You can change plans as the member list, payment
                            channels, and reporting needs grow.
                        </p>
                    </div>

                    <Button
                        as-child
                        size="lg"
                        class="w-full bg-emerald-500 text-emerald-950 hover:bg-emerald-400 sm:w-auto"
                    >
                        <Link :href="planHref(primaryPlan)">
                            {{ planActionLabel(primaryPlan) }}
                            <ArrowRight class="size-4" />
                        </Link>
                    </Button>
                </div>
            </section>
        </main>

        <footer
            class="border-t border-slate-200 bg-white py-10 dark:border-slate-800 dark:bg-slate-950"
        >
            <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div
                    class="flex flex-col items-center justify-between gap-4 sm:flex-row"
                >
                    <div class="flex items-center gap-2">
                        <div
                            class="flex size-8 items-center justify-center rounded-lg bg-emerald-700 text-white dark:bg-emerald-500 dark:text-emerald-950"
                        >
                            <AppLogoIcon class-name="size-4" />
                        </div>
                        <span
                            class="font-semibold text-slate-900 dark:text-white"
                            >FamilyFund</span
                        >
                    </div>
                    <p class="text-sm text-slate-500 dark:text-slate-400">
                        © {{ new Date().getFullYear() }} FamilyFund.
                        Contribution records made clear and accountable.
                    </p>
                    <div class="flex items-center gap-4">
                        <Link
                            href="/privacy"
                            class="text-sm text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200"
                        >
                            Privacy
                        </Link>
                        <Link
                            href="/terms"
                            class="text-sm text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200"
                        >
                            Terms
                        </Link>
                        <Link
                            href="/data-deletion"
                            class="text-sm text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200"
                        >
                            Data Deletion
                        </Link>
                    </div>
                </div>
            </div>
        </footer>
    </div>
</template>
