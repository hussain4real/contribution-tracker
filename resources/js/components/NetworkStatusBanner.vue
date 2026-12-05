<script setup lang="ts">
import { useNetworkStatus } from '@/composables/useNetworkStatus';
import { useOfflineQueue } from '@/composables/useOfflineQueue';
import { useCurrencyFormatter } from '@/lib/currency';
import { RefreshCw, Wifi, WifiOff } from '@lucide/vue';
import { computed, onMounted, onUnmounted, ref } from 'vue';

const { isOnline, cachedAt, justReconnected } = useNetworkStatus();
const { formatCurrency } = useCurrencyFormatter({
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
});
const {
    pendingCount,
    conflictCount,
    pendingTotals,
    isSyncing,
    drawerOpen,
    syncQueue,
} = useOfflineQueue();

// Reactive "now" so the relative timestamp updates as time passes.
const hasMounted = ref(false);
const now = ref(Date.now());
let ticker: ReturnType<typeof setInterval> | undefined;

onMounted(() => {
    hasMounted.value = true;
    ticker = setInterval(() => {
        now.value = Date.now();
    }, 30_000);
});

onUnmounted(() => {
    hasMounted.value = false;
    clearInterval(ticker);
});

const timeAgo = computed(() => {
    if (!cachedAt.value) return null;

    const seconds = Math.floor((now.value - cachedAt.value.getTime()) / 1000);

    if (seconds < 60) return 'just now';
    if (seconds < 3600) {
        const minutes = Math.floor(seconds / 60);
        return `${minutes} minute${minutes !== 1 ? 's' : ''} ago`;
    }
    if (seconds < 86400) {
        const hours = Math.floor(seconds / 3600);
        return `${hours} hour${hours !== 1 ? 's' : ''} ago`;
    }

    const days = Math.floor(seconds / 86400);
    return `${days} day${days !== 1 ? 's' : ''} ago`;
});

const hasQueueActivity = computed(
    () => pendingCount.value > 0 || conflictCount.value > 0,
);

const visible = computed(
    () =>
        hasMounted.value &&
        (!isOnline.value || justReconnected.value || hasQueueActivity.value),
);

const bannerClasses = computed(() => {
    if (conflictCount.value > 0 && isOnline.value) {
        return 'border-destructive/40 bg-destructive/10 text-destructive';
    }

    if (isOnline.value) {
        return 'border-emerald-800 bg-emerald-700 text-white dark:bg-emerald-800';
    }

    return 'border-amber-300 bg-amber-100 text-amber-950 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100';
});
</script>

<template>
    <Transition
        enter-active-class="transition duration-300 ease-out"
        enter-from-class="-translate-y-full opacity-0"
        enter-to-class="translate-y-0 opacity-100"
        leave-active-class="transition duration-200 ease-in"
        leave-from-class="translate-y-0 opacity-100"
        leave-to-class="-translate-y-full opacity-0"
    >
        <div
            v-if="visible"
            :class="[
                'flex flex-wrap items-center justify-between gap-2 border-b px-4 py-1.5 text-xs font-medium',
                bannerClasses,
            ]"
            role="status"
            aria-live="polite"
            data-test="network-status-banner"
        >
            <div class="flex flex-wrap items-center gap-2">
                <template v-if="isOnline">
                    <Wifi class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    <span v-if="conflictCount > 0">
                        {{ conflictCount }} offline
                        {{
                            conflictCount === 1 ? 'entry needs' : 'entries need'
                        }}
                        resolution
                    </span>
                    <span v-else-if="isSyncing">
                        Syncing offline entries...
                    </span>
                    <span v-else-if="pendingCount > 0">
                        {{ pendingCount }} offline
                        {{ pendingCount === 1 ? 'entry' : 'entries' }} ready to
                        sync
                    </span>
                    <span v-else>Back online</span>
                </template>
                <template v-else>
                    <WifiOff class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    <span>
                        You're offline
                        <template v-if="timeAgo">
                            — showing data from {{ timeAgo }}
                        </template>
                    </span>
                </template>

                <span
                    v-if="pendingCount > 0"
                    class="rounded-full bg-black/10 px-2 py-0.5 text-[11px] tabular-nums dark:bg-white/15"
                    data-test="banner-pending-summary"
                >
                    Pending net:
                    {{ formatCurrency(pendingTotals.netImpact) }}
                </span>
            </div>

            <div class="flex items-center gap-2">
                <button
                    v-if="isOnline && pendingCount > 0"
                    type="button"
                    class="inline-flex items-center gap-1 rounded-md border border-current/25 px-2 py-0.5 text-[11px] font-semibold hover:bg-black/10 disabled:opacity-50"
                    :disabled="isSyncing"
                    data-test="banner-sync-now-btn"
                    @click="syncQueue"
                >
                    <RefreshCw
                        class="h-3 w-3"
                        :class="{ 'animate-spin': isSyncing }"
                    />
                    Sync now
                </button>
                <button
                    v-if="hasQueueActivity || !isOnline"
                    type="button"
                    class="inline-flex items-center rounded-md border border-current/25 px-2 py-0.5 text-[11px] font-semibold hover:bg-black/10"
                    data-test="banner-view-queue-btn"
                    @click="drawerOpen = true"
                >
                    Offline queue ({{ pendingCount + conflictCount }})
                </button>
            </div>
        </div>
    </Transition>
</template>
