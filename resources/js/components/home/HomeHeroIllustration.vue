<script setup lang="ts">
import {
    CheckCircle2,
    ClipboardCheck,
    Pause,
    Play,
    ReceiptText,
    RotateCcw,
    ShieldCheck,
    Sparkles,
    Users,
} from '@lucide/vue';
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

interface Props {
    isReducedMotion: boolean;
}

const props = defineProps<Props>();

type ContributionStatus = 'Paid' | 'Partial' | 'Still owes';

interface LedgerRow {
    id: string;
    name: string;
    expected: string;
    paid: string;
    balance: string;
    status: ContributionStatus;
}

const stageRoot = ref<HTMLElement | null>(null);
const dotAmina = ref<SVGCircleElement | null>(null);
const dotFarouk = ref<SVGCircleElement | null>(null);
const pathAmina = ref<SVGPathElement | null>(null);
const pathFarouk = ref<SVGPathElement | null>(null);

const isMotionPaused = ref(false);
const demoPaid = ref(false);

type AnimationContext = {
    revert: () => void;
};

type GsapTimeline = ReturnType<(typeof import('gsap'))['gsap']['timeline']>;

let animationContext: AnimationContext | null = null;
let stageTimeline: GsapTimeline | null = null;

const vaultCircumference = 2 * Math.PI * 44;

const collectionPercentage = computed(() => (demoPaid.value ? 87 : 85));
const collectedAmount = computed(() => (demoPaid.value ? '₦416k' : '₦408k'));
const vaultDashOffset = computed(
    () => vaultCircumference * (1 - collectionPercentage.value / 100),
);

const contributionSummary = computed(() => [
    {
        label: 'Paid',
        value: demoPaid.value ? '18' : '17',
        tone: 'emerald',
    },
    {
        label: 'Partial',
        value: demoPaid.value ? '2' : '3',
        tone: 'amber',
    },
    {
        label: 'Still owes',
        value: '4',
        tone: 'rose',
    },
]);

const paymentRows = computed<LedgerRow[]>(() => [
    {
        id: 'amina',
        name: 'Amina H.',
        expected: '₦24,000',
        paid: '₦24,000',
        balance: '₦0',
        status: 'Paid',
    },
    {
        id: 'farouk',
        name: 'Farouk B.',
        expected: '₦18,000',
        paid: demoPaid.value ? '₦18,000' : '₦10,000',
        balance: demoPaid.value ? '₦0' : '₦8,000',
        status: demoPaid.value ? 'Paid' : 'Partial',
    },
    {
        id: 'maryam',
        name: 'Maryam S.',
        expected: '₦12,000',
        paid: '₦0',
        balance: '₦12,000',
        status: 'Still owes',
    },
]);

function cleanupAnimations(): void {
    animationContext?.revert();
    animationContext = null;
    stageTimeline = null;
}

function moveDotAlongPath(
    dot: SVGCircleElement | null,
    path: SVGPathElement | null,
    progress: number,
): void {
    if (!dot || !path || typeof path.getTotalLength !== 'function') {
        return;
    }

    const totalLength = path.getTotalLength();

    if (totalLength <= 0) {
        return;
    }

    const point = path.getPointAtLength(progress * totalLength);
    dot.setAttribute('cx', point.x.toFixed(1));
    dot.setAttribute('cy', point.y.toFixed(1));
}

