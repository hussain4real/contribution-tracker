import OfflineSyncController from '@/actions/App/Http/Controllers/OfflineSyncController';
import {
    deleteOfflineItem,
    ensureActivePartition,
    listPartitionItems,
    partitionKeyFor,
    putOfflineItem,
    type OfflineMutationType,
    type OfflineQueueItem,
    type OfflineQueueSummary,
} from '@/lib/offlineStorage';
import { router } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { toast } from 'vue-sonner';

const items = ref<OfflineQueueItem[]>([]);
const activeUserId = ref<number | null>(null);
const activeFamilyId = ref<number | null>(null);
const activePartitionKey = ref<string | null>(null);
const isSyncing = ref(false);
const drawerOpen = ref(false);

let activeSyncPromise: Promise<void> | null = null;
let listenersBound = false;

function xsrfToken(): string {
    if (typeof document === 'undefined') {
        return '';
    }

    return decodeURIComponent(
        document.cookie
            .split('; ')
            .find((row) => row.startsWith('XSRF-TOKEN='))
            ?.split('=')[1] ?? '',
    );
}

function generateUuid(): string {
    if (
        typeof crypto !== 'undefined' &&
        typeof crypto.randomUUID === 'function'
    ) {
        return crypto.randomUUID();
    }

    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (char) => {
        const rand = Math.floor(Math.random() * 16);
        const value = char === 'x' ? rand : (rand & 0x3) | 0x8;

        return value.toString(16);
    });
}

async function registerBackgroundSyncTag(): Promise<void> {
    if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) {
        return;
    }

    try {
        const registration = (await navigator.serviceWorker
            .ready) as ServiceWorkerRegistration & {
            sync?: { register: (tag: string) => Promise<void> };
        };

        if (registration.sync) {
            await registration.sync.register('familyfund-offline-sync');
        }
    } catch {
        // Background Sync is strictly optional progressive enhancement.
    }
}

async function reloadPartitionItems(): Promise<void> {
    if (!activePartitionKey.value) {
        items.value = [];

        return;
    }

    items.value = await listPartitionItems(activePartitionKey.value);
}

function upsertInMemoryItem(updated: OfflineQueueItem): void {
    const idx = items.value.findIndex(
        (item) => item.client_request_id === updated.client_request_id,
    );

    if (idx === -1) {
        items.value = [...items.value, updated];
    } else {
        const copy = [...items.value];
        copy[idx] = updated;
        items.value = copy;
    }
}

function removeInMemoryItem(clientRequestId: string): void {
    items.value = items.value.filter(
        (item) => item.client_request_id !== clientRequestId,
    );
}

function bindGlobalListeners(): void {
    if (listenersBound || typeof window === 'undefined') {
        return;
    }

    listenersBound = true;

    window.addEventListener('online', () => {
        void syncQueue();
    });

    if ('serviceWorker' in navigator) {
        navigator.serviceWorker.addEventListener('message', (event) => {
            if (event.data?.type === 'FAMILYFUND_SYNC_REQUEST') {
                void syncQueue();
            }
        });
    }
}

export async function activatePartition(
    userId: number | null | undefined,
    familyId: number | null | undefined,
): Promise<void> {
    bindGlobalListeners();

    if (!userId || !familyId) {
        activeUserId.value = null;
        activeFamilyId.value = null;
        activePartitionKey.value = null;
        items.value = [];

        return;
    }

    const { partitionKey } = await ensureActivePartition(userId, familyId);
    activeUserId.value = userId;
    activeFamilyId.value = familyId;
    activePartitionKey.value = partitionKey;

    const loaded = await listPartitionItems(partitionKey);

    // Recover any rows interrupted in "syncing" state back to "pending"
    const normalized = await Promise.all(
        loaded.map(async (item) => {
            if (item.status === 'syncing') {
                const resetItem: OfflineQueueItem = {
                    ...item,
                    status: 'pending',
                    updated_at: new Date().toISOString(),
                };
                await putOfflineItem(resetItem);

                return resetItem;
            }

            return item;
        }),
    );

    items.value = normalized;

    if (
        typeof navigator !== 'undefined' &&
        navigator.onLine !== false &&
        normalized.some((item) => item.status === 'pending')
    ) {
        void syncQueue();
    }
}

