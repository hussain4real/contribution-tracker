<script setup lang="ts">
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetFooter,
    SheetHeader,
    SheetTitle,
} from '@/components/ui/sheet';
import { useNetworkStatus } from '@/composables/useNetworkStatus';
import { useOfflineQueue } from '@/composables/useOfflineQueue';
import { formatCurrencyAmount, useCurrencyFormatter } from '@/lib/currency';
import type {
    OfflineMutationType,
    OfflineQueueItem,
} from '@/lib/offlineStorage';
import {
    AlertTriangle,
    CheckCircle2,
    Clock,
    Pencil,
    RefreshCw,
    Trash2,
} from '@lucide/vue';
import { reactive, ref } from 'vue';

const { isOnline } = useNetworkStatus();
const { formatCurrency } = useCurrencyFormatter({
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
});
const {
    items,
    pendingCount,
    conflictCount,
    completedItems,
    pendingTotals,
    isSyncing,
    drawerOpen,
    syncQueue,
    retryItem,
    editAndRetryItem,
    discardItem,
    clearCompletedItems,
} = useOfflineQueue();

const editingId = ref<string | null>(null);
const editForm = reactive<{
    amount: string;
    date: string;
    descriptionOrNotes: string;
    reference: string;
}>({
    amount: '',
    date: '',
    descriptionOrNotes: '',
    reference: '',
});

function typeLabel(type: OfflineMutationType): string {
    switch (type) {
        case 'manual_payment':
            return 'Manual Payment';
        case 'expense':
            return 'Expense';
        case 'expense_request':
            return 'Expense Request';
        case 'fund_adjustment':
            return 'Fund Adjustment';
    }
}

function statusBadgeVariant(
    status: OfflineQueueItem['status'],
): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (status) {
        case 'completed':
            return 'default';
        case 'conflict':
            return 'destructive';
        case 'syncing':
            return 'secondary';
        default:
            return 'outline';
    }
}

function beginEdit(item: OfflineQueueItem): void {
    editingId.value = item.client_request_id;
    editForm.amount = String(item.payload.amount ?? item.summary.amount ?? '');
    editForm.date = String(
        item.payload.paid_at ??
            item.payload.spent_at ??
            item.payload.recorded_at ??
            item.summary.date ??
            '',
    );
    editForm.descriptionOrNotes = String(
        item.payload.description ?? item.payload.notes ?? '',
    );
    editForm.reference = String(item.payload.reference ?? '');
}

function cancelEdit(): void {
    editingId.value = null;
}

async function saveAndRetry(item: OfflineQueueItem): Promise<void> {
    const parsedAmount = Number.parseInt(editForm.amount, 10);
    const updatedPayload: Record<string, unknown> = {
        ...item.payload,
        amount: Number.isNaN(parsedAmount) ? item.summary.amount : parsedAmount,
    };

    if (item.type === 'manual_payment') {
        updatedPayload.paid_at = editForm.date;
        updatedPayload.notes = editForm.descriptionOrNotes.trim() || null;
        updatedPayload.reference = editForm.reference.trim() || null;
    } else if (item.type === 'expense' || item.type === 'expense_request') {
        updatedPayload.spent_at = editForm.date;
        updatedPayload.description = editForm.descriptionOrNotes.trim();
    } else if (item.type === 'fund_adjustment') {
        updatedPayload.recorded_at = editForm.date;
        updatedPayload.description = editForm.descriptionOrNotes.trim();
    }

    const updatedSummary = {
        ...item.summary,
        amount: Number.isNaN(parsedAmount) ? item.summary.amount : parsedAmount,
        date: editForm.date,
        title:
            item.type === 'manual_payment'
                ? item.summary.title
                : editForm.descriptionOrNotes.trim() || item.summary.title,
    };

    editingId.value = null;
    await editAndRetryItem(
        item.client_request_id,
        updatedPayload,
        updatedSummary,
    );
}
</script>