async function setupStageAnimations(): Promise<void> {
    if (!stageRoot.value || props.isReducedMotion) {
        cleanupAnimations();

        return;
    }

    cleanupAnimations();

    const { gsap } = await import('gsap');

    if (!stageRoot.value || props.isReducedMotion) {
        return;
    }

    const container = stageRoot.value;

    animationContext = gsap.context(() => {
        const revealTargets = gsap.utils.toArray('[data-gsap-reveal]');
        const popTargets = gsap.utils.toArray('[data-gsap-pop]');

        if (revealTargets.length) {
            gsap.set(revealTargets, { y: 14 });
        }

        if (popTargets.length) {
            gsap.set(popTargets, { scale: 0.97 });
        }

        const tl = gsap.timeline({
            defaults: { ease: 'power3.out' },
            paused: isMotionPaused.value,
        });
        stageTimeline = tl;

        if (revealTargets.length) {
            tl.to(revealTargets, {
                y: 0,
                duration: 0.65,
                stagger: 0.08,
            });
        }

        if (popTargets.length) {
            tl.to(
                popTargets,
                {
                    scale: 1,
                    duration: 0.45,
                    stagger: 0.06,
                },
                '-=0.35',
            );
        }

        const aminaProxy = { progress: 0 };
        tl.to(
            aminaProxy,
            {
                progress: 1,
                duration: 2.6,
                ease: 'power1.inOut',
                repeat: -1,
                repeatDelay: 0.4,
                onUpdate: () => {
                    moveDotAlongPath(
                        dotAmina.value,
                        pathAmina.value,
                        aminaProxy.progress,
                    );
                },
            },
            0.2,
        );

        const faroukProxy = { progress: 0.15 };
        tl.to(
            faroukProxy,
            {
                progress: 1,
                duration: 3.1,
                ease: 'power1.inOut',
                repeat: -1,
                repeatDelay: 0.5,
                onUpdate: () => {
                    moveDotAlongPath(
                        dotFarouk.value,
                        pathFarouk.value,
                        faroukProxy.progress,
                    );
                },
            },
            0.7,
        );
    }, container);
}

async function triggerDemoPayment(): Promise<void> {
    if (demoPaid.value) {
        demoPaid.value = false;

        return;
    }

    demoPaid.value = true;

    if (props.isReducedMotion || isMotionPaused.value || !stageRoot.value) {
        return;
    }

    const { gsap } = await import('gsap');

    if (dotFarouk.value && pathFarouk.value) {
        const surgeProxy = { progress: 0 };
        gsap.to(surgeProxy, {
            progress: 1,
            duration: 0.85,
            ease: 'power2.out',
            onUpdate: () => {
                moveDotAlongPath(
                    dotFarouk.value,
                    pathFarouk.value,
                    surgeProxy.progress,
                );
            },
        });
    }

    const vaultPulse = stageRoot.value.querySelector('[data-vault-badge]');
    if (vaultPulse) {
        gsap.fromTo(
            vaultPulse,
            { scale: 1 },
            {
                scale: 1.08,
                duration: 0.25,
                yoyo: true,
                repeat: 1,
                ease: 'sine.inOut',
            },
        );
    }
}

function togglePauseMotion(): void {
    isMotionPaused.value = !isMotionPaused.value;
    stageTimeline?.paused(isMotionPaused.value);
}

watch(
    () => props.isReducedMotion,
    (reduced) => {
        if (reduced) {
            cleanupAnimations();

            return;
        }

        void setupStageAnimations();
    },
);

onMounted(() => {
    moveDotAlongPath(dotAmina.value, pathAmina.value, 0.72);
    moveDotAlongPath(dotFarouk.value, pathFarouk.value, 0.48);

    if (!props.isReducedMotion) {
        void setupStageAnimations();
    }
});

onBeforeUnmount(() => {
    cleanupAnimations();
});
</script>

