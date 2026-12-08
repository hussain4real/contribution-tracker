<script setup lang="ts">
interface Props {
    paused?: boolean;
}

withDefaults(defineProps<Props>(), {
    paused: false,
});
</script>

<template>
    <div
        class="mt-8 overflow-hidden rounded-xl border border-slate-200/90 bg-white/90 p-4 shadow-sm backdrop-blur-sm dark:border-slate-800/90 dark:bg-slate-900/65"
        :class="{ 'ff-motion-paused': paused }"
    >
        <div
            class="mb-3 flex items-center justify-between text-xs font-medium text-slate-500 dark:text-slate-400"
        >
            <span>How one source record stays in sync</span>
            <span class="text-emerald-700 dark:text-emerald-400">
                Pay · Verify · Share
            </span>
        </div>

        <svg
            viewBox="0 0 520 162"
            class="block h-auto w-full select-none"
            aria-hidden="true"
        >
            <defs>
                <linearGradient
                    id="ffFlowStroke"
                    x1="0%"
                    y1="0%"
                    x2="100%"
                    y2="0%"
                >
                    <stop
                        offset="0%"
                        stop-color="#059669"
                        stop-opacity="0.35"
                    />
                    <stop
                        offset="50%"
                        stop-color="#10b981"
                        stop-opacity="0.95"
                    />
                    <stop
                        offset="100%"
                        stop-color="#14b8a6"
                        stop-opacity="0.45"
                    />
                </linearGradient>
                <filter
                    id="ffNodeShadow"
                    x="-15%"
                    y="-15%"
                    width="130%"
                    height="140%"
                >
                    <feDropShadow
                        dx="0"
                        dy="4"
                        stdDeviation="6"
                        flood-color="#0f172a"
                        flood-opacity="0.08"
                    />
                </filter>
            </defs>

            <!-- Subtle drafting rails -->
            <path
                d="M 134 78 C 160 78, 174 78, 200 78"
                fill="none"
                stroke="currentColor"
                stroke-width="1.5"
                class="text-slate-200 dark:text-slate-800"
            />
            <path
                d="M 134 78 C 160 78, 174 78, 200 78"
                fill="none"
                stroke="url(#ffFlowStroke)"
                stroke-width="2"
                stroke-dasharray="5 9"
                stroke-linecap="round"
                class="ff-dash-flow"
            />

            <path
                d="M 320 78 C 346 78, 360 78, 386 78"
                fill="none"
                stroke="currentColor"
                stroke-width="1.5"
                class="text-slate-200 dark:text-slate-800"
            />
            <path
                d="M 320 78 C 346 78, 360 78, 386 78"
                fill="none"
                stroke="url(#ffFlowStroke)"
                stroke-width="2"
                stroke-dasharray="5 9"
                stroke-linecap="round"
                class="ff-dash-flow"
            />

            <!-- Step 1: Member payment -->
            <g filter="url(#ffNodeShadow)">
                <rect
                    x="14"
                    y="24"
                    width="120"
                    height="108"
                    rx="14"
                    class="fill-slate-50 stroke-slate-200 dark:fill-slate-950 dark:stroke-slate-800"
                    stroke-width="1.25"
                />
                <rect
                    x="26"
                    y="38"
                    width="42"
                    height="28"
                    rx="6"
                    class="fill-emerald-100 stroke-emerald-600/35 dark:fill-emerald-950/70 dark:stroke-emerald-500/40"
                    stroke-width="1"
                />
                <rect
                    x="33"
                    y="47"
                    width="12"
                    height="8"
                    rx="2"
                    class="fill-emerald-600 dark:fill-emerald-400"
                />
                <circle
                    cx="108"
                    cy="50"
                    r="11"
                    class="fill-emerald-500/15 dark:fill-emerald-400/15"
                />
                <path
                    d="M 103 50 L 106.5 53.5 L 113.5 46.5"
                    fill="none"
                    stroke="#10b981"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                />
                <text
                    x="26"
                    y="92"
                    class="fill-slate-900 text-[12px] font-semibold dark:fill-white"
                >
                    Payment
                </text>
                <text
                    x="26"
                    y="110"
                    class="fill-slate-500 text-[10px] dark:fill-slate-400"
                >
                    Online or manual
                </text>
            </g>

            <!-- Step 2: Shared Ledger Engine (with gentle orbiting precision halo) -->
            <g filter="url(#ffNodeShadow)">
                <rect
                    x="200"
                    y="18"
                    width="120"
                    height="120"
                    rx="16"
                    class="fill-white stroke-emerald-500/45 dark:fill-slate-950 dark:stroke-emerald-500/40"
                    stroke-width="1.5"
                />
                <circle
                    cx="260"
                    cy="58"
                    r="23"
                    fill="none"
                    stroke="#10b981"
                    stroke-opacity="0.3"
                    stroke-width="1.25"
                    stroke-dasharray="4 5"
                    class="ff-orbit-slow"
                />
                <circle
                    cx="260"
                    cy="58"
                    r="16"
                    class="fill-emerald-600/10 stroke-emerald-600 dark:fill-emerald-500/15 dark:stroke-emerald-400"
                    stroke-width="1.5"
                />
                <path
                    d="M 253 58 L 258 63 L 268 53"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2.2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    class="text-emerald-700 dark:text-emerald-300"
                />
                <text
                    x="260"
                    y="100"
                    text-anchor="middle"
                    class="fill-slate-900 text-[12px] font-semibold dark:fill-white"
                >
                    Shared ledger
                </text>
                <text
                    x="260"
                    y="117"
                    text-anchor="middle"
                    class="fill-emerald-700 text-[10px] font-medium dark:fill-emerald-400"
                >
                    Balance synced
                </text>
            </g>

            <!-- Step 3: Member Visibility & Report -->
            <g filter="url(#ffNodeShadow)">
                <rect
                    x="386"
                    y="24"
                    width="120"
                    height="108"
                    rx="14"
                    class="fill-slate-50 stroke-slate-200 dark:fill-slate-950 dark:stroke-slate-800"
                    stroke-width="1.25"
                />
                <rect
                    x="398"
                    y="38"
                    width="96"
                    height="8"
                    rx="4"
                    class="fill-slate-200 dark:fill-slate-800"
                />
                <rect
                    x="398"
                    y="38"
                    width="72"
                    height="8"
                    rx="4"
                    class="fill-emerald-600 dark:fill-emerald-400"
                />
                <rect
                    x="398"
                    y="54"
                    width="64"
                    height="7"
                    rx="3.5"
                    class="fill-slate-200 dark:fill-slate-800"
                />
                <rect
                    x="398"
                    y="54"
                    width="42"
                    height="7"
                    rx="3.5"
                    class="fill-teal-500/70"
                />
                <text
                    x="398"
                    y="92"
                    class="fill-slate-900 text-[12px] font-semibold dark:fill-white"
                >
                    Trusted report
                </text>
                <text
                    x="398"
                    y="110"
                    class="fill-slate-500 text-[10px] dark:fill-slate-400"
                >
                    Role-safe clarity
                </text>
            </g>
        </svg>
    </div>
</template>
