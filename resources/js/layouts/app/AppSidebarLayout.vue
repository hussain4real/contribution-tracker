<script setup lang="ts">
import { stopImpersonating } from '@/actions/App/Http/Controllers/PlatformAdminController';
import AppContent from '@/components/AppContent.vue';
import AppMobileHeader from '@/components/AppMobileHeader.vue';
import AppMobileNav from '@/components/AppMobileNav.vue';
import AppNavigationProgress from '@/components/AppNavigationProgress.vue';
import AppShell from '@/components/AppShell.vue';
import AppSidebar from '@/components/AppSidebar.vue';
import AppSidebarHeader from '@/components/AppSidebarHeader.vue';
import ChangelogUpdatePrompt from '@/components/ChangelogUpdatePrompt.vue';
import FloatingAiAssistant from '@/components/FloatingAiAssistant.vue';
import NetworkStatusBanner from '@/components/NetworkStatusBanner.vue';
import OfflineQueueDrawer from '@/components/OfflineQueueDrawer.vue';
import PullToRefreshIndicator from '@/components/PullToRefreshIndicator.vue';
import PwaInstallPrompt from '@/components/PwaInstallPrompt.vue';
import SwUpdateToast from '@/components/SwUpdateToast.vue';
import WebPushEnablePrompt from '@/components/WebPushEnablePrompt.vue';
import { Button } from '@/components/ui/button';
import { Toaster } from '@/components/ui/sonner';
import { useOfflineQueue } from '@/composables/useOfflineQueue';
import { usePullToRefresh } from '@/composables/usePullToRefresh';
import { usePwaCacheWarmer } from '@/composables/usePwaCacheWarmer';
import { edit as editProfile } from '@/routes/profile';
import type { BreadcrumbItemType } from '@/types';
import { Link, router, usePage } from '@inertiajs/vue3';
import { MessageCircle, X } from '@lucide/vue';
import { computed, onMounted, ref, watch } from 'vue';

usePwaCacheWarmer();

const {
    pullDistance,
    isPulling: isPullingToRefresh,
    isRefreshing: isRefreshingPage,
} = usePullToRefresh();

interface Props {
    breadcrumbs?: BreadcrumbItemType[];
}

withDefaults(defineProps<Props>(), {
    breadcrumbs: () => [],
});

const page = usePage();
const { activatePartition } = useOfflineQueue();

watch(
    () => [page.props.auth?.user?.id, page.props.family?.id] as const,
    ([userId, familyId]) => {
        void activatePartition(userId, familyId);
    },
    { immediate: true },
);

const isImpersonating = computed(() => page.props.impersonating);
const impersonatedName = computed(
    () => page.props.auth?.user?.name ?? 'a user',
);
const stopping = ref(false);

function stopImpersonation(): void {
    stopping.value = true;
    router.post(
        stopImpersonating().url,
        {},
        {
            onFinish: () => {
                stopping.value = false;
            },
        },
    );
}

const WHATSAPP_PROMPT_DISMISS_KEY = 'whatsapp_prompt_dismissed_at';
const whatsappPromptDismissed = ref(false);

const showWhatsAppPrompt = computed(
    () =>
        !!page.props.auth?.user &&
        !page.props.auth.user.whatsapp_verified_at &&
        !whatsappPromptDismissed.value,
);

const hasUnseenChangelog = computed(
    () =>
        page.component !== 'Changelog/Index' &&
        !!page.props.changelogUpdate?.latest &&
        page.props.changelogUpdate?.unseen === true,
);

onMounted(() => {
    const dismissedAt = localStorage.getItem(WHATSAPP_PROMPT_DISMISS_KEY);
    if (dismissedAt) {
        // Re-show the prompt after 7 days.
        const sevenDays = 7 * 24 * 60 * 60 * 1000;
        if (Date.now() - Number(dismissedAt) < sevenDays) {
            whatsappPromptDismissed.value = true;
        }
    }
});

function dismissWhatsAppPrompt(): void {
    whatsappPromptDismissed.value = true;
    localStorage.setItem(WHATSAPP_PROMPT_DISMISS_KEY, String(Date.now()));
}
</script>

<template>
    <AppShell variant="sidebar">
        <AppNavigationProgress />
        <PullToRefreshIndicator
            :distance="pullDistance"
            :pulling="isPullingToRefresh"
            :refreshing="isRefreshingPage"
        />
        <AppSidebar />
        <AppContent
            variant="sidebar"
            class="min-h-dvh overflow-x-hidden pb-[calc(4.75rem+env(safe-area-inset-bottom))] md:pb-0"
        >
            <NetworkStatusBanner />
            <AppMobileHeader :breadcrumbs="breadcrumbs" />
            <!-- Impersonation Banner -->
            <div
                v-if="isImpersonating"
                class="flex items-center justify-between border-b border-amber-300 bg-amber-100 px-4 py-2 text-sm font-medium text-amber-950 dark:border-amber-800 dark:bg-amber-950/90 dark:text-amber-100"
            >
                <span
                    >You are currently impersonating
                    <strong>{{ impersonatedName }}</strong>.</span
                >
                <Button
                    variant="secondary"
                    size="sm"
                    :disabled="stopping"
                    @click="stopImpersonation"
                >
                    {{ stopping ? 'Restoring...' : 'Stop Impersonating' }}
                </Button>
            </div>

            <!-- Single-slot optional nudge (WhatsApp -> Changelog -> Web Push) -->
            <div
                v-if="showWhatsAppPrompt"
                class="flex items-center justify-between gap-3 border-b border-emerald-200 bg-emerald-50 px-4 py-2 text-sm dark:border-emerald-800/60 dark:bg-emerald-950/40"
            >
                <div class="flex min-w-0 items-center gap-2">
                    <MessageCircle
                        class="h-4 w-4 shrink-0 text-emerald-700 dark:text-emerald-300"
                        aria-hidden="true"
                    />
                    <span
                        class="truncate text-emerald-950 dark:text-emerald-100"
                    >
                        Get contribution reminders on WhatsApp.
                    </span>
                </div>
                <div class="flex shrink-0 items-center gap-2">
                    <Button size="sm" variant="default" as-child>
                        <Link :href="editProfile().url">Verify number</Link>
                    </Button>
                    <Button
                        size="icon"
                        variant="ghost"
                        class="size-9"
                        aria-label="Dismiss WhatsApp prompt"
                        @click="dismissWhatsAppPrompt"
                    >
                        <X class="h-4 w-4" />
                    </Button>
                </div>
            </div>

            <ChangelogUpdatePrompt v-else-if="hasUnseenChangelog" />
            <WebPushEnablePrompt v-else />

            <div class="hidden md:block">
                <AppSidebarHeader :breadcrumbs="breadcrumbs" />
            </div>
            <slot />
        </AppContent>
        <AppMobileNav />
        <FloatingAiAssistant />
        <OfflineQueueDrawer />
        <Toaster />
        <PwaInstallPrompt />
        <SwUpdateToast />
    </AppShell>
</template>
