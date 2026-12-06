<script setup lang="ts">
import {
    index,
    store,
} from '@/actions/App/Http/Controllers/FundAdjustmentController';
import FundAdjustmentReversalController from '@/actions/App/Http/Controllers/FundAdjustmentReversalController';
import HeadingSmall from '@/components/HeadingSmall.vue';
import InputError from '@/components/InputError.vue';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useFinancialRequestKey } from '@/composables/useFinancialRequestKey';
import { useNetworkStatus } from '@/composables/useNetworkStatus';
import { useOfflineQueue } from '@/composables/useOfflineQueue';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { type BreadcrumbItem } from '@/types';
import { Form, Head, Link, router } from '@inertiajs/vue3';
import { Landmark, Plus, RotateCcw } from '@lucide/vue';
import { ref } from 'vue';
import { toast } from 'vue-sonner';

interface AdjustmentItem {
    id: number;
    amount: number;
    description: string;
    recorded_at: string;
    recorded_by: string | null;
    created_at: string;
    is_reversed: boolean;
    reversal_reason: string | null;
    can_reverse: boolean;
}

interface PaginatedAdjustments {
    data: AdjustmentItem[];
    links: Array<{ url: string | null; label: string; active: boolean }>;
    current_page: number;
    last_page: number;
}

interface Props {
    adjustments?: PaginatedAdjustments;
    can_create?: boolean;
    idempotencyKey: string;
    idempotencyScope: string;
    aiDraft: {
        amount: number;
        description: string;
        recorded_at: string;
    } | null;
}

const props = defineProps<Props>();
const isAiDraft = props.aiDraft !== null;
const {
    requestKey,
    unconfirmed,
    storageReady,
    storageError,
    options: adjustmentOptions,
    begin,
    rejected,
    confirmed,
    renew,
    startNew,
} = useFinancialRequestKey(
    props.idempotencyKey,
    props.idempotencyScope,
    'adjustment',
);

const breadcrumbs: BreadcrumbItem[] = [
    {
        title: 'Fund Adjustments',
        href: index().url,
    },
];

const showForm = ref(props.aiDraft !== null);
const amount = ref<string>(props.aiDraft?.amount.toString() ?? '');
const description = ref<string>(props.aiDraft?.description ?? '');
const recordedAt = ref<string>(
    props.aiDraft?.recorded_at ?? new Date().toISOString().split('T')[0],
);
const { currency, formatCurrency } = useCurrencyFormatter();
const { isOnline } = useNetworkStatus();
const { enqueue: enqueueOffline, drawerOpen: offlineDrawerOpen } =
    useOfflineQueue();
const offlineError = ref('');
const queuingOffline = ref(false);

async function queueOfflineAdjustment(): Promise<void> {
    offlineError.value = '';
    const parsedAmount = Number.parseInt(amount.value, 10);
    const trimmedDescription = description.value.trim();

    if (
        Number.isNaN(parsedAmount) ||
        parsedAmount === 0 ||
        trimmedDescription === '' ||
        !recordedAt.value
    ) {
        offlineError.value =
            'Enter a non-zero whole-number amount, description, and date before queueing offline.';

        return;
    }

    queuingOffline.value = true;

    try {
        await enqueueOffline(
            'fund_adjustment',
            {
                amount: parsedAmount,
                description: trimmedDescription,
                recorded_at: recordedAt.value,
            },
            {
                title: trimmedDescription,
                amount: parsedAmount,
                date: recordedAt.value,
                currency: currency.value,
            },
        );
        toast.success('Fund adjustment queued for offline sync.');
        amount.value = '';
        description.value = '';
        recordedAt.value = new Date().toISOString().split('T')[0];
        showForm.value = false;
        offlineDrawerOpen.value = true;
    } finally {
        queuingOffline.value = false;
    }
}

function formatDate(date: string): string {
    return new Date(date).toLocaleDateString('en-NG', {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
    });
}

