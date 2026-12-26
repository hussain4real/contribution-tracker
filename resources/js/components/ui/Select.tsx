import type { Ref, SelectHTMLAttributes } from 'react';
import { cn } from '@/lib/utils';

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
    invalid?: boolean;
    ref?: Ref<HTMLSelectElement>;
}

export function Select({ className, invalid, children, ref, ...props }: SelectProps) {
    return (
        <select
            ref={ref}
            aria-invalid={invalid || undefined}
            className={cn(
                'flex h-10 w-full rounded-md border border-input bg-card px-3 py-2 text-base text-foreground shadow-xs transition-colors md:text-sm',
                'focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/25 focus-visible:outline-none',
                'disabled:cursor-not-allowed disabled:bg-muted disabled:opacity-60',
                invalid && 'border-destructive focus-visible:border-destructive focus-visible:ring-destructive/25',
                className,
            )}
            {...props}
        >
            {children}
        </select>
    );
}
