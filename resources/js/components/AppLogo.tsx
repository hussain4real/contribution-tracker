import { cn } from '@/lib/utils';

export interface AppLogoProps {
    showWordmark?: boolean;
    compact?: boolean;
    className?: string;
}

export function AppLogoIcon({ className }: { className?: string }) {
    return (
        <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={2}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
            className={className}
        >
            <path d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0zm6 3a2 2 0 11-4 0 2 2 0 014 0zM7 10a2 2 0 11-4 0 2 2 0 014 0z" />
        </svg>
    );
}

export function AppLogo({ showWordmark = true, compact = false, className }: AppLogoProps) {
    return (
        <span className={cn('inline-flex items-center gap-2.5 select-none', className)}>
            <span
                className={cn(
                    'flex shrink-0 items-center justify-center rounded-lg bg-primary text-primary-foreground shadow-xs',
                    compact ? 'h-8 w-8' : 'h-9 w-9',
                )}
            >
                <AppLogoIcon className={compact ? 'h-4 w-4' : 'h-5 w-5'} />
            </span>
            {showWordmark && (
                <span className="truncate text-base leading-none font-semibold tracking-tight text-foreground">
                    FamilyFund
                </span>
            )}
        </span>
    );
}