export async function enqueueOfflineMutation(
    type: OfflineMutationType,
    payload: Record<string, unknown>,
    summary: OfflineQueueSummary,
): Promise<OfflineQueueItem | null> {
    if (!activeUserId.value || !activeFamilyId.value) {
        return null;
    }

    const nowIso = new Date().toISOString();
    const partitionKey = partitionKeyFor(
        activeUserId.value,
        activeFamilyId.value,
    );

    const item: OfflineQueueItem = {
        client_request_id: generateUuid(),
        partition_key: partitionKey,
        user_id: activeUserId.value,
        family_id: activeFamilyId.value,
        type,
        payload,
        summary,
        status: 'pending',
        conflict_code: null,
        conflict_message: null,
        field_errors: null,
        record_label: null,
        created_at: nowIso,
        updated_at: nowIso,
    };

    await putOfflineItem(item);
    upsertInMemoryItem(item);
    void registerBackgroundSyncTag();

    return item;
}

export async function syncQueue(): Promise<void> {
    if (activeSyncPromise) {
        return activeSyncPromise;
    }

    if (
        typeof window === 'undefined' ||
        (typeof navigator !== 'undefined' && navigator.onLine === false) ||
        !activePartitionKey.value
    ) {
        return;
    }

    const runSync = async (): Promise<void> => {
        isSyncing.value = true;
        let syncedAny = false;
        let encounteredConflict = false;
        const syncPartition = activePartitionKey.value;

        try {
            const snapshot = [...items.value].filter(
                (item) =>
                    item.partition_key === syncPartition &&
                    item.status === 'pending',
            );

            for (const item of snapshot) {
                if (
                    activePartitionKey.value !== syncPartition ||
                    (typeof navigator !== 'undefined' &&
                        navigator.onLine === false)
                ) {
                    break;
                }

                const syncingItem: OfflineQueueItem = {
                    ...item,
                    status: 'syncing',
                    updated_at: new Date().toISOString(),
                };
                await putOfflineItem(syncingItem);
                upsertInMemoryItem(syncingItem);

                try {
                    const response = await fetch(OfflineSyncController.url(), {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: {
                            'Content-Type': 'application/json',
                            Accept: 'application/json',
                            'X-Requested-With': 'XMLHttpRequest',
                            'X-XSRF-TOKEN': xsrfToken(),
                        },
                        body: JSON.stringify({
                            client_request_id: item.client_request_id,
                            type: item.type,
                            payload: item.payload,
                        }),
                    });

                    // Bail if partition switched while request was in flight
                    if (activePartitionKey.value !== syncPartition) {
                        break;
                    }

                    const data = (await response.json().catch(() => null)) as {
                        status?: string;
                        duplicate?: boolean;
                        code?: string;
                        message?: string;
                        errors?: Record<string, string[]>;
                        record?: { label?: string };
                    } | null;

                    if (response.ok && data?.status === 'completed') {
                        const completedItem: OfflineQueueItem = {
                            ...syncingItem,
                            status: 'completed',
                            conflict_code: null,
                            conflict_message: null,
                            field_errors: null,
                            record_label: data.record?.label ?? null,
                            updated_at: new Date().toISOString(),
                        };
                        await putOfflineItem(completedItem);
                        upsertInMemoryItem(completedItem);
                        syncedAny = true;
                    } else if (
                        response.status === 403 ||
                        response.status === 409 ||
                        response.status === 422 ||
                        response.status === 404
                    ) {
                        const conflictItem: OfflineQueueItem = {
                            ...syncingItem,
                            status: 'conflict',
                            conflict_code: data?.code ?? 'conflict',
                            conflict_message:
                                data?.message ??
                                'This offline entry could not be applied and needs your review.',
                            field_errors: data?.errors ?? null,
                            updated_at: new Date().toISOString(),
                        };
                        await putOfflineItem(conflictItem);
                        upsertInMemoryItem(conflictItem);
                        encounteredConflict = true;
                    } else if (
                        response.status === 419 ||
                        response.status === 401
                    ) {
                        const conflictItem: OfflineQueueItem = {
                            ...syncingItem,
                            status: 'conflict',
                            conflict_code: 'session_expired',
                            conflict_message:
                                'Your session expired before syncing. Reload or sign in again, then retry.',
                            field_errors: null,
                            updated_at: new Date().toISOString(),
                        };
                        await putOfflineItem(conflictItem);
                        upsertInMemoryItem(conflictItem);
                        encounteredConflict = true;
                        break;
                    } else {
                        const resetItem: OfflineQueueItem = {
                            ...item,
                            status: 'pending',
                            updated_at: new Date().toISOString(),
                        };
                        await putOfflineItem(resetItem);
                        upsertInMemoryItem(resetItem);
                        break;
                    }
                } catch {
                    // Network error: restore to pending and halt FIFO drain cleanly
                    const resetItem: OfflineQueueItem = {
                        ...item,
                        status: 'pending',
                        updated_at: new Date().toISOString(),
                    };
                    await putOfflineItem(resetItem);
                    upsertInMemoryItem(resetItem);
                    break;
                }
            }
        } finally {
            isSyncing.value = false;
        }

        if (syncedAny) {
            toast.success('Offline entries synchronized with FamilyFund.');
            router.reload();
        }

        if (encounteredConflict) {
            toast.error(
                'One or more offline entries need attention before syncing.',
            );
        }
    };

    activeSyncPromise = runSync().finally(() => {
        activeSyncPromise = null;
    });

    return activeSyncPromise;
}

