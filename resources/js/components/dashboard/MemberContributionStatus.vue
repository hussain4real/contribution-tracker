<script setup lang="ts">
import { show as showContribution } from '@/actions/App/Http/Controllers/ContributionController';
import { create as createPayment } from '@/actions/App/Http/Controllers/PaymentController';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import type { PaymentStatus } from '@/types/dashboard';
import { Link } from '@inertiajs/vue3';

interface Member {
    id: number;
    name: string;
    category: string | null;
    category_label: string | null;
    expected_amount: number;
    total_paid: number;
    current_month_status: PaymentStatus;
    current_month_balance: number;
    accrued_balance: number;
    contribution_id: number;
}

defineProps<{
    member: Member;
    canRecordPayments: boolean;
}>();

const { formatCurrency } = useCurrencyFormatter();

// Format category label
function formatCategory(category: string | null): string {
    if (!category) {
        return 'Contribution';
    }

    return category.charAt(0).toUpperCase() + category.slice(1);
}
</script>

<template>
    <tr
        class="border-b border-neutral-100 transition hover:bg-neutral-50 dark:border-neutral-800 dark:hover:bg-neutral-800/50"
    >
        <td class="px-3 py-3 sm:px-4">
            <Link
                :href="
                    showContribution({ contribution: member.contribution_id })
                        .url
                "
                class="font-medium text-neutral-900 hover:text-blue-600 dark:text-neutral-100 dark:hover:text-blue-400"
            >
                {{ member.name }}
            </Link>
        </td>
        <td class="hidden px-3 py-3 sm:table-cell sm:px-4">
            <span
                class="inline-flex items-center rounded-full border border-border bg-muted px-2.5 py-0.5 text-xs font-medium text-foreground"
            >
                {{ member.category_label ?? formatCategory(member.category) }}
            </span>
        </td>
        <td class="px-3 py-3 sm:px-4">
            <StatusBadge :status="member.current_month_status" />
        </td>
        <td class="px-3 py-3 text-right sm:px-4">
            <span
                class="font-medium tabular-nums"
                :class="{
                    'text-foreground': member.accrued_balance === 0,
                    'text-amber-700 dark:text-amber-400':
                        member.accrued_balance > 0 &&
                        member.current_month_status !== 'overdue',
                    'text-red-700 dark:text-red-400':
                        member.current_month_status === 'overdue',
                }"
            >
                {{
                    member.accrued_balance > 0
                        ? formatCurrency(member.accrued_balance)
                        : '-'
                }}
            </span>
            <Link
                v-if="canRecordPayments && member.accrued_balance > 0"
                :href="createPayment({ member: member.id }).url"
                class="ml-2 text-xs font-medium text-primary hover:underline"
            >
                Pay
            </Link>
        </td>
    </tr>
</template>
