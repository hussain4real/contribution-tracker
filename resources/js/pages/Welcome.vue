<script setup lang="ts">
import AppLogoIcon from '@/components/AppLogoIcon.vue';
import ThemeToggle from '@/components/ThemeToggle.vue';
import HeroGsapAnimation from '@/components/home/HeroGsapAnimation.vue';
import HomeFlowIllustration from '@/components/home/HomeFlowIllustration.vue';
import { Button } from '@/components/ui/button';
import { useGsapPublicPageAnimations } from '@/composables/useGsapPublicPageAnimations';
import { dashboard, login, pricing, register } from '@/routes';
import { Head, Link } from '@inertiajs/vue3';
import {
    ArrowRight,
    CheckCircle2,
    ChevronDown,
    Eye,
    FileClock,
    LockKeyhole,
    ReceiptText,
    ShieldCheck,
    Sparkles,
} from '@lucide/vue';
import { ref, type Component } from 'vue';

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

interface LandingProof {
    icon: Component;
    title: string;
    description: string;
}

const props = withDefaults(
    defineProps<{
        canRegister: boolean;
        pricingPreviewPlans?: Plan[];
        availableFeatures?: Record<string, string>;
    }>(),
    {
        canRegister: true,
        pricingPreviewPlans: () => [],
        availableFeatures: () => ({}),
    },
);

const heroProofs = [
    {
        title: 'Who paid',
        description: 'Recorded payments and paid-in-full members stay visible.',
        dotClass: 'bg-emerald-500',
    },
    {
        title: 'Who partly paid',
        description: 'Partial payments show the remaining balance immediately.',
        dotClass: 'bg-amber-500',
    },
    {
        title: 'Who still owes',
        description: 'Due and overdue contributions are clear without shaming.',
        dotClass: 'bg-rose-500',
    },
];

const trustProofs: LandingProof[] = [
    {
        icon: Eye,
        title: 'Shared visibility',
        description:
            'Members can check their own status while admins and financial secretaries reconcile the full list.',
    },
    {
        icon: ReceiptText,
        title: 'Payment history',
        description:
            'Each contribution keeps expected amount, payments received, balance, recorder, and date.',
    },
    {
        icon: LockKeyhole,
        title: 'Privacy by role',
        description:
            'Sensitive member details stay limited to the people responsible for managing the fund.',
    },
    {
        icon: FileClock,
        title: 'Reports that match records',
        description:
            'Monthly and yearly reports are built from the same contribution records your group reviews.',
    },
];

const workflowDetails = [
    {
        step: '01',
        icon: Eye,
        title: 'Review this month',
        description:
            'Open the current contribution period and see paid, partial, due, and overdue members in one operational view.',
    },
    {
        step: '02',
        icon: CheckCircle2,
        title: 'Record with confidence',
        description:
            'Add manual or online payments against the right balance so the list updates from the source record.',
    },
    {
        step: '03',
        icon: ShieldCheck,
        title: 'Share only what is needed',
        description:
            'Use role-based access to keep accountability transparent without exposing private details broadly.',
    },
];

const faqs = [
    {
        question: 'Can everyone see who has paid?',
        answer: 'Admins and financial secretaries can review the full contribution list. Members can see the status and history available to their role.',
    },
    {
        question: 'How are partial payments handled?',
        answer: 'Partial payments reduce the outstanding balance immediately, so the remaining amount is clear during review.',
    },
    {
        question: 'What happens during the 6-month free Family plan trial?',
        answer: 'Every new family automatically starts with 6 months of the Family plan at zero cost—including all platform features for up to 25 members. Upgrade anytime or move smoothly to Free when the trial ends.',
    },
    {
        question: 'Can contribution amounts differ by member?',
        answer: 'Yes. Families can use contribution categories so different members can have different expected amounts.',
    },
    {
        question: 'What makes the records trustworthy?',
        answer: 'Payments, balances, reports, and reminders all work from the same contribution records instead of separate spreadsheets.',
    },
];

const openFaqIndex = ref<number | null>(0);
const pageRoot = ref<HTMLElement | null>(null);
const { animateDisclosureEnter, animateDisclosureLeave } =
    useGsapPublicPageAnimations(pageRoot);

function toggleFaq(index: number): void {
    openFaqIndex.value = openFaqIndex.value === index ? null : index;
}

function memberLimitLabel(plan: Plan): string {
    if (plan.max_members) {
        return `Up to ${plan.max_members} members`;
    }

    return 'Custom member limit';
}

