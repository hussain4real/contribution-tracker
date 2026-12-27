import type { HTMLAttributes, ReactNode } from 'react';
import { cn } from '@/lib/utils';

export type BadgeVariant = 'default' | 'secondary' | 'success' | 'warning' | 'destructive' | 'info' | 'outline';

export interface BadgeProps extends HTMLAttributes<HTMLSpanElement> {
    variant?: BadgeVariant;
    icon?: ReactNode;
}

const variantClasses: Record<BadgeVariant, string> = {
    default: 'bg-accent text-accent-foreground border-primary/20',
    secondary: 'bg-secondary text-secondary-foreground border-border',
    success:
        'bg-emerald-50 text-emerald-800 border-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:border-emerald-800/70',
    warning:
        'bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800/70',
    destructive: 'bg-red-50 text-red-800 border-red-200 dark:bg-red-950/60 dark:text-red-300 dark:border-red-800/70',
    info: 'bg-blue-50 text-blue-800 border-blue-200 dark:bg-blue-950/60 dark:text-blue-300 dark:border-blue-800/70',
    outline: 'bg-transparent text-foreground border-border',
};

export function Badge({ className, variant = 'secondary', icon, children, ...props }: BadgeProps) {
    return (
        <span
            className={cn(
                'inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs leading-tight font-medium whitespace-nowrap',
                variantClasses[variant],
                className,
            )}
            {...props}
        >
            {icon}
            {children}
        </span>
    );
}
