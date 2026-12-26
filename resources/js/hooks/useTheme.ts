import { useCallback, useEffect, useState } from 'react';
import type { ThemeMode } from '@/types';

const STORAGE_KEY = 'familyfund-theme';

function getStoredTheme(): ThemeMode {
    if (typeof window === 'undefined') return 'system';
    try {
        const value = window.localStorage.getItem(STORAGE_KEY);
        if (value === 'light' || value === 'dark' || value === 'system') {
            return value;
        }
    } catch {
        // Ignore storage errors (private mode, disabled storage)
    }
    return 'system';
}

function resolveDark(mode: ThemeMode): boolean {
    if (mode === 'dark') return true;
    if (mode === 'light') return false;
    if (typeof window === 'undefined') return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

function applyTheme(mode: ThemeMode): void {
    if (typeof document === 'undefined') return;
    const isDark = resolveDark(mode);
    document.documentElement.classList.toggle('dark', isDark);
}

/**
 * Persists light / dark / system theme preference in localStorage and syncs the `.dark` class on <html>.
 */
export function useTheme() {
    const [theme, setThemeState] = useState<ThemeMode>('system');
    const [resolvedTheme, setResolvedTheme] = useState<'light' | 'dark'>('light');

    useEffect(() => {
        const initial = getStoredTheme();
        setThemeState(initial);
        const isDark = resolveDark(initial);
        setResolvedTheme(isDark ? 'dark' : 'light');
        applyTheme(initial);

        const media = window.matchMedia('(prefers-color-scheme: dark)');
        const onSystemChange = () => {
            const current = getStoredTheme();
            if (current === 'system') {
                const dark = media.matches;
                setResolvedTheme(dark ? 'dark' : 'light');
                document.documentElement.classList.toggle('dark', dark);
            }
        };

        media.addEventListener('change', onSystemChange);
        return () => media.removeEventListener('change', onSystemChange);
    }, []);

    const setTheme = useCallback((next: ThemeMode) => {
        setThemeState(next);
        try {
            window.localStorage.setItem(STORAGE_KEY, next);
        } catch {
            // Ignore storage errors
        }
        const isDark = resolveDark(next);
        setResolvedTheme(isDark ? 'dark' : 'light');
        applyTheme(next);
    }, []);

    const toggleTheme = useCallback(() => {
        setTheme(resolvedTheme === 'dark' ? 'light' : 'dark');
    }, [resolvedTheme, setTheme]);

    return { theme, resolvedTheme, setTheme, toggleTheme };
}
