import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

export interface EmptyStateProps {
    icon?: ReactNode;
    title: ReactNode;
    description?: ReactNode;
    action?: ReactNode;
    className?: string;
}

export function EmptyState({ icon, title, description, action, className }: EmptyStateProps) {
    return (
        <div
            className={cn(
                'flex flex-col items-center justify-center rounded-lg border border-dashed border-border bg-card/60 px-6 py-12 text-center',
                className,
            )}
        >
            {icon && (
                <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-muted text-muted-foreground">
                    {icon}
                </div>
            )}
            <h3 className="text-sm font-semibold text-foreground">{title}</h3>
            {description && (
                <p className="mt-1 max-w-md text-sm leading-relaxed text-muted-foreground">{description}</p>
            )}
            {action && <div className="mt-5 flex flex-wrap items-center justify-center gap-2">{action}</div>}
        </div>
    );
}
