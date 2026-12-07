<script setup lang="ts">
import {
    cancel,
    subscribe as subscribeAction,
    callback as subscriptionCallback,
} from '@/actions/App/Http/Controllers/SubscriptionController';
import FamilyTrialNotice from '@/components/FamilyTrialNotice.vue';
import HeadingSmall from '@/components/HeadingSmall.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import AppLayout from '@/layouts/AppLayout.vue';
import { dashboard } from '@/routes';
import type { BreadcrumbItem, FamilyTrial } from '@/types';
import { Head, router } from '@inertiajs/vue3';
import { Check } from '@lucide/vue';
import { computed, ref } from 'vue';
import { toast } from 'vue-sonner';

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
    trial?: FamilyTrial | null;
    current_plan?: {
        id: number;
        name: string;
        slug: string;
        price: number;
    } | null;
    admin_assigned_plan?: boolean;
    billed_plan_name?: string | null;
    can_cancel_subscription?: boolean;
    subscription_status?: string;
    current_period_end?: string | null;
    member_count?: number;
    is_admin?: boolean;
    paystack_public_key?: string;
    available_features?: Record<string, string>;
}

const props = withDefaults(defineProps<Props>(), {
    plans: () => [],
    trial: null,
    current_plan: null,
    admin_assigned_plan: false,
    billed_plan_name: null,
    can_cancel_subscription: false,
    subscription_status: 'free',
    current_period_end: null,
    member_count: 0,
    is_admin: false,
    paystack_public_key: '',
    available_features: () => ({}),
});

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Dashboard', href: dashboard().url },
    { title: 'Subscription', href: '#' },
];

const processing = ref(false);
const processingPlanId = ref<number | null>(null);
const cancelling = ref(false);

const xsrfToken = () =>
    decodeURIComponent(
        document.cookie
            .split('; ')
            .find((row) => row.startsWith('XSRF-TOKEN='))
            ?.split('=')
            .slice(1)
            .join('=') ?? '',
    );

const cancelSubscription = () => {
    if (cancelling.value) {
        return;
    }

    router.post(
        cancel().url,
        {},
        {
            onStart: () => {
                cancelling.value = true;
            },
            onFinish: () => {
                cancelling.value = false;
            },
        },
    );
};

const featureLabels = computed(() => props.available_features);
const trialActive = computed(() => props.trial?.active === true);

function planBadge(plan: Plan): string | null {
    if (!trialActive.value) {
        return plan.is_current ? 'Current' : null;
    }

    if (plan.slug === 'growth') {
        return 'Trial active';
    }

    return plan.is_current && plan.price > 0 ? 'Paid plan' : null;
}

const memberLimitLabel = (plan: Plan) => {
    if (plan.max_members) {
        return `Up to ${plan.max_members} members`;
    }

    return 'Custom member limit';
};

const statusLabel = computed(() => {
    if (props.admin_assigned_plan) {
        return 'Admin-assigned plan';
    }

    if (trialActive.value) {
        return 'Family plan trial';
    }

    const map: Record<string, string> = {
        free: 'Free Plan',
        active: 'Active',
        cancelled: 'Cancelled',
        past_due: 'Past Due',
    };

    return map[props.subscription_status] || props.subscription_status;
});

const statusVariant = computed(() => {
    if (trialActive.value || props.admin_assigned_plan) {
        return 'default';
    }

    const map: Record<string, string> = {
        free: 'secondary',
        active: 'default',
        cancelled: 'destructive',
        past_due: 'destructive',
    };

    return (map[props.subscription_status] || 'secondary') as
        'default' | 'secondary' | 'destructive';
});

