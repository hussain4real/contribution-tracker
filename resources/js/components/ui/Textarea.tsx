import type { Ref, TextareaHTMLAttributes } from 'react';
import { cn } from '@/lib/utils';

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
    invalid?: boolean;
    ref?: Ref<HTMLTextAreaElement>;
}

export function Textarea({ className, invalid, rows = 3, ref, ...props }: TextareaProps) {
    return (
        <textarea
            ref={ref}
            rows={rows}
            aria-invalid={invalid || undefined}
            className={cn(
                'flex min-h-[84px] w-full rounded-md border border-input bg-card px-3 py-2 text-base text-foreground shadow-xs transition-colors md:text-sm',
                'placeholder:text-muted-foreground',
                'focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/25 focus-visible:outline-none',
                'disabled:cursor-not-allowed disabled:bg-muted disabled:opacity-60',
                invalid && 'border-destructive focus-visible:border-destructive focus-visible:ring-destructive/25',
                className,
            )}
            {...props}
        />
    );
}
