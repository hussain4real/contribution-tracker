<script setup lang="ts">
import {
    index as contributionsIndex,
    my as myContributions,
} from '@/actions/App/Http/Controllers/ContributionController';
import { send as sendEmailReminderAction } from '@/actions/App/Http/Controllers/ContributionEmailReminderController';
import ContributionReminderDeliveryRetryController from '@/actions/App/Http/Controllers/ContributionReminderDeliveryRetryController';
import { send as sendWebPushReminderAction } from '@/actions/App/Http/Controllers/ContributionWebPushReminderController';
import { send as sendWhatsAppReminderAction } from '@/actions/App/Http/Controllers/ContributionWhatsAppReminderController';
import { create as createPayment } from '@/actions/App/Http/Controllers/PaymentController';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import HeadingSmall from '@/components/HeadingSmall.vue';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui/table';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { dashboard } from '@/routes';
import type { BreadcrumbItem } from '@/types';
import { Head, Link, router } from '@inertiajs/vue3';
import { Bell, Mail, MessageCircle } from '@lucide/vue';
import { computed, ref } from 'vue';

interface Payment {
    id: number;
    amount: number;
    paid_at: string;
    notes: string | null;
    recorder: {
        id: number;
        name: string;
    };
    created_at: string;
}

interface Contribution {
    id: number;
    year: number;
    month: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: 'paid' | 'partial' | 'unpaid' | 'overdue';
    period_label: string;
    due_date: string;
    payments: Payment[];
    user: {
        id: number;
        name: string;
        email: string;
        category: string | null;
        whatsapp_verified?: boolean;
        web_push_subscribed?: boolean;
    };
}

interface Props {
    contribution: Contribution;
    can_record_payment: boolean;
    can_send_email_reminder?: boolean;
    can_send_whatsapp_reminder?: boolean;
    can_send_web_push_reminder?: boolean;
    reminder_deliveries: {
        id: number;
        type: string;
        channel: string;
        status: string;
        created_at: string | null;
        failure_reason: string | null;
        can_retry: boolean;
    }[];
}

const props = defineProps<Props>();

const breadcrumbs: BreadcrumbItem[] = [
    {
        title: 'Dashboard',
        href: dashboard().url,
    },
    {
        title: 'Contributions',
        href: props.can_record_payment
            ? contributionsIndex().url
            : myContributions().url,
    },
    {
        title: props.contribution.period_label,
        href: '#',
    },
];

const { formatCurrency: formatAmount } = useCurrencyFormatter();
const sendingReminder = ref<string | null>(null);
const retryTarget = ref<{ id: number; status: string } | null>(null);
const retrying = ref(false);
const retryDialogOpen = computed({
    get: () => retryTarget.value !== null,
    set: (open: boolean) => {
        if (!open) {
            retryTarget.value = null;
        }
    },
});

const retryPromptMessage = computed(() =>
    retryTarget.value?.status === 'unconfirmed'
        ? 'The earlier reminder may have arrived. Retry and possibly send another?'
        : 'Retry this reminder delivery?',
);

function sendReminder(channel: 'email' | 'whatsapp' | 'webpush'): void {
    const url =
        channel === 'email'
            ? sendEmailReminderAction({ contribution: props.contribution.id })
                  .url
            : channel === 'whatsapp'
              ? sendWhatsAppReminderAction({
                    contribution: props.contribution.id,
                }).url
              : sendWebPushReminderAction({
                    contribution: props.contribution.id,
                }).url;

    sendingReminder.value = channel;
    router.post(
        url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                sendingReminder.value = null;
            },
        },
    );
}

function reminderStatus(channel: string, status: string): string {
    if (status === 'queued') return 'Queued';
    if (status === 'accepted')
        return channel === 'mail'
            ? 'Submitted to mailer'
            : channel === 'database'
              ? 'Stored in app'
              : 'Accepted by WhatsApp';
    if (status === 'submitted')
        return 'Submitted to browser notification service';
    if (status === 'delivered') return 'Delivered';
    if (status === 'failed') return 'Delivery failed';
    if (status === 'unconfirmed') return 'Delivery could not be confirmed';
    if (status === 'unavailable')
        return 'Not sent: payment, preferences or contact details changed';
    return 'Unknown';
}

function retryReminder(id: number, status: string): void {
    retryTarget.value = { id, status };
}

function confirmRetryReminder(): void {
    if (!retryTarget.value || retrying.value) {
        return;
    }

    retrying.value = true;
    router.post(
        ContributionReminderDeliveryRetryController({
            delivery: retryTarget.value.id,
        }).url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                retrying.value = false;
                retryTarget.value = null;
            },
        },
    );
}

// Helper to format date
const formatDate = (dateStr: string): string => {
    return new Date(dateStr).toLocaleDateString('en-NG', {
        year: 'numeric',
        month: 'long',
        day: 'numeric',
    });
};

