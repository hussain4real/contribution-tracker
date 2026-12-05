<script setup lang="ts">
import { index, store } from '@/actions/App/Http/Controllers/ExpenseController';
import ExpenseBudgetPreview from '@/components/ExpenseBudgetPreview.vue';
import HeadingSmall from '@/components/HeadingSmall.vue';
import InputError from '@/components/InputError.vue';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useFinancialRequestKey } from '@/composables/useFinancialRequestKey';
import { useNetworkStatus } from '@/composables/useNetworkStatus';
import { useOfflineQueue } from '@/composables/useOfflineQueue';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import type { BreadcrumbItem } from '@/types';
import { Form, Head } from '@inertiajs/vue3';
import { ref } from 'vue';
import { toast } from 'vue-sonner';

const props = defineProps<{
    categories: { id: number; name: string }[];
    idempotencyKey: string;
    idempotencyScope: string;
    aiDraft: { amount: number; description: string; spent_at: string } | null;
}>();
const {
    requestKey,
    unconfirmed,
    storageReady,
    storageError,
    options: expenseOptions,
    begin,
    rejected,
    renew,
    startNew,
} = useFinancialRequestKey(
    props.idempotencyKey,
    props.idempotencyScope,
    'expense',
);

const breadcrumbs: BreadcrumbItem[] = [
    {
        title: 'Expenses',
        href: index().url,
    },
    {
        title: 'Record Expense',
        href: '#',
    },
];

const expenseCategory = ref('');
const amount = ref<string>(props.aiDraft?.amount.toString() ?? '');
const description = ref<string>(props.aiDraft?.description ?? '');
const spentAt = ref<string>(
    props.aiDraft?.spent_at ?? new Date().toISOString().split('T')[0],
);
const { currency } = useCurrencyFormatter();
const { isOnline } = useNetworkStatus();
const { enqueue: enqueueOffline, drawerOpen: offlineDrawerOpen } =
    useOfflineQueue();
const offlineError = ref('');
const queuingOffline = ref(false);

async function queueOfflineExpense(): Promise<void> {
    offlineError.value = '';
    const parsedAmount = Number.parseInt(amount.value, 10);
    const trimmedDescription = description.value.trim();

    if (
        Number.isNaN(parsedAmount) ||
        parsedAmount < 1 ||
        trimmedDescription === '' ||
        !spentAt.value
    ) {
        offlineError.value =
            'Enter a valid whole-number amount, description, and date before queueing offline.';

        return;
    }

    const categoryName =
        props.categories.find(
            (category) => String(category.id) === expenseCategory.value,
        )?.name ?? 'Uncategorized';

    queuingOffline.value = true;

    try {
        await enqueueOffline(
            'expense',
            {
                expense_category_id: expenseCategory.value
                    ? Number.parseInt(expenseCategory.value, 10)
                    : null,
                amount: parsedAmount,
                description: trimmedDescription,
                spent_at: spentAt.value,
            },
            {
                title: trimmedDescription,
                subtitle: categoryName,
                amount: parsedAmount,
                date: spentAt.value,
                currency: currency.value,
            },
        );
        toast.success('Expense queued for offline sync.');
        expenseCategory.value = '';
        amount.value = '';
        description.value = '';
        spentAt.value = new Date().toISOString().split('T')[0];
        offlineDrawerOpen.value = true;
    } finally {
        queuingOffline.value = false;
    }
}
</script>