function formatAdjustmentAmount(amount: number): string {
    const sign = amount < 0 ? '-' : '+';

    return `${sign}${formatCurrency(Math.abs(amount))}`;
}

const reversalTarget = ref<AdjustmentItem | null>(null);
const reversalReason = ref('');
const reversalError = ref('');
const reversing = ref(false);

function openReversal(adjustment: AdjustmentItem): void {
    reversalTarget.value = adjustment;
    reversalReason.value = '';
    reversalError.value = '';
}

function reverseAdjustment(): void {
    if (!reversalTarget.value || reversalReason.value.trim().length < 5) {
        reversalError.value = 'Enter a reason of at least 5 characters.';
        return;
    }

    reversing.value = true;
    router.post(
        FundAdjustmentReversalController({
            fund_adjustment: reversalTarget.value.id,
        }).url,
        { reason: reversalReason.value },
        {
            preserveScroll: true,
            onSuccess: () => (reversalTarget.value = null),
            onError: (errors) => {
                reversalError.value =
                    errors.reason ?? 'Unable to reverse this adjustment.';
            },
            onFinish: () => (reversing.value = false),
        },
    );
}

function resetForm(): void {
    if (isAiDraft) {
        confirmed();
        return;
    }
    renew();
    amount.value = '';
    description.value = '';
    recordedAt.value = new Date().toISOString().split('T')[0];
    showForm.value = false;
}
</script>

