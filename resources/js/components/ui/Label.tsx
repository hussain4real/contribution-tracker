import type { LabelHTMLAttributes, Ref } from 'react';
import { cn } from '@/lib/utils';

export interface LabelProps extends LabelHTMLAttributes<HTMLLabelElement> {
    required?: boolean;
    ref?: Ref<HTMLLabelElement>;
}

export function Label({ className, required, children, ref, ...props }: LabelProps) {
    return (
        <label
            ref={ref}
            className={cn('inline-flex items-center gap-1 text-sm leading-none font-medium text-foreground', className)}
            {...props}
        >
            <span>{children}</span>
            {required && (
                <span className="text-destructive" aria-hidden="true">
                    *
                </span>
            )}
        </label>
    );
}