function quotaSummaryLabel(plan: Plan): string | null {
    if (
        typeof plan.monthly_ai_requests !== 'number' ||
        typeof plan.monthly_whatsapp_messages !== 'number'
    ) {
        return null;
    }

    if (
        plan.monthly_ai_requests === 0 &&
        plan.monthly_whatsapp_messages === 0
    ) {
        return 'Manual tracking core';
    }

    return `${plan.monthly_ai_requests} AI · ${plan.monthly_whatsapp_messages} WhatsApp / mo`;
}

function featureLabel(feature: string): string {
    return props.availableFeatures[feature] || feature;
}
</script>

<template>
    <Head title="FamilyFund | Contribution Tracking" />

    <div
        ref="pageRoot"
        class="min-h-screen bg-[#FAFBF9] text-slate-950 dark:bg-[#060B10] dark:text-white"
    >
        <!-- Sticky Navigation -->
        <header
            class="fixed top-0 z-50 w-full border-b border-slate-200/80 bg-[#FAFBF9]/85 backdrop-blur-md dark:border-slate-800/80 dark:bg-[#060B10]/85"
        >
            <div
                class="mx-auto flex h-16 max-w-7xl items-center justify-between gap-2 px-4 sm:px-6 lg:px-8"
            >
                <div class="flex min-w-0 items-center gap-6">
                    <Link
                        href="/"
                        class="flex shrink-0 items-center gap-2 sm:gap-2.5"
                    >
                        <div
                            class="flex size-8 items-center justify-center rounded-xl bg-emerald-700 text-white shadow-sm shadow-emerald-900/15 sm:size-9 dark:bg-emerald-500 dark:text-emerald-950"
                        >
                            <AppLogoIcon class-name="size-4 sm:size-5" />
                        </div>
                        <span
                            class="text-base font-bold tracking-tight text-slate-950 sm:text-lg dark:text-white"
                            >FamilyFund</span
                        >
                    </Link>

                    <div class="hidden items-center gap-1 md:flex">
                        <a
                            href="#section-trust"
                            class="rounded-md px-3 py-1.5 text-sm font-medium text-slate-600 transition-colors hover:text-slate-950 dark:text-slate-300 dark:hover:text-white"
                        >
                            How it works
                        </a>
                        <a
                            href="#section-pricing"
                            class="rounded-md px-3 py-1.5 text-sm font-medium text-slate-600 transition-colors hover:text-slate-950 dark:text-slate-300 dark:hover:text-white"
                        >
                            Plans
                        </a>
                        <a
                            href="#section-faq"
                            class="rounded-md px-3 py-1.5 text-sm font-medium text-slate-600 transition-colors hover:text-slate-950 dark:text-slate-300 dark:hover:text-white"
                        >
                            FAQ
                        </a>
                    </div>
                </div>

                <nav class="flex shrink-0 items-center gap-1 sm:gap-3">
                    <Link
                        :href="pricing()"
                        class="hidden rounded-md px-2 py-1.5 text-xs font-medium text-slate-600 transition-colors hover:text-slate-950 sm:inline-flex sm:px-3 sm:py-2 sm:text-sm dark:text-slate-300 dark:hover:text-white"
                    >
                        Pricing
                    </Link>
                    <ThemeToggle />
                    <Button
                        v-if="$page.props.auth.user"
                        as-child
                        variant="default"
                        size="sm"
                    >
                        <Link :href="dashboard()"> Dashboard </Link>
                    </Button>
                    <template v-else>
                        <Button
                            as-child
                            variant="ghost"
                            size="sm"
                            class="px-2 text-xs sm:px-3 sm:text-sm"
                        >
                            <Link :href="login()"> Log in </Link>
                        </Button>
                        <Button
                            v-if="props.canRegister"
                            as-child
                            size="sm"
                            class="bg-emerald-700 px-2.5 text-xs text-white hover:bg-emerald-800 sm:px-3 sm:text-sm dark:bg-emerald-500 dark:text-emerald-950 dark:hover:bg-emerald-400"
                        >
                            <Link :href="register()"> Get started </Link>
                        </Button>
                    </template>
                </nav>
            </div>
        </header>

        <!-- Hero Section -->
        <section
            class="relative overflow-hidden border-b border-slate-200/80 pt-20 pb-12 sm:pt-24 sm:pb-16 dark:border-slate-800/80"
        >
            <!-- Atmospheric backdrop -->
            <div
                class="pointer-events-none absolute inset-0 overflow-hidden"
                aria-hidden="true"
            >
                <div
                    class="absolute -top-24 right-0 h-[420px] w-[520px] rounded-full bg-emerald-400/12 blur-3xl dark:bg-emerald-500/10"
                />
                <div
                    class="absolute bottom-0 -left-24 h-[340px] w-[420px] rounded-full bg-teal-300/10 blur-3xl dark:bg-teal-600/8"
                />
            </div>

            <div class="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div
                    class="grid items-start gap-6 lg:grid-cols-[0.86fr_1.14fr] lg:items-center lg:gap-x-12 lg:gap-y-8"
                >
                    <div
                        class="max-w-xl lg:col-start-1 lg:row-start-1 lg:self-end"
                    >
                        <div
                            class="inline-flex items-center gap-2 rounded-full border border-emerald-200/90 bg-emerald-50/90 px-3 py-1 text-xs font-medium text-emerald-900 sm:px-3.5 sm:py-1.5 sm:text-sm dark:border-emerald-800/70 dark:bg-emerald-950/60 dark:text-emerald-200"
                        >
                            <Sparkles
                                class="size-3.5 shrink-0 text-emerald-700 dark:text-emerald-400"
                            />
                            6 months free on Family plan · all features included
                        </div>

                        <h1
                            class="mt-4 text-3xl leading-[1.1] font-bold tracking-tight text-balance text-slate-950 sm:mt-6 sm:text-5xl lg:text-6xl dark:text-white"
                        >
                            See who paid and who still owes.
                        </h1>

                        <p
                            class="mt-3 max-w-lg text-sm leading-6 text-pretty text-slate-600 sm:mt-5 sm:text-lg sm:leading-8 dark:text-slate-300"
                        >
                            FamilyFund gives families and contribution groups a
                            shared monthly record: expected amounts, received
                            payments, remaining balances, and reports everyone
                            can trust.
                        </p>

                        <div
                            class="mt-5 flex flex-wrap items-center gap-2.5 sm:mt-8 sm:gap-3"
                        >
                            <Link
                                v-if="
                                    !$page.props.auth.user && props.canRegister
                                "
                                :href="register()"
                            >
                                <Button
                                    size="lg"
                                    class="bg-emerald-700 text-white shadow-sm shadow-emerald-950/15 hover:bg-emerald-800 dark:bg-emerald-500 dark:text-emerald-950 dark:hover:bg-emerald-400"
                                >
                                    Start 6-month free trial
                                    <ArrowRight class="size-4" />
                                </Button>
                            </Link>
                            <Link
                                v-else-if="$page.props.auth.user"
                                :href="dashboard()"
                            >
                                <Button
                                    size="lg"
                                    class="bg-emerald-700 text-white shadow-sm shadow-emerald-950/15 hover:bg-emerald-800 dark:bg-emerald-500 dark:text-emerald-950 dark:hover:bg-emerald-400"
                                >
                                    Go to Dashboard
                                    <ArrowRight class="size-4" />
                                </Button>
                            </Link>
                            <Link
                                v-if="!$page.props.auth.user"
                                :href="pricing()"
                            >
                                <Button
                                    variant="outline"
                                    size="lg"
                                    class="border-slate-300 bg-white dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800"
                                >
                                    Explore plans
                                </Button>
                            </Link>
                        </div>
                    </div>

                    <div
                        class="mx-auto w-full max-w-2xl lg:col-start-2 lg:row-span-2 lg:row-start-1 lg:mx-0 lg:max-w-none"
                    >
                        <HeroGsapAnimation
                            label="Interactive FamilyFund monthly contribution illustration showing paid, partial, and due member flows"
                            variant="home"
                        />
                    </div>

                    <div
                        class="max-w-xl divide-y divide-slate-200/80 border-y border-slate-200/80 lg:col-start-1 lg:row-start-2 lg:self-start dark:divide-slate-800/80 dark:border-slate-800/80"
                    >
                        <div
                            v-for="proof in heroProofs"
                            :key="proof.title"
                            class="flex items-start gap-3.5 py-3.5"
                        >
                            <span
                                :class="proof.dotClass"
                                class="mt-2 size-2 shrink-0 rounded-full"
                            />
                            <div>
                                <p
                                    class="text-sm font-semibold text-slate-950 dark:text-white"
                                >
                                    {{ proof.title }}
                                </p>
                                <p
                                    class="mt-0.5 text-sm leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    {{ proof.description }}
                                </p>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </section>

        <!-- Trust Architecture Section -->
        <section id="section-trust" data-gsap-section class="py-16 sm:py-24">
            <div
                class="mx-auto grid max-w-7xl items-start gap-12 px-4 sm:px-6 lg:grid-cols-[0.9fr_1.1fr] lg:px-8"
            >
                <div data-gsap-reveal>
                    <p
                        class="text-sm font-semibold text-emerald-700 dark:text-emerald-400"
                    >
                        Trust before reminders
                    </p>
                    <h2
                        class="mt-3 max-w-xl text-3xl leading-tight font-bold tracking-tight text-balance text-slate-950 sm:text-4xl dark:text-white"
                    >
                        The record should settle the question before the group
                        chat starts.
                    </h2>
                    <p
                        class="mt-4 max-w-xl text-base leading-7 text-pretty text-slate-600 dark:text-slate-400"
                    >
                        FamilyFund keeps contribution status, payment history,
                        and reports tied to one source of truth so
                        accountability feels practical instead of personal.
                    </p>

                    <HomeFlowIllustration />
                </div>

                <div class="grid gap-4 sm:grid-cols-2">
                    <div
                        v-for="proof in trustProofs"
                        :key="proof.title"
                        class="rounded-xl border border-slate-200/90 bg-white p-5 shadow-xs transition-colors dark:border-slate-800/90 dark:bg-slate-900/55"
                        data-gsap-card
                        data-gsap-hover
                    >
                        <div
                            class="mb-4 flex size-10 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300"
                        >
                            <component :is="proof.icon" class="size-5" />
                        </div>
                        <h3
                            class="text-base font-semibold text-slate-950 dark:text-white"
                        >
                            {{ proof.title }}
                        </h3>
                        <p
                            class="mt-2 text-sm leading-6 text-slate-600 dark:text-slate-400"
                        >
                            {{ proof.description }}
                        </p>
                    </div>
                </div>
            </div>
        </section>

        <!-- Pricing Preview Section -->
        <section
            v-if="props.pricingPreviewPlans.length"
            id="section-pricing"
            data-gsap-section
            data-testid="home-pricing-preview-animation"
            class="border-y border-slate-200/80 bg-slate-100/70 py-16 sm:py-22 dark:border-slate-800/80 dark:bg-slate-900/35"
        >
            <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div
                    class="flex flex-col justify-between gap-6 md:flex-row md:items-end"
                    data-gsap-reveal
                >
                    <div class="max-w-2xl">
                        <p
                            class="text-sm font-semibold text-emerald-700 dark:text-emerald-400"
                        >
                            All features included on every paid tier
                        </p>
                        <h2
                            class="mt-2 text-3xl font-bold tracking-tight text-slate-950 sm:text-4xl dark:text-white"
                        >
                            Pick the member capacity your group needs.
                        </h2>
                        <p
                            class="mt-3 max-w-xl text-base leading-7 text-slate-600 dark:text-slate-400"
                        >
                            Every new family starts with 6 months free on the
                            Family plan. Paid tiers differ only by member count
                            and monthly AI and WhatsApp limits.
                        </p>
                    </div>
                    <Link :href="pricing()">
                        <Button
                            variant="outline"
                            class="w-full border-slate-300 bg-white sm:w-auto dark:border-slate-700 dark:bg-slate-950"
                        >
                            Compare all plans
                            <ArrowRight class="size-4" />
                        </Button>
                    </Link>
                </div>

                <div class="mt-10 grid gap-4 md:grid-cols-2 xl:grid-cols-4">
                    <div
                        v-for="plan in props.pricingPreviewPlans"
                        :key="plan.id"
                        data-gsap-card
                        data-gsap-hover
                        :data-gsap-highlight="
                            plan.is_recommended ? 'true' : undefined
                        "
                        :class="[
                            'flex min-h-72 flex-col rounded-xl border p-5 transition-colors',
                            plan.is_recommended
                                ? 'border-emerald-500 bg-white shadow-sm shadow-emerald-950/10 dark:bg-slate-950'
                                : 'border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-950',
                        ]"
                    >
                        <div class="flex items-start justify-between gap-3">
                            <div>
                                <h3
                                    class="text-lg font-semibold text-slate-950 dark:text-white"
                                >
                                    {{ plan.name }}
                                </h3>
                                <p
                                    class="mt-1 text-sm text-slate-600 dark:text-slate-400"
                                >
                                    {{ memberLimitLabel(plan) }}
                                </p>
                            </div>
                            <span
                                v-if="plan.slug === 'family'"
                                class="rounded-full bg-emerald-700 px-2.5 py-1 text-xs font-medium text-white dark:bg-emerald-500 dark:text-emerald-950"
                            >
                                6 mo free
                            </span>
                            <span
                                v-else-if="plan.is_recommended"
                                class="rounded-full bg-emerald-700 px-2.5 py-1 text-xs font-medium text-white dark:bg-emerald-500 dark:text-emerald-950"
                            >
                                Popular
                            </span>
                        </div>

                        <div class="mt-5">
                            <span
                                class="text-2xl font-bold text-slate-950 tabular-nums dark:text-white"
                            >
                                {{ plan.formatted_price }}
                            </span>
                            <span
                                v-if="plan.price > 0"
                                class="text-sm text-slate-500 dark:text-slate-400"
                            >
                                /month
                            </span>
                        </div>

                        <p
                            v-if="quotaSummaryLabel(plan)"
                            class="mt-2 text-xs font-medium text-emerald-700 dark:text-emerald-400"
                        >
                            {{ quotaSummaryLabel(plan) }}
                        </p>

                        <p
                            class="mt-3 flex-1 text-sm leading-6 text-slate-600 dark:text-slate-400"
                        >
                            {{ plan.summary }}
                        </p>

                        <ul
                            class="mt-5 space-y-2 border-t border-slate-100 pt-4 dark:border-slate-800/80"
                        >
                            <li
                                v-for="feature in plan.features.slice(0, 3)"
                                :key="feature"
                                class="flex items-center gap-2 text-sm text-slate-700 dark:text-slate-300"
                            >
                                <CheckCircle2
                                    class="size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
                                />
                                {{ featureLabel(feature) }}
                            </li>
                        </ul>
                    </div>
                </div>
            </div>
        </section>

        <!-- Workflow Sequence Section -->
        <section id="section-workflow" data-gsap-section class="py-16 sm:py-24">
            <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div class="max-w-2xl" data-gsap-reveal>
                    <p
                        class="text-sm font-semibold text-emerald-700 dark:text-emerald-400"
                    >
                        Three steps every month
                    </p>
                    <h2
                        class="mt-2 text-3xl font-bold tracking-tight text-slate-950 sm:text-4xl dark:text-white"
                    >
                        A monthly review without the spreadsheet arguments.
                    </h2>
                    <p
                        class="mt-4 text-base leading-7 text-slate-600 dark:text-slate-400"
                    >
                        Built to answer one question quickly: who is settled,
                        who is partly paid, and who needs a gentle follow-up?
                    </p>
                </div>

                <div class="mt-10 grid gap-5 md:grid-cols-3">
                    <div
                        v-for="detail in workflowDetails"
                        :key="detail.title"
                        class="flex flex-col justify-between rounded-xl border border-slate-200/90 bg-white p-6 dark:border-slate-800/90 dark:bg-slate-900/55"
                        data-gsap-step
                        data-gsap-hover
                    >
                        <div>
                            <div class="mb-6 flex items-center justify-between">
                                <div
                                    class="flex size-10 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300"
                                >
                                    <component
                                        :is="detail.icon"
                                        class="size-5"
                                    />
                                </div>
                                <span
                                    class="text-xs font-semibold text-slate-400 tabular-nums dark:text-slate-500"
                                >
                                    {{ detail.step }}
                                </span>
                            </div>
                            <h3
                                class="text-lg font-semibold text-slate-950 dark:text-white"
                            >
                                {{ detail.title }}
                            </h3>
                            <p
                                class="mt-2.5 text-sm leading-6 text-slate-600 dark:text-slate-400"
                            >
                                {{ detail.description }}
                            </p>
                        </div>
                    </div>
                </div>
            </div>
        </section>

        <!-- FAQ Section -->
        <section
            id="section-faq"
            data-gsap-section
            data-testid="home-faq-animation"
            class="border-y border-slate-200/80 bg-slate-100/70 py-16 sm:py-24 dark:border-slate-800/80 dark:bg-slate-900/35"
        >
            <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div class="mx-auto max-w-2xl text-center" data-gsap-reveal>
                    <h2
                        class="text-3xl font-bold tracking-tight text-slate-950 sm:text-4xl dark:text-white"
                    >
                        Questions families ask before trusting the record.
                    </h2>
                    <p
                        class="mt-4 text-base leading-7 text-slate-600 dark:text-slate-400"
                    >
                        Clear enough for members, detailed enough for financial
                        secretaries.
                    </p>
                </div>

                <div
                    class="mx-auto mt-12 max-w-3xl divide-y divide-slate-200 border-y border-slate-200 dark:divide-slate-800 dark:border-slate-800"
                >
                    <div
                        v-for="(faq, index) in faqs"
                        :key="index"
                        class="py-5"
                        data-gsap-row
                    >
                        <button
                            type="button"
                            @click="toggleFaq(index)"
                            class="flex w-full items-center justify-between gap-4 text-left"
                            :aria-expanded="openFaqIndex === index"
                        >
                            <span
                                class="text-base font-semibold text-slate-950 dark:text-white"
                            >
                                {{ faq.question }}
                            </span>
                            <ChevronDown
                                class="size-5 shrink-0 text-slate-500 transition-transform duration-200"
                                :class="
                                    openFaqIndex === index ? 'rotate-180' : ''
                                "
                            />
                        </button>
                        <Transition
                            :css="false"
                            @enter="animateDisclosureEnter"
                            @leave="animateDisclosureLeave"
                        >
                            <div
                                v-if="openFaqIndex === index"
                                class="overflow-hidden"
                            >
                                <p
                                    class="mt-3 text-sm leading-6 text-slate-600 dark:text-slate-400"
                                >
                                    {{ faq.answer }}
                                </p>
                            </div>
                        </Transition>
                    </div>
                </div>
            </div>
        </section>

        <!-- Final CTA Section -->
        <section
            data-gsap-section
            data-testid="home-final-cta-animation"
            class="relative overflow-hidden bg-[#071D17] py-16 text-white sm:py-22"
        >
            <svg
                viewBox="0 0 600 320"
                class="pointer-events-none absolute right-0 bottom-0 h-full w-auto opacity-20 select-none"
                aria-hidden="true"
            >
                <circle
                    cx="460"
                    cy="160"
                    r="110"
                    fill="none"
                    stroke="#34d399"
                    stroke-width="1"
                    stroke-dasharray="4 6"
                />
                <circle
                    cx="460"
                    cy="160"
                    r="165"
                    fill="none"
                    stroke="#34d399"
                    stroke-width="1"
                />
                <circle
                    cx="460"
                    cy="160"
                    r="220"
                    fill="none"
                    stroke="#10b981"
                    stroke-opacity="0.5"
                    stroke-width="1"
                />
            </svg>

            <div class="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div
                    class="grid items-center gap-8 md:grid-cols-[1fr_auto]"
                    data-gsap-reveal
                >
                    <div class="max-w-2xl">
                        <p class="text-sm font-semibold text-emerald-300">
                            Ready when the next contribution period opens
                        </p>
                        <h2
                            class="mt-3 text-3xl font-bold tracking-tight text-balance sm:text-4xl"
                        >
                            Replace the reconciliation spreadsheet with one
                            shared record.
                        </h2>
                        <p class="mt-4 text-base leading-7 text-emerald-100/80">
                            Start with 6 months free on the Family plan. Keep
                            proofs, permissions, and reports in the same place.
                        </p>
                    </div>
                    <div data-gsap-card data-gsap-hover>
                        <Link
                            v-if="!$page.props.auth.user && props.canRegister"
                            :href="register()"
                        >
                            <Button
                                size="lg"
                                class="w-full bg-emerald-400 text-emerald-950 hover:bg-emerald-300 sm:w-auto"
                            >
                                Create your account
                                <ArrowRight class="size-4" />
                            </Button>
                        </Link>
                        <Link
                            v-else-if="$page.props.auth.user"
                            :href="dashboard()"
                        >
                            <Button
                                size="lg"
                                class="w-full bg-emerald-400 text-emerald-950 hover:bg-emerald-300 sm:w-auto"
                            >
                                Go to Dashboard
                                <ArrowRight class="size-4" />
                            </Button>
                        </Link>
                        <Link v-else :href="login()">
                            <Button
                                size="lg"
                                class="w-full bg-emerald-400 text-emerald-950 hover:bg-emerald-300 sm:w-auto"
                            >
                                Sign in to continue
                                <ArrowRight class="size-4" />
                            </Button>
                        </Link>
                    </div>
                </div>
            </div>
        </section>

        <!-- Footer -->
        <footer
            class="border-t border-slate-200/80 bg-[#FAFBF9] py-10 dark:border-slate-800/80 dark:bg-[#060B10]"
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