// Calculate progress percentage
const progressPercentage = (): number => {
    if (props.contribution.expected_amount === 0) return 0;
    return Math.min(
        100,
        (props.contribution.total_paid / props.contribution.expected_amount) *
            100,
    );
};
</script>

<template>
    <Head :title="`Contribution - ${contribution.period_label}`" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="mx-auto max-w-4xl space-y-6 p-4">
            <!-- Header -->
            <div class="flex items-start justify-between">
                <div>
                    <HeadingSmall
                        :title="`${contribution.period_label} Contribution`"
                        :description="`${contribution.user.name}${contribution.user.category ? ` · ${contribution.user.category}` : ''}`"
                    />
                </div>
                <StatusBadge :status="contribution.status" />
            </div>

            <!-- Summary Card -->
            <Card>
                <CardHeader>
                    <CardTitle>Payment Summary</CardTitle>
                    <CardDescription>
                        Due date: {{ formatDate(contribution.due_date) }}
                    </CardDescription>
                </CardHeader>
                <CardContent class="space-y-4">
                    <!-- Progress Bar -->
                    <div class="space-y-2">
                        <div class="flex justify-between text-sm tabular-nums">
                            <span>Progress</span>
                            <span>
                                {{ formatAmount(contribution.total_paid) }} /
                                {{ formatAmount(contribution.expected_amount) }}
                            </span>
                        </div>
                        <div
                            role="progressbar"
                            aria-label="Contribution progress"
                            :aria-valuenow="Math.round(progressPercentage())"
                            aria-valuemin="0"
                            aria-valuemax="100"
                            class="h-2 w-full overflow-hidden rounded-full bg-muted"
                        >
                            <div
                                class="h-full rounded-full transition-all duration-300"
                                :class="{
                                    'bg-emerald-600 dark:bg-emerald-400':
                                        contribution.status === 'paid',
                                    'bg-amber-500':
                                        contribution.status === 'partial',
                                    'bg-red-600 dark:bg-red-400':
                                        contribution.status === 'overdue',
                                    'bg-muted-foreground/40':
                                        contribution.status === 'unpaid',
                                }"
                                :style="{ width: `${progressPercentage()}%` }"
                            />
                        </div>
                    </div>

                    <!-- Stats Grid -->
                    <div class="grid grid-cols-3 gap-2 pt-2 sm:gap-4">
                        <div class="text-center">
                            <div
                                class="text-lg font-bold tabular-nums sm:text-2xl"
                            >
                                {{ formatAmount(contribution.expected_amount) }}
                            </div>
                            <div
                                class="text-xs text-muted-foreground sm:text-sm"
                            >
                                Expected
                            </div>
                        </div>
                        <div class="text-center">
                            <div
                                class="text-lg font-bold text-emerald-700 tabular-nums sm:text-2xl dark:text-emerald-400"
                            >
                                {{ formatAmount(contribution.total_paid) }}
                            </div>
                            <div
                                class="text-xs text-muted-foreground sm:text-sm"
                            >
                                Paid
                            </div>
                        </div>
                        <div class="text-center">
                            <div
                                class="text-lg font-bold tabular-nums sm:text-2xl"
                                :class="{
                                    'text-amber-700 dark:text-amber-400':
                                        contribution.balance > 0,
                                    'text-emerald-700 dark:text-emerald-400':
                                        contribution.balance === 0,
                                }"
                            >
                                {{ formatAmount(contribution.balance) }}
                            </div>
                            <div
                                class="text-xs text-muted-foreground sm:text-sm"
                            >
                                Balance
                            </div>
                        </div>
                    </div>

                    <!-- Record Payment Button -->
                    <div
                        v-if="can_record_payment && contribution.balance > 0"
                        class="pt-4"
                    >
                        <Button class="w-full" as-child>
                            <Link
                                :href="
                                    createPayment({
                                        member: contribution.user.id,
                                    }).url
                                "
                            >
                                Record Payment
                            </Link>
                        </Button>
                    </div>
                </CardContent>
            </Card>

            <Card v-if="can_record_payment">
                <CardHeader
                    class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
                >
                    <div>
                        <CardTitle>Reminder delivery</CardTitle>
                        <CardDescription>
                            Send a reminder or inspect recent delivery attempts.
                        </CardDescription>
                    </div>
                    <div
                        v-if="contribution.balance > 0"
                        class="flex flex-wrap items-center gap-2"
                    >
                        <Button
                            v-if="can_send_email_reminder"
                            size="sm"
                            variant="outline"
                            :disabled="sendingReminder !== null"
                            @click="sendReminder('email')"
                        >
                            <Mail class="size-4" aria-hidden="true" />
                            {{
                                sendingReminder === 'email'
                                    ? 'Sending...'
                                    : 'Send Email'
                            }}
                        </Button>
                        <Button
                            v-if="
                                can_send_whatsapp_reminder &&
                                contribution.user.whatsapp_verified
                            "
                            size="sm"
                            variant="outline"
                            :disabled="sendingReminder !== null"
                            @click="sendReminder('whatsapp')"
                        >
                            <MessageCircle class="size-4" aria-hidden="true" />
                            {{
                                sendingReminder === 'whatsapp'
                                    ? 'Sending...'
                                    : 'Send WhatsApp'
                            }}
                        </Button>
                        <Button
                            v-if="
                                can_send_web_push_reminder &&
                                contribution.user.web_push_subscribed
                            "
                            size="sm"
                            variant="outline"
                            :disabled="sendingReminder !== null"
                            @click="sendReminder('webpush')"
                        >
                            <Bell class="size-4" aria-hidden="true" />
                            {{
                                sendingReminder === 'webpush'
                                    ? 'Sending...'
                                    : 'Send Push'
                            }}
                        </Button>
                    </div>
                </CardHeader>
                <CardContent>
                    <p
                        v-if="!reminder_deliveries.length"
                        class="text-sm text-muted-foreground"
                    >
                        No delivery history is available.
                    </p>
                    <ul v-else class="divide-y">
                        <li
                            v-for="delivery in reminder_deliveries"
                            :key="delivery.id"
                            class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
                        >
                            <div>
                                <p class="font-medium">
                                    {{
                                        delivery.type === 'follow_up'
                                            ? 'Follow-up'
                                            : 'Reminder'
                                    }}
                                    ·
                                    {{
                                        delivery.channel === 'mail'
                                            ? 'Email'
                                            : delivery.channel === 'whatsapp'
                                              ? 'WhatsApp'
                                              : delivery.channel === 'webpush'
                                                ? 'Browser'
                                                : delivery.channel ===
                                                    'database'
                                                  ? 'In-app'
                                                  : 'Unknown channel'
                                    }}
                                </p>
                                <p>
                                    {{
                                        reminderStatus(
                                            delivery.channel,
                                            delivery.status,
                                        )
                                    }}
                                </p>
                                <p
                                    v-if="delivery.failure_reason"
                                    class="text-muted-foreground"
                                >
                                    {{ delivery.failure_reason }}
                                </p>
                                <time
                                    v-if="delivery.created_at"
                                    :datetime="delivery.created_at"
                                    class="text-muted-foreground"
                                    >{{ formatDate(delivery.created_at) }}</time
                                >
                            </div>
                            <Button
                                v-if="delivery.can_retry"
                                size="sm"
                                variant="outline"
                                @click="
                                    retryReminder(delivery.id, delivery.status)
                                "
                                >Retry</Button
                            >
                        </li>
                    </ul>
                </CardContent>
            </Card>

            <!-- Payment History -->
            <Card>
                <CardHeader>
                    <CardTitle>Payment History</CardTitle>
                    <CardDescription>
                        {{ contribution.payments.length }} payment{{
                            contribution.payments.length !== 1 ? 's' : ''
                        }}
                        recorded
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <div
                        v-if="contribution.payments.length === 0"
                        class="py-8 text-center text-muted-foreground"
                    >
                        No payments recorded yet.
                    </div>

                    <Table v-else>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Date</TableHead>
                                <TableHead>Amount</TableHead>
                                <TableHead class="hidden md:table-cell"
                                    >Recorded By</TableHead
                                >
                                <TableHead class="hidden sm:table-cell"
                                    >Notes</TableHead
                                >
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            <TableRow
                                v-for="payment in contribution.payments"
                                :key="payment.id"
                            >
                                <TableCell>
                                    {{ formatDate(payment.paid_at) }}
                                </TableCell>
                                <TableCell class="font-medium tabular-nums">
                                    {{ formatAmount(payment.amount) }}
                                </TableCell>
                                <TableCell class="hidden md:table-cell">
                                    {{ payment.recorder.name }}
                                </TableCell>
                                <TableCell
                                    class="hidden max-w-xs truncate text-muted-foreground sm:table-cell"
                                >
                                    {{ payment.notes || '-' }}
                                </TableCell>
                            </TableRow>
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>

            <Dialog v-model:open="retryDialogOpen">
                <DialogContent class="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Retry reminder delivery</DialogTitle>
                        <DialogDescription>
                            {{ retryPromptMessage }}
                        </DialogDescription>
                    </DialogHeader>
                    <DialogFooter class="gap-2">
                        <Button
                            type="button"
                            variant="outline"
                            :disabled="retrying"
                            @click="retryDialogOpen = false"
                        >
                            Cancel
                        </Button>
                        <Button
                            type="button"
                            :disabled="retrying"
                            @click="confirmRetryReminder"
                        >
                            {{ retrying ? 'Retrying...' : 'Retry reminder' }}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    </AppLayout>
</template>