export async function retryOfflineItem(clientRequestId: string): Promise<void> {
    const existing = items.value.find(
        (item) => item.client_request_id === clientRequestId,
    );

    if (!existing) {
        return;
    }

    const updated: OfflineQueueItem = {
        ...existing,
        status: 'pending',
        conflict_code: null,
        conflict_message: null,
        field_errors: null,
        updated_at: new Date().toISOString(),
    };

    await putOfflineItem(updated);
    upsertInMemoryItem(updated);

    if (typeof navigator === 'undefined' || navigator.onLine !== false) {
        await syncQueue();
    }
}

export async function editAndRetryOfflineItem(
    oldClientRequestId: string,
    updatedPayload: Record<string, unknown>,
    updatedSummary: OfflineQueueSummary,
): Promise<OfflineQueueItem | null> {
    const existing = items.value.find(
        (item) => item.client_request_id === oldClientRequestId,
    );

    if (!existing || !activeUserId.value || !activeFamilyId.value) {
        return null;
    }

    const nowIso = new Date().toISOString();
    const replacement: OfflineQueueItem = {
        ...existing,
        client_request_id: generateUuid(),
        payload: updatedPayload,
        summary: updatedSummary,
        status: 'pending',
        conflict_code: null,
        conflict_message: null,
        field_errors: null,
        record_label: null,
        created_at: nowIso,
        updated_at: nowIso,
    };

    await deleteOfflineItem(oldClientRequestId);
    removeInMemoryItem(oldClientRequestId);
    await putOfflineItem(replacement);
    upsertInMemoryItem(replacement);

    if (typeof navigator === 'undefined' || navigator.onLine !== false) {
        await syncQueue();
    }

    return replacement;
}

export async function discardOfflineItem(
    clientRequestId: string,
): Promise<void> {
    await deleteOfflineItem(clientRequestId);
    removeInMemoryItem(clientRequestId);
}

export async function clearCompletedOfflineItems(): Promise<void> {
    const completed = items.value.filter((item) => item.status === 'completed');

    await Promise.all(
        completed.map((item) => deleteOfflineItem(item.client_request_id)),
    );

    await reloadPartitionItems();
}

export function useOfflineQueue() {
    const pendingItems = computed(() =>
        items.value.filter(
            (item) => item.status === 'pending' || item.status === 'syncing',
        ),
    );
    const conflictItems = computed(() =>
        items.value.filter((item) => item.status === 'conflict'),
    );
    const completedItems = computed(() =>
        items.value.filter((item) => item.status === 'completed'),
    );

    const pendingCount = computed(() => pendingItems.value.length);
    const conflictCount = computed(() => conflictItems.value.length);

    const pendingTotals = computed(() => {
        let payments = 0;
        let expenses = 0;
        let expenseRequests = 0;
        let adjustments = 0;

        for (const item of pendingItems.value) {
            const amount = Number(item.summary.amount ?? 0);

            if (item.type === 'manual_payment') {
                payments += amount;
            } else if (item.type === 'expense') {
                expenses += amount;
            } else if (item.type === 'expense_request') {
                expenseRequests += amount;
            } else if (item.type === 'fund_adjustment') {
                adjustments += amount;
            }
        }

        return {
            payments,
            expenses,
            expenseRequests,
            adjustments,
            netImpact: payments - expenses + adjustments,
        };
    });

    return {
        items,
        pendingItems,
        conflictItems,
        completedItems,
        pendingCount,
        conflictCount,
        pendingTotals,
        isSyncing,
        drawerOpen,
        activatePartition,
        enqueue: enqueueOfflineMutation,
        syncQueue,
        retryItem: retryOfflineItem,
        editAndRetryItem: editAndRetryOfflineItem,
        discardItem: discardOfflineItem,
        clearCompletedItems: clearCompletedOfflineItems,
    };
}
