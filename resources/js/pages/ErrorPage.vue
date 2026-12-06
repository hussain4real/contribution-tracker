<script setup lang="ts">
import AppLogoIcon from '@/components/AppLogoIcon.vue';
import { Button } from '@/components/ui/button';
import { Head, Link, router } from '@inertiajs/vue3';
import {
    AlertTriangle,
    ArrowLeft,
    Clock,
    Home,
    Search,
    Settings,
    ShieldAlert,
} from '@lucide/vue';
import { computed, type Component } from 'vue';

const props = defineProps<{
    status: number;
}>();

const errorConfig = computed(() => {
    const configs: Record<
        number,
        {
            title: string;
            description: string;
            icon: Component;
            badgeClass: string;
        }
    > = {
        403: {
            title: 'Access Denied',
            description:
                "You don't have permission to view this page. If you believe this is a mistake, contact your family admin.",
            icon: ShieldAlert,
            badgeClass:
                'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
        },
        404: {
            title: 'Page Not Found',
            description:
                "The page you're looking for has moved or doesn't exist. Let's get you back on track.",
            icon: Search,
            badgeClass: 'bg-muted text-muted-foreground',
        },
        410: {
            title: 'Draft Expired',
            description:
                'This AI draft is no longer available. Return to the assistant to prepare a fresh draft, then review its details before submitting.',
            icon: Clock,
            badgeClass:
                'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
        },
        500: {
            title: 'Something Went Wrong',
            description:
                "We hit an unexpected snag on our end. Our team has been notified and we're working on it.",
            icon: AlertTriangle,
            badgeClass:
                'bg-red-100 text-red-700 dark:bg-red-950/60 dark:text-red-300',
        },
        503: {
            title: 'Under Maintenance',
            description:
                "We're making improvements to serve you better. Please check back in a few minutes.",
            icon: Settings,
            badgeClass:
                'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
        },
    };

    return (
        configs[props.status] ?? {
            title: 'Unexpected Error',
            description: 'Something unexpected happened. Please try again.',
            icon: AlertTriangle,
            badgeClass:
                'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
        }
    );
});

function goBack(): void {
    if (window.history.length > 1) {
        window.history.back();
    } else {
        router.visit('/');
    }
}
</script>

<template>
    <div>
        <Head :title="`${status} - ${errorConfig.title}`" />

        <div
            class="flex min-h-screen items-center justify-center bg-background px-4 py-12 text-foreground"
        >
            <div
                class="w-full max-w-md rounded-2xl border border-border bg-card p-8 text-center shadow-xs"
            >
                <Link
                    href="/"
                    class="mb-8 inline-flex items-center gap-2.5 transition-opacity hover:opacity-80"
                >
                    <div
                        class="flex size-9 items-center justify-center rounded-lg bg-primary text-primary-foreground"
                    >
                        <AppLogoIcon class="size-5" />
                    </div>
                    <span class="text-lg font-semibold text-foreground"
                        >FamilyFund</span
                    >
                </Link>

                <div class="mb-5 flex flex-col items-center gap-3">
                    <div
                        class="flex size-14 items-center justify-center rounded-xl"
                        :class="errorConfig.badgeClass"
                    >
                        <component
                            :is="errorConfig.icon"
                            class="size-7"
                            aria-hidden="true"
                        />
                    </div>
                    <span
                        class="inline-flex items-center rounded-full border border-border bg-muted/50 px-3 py-0.5 font-mono text-xs font-medium text-muted-foreground tabular-nums"
                    >
                        HTTP {{ status }}
                    </span>
                </div>

                <h1
                    class="mb-2.5 text-2xl font-bold tracking-tight text-foreground sm:text-3xl"
                >
                    {{ errorConfig.title }}
                </h1>

                <p
                    class="mx-auto mb-8 text-sm leading-relaxed text-muted-foreground"
                >
                    {{ errorConfig.description }}
                </p>

                <div class="flex flex-col justify-center gap-2.5 sm:flex-row">
                    <Button as-child size="lg" class="w-full sm:w-auto">
                        <Link href="/">
                            <Home class="size-4" aria-hidden="true" />
                            Go Home
                        </Link>
                    </Button>

                    <Button
                        v-if="status !== 503"
                        type="button"
                        variant="outline"
                        size="lg"
                        class="w-full sm:w-auto"
                        @click="goBack"
                    >
                        <ArrowLeft class="size-4" aria-hidden="true" />
                        Go Back
                    </Button>
                </div>

                <p
                    v-if="status === 404"
                    class="mt-8 text-xs text-muted-foreground"
                >
                    Try checking the URL for typos or
                    <Link
                        href="/"
                        class="font-medium text-primary underline underline-offset-2 hover:text-primary/80"
                    >
                        browse from the homepage </Link
                    >.
                </p>
            </div>
        </div>
    </div>
</template>
