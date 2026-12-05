<script setup lang="ts">
import {
    decide,
    index,
    pay,
    store,
    submitDraft,
} from '@/actions/App/Http/Controllers/ExpenseRequestController';
import ExpenseBudgetNotice, {
    type BudgetAdvisory,
} from '@/components/ExpenseBudgetNotice.vue';
import ExpenseBudgetPreview from '@/components/ExpenseBudgetPreview.vue';
import ExpenseDocuments from '@/components/ExpenseDocuments.vue';
import ExpenseSubNav from '@/components/expenses/ExpenseSubNav.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFinancialRequestKey } from '@/composables/useFinancialRequestKey';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { Head, Link, router, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
interface ExpenseRequest {
    category: string;
    budget_advisory: BudgetAdvisory | null;
    id: number;
    amount: number;
    description: string;
    spent_at: string;
    requester: string;
    status: string;
    required: number;
    approved: number;
    can_decide: boolean;
    can_pay: boolean;
    can_submit_draft: boolean;
    expense_id: number | null;
    is_reversed: boolean;
    decisions: { by: string; decision: string; reason: string | null }[];
    documents: { id: number; filename: string }[];
}
const props = defineProps<{
    requests: {
        data: ExpenseRequest[];
        prev_page_url: string | null;
        next_page_url: string | null;
    };
    categories: { id: number; name: string }[];
    can_submit: boolean;
    can_manage_templates: boolean;
    idempotencyKey: string;
    idempotencyScope: string;
}>();
const { formatCurrency } = useCurrencyFormatter();
const key = useFinancialRequestKey(
    props.idempotencyKey,
    props.idempotencyScope,
    'expense request',
);
const form = useForm({
    expense_category_id: '',
    amount: '',
    description: '',
    spent_at: new Date().toLocaleDateString('en-CA'),
    idempotency_key: '',
});
const reasons = ref<Record<number, string>>({});
const error = ref('');
const processing = ref(false);
function submit() {
    if (!key.begin()) return;
    form.idempotency_key = key.requestKey.value;
    form.post(store().url, {
        ...key.options,
        preserveScroll: true,
        onError: () => key.rejected(),
        onSuccess: () => {
            key.renew();
            form.reset();
        },
    });
}
function requestAction(url: string, data: Record<string, string | null> = {}) {
    router.post(url, data, {
        preserveScroll: true,
        onStart: () => {
            processing.value = true;
            error.value = '';
        },
        onError: (errors) => {
            error.value = Object.values(errors).join(' ');
        },
        onFinish: () => {
            processing.value = false;
        },
    });
}
function decision(request: ExpenseRequest, value: 'approved' | 'rejected') {
    requestAction(decide({ expense_request: request.id }).url, {
        decision: value,
        reason: value === 'rejected' ? (reasons.value[request.id] ?? '') : null,
    });
}
function recordPayment(request: ExpenseRequest) {
    if (
        !window.confirm(
            'Record ' +
                formatCurrency(request.amount) +
                ' as paid? This will reduce the family balance.',
        )
    )
        return;
    requestAction(pay({ expense_request: request.id }).url);
}
function requestStatusClass(status: string): string {
    switch (status) {
        case 'approved':
        case 'paid':
            return 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800/60 dark:bg-emerald-950/60 dark:text-emerald-300';
        case 'rejected':
            return 'border-red-200 bg-red-50 text-red-800 dark:border-red-800/60 dark:bg-red-950/60 dark:text-red-300';
        case 'submitted':
        case 'pending':
            return 'border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-800/60 dark:bg-amber-950/60 dark:text-amber-300';
        default:
            return 'border-border bg-muted text-muted-foreground';
    }
}
</script>
<template>
    <Head title="Expense requests" />
    <AppLayout
        :breadcrumbs="[{ title: 'Expense requests', href: index().url }]"
    >
        <div class="mx-auto w-full max-w-4xl space-y-6 p-4 md:p-6">
            <header>
                <h1 class="text-2xl font-semibold">Expense requests</h1>
            </header>
            <ExpenseSubNav
                current="requests"
                :show-templates="can_manage_templates"
            />
            <p class="text-muted-foreground">
                Requests and approvals do not change the balance. Record payment
                after approval when the money has been spent.
            </p>
            <form
                v-if="can_submit"
                class="grid gap-3 rounded-xl border border-border bg-card p-4"
                @submit.prevent="submit"
            >
                <h2 class="text-lg font-semibold">Submit an expense request</h2>
                <label class="grid gap-1 text-sm font-medium"
                    >Expense category<select
                        v-model="form.expense_category_id"
                        class="block min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    >
                        <option value="">Uncategorized</option>
                        <option
                            v-for="category in categories"
                            :key="category.id"
                            :value="String(category.id)"
                        >
                            {{ category.name }}
                        </option>
                    </select></label
                >
                <label class="grid gap-1 text-sm font-medium"
                    >Amount<input
                        v-model="form.amount"
                        type="number"
                        min="1"
                        step="1"
                        required
                        class="block min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm tabular-nums focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                /></label>
                <label class="grid gap-1 text-sm font-medium"
                    >Description<input
                        v-model="form.description"
                        maxlength="1000"
                        required
                        class="block min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                /></label>
                <label class="grid gap-1 text-sm font-medium"
                    >Expense date<input
                        v-model="form.spent_at"
                        type="date"
                        required
                        class="block min-h-11 rounded-md border border-input bg-background px-3 text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                /></label>
                <ExpenseBudgetPreview
                    :category="form.expense_category_id"
                    :amount="form.amount"
                    :date="form.spent_at"
                />
                <p
                    v-for="message in form.errors"
                    :key="message"
                    role="alert"
                    class="text-sm text-destructive"
                >
                    {{ message }}
                </p>
                <p v-if="key.storageError.value" role="alert">
                    {{ key.storageError.value }}
                </p>
                <p v-if="key.unconfirmed.value" role="status">
                    A submission may already have succeeded. Check the requests
                    below before retrying.
                </p>
                <div class="flex flex-wrap gap-2">
                    <Button
                        type="submit"
                        :disabled="form.processing || !key.storageReady.value"
                        class="min-h-11"
                    >
                        {{ form.processing ? 'Submitting…' : 'Submit request' }}
                    </Button>
                    <Button
                        v-if="
                            key.unconfirmed.value || form.errors.idempotency_key
                        "
                        type="button"
                        variant="outline"
                        class="min-h-11"
                        @click="key.startNew()"
                    >
                        Start a new request
                    </Button>
                </div>
            </form>
            <p v-else class="text-sm text-muted-foreground">
                Submitting new requests requires an active Organization plan.
                Existing requests can still be reviewed.
            </p>
            <p v-if="error" role="alert" class="text-destructive">
                {{ error }}
            </p>
            <p
                v-if="!requests.data.length"
                class="text-sm text-muted-foreground"
            >
                No expense requests yet.
            </p>
            <article
                v-for="request in requests.data"
                :key="request.id"
                class="space-y-3 rounded-xl border border-border bg-card p-4"
            >
                <div class="flex flex-wrap items-start justify-between gap-2">
                    <div>
                        <h2 class="text-lg font-semibold tabular-nums">
                            {{ request.description }} ·
                            {{ formatCurrency(request.amount) }}
                        </h2>
                        <p class="text-sm text-muted-foreground">
                            {{ request.category }}
                        </p>
                    </div>
                    <Badge
                        variant="outline"
                        :class="[
                            'capitalize',
                            requestStatusClass(request.status),
                        ]"
                    >
                        {{ request.status }}
                    </Badge>
                </div>
                <ExpenseBudgetNotice :advisory="request.budget_advisory" />
                <p class="text-sm text-muted-foreground">
                    {{ request.requester }} · {{ request.spent_at }}
                    <span
                        v-if="request.is_reversed"
                        class="font-medium text-amber-700 dark:text-amber-400"
                    >
                        · Payment reversed
                    </span>
                </p>
                <p
                    v-if="request.status !== 'draft'"
                    class="text-sm tabular-nums"
                >
                    {{ request.approved }} of {{ request.required }} independent
                    approvals
                </p>
                <Button
                    v-if="request.can_submit_draft"
                    type="button"
                    variant="outline"
                    class="min-h-11"
                    :disabled="processing"
                    :aria-label="`Submit expense draft ${request.id}`"
                    @click="
                        requestAction(
                            submitDraft({ expense_request: request.id }).url,
                        )
                    "
                >
                    Submit draft
                </Button>
                <ul v-if="request.decisions.length" class="space-y-1 text-sm">
                    <li v-for="(entry, i) in request.decisions" :key="i">
                        {{ entry.by }} · {{ entry.decision
                        }}{{ entry.reason ? ' · ' + entry.reason : '' }}
                    </li>
                </ul>
                <div
                    v-if="request.can_decide"
                    class="space-y-2 rounded-lg border border-border bg-muted/30 p-3"
                >
                    <div class="flex flex-wrap gap-2">
                        <Button
                            type="button"
                            class="min-h-11"
                            :disabled="processing"
                            :aria-label="
                                'Approve expense request ' + request.id
                            "
                            @click="decision(request, 'approved')"
                        >
                            Approve request #{{ request.id }}
                        </Button>
                    </div>
                    <label class="block text-sm font-medium"
                        >Reason for rejection<input
                            v-model="reasons[request.id]"
                            maxlength="1000"
                            class="mt-1 block min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <Button
                        type="button"
                        variant="destructive"
                        class="min-h-11"
                        :disabled="processing || !reasons[request.id]?.trim()"
                        @click="decision(request, 'rejected')"
                    >
                        Reject request #{{ request.id }}
                    </Button>
                </div>
                <Button
                    v-if="request.can_pay"
                    type="button"
                    class="min-h-11"
                    :disabled="processing"
                    :aria-label="
                        'Record payment for expense request ' + request.id
                    "
                    @click="recordPayment(request)"
                >
                    Record payment for request #{{ request.id }}
                </Button>
                <p v-if="request.expense_id">
                    Posted expense #{{ request.expense_id }}
                </p>
                <ExpenseDocuments
                    :request-id="request.id"
                    :documents="request.documents"
                    :can-upload="true"
                />
            </article>
            <nav class="flex gap-4" aria-label="Expense request pages">
                <Link
                    v-if="requests.prev_page_url"
                    :href="requests.prev_page_url"
                    class="inline-flex min-h-11 items-center underline"
                    >Previous requests</Link
                >
                <Link
                    v-if="requests.next_page_url"
                    :href="requests.next_page_url"
                    class="inline-flex min-h-11 items-center underline"
                    >Next requests</Link
                >
            </nav>
        </div>
    </AppLayout>
</template>