<template>
    <Head title="Record Expense" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="mx-auto w-full max-w-2xl space-y-6 p-4">
            <p
                v-if="aiDraft"
                role="status"
                class="rounded-lg border bg-muted p-3 text-sm"
            >
                AI draft — review these details before recording. Nothing has
                been recorded yet. To record another entry afterward, start from
                the list.
            </p>
            <HeadingSmall
                title="Record Expense"
                description="Record an expense from the family fund."
            />

            <Form
                :action="store()"
                :options="expenseOptions"
                :on-before="begin"
                @error="rejected"
                @success="
                    () => {
                        if (!aiDraft) renew();
                    }
                "
                class="space-y-6"
                #default="{
                    errors,
                    validate,
                    processing,
                    recentlySuccessful,
                    clearErrors,
                }"
            >
                <input
                    type="hidden"
                    name="idempotency_key"
                    :value="requestKey"
                />
                <p v-if="storageError" role="alert">{{ storageError }}</p>
                <p v-if="unconfirmed" role="alert">
                    We could not confirm whether the expense was recorded. Retry
                    with the same details, or check the expense list before
                    starting a new expense.
                </p>
                <div v-if="unconfirmed || errors.idempotency_key" role="alert">
                    <InputError :message="errors.idempotency_key" />
                    <Button
                        type="button"
                        variant="outline"
                        :disabled="processing"
                        @click="if (startNew()) clearErrors('idempotency_key');"
                        >Start a new expense</Button
                    >
                </div>
                <div class="grid gap-2">
                    <Label for="expense-category">Expense category</Label>
                    <select
                        id="expense-category"
                        v-model="expenseCategory"
                        name="expense_category_id"
                        class="min-h-11 w-full rounded-md border bg-background px-3"
                    >
                        <option value="">Uncategorized</option>
                        <option
                            v-for="category in categories"
                            :key="category.id"
                            :value="String(category.id)"
                        >
                            {{ category.name }}
                        </option>
                    </select>
                    <InputError :message="errors.expense_category_id" />
                </div>
                <!-- Amount Field -->
                <div class="grid gap-2">
                    <Label for="amount">Amount ({{ currency }})</Label>
                    <Input
                        id="amount"
                        type="number"
                        name="amount"
                        v-model="amount"
                        :placeholder="`Enter amount in ${currency}`"
                        required
                        min="1"
                        step="1"
                        @change="if (isOnline) validate('amount');"
                    />
                    <InputError :message="errors.amount" />
                </div>

                <!-- Description Field -->
                <div class="grid gap-2">
                    <Label for="description">Description</Label>
                    <Input
                        id="description"
                        type="text"
                        name="description"
                        v-model="description"
                        placeholder="e.g., Transport to meeting, Phone calls"
                        required
                        maxlength="1000"
                        @change="if (isOnline) validate('description');"
                    />
                    <InputError :message="errors.description" />
                </div>

                <!-- Date Field -->
                <div class="grid gap-2">
                    <Label for="spent_at">Date</Label>
                    <Input
                        id="spent_at"
                        type="date"
                        name="spent_at"
                        v-model="spentAt"
                        required
                    />
                    <InputError :message="errors.spent_at" />
                </div>

                <ExpenseBudgetPreview
                    :category="expenseCategory"
                    :amount="amount"
                    :date="spentAt"
                />
                <div
                    v-if="!isOnline"
                    class="rounded-lg border border-amber-300 bg-amber-50 p-3 text-xs text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-100"
                    role="status"
                >
                    You're offline. Expenses queued here will sync sequentially
                    once reconnected. Canonical balances do not change until
                    posted on the server.
                </div>
                <p
                    v-if="offlineError"
                    role="alert"
                    class="text-sm text-destructive"
                >
                    {{ offlineError }}
                </p>
                <!-- Submit Button -->
                <div class="flex items-center gap-4">
                    <Button
                        v-if="!isOnline"
                        type="button"
                        :disabled="queuingOffline"
                        data-test="queue-offline-expense-btn"
                        @click="queueOfflineExpense"
                    >
                        {{
                            queuingOffline
                                ? 'Queueing...'
                                : 'Queue Offline Expense'
                        }}
                    </Button>
                    <Button
                        v-else
                        type="submit"
                        :disabled="processing || !storageReady"
                    >
                        {{ processing ? 'Recording...' : 'Record Expense' }}
                    </Button>

                    <Transition
                        enter-active-class="transition ease-in-out"
                        enter-from-class="opacity-0"
                        leave-active-class="transition ease-in-out"
                        leave-to-class="opacity-0"
                    >
                        <p
                            v-show="recentlySuccessful"
                            class="text-sm text-green-600"
                        >
                            Expense recorded successfully.
                        </p>
                    </Transition>
                </div>
            </Form>
        </div>
    </AppLayout>
</template>