<template>
    <div
        ref="stageRoot"
        class="relative flex flex-col gap-3 p-3.5 sm:p-5"
        :class="{ 'ff-motion-paused': isMotionPaused }"
    >
        <!-- Top control & period bar -->
        <div
            class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200/80 pb-3.5 dark:border-slate-800/80"
            data-gsap-reveal
        >
            <div class="flex items-center gap-3">
                <div
                    class="flex size-10 items-center justify-center rounded-xl bg-emerald-700 text-white shadow-sm shadow-emerald-900/15 dark:bg-emerald-500 dark:text-emerald-950"
                >
                    <ClipboardCheck class="size-5" />
                </div>
                <div>
                    <p
                        class="text-xs font-semibold text-emerald-700 dark:text-emerald-400"
                    >
                        July contribution review
                    </p>
                    <h3
                        class="text-lg font-bold tracking-tight text-slate-950 sm:text-xl dark:text-white"
                    >
                        Live family treasury flow
                    </h3>
                </div>
            </div>

            <button
                type="button"
                @click="togglePauseMotion"
                data-testid="hero-motion-toggle"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 transition-colors hover:border-slate-300 hover:bg-slate-50 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200 dark:hover:border-slate-700 dark:hover:bg-slate-800"
            >
                <Play v-if="isMotionPaused" class="size-3.5 text-emerald-600" />
                <Pause v-else class="size-3.5 text-emerald-600" />
                <span>{{
                    isMotionPaused ? 'Play motion' : 'Pause motion'
                }}</span>
            </button>
        </div>

        <!-- Custom Animated SVG Contribution Network Stage -->
        <div
            class="relative overflow-hidden rounded-xl border border-slate-200/90 bg-slate-50/85 p-3 sm:p-4 dark:border-slate-800 dark:bg-[#091118]"
            data-gsap-reveal
        >
            <!-- Ambient subtle emerald radial highlight behind vault -->
            <div
                class="pointer-events-none absolute -top-10 -right-10 size-52 rounded-full bg-emerald-500/10 blur-2xl dark:bg-emerald-400/12"
            />

            <svg
                viewBox="0 0 560 222"
                class="relative z-10 block h-auto w-full select-none"
                aria-hidden="true"
            >
                <defs>
                    <linearGradient
                        id="ffPaidStream"
                        x1="0%"
                        y1="0%"
                        x2="100%"
                        y2="0%"
                    >
                        <stop
                            offset="0%"
                            stop-color="#10b981"
                            stop-opacity="0.35"
                        />
                        <stop
                            offset="60%"
                            stop-color="#10b981"
                            stop-opacity="0.95"
                        />
                        <stop
                            offset="100%"
                            stop-color="#14b8a6"
                            stop-opacity="0.95"
                        />
                    </linearGradient>
                    <linearGradient
                        id="ffAmberStream"
                        x1="0%"
                        y1="0%"
                        x2="100%"
                        y2="0%"
                    >
                        <stop
                            offset="0%"
                            stop-color="#f59e0b"
                            stop-opacity="0.4"
                        />
                        <stop
                            offset="100%"
                            stop-color="#10b981"
                            stop-opacity="0.85"
                        />
                    </linearGradient>
                    <filter
                        id="ffCoinGlow"
                        x="-60%"
                        y="-60%"
                        width="220%"
                        height="220%"
                    >
                        <feGaussianBlur stdDeviation="2.5" result="blur" />
                        <feMerge>
                            <feMergeNode in="blur" />
                            <feMergeNode in="SourceGraphic" />
                        </feMerge>
                    </filter>
                </defs>

                <!-- Faint blueprint horizontal guides -->
                <g
                    class="stroke-slate-200/60 dark:stroke-slate-800/70"
                    stroke-width="1"
                >
                    <line
                        x1="16"
                        y1="39"
                        x2="544"
                        y2="39"
                        stroke-dasharray="2 6"
                    />
                    <line
                        x1="16"
                        y1="111"
                        x2="544"
                        y2="111"
                        stroke-dasharray="2 6"
                    />
                    <line
                        x1="16"
                        y1="183"
                        x2="544"
                        y2="183"
                        stroke-dasharray="2 6"
                    />
                </g>

                <!-- Base curve rails -->
                <path
                    ref="pathAmina"
                    d="M 186 39 C 254 39, 290 111, 372 111"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    class="text-emerald-500/20 dark:text-emerald-400/20"
                />
                <path
                    d="M 186 39 C 254 39, 290 111, 372 111"
                    fill="none"
                    stroke="url(#ffPaidStream)"
                    stroke-width="2"
                    stroke-dasharray="6 8"
                    stroke-linecap="round"
                    class="ff-dash-flow"
                />

                <path
                    ref="pathFarouk"
                    d="M 186 111 C 252 111, 300 111, 372 111"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    :class="
                        demoPaid
                            ? 'text-emerald-500/25 dark:text-emerald-400/25'
                            : 'text-amber-500/25 dark:text-amber-400/25'
                    "
                />
                <path
                    d="M 186 111 C 252 111, 300 111, 372 111"
                    fill="none"
                    :stroke="
                        demoPaid ? 'url(#ffPaidStream)' : 'url(#ffAmberStream)'
                    "
                    stroke-width="2"
                    stroke-dasharray="5 9"
                    stroke-linecap="round"
                    class="ff-dash-flow"
                />

                <path
                    d="M 186 183 C 254 183, 290 111, 372 111"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.75"
                    stroke-dasharray="4 6"
                    class="text-rose-400/50 dark:text-rose-400/40"
                />

                <!-- Member 1: Amina H. (Paid) -->
                <g>
                    <rect
                        x="14"
                        y="16"
                        width="172"
                        height="46"
                        rx="12"
                        class="fill-white stroke-emerald-500/45 dark:fill-slate-900 dark:stroke-emerald-500/35"
                        stroke-width="1.25"
                    />
                    <circle
                        cx="39"
                        cy="39"
                        r="14"
                        class="fill-emerald-100 stroke-emerald-500 dark:fill-emerald-950 dark:stroke-emerald-400"
                        stroke-width="1.5"
                    />
                    <circle
                        cx="39"
                        cy="35"
                        r="4.2"
                        class="fill-emerald-700 dark:fill-emerald-300"
                    />
                    <path
                        d="M 30.5 47 C 32.5 42.5, 45.5 42.5, 47.5 47"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        stroke-linecap="round"
                        class="text-emerald-700 dark:text-emerald-300"
                    />
                    <text
                        x="62"
                        y="35"
                        class="fill-slate-950 text-[12px] font-semibold dark:fill-white"
                    >
                        Amina H.
                    </text>
                    <text
                        x="62"
                        y="51"
                        class="fill-emerald-700 text-[10.5px] font-medium dark:fill-emerald-400"
                    >
                        ₦24,000 settled
                    </text>
                </g>

                <!-- Member 2: Farouk B. (Partial -> Paid when simulated) -->
                <g>
                    <rect
                        x="14"
                        y="88"
                        width="172"
                        height="46"
                        rx="12"
                        class="fill-white transition-colors duration-300 dark:fill-slate-900"
                        :class="
                            demoPaid
                                ? 'stroke-emerald-500/50 dark:stroke-emerald-400/45'
                                : 'stroke-amber-400/60 dark:stroke-amber-400/40'
                        "
                        stroke-width="1.25"
                    />
                    <circle
                        cx="39"
                        cy="111"
                        r="14"
                        class="transition-colors duration-300"
                        :class="
                            demoPaid
                                ? 'fill-emerald-100 stroke-emerald-500 dark:fill-emerald-950 dark:stroke-emerald-400'
                                : 'fill-amber-100 stroke-amber-500 dark:fill-amber-950 dark:stroke-amber-400'
                        "
                        stroke-width="1.5"
                    />
                    <circle
                        cx="39"
                        cy="107"
                        r="4.2"
                        :class="
                            demoPaid
                                ? 'fill-emerald-700 dark:fill-emerald-300'
                                : 'fill-amber-700 dark:fill-amber-300'
                        "
                    />
                    <path
                        d="M 30.5 119 C 32.5 114.5, 45.5 114.5, 47.5 119"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        stroke-linecap="round"
                        :class="
                            demoPaid
                                ? 'text-emerald-700 dark:text-emerald-300'
                                : 'text-amber-700 dark:text-amber-300'
                        "
                    />
                    <text
                        x="62"
                        y="107"
                        class="fill-slate-950 text-[12px] font-semibold dark:fill-white"
                    >
                        Farouk B.
                    </text>
                    <text
                        x="62"
                        y="123"
                        class="text-[10.5px] font-medium"
                        :class="
                            demoPaid
                                ? 'fill-emerald-700 dark:fill-emerald-400'
                                : 'fill-amber-700 dark:fill-amber-300'
                        "
                    >
                        {{ demoPaid ? '₦18,000 settled' : '₦8,000 left' }}
                    </text>
                </g>

                <!-- Member 3: Maryam S. (Still owes) -->
                <g>
                    <rect
                        x="14"
                        y="160"
                        width="172"
                        height="46"
                        rx="12"
                        class="fill-white stroke-rose-400/50 dark:fill-slate-900 dark:stroke-rose-500/40"
                        stroke-width="1.25"
                    />
                    <circle
                        cx="39"
                        cy="183"
                        r="14"
                        class="fill-rose-100 stroke-rose-500 dark:fill-rose-950 dark:stroke-rose-400"
                        stroke-width="1.5"
                    />
                    <circle
                        cx="39"
                        cy="179"
                        r="4.2"
                        class="fill-rose-700 dark:fill-rose-300"
                    />
                    <path
                        d="M 30.5 191 C 32.5 186.5, 45.5 186.5, 47.5 191"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        stroke-linecap="round"
                        class="text-rose-700 dark:text-rose-300"
                    />
                    <text
                        x="62"
                        y="179"
                        class="fill-slate-950 text-[12px] font-semibold dark:fill-white"
                    >
                        Maryam S.
                    </text>
                    <text
                        x="62"
                        y="195"
                        class="fill-rose-700 text-[10.5px] font-medium dark:fill-rose-300"
                    >
                        ₦12,000 due
                    </text>
                </g>

                <!-- Traveling GSAP coins along curves -->
                <circle
                    ref="dotAmina"
                    cx="260"
                    cy="62"
                    r="4.5"
                    fill="#10b981"
                    filter="url(#ffCoinGlow)"
                />
                <circle
                    ref="dotFarouk"
                    cx="260"
                    cy="111"
                    r="4.5"
                    :fill="demoPaid ? '#10b981' : '#f59e0b'"
                    filter="url(#ffCoinGlow)"
                />

                <!-- Central Family Treasury Vault Gauge -->
                <g data-vault-badge>
                    <circle
                        cx="452"
                        cy="111"
                        r="62"
                        fill="none"
                        stroke="#10b981"
                        stroke-opacity="0.28"
                        stroke-width="1.25"
                        class="ff-pulse-ring"
                    />
                    <circle
                        cx="452"
                        cy="111"
                        r="55"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.25"
                        stroke-dasharray="4 6"
                        class="ff-orbit-slow text-emerald-500/40 dark:text-emerald-400/35"
                    />
                    <circle
                        cx="452"
                        cy="111"
                        r="44"
                        class="fill-white stroke-slate-200 dark:fill-slate-950 dark:stroke-slate-800"
                        stroke-width="6"
                    />
                    <circle
                        cx="452"
                        cy="111"
                        r="44"
                        fill="none"
                        stroke="#10b981"
                        stroke-width="6"
                        stroke-linecap="round"
                        :stroke-dasharray="vaultCircumference"
                        :stroke-dashoffset="vaultDashOffset"
                        transform="rotate(-90 452 111)"
                        style="
                            transition: stroke-dashoffset 600ms
                                cubic-bezier(0.22, 1, 0.36, 1);
                        "
                    />
                    <text
                        x="452"
                        y="108"
                        text-anchor="middle"
                        class="fill-slate-950 text-[20px] font-bold dark:fill-white"
                        style="font-variant-numeric: tabular-nums"
                    >
                        {{ collectionPercentage }}%
                    </text>
                    <text
                        x="452"
                        y="126"
                        text-anchor="middle"
                        class="fill-slate-500 text-[10px] font-medium dark:fill-slate-400"
                    >
                        Collected
                    </text>
                    <text
                        x="452"
                        y="194"
                        text-anchor="middle"
                        class="fill-slate-700 text-[11px] font-semibold dark:fill-slate-300"
                        style="font-variant-numeric: tabular-nums"
                    >
                        {{ collectedAmount }} / ₦480k
                    </text>
                </g>

                <!-- Clean floating verification pill in top-right corner -->
                <g class="ff-gentle-float">
                    <rect
                        x="386"
                        y="12"
                        width="148"
                        height="26"
                        rx="13"
                        class="fill-white stroke-slate-200 dark:fill-slate-900 dark:stroke-slate-700"
                        stroke-width="1"
                    />
                    <circle cx="401" cy="25" r="3.5" fill="#10b981" />
                    <text
                        x="411"
                        y="29"
                        class="fill-slate-700 text-[10px] font-medium dark:fill-slate-200"
                    >
                        {{
                            demoPaid
                                ? 'Receipt synced · Now'
                                : 'Audit trail · Active'
                        }}
                    </text>
                </g>
            </svg>
        </div>

        <!-- Synchronized Live Stats -->
        <div
            class="grid grid-cols-3 divide-x divide-slate-200 rounded-xl border border-slate-200 bg-white text-center dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-950"
            data-gsap-reveal
        >
            <div
                v-for="summary in contributionSummary"
                :key="summary.label"
                class="p-2.5 sm:p-3"
                data-gsap-pop
            >
                <p
                    class="text-xl font-bold tabular-nums sm:text-2xl"
                    :class="{
                        'text-emerald-700 dark:text-emerald-300':
                            summary.tone === 'emerald',
                        'text-amber-700 dark:text-amber-300':
                            summary.tone === 'amber',
                        'text-rose-700 dark:text-rose-300':
                            summary.tone === 'rose',
                    }"
                >
                    {{ summary.value }}
                </p>
                <p
                    class="mt-0.5 text-xs font-medium text-slate-600 dark:text-slate-400"
                >
                    {{ summary.label }}
                </p>
            </div>
        </div>

        <!-- Synchronized Member Ledger -->
        <div
            class="overflow-hidden rounded-xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-950"
            data-gsap-reveal
        >
            <div
                class="grid grid-cols-[1.2fr_0.8fr_0.8fr_auto] gap-2 border-b border-slate-200 px-3 py-2 text-[11px] font-semibold text-slate-500 dark:border-slate-800 dark:text-slate-400"
            >
                <span>Member</span>
                <span>Paid</span>
                <span>Balance</span>
                <span>Status</span>
            </div>
            <div
                v-for="row in paymentRows"
                :key="row.id"
                class="grid grid-cols-[1.2fr_0.8fr_0.8fr_auto] items-center gap-2 border-b border-slate-100 px-3 py-2.5 text-xs last:border-b-0 dark:border-slate-900"
                data-gsap-pop
            >
                <div class="min-w-0">
                    <p
                        class="truncate font-semibold text-slate-950 dark:text-white"
                    >
                        {{ row.name }}
                    </p>
                    <p class="mt-0.5 text-slate-500 dark:text-slate-400">
                        Expected {{ row.expected }}
                    </p>
                </div>
                <span
                    class="font-medium text-slate-800 tabular-nums dark:text-slate-200"
                >
                    {{ row.paid }}
                </span>
                <span
                    class="font-medium text-slate-800 tabular-nums dark:text-slate-200"
                >
                    {{ row.balance }}
                </span>
                <span
                    class="rounded-full px-2 py-0.5 text-[11px] font-semibold transition-colors duration-300"
                    :class="{
                        'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200':
                            row.status === 'Paid',
                        'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200':
                            row.status === 'Partial',
                        'bg-rose-100 text-rose-800 dark:bg-rose-950 dark:text-rose-200':
                            row.status === 'Still owes',
                    }"
                >
                    {{ row.status }}
                </span>
            </div>
        </div>

        <!-- Interactive Simulation Action + Metadata Footer -->
        <div
            class="flex flex-col justify-between gap-3 rounded-xl border border-emerald-200/80 bg-emerald-50/70 px-3.5 py-2.5 sm:flex-row sm:items-center dark:border-emerald-900/60 dark:bg-emerald-950/35"
            data-gsap-reveal
        >
            <div
                class="flex items-center gap-2 text-xs text-slate-700 dark:text-slate-200"
            >
                <CheckCircle2
                    v-if="demoPaid"
                    class="size-4 shrink-0 text-emerald-700 dark:text-emerald-400"
                />
                <Sparkles
                    v-else
                    class="size-4 shrink-0 text-emerald-700 dark:text-emerald-400"
                />
                <span>
                    {{
                        demoPaid
                            ? "Farouk's balance cleared across the ledger and treasury gauge."
                            : 'Try live sync: clear a partial balance and watch the treasury update.'
                    }}
                </span>
            </div>
            <button
                type="button"
                @click="triggerDemoPayment"
                data-testid="hero-simulate-payment"
                class="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
                :class="
                    demoPaid
                        ? 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800'
                        : 'bg-emerald-700 text-white hover:bg-emerald-800 dark:bg-emerald-500 dark:text-emerald-950 dark:hover:bg-emerald-400'
                "
            >
                <RotateCcw v-if="demoPaid" class="size-3.5" />
                <span>
                    {{
                        demoPaid
                            ? 'Reset demo'
                            : "Record Farouk's ₦8,000 payment"
                    }}
                </span>
            </button>
        </div>

        <!-- Trust Metadata Footer -->
        <div class="grid gap-2.5 text-sm sm:grid-cols-3" data-gsap-reveal>
            <div
                class="rounded-lg border border-slate-200 bg-white px-3 py-2.5 dark:border-slate-800 dark:bg-slate-950"
                data-gsap-pop
            >
                <div class="flex items-center gap-2">
                    <Users
                        class="size-4 text-emerald-700 dark:text-emerald-400"
                    />
                    <span class="font-semibold text-slate-950 dark:text-white">
                        24 members
                    </span>
                </div>
                <p class="mt-0.5 text-xs text-slate-600 dark:text-slate-400">
                    4 contribution categories
                </p>
            </div>
            <div
                class="rounded-lg border border-slate-200 bg-white px-3 py-2.5 dark:border-slate-800 dark:bg-slate-950"
                data-gsap-pop
            >
                <div class="flex items-center gap-2">
                    <ReceiptText
                        class="size-4 text-emerald-700 dark:text-emerald-400"
                    />
                    <span class="font-semibold text-slate-950 dark:text-white">
                        Audit trail
                    </span>
                </div>
                <p class="mt-0.5 text-xs text-slate-600 dark:text-slate-400">
                    Recorded by and date retained
                </p>
            </div>
            <div
                class="rounded-lg border border-slate-200 bg-white px-3 py-2.5 dark:border-slate-800 dark:bg-slate-950"
                data-gsap-pop
            >
                <div class="flex items-center gap-2">
                    <ShieldCheck
                        class="size-4 text-emerald-700 dark:text-emerald-400"
                    />
                    <span class="font-semibold text-slate-950 dark:text-white">
                        Role access
                    </span>
                </div>
                <p class="mt-0.5 text-xs text-slate-600 dark:text-slate-400">
                    Full view for treasurers
                </p>
            </div>
        </div>
    </div>
</template>