<template>
    <Sheet v-model:open="drawerOpen">
        <SheetContent
            side="right"
            class="flex w-full flex-col gap-4 overflow-y-auto sm:max-w-lg"
            data-test="offline-queue-drawer"
        >
            <SheetHeader>
                <SheetTitle>Offline Entry Queue</SheetTitle>
                <SheetDescription>
                    Manual payments, expenses, expense requests, and fund
                    adjustments queued offline are synced sequentially once
                    connected.
                </SheetDescription>
            </SheetHeader>

            <!-- Separate Pending Totals (never alters canonical balances) -->
            <div
                class="rounded-xl border border-amber-300/70 bg-amber-50/70 p-3.5 text-xs dark:border-amber-800/60 dark:bg-amber-950/30"
                data-test="offline-pending-totals"
            >
                <p class="font-semibold text-amber-950 dark:text-amber-100">
                    Pending Offline Totals (not yet posted)
                </p>
                <p class="mt-0.5 text-amber-800/90 dark:text-amber-200/80">
                    Canonical family balances exclude these entries until
                    confirmed by the server.
                </p>
                <div class="mt-2.5 grid grid-cols-2 gap-2 text-xs">
                    <div class="rounded-lg bg-background/80 px-2.5 py-1.5">
                        <span class="text-muted-foreground">Payments</span>
                        <div class="font-semibold text-foreground tabular-nums">
                            {{ formatCurrency(pendingTotals.payments) }}
                        </div>
                    </div>
                    <div class="rounded-lg bg-background/80 px-2.5 py-1.5">
                        <span class="text-muted-foreground">Expenses</span>
                        <div class="font-semibold text-foreground tabular-nums">
                            {{ formatCurrency(pendingTotals.expenses) }}
                        </div>
                    </div>
                    <div class="rounded-lg bg-background/80 px-2.5 py-1.5">
                        <span class="text-muted-foreground">Requests</span>
                        <div class="font-semibold text-foreground tabular-nums">
                            {{ formatCurrency(pendingTotals.expenseRequests) }}
                        </div>
                    </div>
                    <div class="rounded-lg bg-background/80 px-2.5 py-1.5">
                        <span class="text-muted-foreground">Adjustments</span>
                        <div class="font-semibold text-foreground tabular-nums">
                            {{ formatCurrency(pendingTotals.adjustments) }}
                        </div>
                    </div>
                </div>
            </div>

            <div class="flex flex-wrap items-center gap-2">
                <Button
                    type="button"
                    size="sm"
                    :disabled="!isOnline || isSyncing || pendingCount === 0"
                    data-test="offline-sync-now-btn"
                    @click="syncQueue"
                >
                    <RefreshCw
                        class="mr-1.5 h-3.5 w-3.5"
                        :class="{ 'animate-spin': isSyncing }"
                    />
                    {{
                        isSyncing ? 'Syncing...' : `Sync now (${pendingCount})`
                    }}
                </Button>
                <Button
                    v-if="completedItems.length > 0"
                    type="button"
                    size="sm"
                    variant="outline"
                    data-test="offline-clear-completed-btn"
                    @click="clearCompletedItems"
                >
                    Clear completed ({{ completedItems.length }})
                </Button>
                <span
                    v-if="conflictCount > 0"
                    class="ml-auto text-xs font-medium text-destructive"
                >
                    {{ conflictCount }} conflict{{
                        conflictCount === 1 ? '' : 's'
                    }}
                </span>
            </div>

            <!-- Queue Items -->
            <div
                v-if="items.length === 0"
                class="rounded-xl border border-dashed p-6 text-center text-sm text-muted-foreground"
            >
                No queued offline entries for this account and family.
            </div>

            <div v-else class="space-y-3">
                <div
                    v-for="item in items"
                    :key="item.client_request_id"
                    class="rounded-xl border bg-card p-3.5 text-sm shadow-xs"
                    :data-test="`offline-item-${item.status}`"
                >
                    <div class="flex items-start justify-between gap-2">
                        <div class="min-w-0">
                            <div class="flex flex-wrap items-center gap-1.5">
                                <Badge variant="secondary" class="text-[10px]">
                                    {{ typeLabel(item.type) }}
                                </Badge>
                                <Badge
                                    :variant="statusBadgeVariant(item.status)"
                                    class="text-[10px] uppercase"
                                >
                                    {{ item.status }}
                                </Badge>
                            </div>
                            <p
                                class="mt-1 truncate font-medium text-foreground"
                            >
                                {{ item.summary.title }}
                            </p>
                            <p
                                v-if="item.summary.subtitle"
                                class="truncate text-xs text-muted-foreground"
                            >
                                {{ item.summary.subtitle }}
                            </p>
                        </div>
                        <div class="shrink-0 text-right">
                            <div class="font-semibold tabular-nums">
                                {{
                                    formatCurrencyAmount(
                                        item.summary.amount,
                                        item.summary.currency,
                                        {
                                            minimumFractionDigits: 0,
                                            maximumFractionDigits: 0,
                                        },
                                    )
                                }}
                            </div>
                            <div class="text-xs text-muted-foreground">
                                {{ item.summary.date }}
                            </div>
                        </div>
                    </div>

                    <div
                        v-if="item.status === 'completed'"
                        class="mt-2 flex items-center gap-1.5 text-xs text-emerald-700 dark:text-emerald-400"
                    >
                        <CheckCircle2 class="h-3.5 w-3.5 shrink-0" />
                        <span>
                            Posted{{
                                item.record_label
                                    ? `: ${item.record_label}`
                                    : ''
                            }}
                        </span>
                    </div>

                    <div
                        v-else-if="item.status === 'pending'"
                        class="mt-2 flex items-center gap-1.5 text-xs text-muted-foreground"
                    >
                        <Clock class="h-3.5 w-3.5 shrink-0" />
                        <span>Waiting to sync sequentially</span>
                    </div>

                    <div
                        v-if="item.status === 'conflict'"
                        class="mt-2.5 rounded-lg border border-destructive/30 bg-destructive/10 p-2.5 text-xs text-destructive"
                    >
                        <div class="flex items-start gap-1.5 font-medium">
                            <AlertTriangle
                                class="mt-0.5 h-3.5 w-3.5 shrink-0"
                            />
                            <span>{{ item.conflict_message }}</span>
                        </div>
                        <p class="mt-1 text-[11px] opacity-80">
                            Editing creates a new request ID; canonical posted
                            entries stay immutable.
                        </p>
                    </div>

                    <!-- Inline Edit & Retry Form -->
                    <form
                        v-if="editingId === item.client_request_id"
                        class="mt-3 space-y-2.5 rounded-lg border bg-muted/40 p-3"
                        @submit.prevent="saveAndRetry(item)"
                    >
                        <div class="grid grid-cols-2 gap-2">
                            <div>
                                <Label
                                    :for="`edit-amount-${item.client_request_id}`"
                                    class="text-xs"
                                >
                                    Amount
                                </Label>
                                <Input
                                    :id="`edit-amount-${item.client_request_id}`"
                                    v-model="editForm.amount"
                                    type="number"
                                    step="1"
                                    required
                                    class="mt-1 h-9 text-xs"
                                />
                            </div>
                            <div>
                                <Label
                                    :for="`edit-date-${item.client_request_id}`"
                                    class="text-xs"
                                >
                                    Date
                                </Label>
                                <Input
                                    :id="`edit-date-${item.client_request_id}`"
                                    v-model="editForm.date"
                                    type="date"
                                    required
                                    class="mt-1 h-9 text-xs"
                                />
                            </div>
                        </div>

                        <div>
                            <Label
                                :for="`edit-desc-${item.client_request_id}`"
                                class="text-xs"
                            >
                                {{
                                    item.type === 'manual_payment'
                                        ? 'Notes'
                                        : 'Description'
                                }}
                            </Label>
                            <Input
                                :id="`edit-desc-${item.client_request_id}`"
                                v-model="editForm.descriptionOrNotes"
                                :required="item.type !== 'manual_payment'"
                                class="mt-1 h-9 text-xs"
                            />
                        </div>

                        <div v-if="item.type === 'manual_payment'">
                            <Label
                                :for="`edit-ref-${item.client_request_id}`"
                                class="text-xs"
                            >
                                Reference
                            </Label>
                            <Input
                                :id="`edit-ref-${item.client_request_id}`"
                                v-model="editForm.reference"
                                class="mt-1 h-9 text-xs"
                            />
                        </div>

                        <div class="flex items-center gap-2">
                            <Button
                                type="submit"
                                size="sm"
                                data-test="offline-save-retry-btn"
                            >
                                Save with new ID & retry
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant="ghost"
                                @click="cancelEdit"
                            >
                                Cancel
                            </Button>
                        </div>
                    </form>

                    <!-- Action row -->
                    <div
                        v-else-if="item.status !== 'completed'"
                        class="mt-2.5 flex flex-wrap items-center gap-2"
                    >
                        <Button
                            v-if="item.status === 'conflict'"
                            type="button"
                            size="sm"
                            variant="outline"
                            class="h-7 px-2.5 text-xs"
                            data-test="offline-edit-conflict-btn"
                            @click="beginEdit(item)"
                        >
                            <Pencil class="mr-1 h-3 w-3" />
                            Edit & retry (new ID)
                        </Button>
                        <Button
                            v-if="item.status === 'conflict'"
                            type="button"
                            size="sm"
                            variant="secondary"
                            class="h-7 px-2.5 text-xs"
                            :disabled="!isOnline || isSyncing"
                            @click="retryItem(item.client_request_id)"
                        >
                            <RefreshCw class="mr-1 h-3 w-3" />
                            Retry same ID
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant="ghost"
                            class="ml-auto h-7 px-2 text-xs text-destructive hover:text-destructive"
                            data-test="offline-discard-btn"
                            @click="discardItem(item.client_request_id)"
                        >
                            <Trash2 class="mr-1 h-3 w-3" />
                            Discard
                        </Button>
                    </div>
                </div>
            </div>

            <SheetFooter class="mt-auto border-t pt-3">
                <p class="text-[11px] text-muted-foreground">
                    Excluded offline: Paystack payments, approvals, reversals,
                    reconciliation closing, file uploads, and organization
                    settings.
                </p>
            </SheetFooter>
        </SheetContent>
    </Sheet>
</template>