const subscribeToPlan = async (planId: number) => {
    if (!props.is_admin) {
        toast.error('Only family admins can manage subscriptions.');
        return;
    }

    processing.value = true;
    processingPlanId.value = planId;

    try {
        const response = await fetch(subscribeAction.url(), {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-XSRF-TOKEN': xsrfToken(),
                Accept: 'application/json',
            },
            credentials: 'same-origin',
            body: JSON.stringify({ plan_id: planId }),
        });

        const contentType = response.headers.get('content-type') ?? '';
        const data = contentType.includes('application/json')
            ? await response.json()
            : {};

        if (!response.ok) {
            toast.error(data.message || 'Failed to initialize subscription.');
            processing.value = false;
            processingPlanId.value = null;
            return;
        }

        const { default: PaystackPop } = await import('@paystack/inline-js');
        const popup = new PaystackPop();
        popup.resumeTransaction(data.access_code, {
            onSuccess: () => {
                router.visit(
                    subscriptionCallback.url(undefined, {
                        query: { reference: data.reference },
                    }),
                );
            },
            onCancel: () => {
                processing.value = false;
                processingPlanId.value = null;
                toast.error('Subscription was cancelled.');
            },
            onClose: () => {
                if (processing.value) {
                    processing.value = false;
                    processingPlanId.value = null;
                    router.visit(
                        subscriptionCallback.url(undefined, {
                            query: { reference: data.reference },
                        }),
                    );
                }
            },
        });
    } catch {
        toast.error('An error occurred. Please try again.');
        processing.value = false;
        processingPlanId.value = null;
    }
};
</script>

