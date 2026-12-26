import type { Ref, SelectHTMLAttributes } from 'react';
import { ChevronDown } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
    invalid?: boolean;
    ref?: Ref<HTMLSelectElement>;
}

export function Select({ className, invalid, children, ref, ...props }: SelectProps) {
    return (
        <div className="relative w-full">
            <select
                ref={ref}
                aria-invalid={invalid || undefined}
                className={cn(
                    'flex h-10 w-full appearance-none rounded-md border border-input bg-card py-2 pr-9 pl-3 text-base text-foreground shadow-xs transition-colors md:text-sm',
                    'focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/25 focus-visible:outline-none',
                    'disabled:cursor-not-allowed disabled:bg-muted disabled:opacity-60',
                    invalid && 'border-destructive focus-visible:border-destructive focus-visible:ring-destructive/25',
                    className,
                )}
                {...props}
            >
                {children}
            </select>
            <ChevronDown
                className="pointer-events-none absolute top-1/2 right-2.5 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                aria-hidden="true"
            />
        </div>
    );
}
