<script setup lang="ts">
import { show as showContribution } from '@/actions/App/Http/Controllers/ContributionController';
import { create as createPayment } from '@/actions/App/Http/Controllers/PaymentController';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Skeleton } from '@/components/ui/skeleton';
import { useCurrencyFormatter } from '@/lib/currency';
import { Link } from '@inertiajs/vue3';
import { AlertTriangle } from '@lucide/vue';

export interface OverdueMember {
    id: number;
    name: string;
    category: string | null;
    category_label: string | null;
    month: number;
    year: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    contribution_id: number;
}

export type OverdueContent =
    | { kind: 'loading' }
    | { kind: 'failed' }
    | { kind: 'ready'; members: OverdueMember[] };

defineProps<{ content: OverdueContent }>();
defineEmits<{ retry: [] }>();

const isOpen = defineModel<boolean>('isOpen');

const { formatCurrency } = useCurrencyFormatter();

function formatMonth(month: number, year: number): string {
    return new Date(year, month - 1).toLocaleDateString('en-NG', {
        month: 'short',
        year: 'numeric',
    });
}

function formatCategory(category: string | null): string {
    if (!category) {
        return 'Contribution';
    }

    return category.charAt(0).toUpperCase() + category.slice(1);
}
</script>

<template>
    <Dialog v-model:open="isOpen">
        <DialogContent class="sm:max-w-xl">
            <DialogHeader>
                <DialogTitle class="flex items-center gap-2">
                    <span
                        class="flex h-8 w-8 items-center justify-center rounded-lg bg-red-50 text-red-700 dark:bg-red-950/60 dark:text-red-300"
                    >
                        <AlertTriangle class="h-4 w-4" aria-hidden="true" />
                    </span>
                    Overdue Members
                </DialogTitle>
                <DialogDescription>
                    <template v-if="content.kind === 'ready'">
                        {{ content.members.length }} overdue
                        {{
                            content.members.length === 1
                                ? 'contribution'
                                : 'contributions'
                        }}
                        requiring attention.
                    </template>
                    <template v-else
                        >Review contributions past their due date.</template
                    >
                </DialogDescription>
            </DialogHeader>

            <div class="max-h-[60vh] overflow-y-auto">
                <div
                    v-if="content.kind === 'loading'"
                    role="status"
                    class="flex flex-col gap-3"
                >
                    <span class="sr-only">Loading overdue contributions…</span>
                    <Skeleton v-for="row in 3" :key="row" class="h-20 w-full" />
                </div>
                <div
                    v-else-if="content.kind === 'failed'"
                    role="alert"
                    class="flex flex-col items-center gap-3 py-8"
                >
                    <p>Could not load overdue contributions.</p>
                    <Button variant="outline" @click="$emit('retry')"
                        >Try again</Button
                    >
                </div>
                <template v-else>
                    <div
                        v-if="content.members.length === 0"
                        class="py-8 text-center text-neutral-500 dark:text-neutral-400"
                    >
                        No overdue contributions. Great job!
                    </div>

                    <div v-else class="flex flex-col gap-3">
                        <div
                            v-for="member in content.members"
                            :key="`${member.id}-${member.month}-${member.year}`"
                            class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border p-4 transition-colors hover:bg-muted/40"
                        >
                            <div class="flex flex-col gap-1.5">
                                <div class="flex items-center gap-2">
                                    <Link
                                        :href="
                                            showContribution({
                                                contribution:
                                                    member.contribution_id,
                                            }).url
                                        "
                                        class="font-medium text-foreground hover:text-primary hover:underline"
                                    >
                                        {{ member.name }}
                                    </Link>
                                    <span
                                        v-if="
                                            member.category_label ||
                                            member.category
                                        "
                                        class="rounded-full border border-border bg-muted px-2 py-0.5 text-xs font-medium text-foreground"
                                    >
                                        {{
                                            member.category_label ??
                                            formatCategory(member.category)
                                        }}
                                    </span>
                                </div>
                                <div
                                    class="flex items-center gap-2 text-xs text-muted-foreground"
                                >
                                    <span>{{
                                        formatMonth(member.month, member.year)
                                    }}</span>
                                    <span>&middot;</span>
                                    <StatusBadge status="overdue" />
                                </div>
                            </div>

                            <div class="flex items-center gap-3">
                                <div class="flex flex-col items-end gap-0.5">
                                    <span
                                        class="text-sm font-semibold text-red-700 tabular-nums dark:text-red-400"
                                    >
                                        {{ formatCurrency(member.balance) }}
                                    </span>
                                    <span
                                        v-if="member.total_paid > 0"
                                        class="text-xs text-muted-foreground tabular-nums"
                                    >
                                        {{ formatCurrency(member.total_paid) }}
                                        paid
                                    </span>
                                </div>
                                <div class="flex items-center gap-1.5">
                                    <Button
                                        size="sm"
                                        variant="outline"
                                        as-child
                                    >
                                        <Link
                                            :href="
                                                showContribution({
                                                    contribution:
                                                        member.contribution_id,
                                                }).url
                                            "
                                        >
                                            Remind
                                        </Link>
                                    </Button>
                                    <Button size="sm" as-child>
                                        <Link
                                            :href="
                                                createPayment({
                                                    member: member.id,
                                                }).url
                                            "
                                        >
                                            Pay
                                        </Link>
                                    </Button>
                                </div>
                            </div>
                        </div>
                    </div>
                </template>
            </div>
        </DialogContent>
    </Dialog>
</template>