<template>
    <Head title="Fund Adjustments" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <!-- Header -->
            <div
                class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
            >
                <div class="flex items-center gap-3">
                    <Landmark class="h-6 w-6 text-neutral-500" />
                    <h1
                        class="text-xl font-semibold text-neutral-900 sm:text-2xl dark:text-neutral-100"
                    >
                        Fund Adjustments
                    </h1>
                </div>
                <Button
                    v-if="can_create && !showForm"
                    size="sm"
                    @click="showForm = true"
                >
                    <Plus class="mr-2 h-4 w-4" />
                    Record Adjustment
                </Button>
            </div>

            <!-- Info -->
            <div
                class="rounded-xl border border-blue-200 bg-blue-50 p-4 dark:border-blue-800 dark:bg-blue-900/20"
            >
                <p class="text-sm text-blue-800 dark:text-blue-200">
                    Fund adjustments record signed corrections to the family
                    fund. Use a positive amount for money in and a negative
                    amount for money out.
                </p>
            </div>

            <!-- Inline Form (Admin only) -->
            <div
                v-if="showForm && can_create"
                class="rounded-xl border border-sidebar-border/70 bg-white p-6 dark:border-sidebar-border dark:bg-neutral-900"
            >
                <p
                    v-if="aiDraft"
                    role="status"
                    class="rounded-lg border bg-muted p-3 text-sm"
                >
                    AI draft — review these details before recording. Nothing
                    has been recorded yet. To record another entry afterward,
                    start from the list.
                </p>
                <HeadingSmall
                    title="Record Fund Adjustment"
                    description="Add a lump sum to the family fund balance."
                />

                <Form
                    :action="store()"
                    :options="{
                        ...adjustmentOptions,
                        preserveState: isAiDraft ? 'errors' : true,
                    }"
                    :on-before="begin"
                    @error="rejected"
                    class="mt-4 space-y-4"
                    #default="{ errors, validate, processing, clearErrors }"
                    @success="resetForm"
                >
                    <input
                        type="hidden"
                        name="idempotency_key"
                        :value="requestKey"
                    />
                    <p v-if="storageError" role="alert">{{ storageError }}</p>
                    <p v-if="unconfirmed" role="alert">
                        We could not confirm whether the adjustment was
                        recorded. Retry with the same details, or check the
                        adjustment list before starting a new adjustment.
                    </p>
                    <div
                        v-if="unconfirmed || errors.idempotency_key"
                        role="alert"
                    >
                        <InputError :message="errors.idempotency_key" />
                        <Button
                            type="button"
                            variant="outline"
                            :disabled="processing"
                            @click="
                                if (startNew()) clearErrors('idempotency_key');
                            "
                            >Start a new adjustment</Button
                        >
                    </div>
                    <div class="grid gap-4 sm:grid-cols-2">
                        <div class="grid gap-2">
                            <Label for="amount">Amount ({{ currency }})</Label>
                            <Input
                                id="amount"
                                type="number"
                                name="amount"
                                v-model="amount"
                                :placeholder="`Enter amount in ${currency}`"
                                required
                                step="1"
                                @change="if (isOnline) validate('amount');"
                            />
                            <InputError :message="errors.amount" />
                        </div>
                        <div class="grid gap-2">
                            <Label for="recorded_at">Date</Label>
                            <Input
                                id="recorded_at"
                                type="date"
                                name="recorded_at"
                                v-model="recordedAt"
                                required
                            />
                            <InputError :message="errors.recorded_at" />
                        </div>
                    </div>

                    <div class="grid gap-2">
                        <Label for="description">Description</Label>
                        <Input
                            id="description"
                            type="text"
                            name="description"
                            v-model="description"
                            placeholder="e.g., Opening balance or bank correction"
                            required
                            maxlength="1000"
                            @change="if (isOnline) validate('description');"
                        />
                        <InputError :message="errors.description" />
                    </div>

                    <div
                        v-if="!isOnline"
                        class="rounded-lg border border-amber-300 bg-amber-50 p-3 text-xs text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-100"
                        role="status"
                    >
                        You're offline. Fund adjustments queued here will sync
                        sequentially once connected; reversals stay online-only.
                    </div>
                    <p
                        v-if="offlineError"
                        role="alert"
                        class="text-sm text-destructive"
                    >
                        {{ offlineError }}
                    </p>
                    <div class="flex items-center gap-4">
                        <Button
                            v-if="!isOnline"
                            type="button"
                            :disabled="queuingOffline"
                            data-test="queue-offline-adjustment-btn"
                            @click="queueOfflineAdjustment"
                        >
                            {{
                                queuingOffline
                                    ? 'Queueing...'
                                    : 'Queue Offline Adjustment'
                            }}
                        </Button>
                        <Button
                            v-else
                            type="submit"
                            :disabled="processing || !storageReady"
                        >
                            {{
                                processing
                                    ? 'Recording...'
                                    : 'Record Adjustment'
                            }}
                        </Button>
                        <Button
                            type="button"
                            variant="outline"
                            @click="showForm = false"
                        >
                            Cancel
                        </Button>
                    </div>
                </Form>
            </div>

            <!-- Adjustments Table -->
            <div
                class="rounded-xl border border-sidebar-border/70 bg-white dark:border-sidebar-border dark:bg-neutral-900"
            >
                <div v-if="!adjustments?.data?.length" class="p-6 text-center">
                    <p class="text-neutral-600 dark:text-neutral-400">
                        No fund adjustments recorded yet.
                    </p>
                </div>

                <div v-else class="overflow-x-auto">
                    <table class="w-full text-left text-sm">
                        <thead>
                            <tr
                                class="border-b border-neutral-200 dark:border-neutral-700"
                            >
                                <th
                                    class="px-4 py-3 font-medium text-neutral-600 sm:px-6 dark:text-neutral-400"
                                >
                                    Date
                                </th>
                                <th
                                    class="px-4 py-3 font-medium text-neutral-600 sm:px-6 dark:text-neutral-400"
                                >
                                    Description
                                </th>
                                <th
                                    class="px-4 py-3 text-right font-medium text-neutral-600 sm:px-6 dark:text-neutral-400"
                                >
                                    Amount
                                </th>
                                <th
                                    class="hidden px-6 py-3 font-medium text-neutral-600 md:table-cell dark:text-neutral-400"
                                >
                                    Recorded By
                                </th>
                                <th
                                    class="px-4 py-3 font-medium text-neutral-600 sm:px-6 dark:text-neutral-400"
                                ></th>
                            </tr>
                        </thead>
                        <tbody
                            class="divide-y divide-neutral-100 dark:divide-neutral-800"
                        >
                            <tr
                                v-for="adjustment in adjustments.data"
                                :key="adjustment.id"
                                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/50"
                                :class="{
                                    'opacity-60': adjustment.is_reversed,
                                }"
                            >
                                <td
                                    class="px-4 py-4 text-neutral-900 sm:px-6 dark:text-neutral-100"
                                >
                                    {{ formatDate(adjustment.recorded_at) }}
                                </td>
                                <td
                                    class="max-w-[120px] truncate px-4 py-4 text-neutral-700 sm:max-w-xs sm:px-6 dark:text-neutral-300"
                                >
                                    {{ adjustment.description }}
                                    <span
                                        v-if="adjustment.is_reversed"
                                        class="ml-2 text-xs font-medium text-amber-600"
                                        >Reversed</span
                                    >
                                </td>
                                <td
                                    class="px-4 py-4 text-right font-medium sm:px-6"
                                    :class="
                                        adjustment.amount < 0
                                            ? 'text-red-600 dark:text-red-400'
                                            : 'text-green-600 dark:text-green-400'
                                    "
                                >
                                    {{
                                        formatAdjustmentAmount(
                                            adjustment.amount,
                                        )
                                    }}
                                </td>
                                <td
                                    class="hidden px-6 py-4 text-neutral-500 md:table-cell dark:text-neutral-400"
                                >
                                    {{ adjustment.recorded_by ?? 'System' }}
                                </td>
                                <td class="px-4 py-4 text-right sm:px-6">
                                    <Button
                                        v-if="adjustment.can_reverse"
                                        variant="ghost"
                                        size="sm"
                                        @click="openReversal(adjustment)"
                                        class="text-red-500 hover:text-red-700"
                                    >
                                        <RotateCcw class="h-4 w-4" />
                                    </Button>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>

                <!-- Pagination -->
                <div
                    v-if="adjustments && adjustments.last_page > 1"
                    class="flex items-center justify-center gap-2 border-t border-neutral-200 px-6 py-4 dark:border-neutral-700"
                >
                    <template
                        v-for="link in adjustments.links"
                        :key="link.label"
                    >
                        <Link
                            v-if="link.url"
                            :href="link.url"
                            class="rounded-md px-3 py-1 text-sm"
                            :class="
                                link.active
                                    ? 'bg-primary text-primary-foreground'
                                    : 'text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-neutral-800'
                            "
                        >
                            <span v-html="link.label" />
                        </Link>
                        <span
                            v-else
                            class="px-3 py-1 text-sm text-neutral-400 dark:text-neutral-600"
                            v-html="link.label"
                        />
                    </template>
                </div>
            </div>

            <Dialog
                :open="reversalTarget !== null"
                @update:open="(open) => !open && (reversalTarget = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Reverse fund adjustment</DialogTitle>
                        <DialogDescription>
                            This keeps the original entry in the audit trail and
                            removes it from the effective family balance.
                        </DialogDescription>
                    </DialogHeader>
                    <div class="grid gap-2">
                        <Label for="adjustment-reversal-reason">Reason</Label>
                        <textarea
                            id="adjustment-reversal-reason"
                            v-model="reversalReason"
                            rows="4"
                            maxlength="1000"
                            class="rounded-md border border-input bg-transparent px-3 py-2 text-sm"
                        />
                        <InputError :message="reversalError" />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" @click="reversalTarget = null"
                            >Cancel</Button
                        >
                        <Button
                            variant="destructive"
                            :disabled="reversing"
                            @click="reverseAdjustment"
                        >
                            {{
                                reversing ? 'Reversing…' : 'Reverse adjustment'
                            }}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    </AppLayout>
</template>
