import { useCallback, useEffect, useState } from 'react';
import { useAppProps } from './useAppProps';

export type ToastVariant = 'success' | 'error' | 'warning' | 'info';

export interface ToastItem {
    id: string;
    variant: ToastVariant;
    message: string;
}

type Listener = (items: ToastItem[]) => void;

let toasts: ToastItem[] = [];
const listeners = new Set<Listener>();
let nextId = 1;

function emit() {
    for (const listener of listeners) {
        listener(toasts);
    }
}

export function dismissToast(id: string): void {
    toasts = toasts.filter((t) => t.id !== id);
    emit();
}

export function pushToast(variant: ToastVariant, message: string, durationMs = 5000): string {
    const id = `toast-${nextId++}`;
    toasts = [...toasts, { id, variant, message }];
    emit();

    if (durationMs > 0 && typeof window !== 'undefined') {
        window.setTimeout(() => {
            dismissToast(id);
        }, durationMs);
    }

    return id;
}

/**
 * Lightweight toast notification API backed by module state (no provider required).
 */
export const toast = {
    success: (message: string, durationMs?: number) => pushToast('success', message, durationMs),
    error: (message: string, durationMs?: number) => pushToast('error', message, durationMs),
    warning: (message: string, durationMs?: number) => pushToast('warning', message, durationMs),
    info: (message: string, durationMs?: number) => pushToast('info', message, durationMs),
    dismiss: dismissToast,
};

/**
 * Subscribes to active client toasts and returns dismiss helpers alongside current flash messages.
 */
export function useToast() {
    const { flash } = useAppProps();
    const [items, setItems] = useState<ToastItem[]>(toasts);

    useEffect(() => {
        listeners.add(setItems);
        setItems(toasts);
        return () => {
            listeners.delete(setItems);
        };
    }, []);

    const dismiss = useCallback((id: string) => {
        dismissToast(id);
    }, []);

    return {
        toasts: items,
        flash,
        toast,
        dismiss,
    };
}
