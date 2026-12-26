import type { InputHTMLAttributes, Ref } from 'react';
import { cn } from '@/lib/utils';

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
    invalid?: boolean;
    ref?: Ref<HTMLInputElement>;
}

export function Input({ className, type = 'text', invalid, ref, ...props }: InputProps) {
    return (
        <input
            ref={ref}
            type={type}
            aria-invalid={invalid || undefined}
            className={cn(
                'flex h-10 w-full rounded-md border border-input bg-card px-3 py-2 text-base text-foreground shadow-xs transition-colors md:text-sm',
                'placeholder:text-muted-foreground',
                'focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/25 focus-visible:outline-none',
                'disabled:cursor-not-allowed disabled:bg-muted disabled:opacity-60',
                'file:border-0 file:bg-transparent file:text-sm file:font-medium file:text-foreground',
                invalid && 'border-destructive focus-visible:border-destructive focus-visible:ring-destructive/25',
                className,
            )}
            {...props}
        />
    );
}
