<script setup lang="ts">
import {
    create as createExpense,
    index,
} from '@/actions/App/Http/Controllers/ExpenseController';
import ExpenseReversalController from '@/actions/App/Http/Controllers/ExpenseReversalController';
import BranchFilterSelect from '@/components/BranchFilterSelect.vue';
import ExpenseDocuments from '@/components/ExpenseDocuments.vue';
import ExpenseSubNav from '@/components/expenses/ExpenseSubNav.vue';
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
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { type BreadcrumbItem } from '@/types';
import { Head, Link, router } from '@inertiajs/vue3';
import { Plus, Receipt, RotateCcw } from '@lucide/vue';
import { ref } from 'vue';

interface ExpenseItem {
    documents: { id: number; filename: string }[];
    can_upload: boolean;
    id: number;
    amount: number;
    description: string;
    category: string;
    spent_at: string;
    recorded_by: string | null;
    created_at: string;
    is_reversed: boolean;
    reversal_reason: string | null;
    can_reverse: boolean;
}

interface PaginatedExpenses {
    data: ExpenseItem[];
    links: Array<{ url: string | null; label: string; active: boolean }>;
    current_page: number;
    last_page: number;
}

interface Props {
    expenses?: PaginatedExpenses;
    can_create?: boolean;
    can_manage_templates?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
    can_manage_templates: false,
});

const breadcrumbs: BreadcrumbItem[] = [
    {
        title: 'Expenses',
        href: index().url,
    },
];

const { formatCurrency } = useCurrencyFormatter();

function formatDate(date: string): string {
    return new Date(date).toLocaleDateString('en-NG', {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
    });
}

const reversalTarget = ref<ExpenseItem | null>(null);
const reversalReason = ref('');
const reversalError = ref('');
const reversing = ref(false);

function openReversal(expense: ExpenseItem): void {
    reversalTarget.value = expense;
    reversalReason.value = '';
    reversalError.value = '';
}

function reverseExpense(): void {
    if (!reversalTarget.value || reversalReason.value.trim().length < 5) {
        reversalError.value = 'Enter a reason of at least 5 characters.';
        return;
    }

    reversing.value = true;
    router.post(
        ExpenseReversalController({ expense: reversalTarget.value.id }).url,
        { reason: reversalReason.value },
        {
            preserveScroll: true,
            onSuccess: () => (reversalTarget.value = null),
            onError: (errors) => {
                reversalError.value =
                    errors.reason ?? 'Unable to reverse this expense.';
            },
            onFinish: () => (reversing.value = false),
        },
    );
}
</script>

