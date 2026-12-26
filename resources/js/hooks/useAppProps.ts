import { usePage } from '@inertiajs/react';
import type { SharedProps } from '@/types';

/**
 * Typed wrapper around Inertia's usePage() returning FamilyFund shared props.
 */
export function useAppProps<T extends Record<string, unknown> = Record<string, unknown>>(): SharedProps & T {
    return usePage<SharedProps & T>().props;
}

/**
 * Convenience helper returning the active family slug (or null outside family scope).
 */
export function useCurrentFamilySlug(): string | null {
    const { family } = useAppProps();
    return family?.slug ?? null;
}

/**
 * Convenience helper for checking a permission flag on the active family.
 */
export function useCan() {
    const { auth } = useAppProps();
    return auth.can;
}
