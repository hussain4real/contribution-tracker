import type { InputHTMLAttributes, ReactNode, Ref } from 'react';
import { cn } from '@/lib/utils';

export interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
    label?: ReactNode;
    description?: ReactNode;
    ref?: Ref<HTMLInputElement>;
}

export function Checkbox({ className, label, description, id, ref, ...props }: CheckboxProps) {
    const inputEl = (
        <input
            ref={ref}
            id={id}
            type="checkbox"
            className={cn(
                'h-4 w-4 shrink-0 cursor-pointer rounded border border-input bg-card text-primary accent-primary',
                'focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none',
                'disabled:cursor-not-allowed disabled:opacity-50',
                className,
            )}
            {...props}
        />
    );

    if (!label && !description) {
        return inputEl;
    }

    return (
        <label htmlFor={id} className="inline-flex cursor-pointer items-start gap-2.5 select-none">
            <span className="mt-0.5 flex items-center">{inputEl}</span>
            <span className="flex flex-col gap-0.5">
                {label && <span className="text-sm leading-snug font-medium text-foreground">{label}</span>}
                {description && <span className="text-xs leading-relaxed text-muted-foreground">{description}</span>}
            </span>
        </label>
    );
}