<template>
    <Head title="Expenses" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <!-- Header -->
            <div
                class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
            >
                <div class="flex items-center gap-3">
                    <Receipt class="h-6 w-6 text-muted-foreground" />
                    <h1
                        class="text-xl font-semibold text-foreground sm:text-2xl"
                    >
                        Expenses
                    </h1>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                    <BranchFilterSelect />
                    <Button v-if="can_create" size="sm" as-child>
                        <Link :href="createExpense().url">
                            <Plus class="mr-2 h-4 w-4" />
                            Record Expense
                        </Link>
                    </Button>
                </div>
            </div>

            <ExpenseSubNav
                v-if="can_create"
                current="index"
                :show-templates="props.can_manage_templates"
            />

            <!-- Expenses Table -->
            <div class="rounded-xl border border-border bg-card">
                <div v-if="!expenses?.data?.length" class="p-6 text-center">
                    <p class="text-muted-foreground">
                        No expenses recorded yet.
                    </p>
                </div>

                <div
                    v-if="expenses?.data?.length"
                    class="divide-y divide-border md:hidden"
                >
                    <div
                        v-for="expense in expenses.data"
                        :key="expense.id"
                        class="p-4"
                        :class="{ 'opacity-60': expense.is_reversed }"
                    >
                        <div class="flex items-start justify-between gap-3">
                            <div class="min-w-0">
                                <p class="font-medium text-foreground">
                                    {{ expense.description }} ·
                                    {{ expense.category }}
                                </p>
                                <p class="mt-1 text-xs text-muted-foreground">
                                    {{ formatDate(expense.spent_at) }}
                                    <template v-if="expense.recorded_by">
                                        &middot; {{ expense.recorded_by }}
                                    </template>
                                </p>
                                <p
                                    v-if="expense.is_reversed"
                                    class="mt-1 text-xs font-medium text-amber-700 dark:text-amber-400"
                                >
                                    Reversed — {{ expense.reversal_reason }}
                                </p>
                            </div>
                            <p
                                class="shrink-0 font-semibold text-red-700 tabular-nums dark:text-red-400"
                            >
                                -{{ formatCurrency(expense.amount) }}
                            </p>
                        </div>
                        <div
                            v-if="expense.can_reverse"
                            class="mt-3 flex justify-end"
                        >
                            <Button
                                variant="ghost"
                                size="sm"
                                @click="openReversal(expense)"
                                class="text-red-700 hover:text-red-800 dark:text-red-400 dark:hover:text-red-300"
                            >
                                <RotateCcw class="mr-2 h-4 w-4" />
                                Reverse
                            </Button>
                        </div>
                    </div>
                </div>

                <div
                    v-if="expenses?.data?.length"
                    class="hidden overflow-x-auto md:block"
                >
                    <table class="w-full text-left text-sm">
                        <thead>
                            <tr class="border-b border-border">
                                <th
                                    class="px-4 py-3 font-medium text-muted-foreground sm:px-6"
                                >
                                    Date
                                </th>
                                <th
                                    class="px-4 py-3 font-medium text-muted-foreground sm:px-6"
                                >
                                    Description
                                </th>
                                <th
                                    class="px-4 py-3 text-right font-medium text-muted-foreground sm:px-6"
                                >
                                    Amount
                                </th>
                                <th
                                    class="hidden px-6 py-3 font-medium text-muted-foreground md:table-cell"
                                >
                                    Recorded By
                                </th>
                                <th
                                    class="px-4 py-3 font-medium text-muted-foreground sm:px-6"
                                ></th>
                            </tr>
                        </thead>
                        <tbody class="divide-y divide-border">
                            <tr
                                v-for="expense in expenses.data"
                                :key="expense.id"
                                class="hover:bg-muted/40"
                                :class="{ 'opacity-60': expense.is_reversed }"
                            >
                                <td class="px-4 py-4 text-foreground sm:px-6">
                                    {{ formatDate(expense.spent_at) }}
                                </td>
                                <td
                                    class="max-w-[160px] px-4 py-4 text-muted-foreground sm:max-w-xs sm:px-6"
                                >
                                    <div class="flex items-center gap-2">
                                        <span class="min-w-0 truncate">
                                            <span class="text-foreground">{{
                                                expense.description
                                            }}</span>
                                            · {{ expense.category }}
                                        </span>
                                        <span
                                            v-if="expense.is_reversed"
                                            class="shrink-0 rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-800 dark:bg-amber-950/60 dark:text-amber-300"
                                            >Reversed</span
                                        >
                                    </div>
                                </td>
                                <td
                                    class="px-4 py-4 text-right font-medium text-red-700 tabular-nums sm:px-6 dark:text-red-400"
                                >
                                    -{{ formatCurrency(expense.amount) }}
                                </td>
                                <td
                                    class="hidden px-6 py-4 text-muted-foreground md:table-cell"
                                >
                                    {{ expense.recorded_by ?? 'System' }}
                                </td>
                                <td class="px-4 py-4 text-right sm:px-6">
                                    <Button
                                        v-if="expense.can_reverse"
                                        variant="ghost"
                                        size="sm"
                                        aria-label="Reverse expense"
                                        @click="openReversal(expense)"
                                        class="text-red-700 hover:text-red-800 dark:text-red-400 dark:hover:text-red-300"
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
                    v-if="expenses && expenses.last_page > 1"
                    class="flex items-center justify-center gap-2 border-t border-border px-6 py-4"
                >
                    <template v-for="link in expenses.links" :key="link.label">
                        <Link
                            v-if="link.url"
                            :href="link.url"
                            class="rounded-md px-3 py-1 text-sm"
                            :class="
                                link.active
                                    ? 'bg-primary text-primary-foreground'
                                    : 'text-muted-foreground hover:bg-muted'
                            "
                        >
                            <span v-html="link.label" />
                        </Link>
                        <span
                            v-else
                            class="px-3 py-1 text-sm text-muted-foreground/60"
                            v-html="link.label"
                        />
                    </template>
                </div>
            </div>

            <!-- Supporting Receipts & Documents (moved below table) -->
            <section
                v-if="expenses?.data.some((item) => item.can_upload)"
                class="space-y-2 rounded-xl border border-border bg-card p-4"
            >
                <h2 class="text-sm font-semibold text-foreground">
                    Supporting documents
                </h2>
                <details
                    v-for="expense in expenses?.data.filter(
                        (item) => item.can_upload,
                    )"
                    :key="'documents-' + expense.id"
                    class="rounded-lg border border-border p-3"
                >
                    <summary class="cursor-pointer py-1.5 text-sm font-medium">
                        Documents for {{ expense.description }} ·
                        {{ expense.category }} ·
                        {{ formatDate(expense.spent_at) }}
                    </summary>
                    <ExpenseDocuments
                        :expense-id="expense.id"
                        :documents="expense.documents"
                        :can-upload="expense.can_upload"
                    />
                </details>
            </section>

            <Dialog
                :open="reversalTarget !== null"
                @update:open="(open) => !open && (reversalTarget = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Reverse expense</DialogTitle>
                        <DialogDescription>
                            This keeps the original entry in the audit trail and
                            removes it from the effective family balance.
                        </DialogDescription>
                    </DialogHeader>
                    <div class="grid gap-2">
                        <Label for="expense-reversal-reason">Reason</Label>
                        <textarea
                            id="expense-reversal-reason"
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
                            @click="reverseExpense"
                        >
                            {{ reversing ? 'Reversing…' : 'Reverse expense' }}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    </AppLayout>
</template>
