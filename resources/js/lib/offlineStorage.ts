export const INERTIA_PAGES_CACHE = 'inertia-pages-v4';
const OFFLINE_DB_NAME = 'familyfund-offline-v1';
const OFFLINE_DB_VERSION = 1;
const MUTATIONS_STORE = 'mutations';
const ACTIVE_PARTITION_KEY = 'familyfund:active-partition';

export type OfflineMutationType =
    'manual_payment' | 'expense' | 'expense_request' | 'fund_adjustment';

export type OfflineQueueStatus =
    'pending' | 'syncing' | 'completed' | 'conflict';

export interface OfflineQueueSummary {
    title: string;
    subtitle?: string;
    amount: number;
    date: string;
    currency: string;
}

export interface OfflineQueueItem {
    client_request_id: string;
    partition_key: string;
    user_id: number;
    family_id: number;
    type: OfflineMutationType;
    payload: Record<string, unknown>;
    summary: OfflineQueueSummary;
    status: OfflineQueueStatus;
    conflict_code?: string | null;
    conflict_message?: string | null;
    field_errors?: Record<string, string[]> | null;
    record_label?: string | null;
    created_at: string;
    updated_at: string;
}

export function partitionKeyFor(userId: number, familyId: number): string {
    return `u:${userId}:f:${familyId}`;
}

function openOfflineDatabase(): Promise<IDBDatabase | null> {
    if (typeof window === 'undefined' || !('indexedDB' in window)) {
        return Promise.resolve(null);
    }

    return new Promise((resolve, reject) => {
        const request = window.indexedDB.open(
            OFFLINE_DB_NAME,
            OFFLINE_DB_VERSION,
        );

        request.onupgradeneeded = () => {
            const db = request.result;

            if (!db.objectStoreNames.contains(MUTATIONS_STORE)) {
                const store = db.createObjectStore(MUTATIONS_STORE, {
                    keyPath: 'client_request_id',
                });
                store.createIndex('by_partition', 'partition_key', {
                    unique: false,
                });
            }
        };

        request.onsuccess = () => resolve(request.result);
        request.onerror = () => reject(request.error);
    });
}

export async function listPartitionItems(
    partitionKey: string,
): Promise<OfflineQueueItem[]> {
    const db = await openOfflineDatabase();

    if (!db) {
        return [];
    }

    return new Promise((resolve, reject) => {
        const tx = db.transaction(MUTATIONS_STORE, 'readonly');
        const store = tx.objectStore(MUTATIONS_STORE);
        const index = store.index('by_partition');
        const request = index.getAll(IDBKeyRange.only(partitionKey));

        request.onsuccess = () => {
            const rows = (request.result as OfflineQueueItem[]) ?? [];
            rows.sort((a, b) => a.created_at.localeCompare(b.created_at));
            resolve(rows);
        };
        request.onerror = () => reject(request.error);
        tx.oncomplete = () => db.close();
    });
}

export async function putOfflineItem(item: OfflineQueueItem): Promise<void> {
    const db = await openOfflineDatabase();

    if (!db) {
        return;
    }

    return new Promise((resolve, reject) => {
        const tx = db.transaction(MUTATIONS_STORE, 'readwrite');
        const store = tx.objectStore(MUTATIONS_STORE);
        const plainItem = JSON.parse(JSON.stringify(item)) as OfflineQueueItem;
        const request = store.put(plainItem);

        request.onsuccess = () => resolve();
        request.onerror = () => reject(request.error);
        tx.oncomplete = () => db.close();
    });
}

export async function deleteOfflineItem(
    clientRequestId: string,
): Promise<void> {
    const db = await openOfflineDatabase();

    if (!db) {
        return;
    }

    return new Promise((resolve, reject) => {
        const tx = db.transaction(MUTATIONS_STORE, 'readwrite');
        const store = tx.objectStore(MUTATIONS_STORE);
        const request = store.delete(clientRequestId);

        request.onsuccess = () => resolve();
        request.onerror = () => reject(request.error);
        tx.oncomplete = () => db.close();
    });
}

async function clearIndexedDbMutations(): Promise<void> {
    const db = await openOfflineDatabase();

    if (!db) {
        return;
    }

    return new Promise((resolve, reject) => {
        const tx = db.transaction(MUTATIONS_STORE, 'readwrite');
        const store = tx.objectStore(MUTATIONS_STORE);
        const request = store.clear();

        request.onsuccess = () => resolve();
        request.onerror = () => reject(request.error);
        tx.oncomplete = () => db.close();
    });
}

export async function clearInertiaPageCaches(): Promise<void> {
    if (typeof window === 'undefined') {
        return;
    }

    if ('caches' in window) {
        try {
            const keys = await window.caches.keys();
            await Promise.all(
                keys
                    .filter((key) => key.startsWith('inertia-pages-'))
                    .map((key) => window.caches.delete(key)),
            );
        } catch {
            // Ignore cache storage errors
        }
    }

    if ('serviceWorker' in navigator && navigator.serviceWorker.controller) {
        try {
            navigator.serviceWorker.controller.postMessage({
                type: 'CLEAR_FAMILYFUND_CACHES',
            });
        } catch {
            // Ignore SW messaging errors
        }
    }
}

export async function clearOfflineState(): Promise<void> {
    if (typeof window === 'undefined') {
        return;
    }

    try {
        await clearIndexedDbMutations();
    } catch {
        // Ignore IDB clear failure
    }

    await clearInertiaPageCaches();

    try {
        window.localStorage.removeItem(ACTIVE_PARTITION_KEY);
    } catch {
        // Ignore storage errors
    }

    try {
        window.sessionStorage.removeItem('pwa-cache-warmed');
        const keysToRemove: string[] = [];

        for (let i = 0; i < window.sessionStorage.length; i++) {
            const key = window.sessionStorage.key(i);

            if (key && key.startsWith('familyfund:')) {
                keysToRemove.push(key);
            }
        }

        keysToRemove.forEach((key) => window.sessionStorage.removeItem(key));
    } catch {
        // Ignore sessionStorage errors
    }
}

export async function ensureActivePartition(
    userId: number,
    familyId: number,
): Promise<{ partitionKey: string; purgedPrevious: boolean }> {
    const partitionKey = partitionKeyFor(userId, familyId);

    if (typeof window === 'undefined') {
        return { partitionKey, purgedPrevious: false };
    }

    let previousPartition: string | null = null;

    try {
        previousPartition = window.localStorage.getItem(ACTIVE_PARTITION_KEY);
    } catch {
        previousPartition = null;
    }

    let purgedPrevious = false;

    if (previousPartition !== null && previousPartition !== partitionKey) {
        await clearOfflineState();
        purgedPrevious = true;
    }

    try {
        window.localStorage.setItem(ACTIVE_PARTITION_KEY, partitionKey);
    } catch {
        // Ignore storage errors
    }

    return { partitionKey, purgedPrevious };
}