<template>
    <AppLayout :breadcrumbs="breadcrumbs">
        <Head title="Subscription" />

        <div class="mx-auto max-w-4xl space-y-6 p-4">
            <div class="flex items-center justify-between gap-3">
                <HeadingSmall
                    title="Subscription Plans"
                    :description="
                        admin_assigned_plan
                            ? 'Your plan is managed by the platform team.'
                            : 'Choose the monthly plan that fits your family or organization.'
                    "
                />
                <Badge :variant="statusVariant">
                    {{ statusLabel }}
                </Badge>
            </div>

            <FamilyTrialNotice v-if="trial" :trial="trial" />

            <div
                v-if="admin_assigned_plan && current_plan"
                class="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-muted/30 p-4"
            >
                <div>
                    <p class="text-sm text-muted-foreground">Current plan</p>
                    <p class="font-semibold">{{ current_plan.name }}</p>
                    <p
                        v-if="
                            billed_plan_name && subscription_status === 'active'
                        "
                        class="text-sm text-muted-foreground"
                    >
                        Paid subscription: {{ billed_plan_name }}
                        <span v-if="current_period_end">
                            · Renews on {{ current_period_end }}
                        </span>
                    </p>
                </div>
                <Button
                    v-if="can_cancel_subscription"
                    variant="outline"
                    :disabled="cancelling"
                    @click="cancelSubscription"
                >
                    {{
                        cancelling
                            ? 'Cancelling...'
                            : 'Cancel paid subscription'
                    }}
                </Button>
            </div>

            <!-- Current Plan Info -->
            <div
                v-else-if="
                    current_plan &&
                    subscription_status === 'active' &&
                    (!trialActive || current_plan.price > 0)
                "
                class="rounded-lg border bg-muted/30 p-4"
            >
                <div class="flex items-center justify-between">
                    <div>
                        <p class="text-sm text-muted-foreground">
                            {{ trialActive ? 'Paid plan' : 'Current plan' }}
                        </p>
                        <p class="font-semibold">
                            {{ current_plan.name }}
                        </p>
                    </div>
                    <div class="text-right">
                        <p
                            v-if="current_period_end"
                            class="text-sm text-muted-foreground"
                        >
                            Renews on {{ current_period_end }}
                        </p>
                        <p class="text-sm text-muted-foreground">
                            {{ member_count }} member{{
                                member_count !== 1 ? 's' : ''
                            }}
                        </p>
                    </div>
                </div>
            </div>

            <!-- Plans Grid -->
            <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Card
                    v-for="plan in plans"
                    :key="plan.id"
                    :class="[
                        'relative flex flex-col',
                        planBadge(plan)
                            ? 'border-primary ring-2 ring-primary/20'
                            : plan.is_recommended
                              ? 'border-primary/60'
                              : '',
                    ]"
                >
                    <div
                        v-if="planBadge(plan)"
                        class="absolute -top-3 left-1/2 -translate-x-1/2"
                    >
                        <Badge variant="default">{{ planBadge(plan) }}</Badge>
                    </div>

                    <CardHeader class="pb-2">
                        <div class="flex items-start justify-between gap-2">
                            <CardTitle class="text-lg leading-tight">
                                {{ plan.name }}
                            </CardTitle>
                            <Badge
                                v-if="plan.is_recommended"
                                variant="secondary"
                            >
                                Recommended
                            </Badge>
                        </div>
                        <CardDescription class="space-y-2">
                            <template
                                v-if="!admin_assigned_plan || !plan.is_current"
                            >
                                <span
                                    class="text-2xl font-bold text-foreground"
                                >
                                    {{ plan.formatted_price }}
                                </span>
                                <span v-if="plan.price > 0" class="text-sm">
                                    /month
                                </span>
                            </template>
                            <span class="block text-sm">
                                {{ plan.audience }}
                            </span>
                        </CardDescription>
                    </CardHeader>

                    <CardContent class="flex-1">
                        <p class="mb-3 text-sm text-muted-foreground">
                            {{ plan.summary }}
                        </p>
                        <p class="mb-2 text-sm font-medium">
                            {{ memberLimitLabel(plan) }}
                        </p>
                        <p
                            v-if="plan.price > 0"
                            class="mb-3 text-xs text-muted-foreground"
                        >
                            {{ plan.monthly_ai_requests ?? 'Unlimited' }} AI
                            requests ·
                            {{ plan.monthly_whatsapp_messages ?? 'Unlimited' }}
                            WhatsApp messages/mo
                        </p>
                        <ul class="space-y-2">
                            <li
                                v-for="feature in plan.features"
                                :key="feature"
                                class="flex items-center gap-2 text-sm"
                            >
                                <Check
                                    class="size-4 shrink-0 text-green-600 dark:text-green-400"
                                />
                                {{ featureLabels[feature] || feature }}
                            </li>
                        </ul>
                    </CardContent>

                    <CardFooter v-if="!admin_assigned_plan">
                        <Button
                            v-if="plan.is_current && plan.price > 0 && is_admin"
                            variant="outline"
                            class="w-full"
                            :disabled="cancelling"
                            @click="cancelSubscription"
                        >
                            {{ cancelling ? 'Cancelling...' : 'Cancel Plan' }}
                        </Button>
                        <Button
                            v-else-if="
                                !plan.is_current && plan.price > 0 && is_admin
                            "
                            class="w-full"
                            :disabled="
                                processing && processingPlanId === plan.id
                            "
                            @click="subscribeToPlan(plan.id)"
                        >
                            {{
                                processing && processingPlanId === plan.id
                                    ? 'Processing...'
                                    : 'Subscribe'
                            }}
                        </Button>
                        <div
                            v-else-if="plan.price === 0"
                            class="w-full text-center text-sm text-muted-foreground"
                        >
                            {{
                                plan.is_current
                                    ? trialActive
                                        ? 'Plan after trial'
                                        : 'Your current plan'
                                    : 'Default plan'
                            }}
                        </div>
                        <div
                            v-else
                            class="w-full text-center text-sm text-muted-foreground"
                        >
                            {{
                                trialActive && plan.slug === 'family'
                                    ? 'Included in your trial'
                                    : 'Ask your admin to upgrade'
                            }}
                        </div>
                    </CardFooter>
                </Card>
            </div>

            <p class="text-sm text-muted-foreground">
                Subscription prices are final monthly platform prices. Groups
                above 250 members are handled through a custom onboarding
                review.
            </p>

            <!-- Non-admin notice -->
            <div
                v-if="!is_admin"
                class="rounded-lg border border-amber-200 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950"
            >
                <p class="text-sm text-amber-800 dark:text-amber-200">
                    Only the family admin can manage subscription plans.
                </p>
            </div>
        </div>
    </AppLayout>
</template>
