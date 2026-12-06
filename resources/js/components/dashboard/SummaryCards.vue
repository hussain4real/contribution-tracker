<script setup lang="ts">
import { index as paymentsIndex } from '@/actions/App/Http/Controllers/PaymentController';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { useCurrencyFormatter } from '@/lib/currency';
import type { MonthlyBreakdown } from '@/types/dashboard';
import { Link } from '@inertiajs/vue3';
import {
    AlertTriangle,
    CheckCircle2,
    CircleDollarSign,
    Clock,
    Users,
} from '@lucide/vue';
import { ref } from 'vue';

defineProps<{
    totalMembers: number;
    totalExpected: number;
    totalCollected: number;
    currentMonthCollected: number;
    totalOutstanding: number;
    overdueCount: number;
    collectionRate: number;
    monthlyBreakdown: MonthlyBreakdown[];
    canRecordPayments: boolean;
}>();

const emit = defineEmits<{
    overdueClick: [];
}>();

const showBreakdownModal = ref(false);

const { formatCurrency } = useCurrencyFormatter();

function formatMonth(month: number, year: number): string {
    return new Date(year, month - 1).toLocaleDateString('en-NG', {
        month: 'short',
        year: 'numeric',
    });
}
</script>

<template>
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <!-- Total Members -->
        <div class="min-w-0 rounded-xl border border-border bg-card p-5">
            <div class="flex items-center gap-3">
                <div
                    class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-foreground"
                >
                    <Users class="size-5" aria-hidden="true" />
                </div>
                <div class="min-w-0 flex-1">
                    <p class="text-sm text-muted-foreground">Total Members</p>
                    <p
                        class="text-xl leading-tight font-semibold text-foreground tabular-nums xl:text-lg 2xl:text-2xl"
                    >
                        {{ totalMembers }}
                    </p>
                </div>
            </div>
        </div>

        <!-- Total Collected -->
        <button
            type="button"
            class="min-w-0 cursor-pointer rounded-xl border border-border bg-card p-5 text-left transition-all duration-200 hover:border-emerald-300 hover:shadow-sm active:scale-[0.98] dark:hover:border-emerald-700"
            @click="showBreakdownModal = true"
        >
            <div class="flex items-center gap-3">
                <div
                    class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300"
                >
                    <CircleDollarSign class="size-5" aria-hidden="true" />
                </div>
                <div class="min-w-0 flex-1">
                    <p class="text-sm text-muted-foreground">Total Collected</p>
                    <p
                        class="text-xl leading-tight font-semibold text-emerald-700 tabular-nums xl:text-lg 2xl:text-2xl dark:text-emerald-400"
                    >
                        {{ formatCurrency(totalCollected) }}
                    </p>
                    <p
                        class="mt-0.5 text-xs text-muted-foreground tabular-nums"
                    >
                        This month:
                        {{ formatCurrency(currentMonthCollected) }}
                    </p>
                </div>
            </div>
        </button>

        <!-- Outstanding -->
        <div class="min-w-0 rounded-xl border border-border bg-card p-5">
            <div class="flex items-center gap-3">
                <div
                    class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-amber-50 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300"
                >
                    <Clock class="size-5" aria-hidden="true" />
                </div>
                <div class="min-w-0 flex-1">
                    <p class="text-sm text-muted-foreground">Outstanding</p>
                    <p
                        class="text-xl leading-tight font-semibold text-amber-700 tabular-nums xl:text-lg 2xl:text-2xl dark:text-amber-400"
                    >
                        {{ formatCurrency(totalOutstanding) }}
                    </p>
                </div>
            </div>
        </div>

        <!-- Overdue Count -->
        <button
            type="button"
            :disabled="overdueCount === 0"
            class="min-w-0 rounded-xl border border-border bg-card p-5 text-left transition-all duration-200"
            :class="
                overdueCount > 0
                    ? 'cursor-pointer hover:border-red-300 hover:shadow-sm active:scale-[0.98] dark:hover:border-red-700'
                    : 'cursor-default'
            "
            @click="emit('overdueClick')"
        >
            <div class="flex items-center gap-3">
                <div
                    class="flex size-10 shrink-0 items-center justify-center rounded-lg"
                    :class="
                        overdueCount > 0
                            ? 'bg-red-50 text-red-700 dark:bg-red-950/60 dark:text-red-300'
                            : 'bg-muted text-muted-foreground'
                    "
                >
                    <AlertTriangle class="size-5" aria-hidden="true" />
                </div>
                <div class="min-w-0 flex-1">
                    <p class="text-sm text-muted-foreground">Overdue Members</p>
                    <p
                        class="text-xl leading-tight font-semibold tabular-nums xl:text-lg 2xl:text-2xl"
                        :class="
                            overdueCount > 0
                                ? 'text-red-700 dark:text-red-400'
                                : 'text-foreground'
                        "
                    >
                        {{ overdueCount }}
                    </p>
                </div>
            </div>
        </button>
    </div>

    <!-- Collection Rate Bar -->
    <div class="mt-4 rounded-xl border border-border bg-card p-6">
        <div class="flex items-center justify-between gap-3">
            <div>
                <h3 class="text-sm font-medium text-muted-foreground">
                    Collection Rate
                </h3>
                <p
                    class="mt-1 text-lg font-semibold text-foreground tabular-nums"
                >
                    {{ collectionRate }}%
                </p>
            </div>
            <Button v-if="canRecordPayments" as-child>
                <Link :href="paymentsIndex().url">Record Payment</Link>
            </Button>
        </div>
        <div
            role="progressbar"
            aria-label="Collection rate"
            :aria-valuenow="collectionRate"
            aria-valuemin="0"
            aria-valuemax="100"
            class="mt-3 h-3 overflow-hidden rounded-full bg-muted"
        >
            <div
                class="h-full rounded-full transition-all duration-500"
                :class="{
                    'bg-emerald-600 dark:bg-emerald-400': collectionRate >= 80,
                    'bg-amber-500': collectionRate >= 50 && collectionRate < 80,
                    'bg-red-600 dark:bg-red-400': collectionRate < 50,
                }"
                :style="{ width: `${collectionRate}%` }"
            />
        </div>
    </div>

    <!-- Monthly Breakdown Modal -->
    <Dialog v-model:open="showBreakdownModal">
        <DialogContent class="max-h-[80vh] sm:max-w-lg">
            <DialogHeader>
                <DialogTitle>Monthly Collection Breakdown</DialogTitle>
                <DialogDescription>
                    All-time total:
                    {{ formatCurrency(totalCollected) }}
                </DialogDescription>
            </DialogHeader>

            <div class="max-h-[60vh] overflow-y-auto">
                <table class="w-full text-left text-sm">
                    <thead class="sticky top-0 bg-white dark:bg-neutral-950">
                        <tr
                            class="border-b border-neutral-200 dark:border-neutral-700"
                        >
                            <th
                                class="px-3 py-2 font-medium text-neutral-600 dark:text-neutral-400"
                            >
                                Month
                            </th>
                            <th
                                class="px-3 py-2 text-right font-medium text-neutral-600 dark:text-neutral-400"
                            >
                                Expected
                            </th>
                            <th
                                class="px-3 py-2 text-right font-medium text-neutral-600 dark:text-neutral-400"
                            >
                                Collected
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="row in monthlyBreakdown"
                            :key="row.period"
                            class="border-b border-neutral-100 dark:border-neutral-800"
                        >
                            <td
                                class="px-3 py-2 text-neutral-900 dark:text-neutral-100"
                            >
                                {{ formatMonth(row.month, row.year) }}
                            </td>
                            <td
                                class="px-3 py-2 text-right text-muted-foreground tabular-nums"
                            >
                                {{ formatCurrency(row.expected) }}
                            </td>
                            <td
                                class="px-3 py-2 text-right font-medium tabular-nums"
                                :class="
                                    row.collected >= row.expected
                                        ? 'text-emerald-700 dark:text-emerald-400'
                                        : 'text-amber-700 dark:text-amber-400'
                                "
                            >
                                <span
                                    class="inline-flex items-center justify-end gap-1"
                                >
                                    <CheckCircle2
                                        v-if="row.collected >= row.expected"
                                        class="size-3.5 shrink-0"
                                        aria-hidden="true"
                                    />
                                    <Clock
                                        v-else
                                        class="size-3.5 shrink-0"
                                        aria-hidden="true"
                                    />
                                    {{ formatCurrency(row.collected) }}
                                </span>
                            </td>
                        </tr>
                    </tbody>
                </table>

                <div
                    v-if="monthlyBreakdown.length === 0"
                    class="py-8 text-center text-sm text-neutral-500 dark:text-neutral-400"
                >
                    No collection data available yet.
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
