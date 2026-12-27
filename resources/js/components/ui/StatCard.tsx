import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

export type StatTone = 'default' | 'success' | 'warning' | 'destructive' | 'info';

export interface StatCardProps {
    label: ReactNode;
    value: ReactNode;
    description?: ReactNode;
    icon?: ReactNode;
    tone?: StatTone;
    trend?: ReactNode;
    className?: string;
}

const iconToneClasses: Record<StatTone, string> = {
    default: 'bg-muted text-muted-foreground',
    success: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300',
    warning: 'bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300',
    destructive: 'bg-red-50 text-red-700 dark:bg-red-950/60 dark:text-red-300',
    info: 'bg-blue-50 text-blue-700 dark:bg-blue-950/60 dark:text-blue-300',
};

const valueToneClasses: Record<StatTone, string> = {
    default: 'text-foreground',
    success: 'text-emerald-800 dark:text-emerald-300',
    warning: 'text-amber-800 dark:text-amber-300',
    destructive: 'text-red-800 dark:text-red-300',
    info: 'text-blue-800 dark:text-blue-300',
};

export function StatCard({ label, value, description, icon, tone = 'default', trend, className }: StatCardProps) {
    return (
        <div
            className={cn(
                'flex flex-col justify-between gap-3 rounded-lg border border-border bg-card p-5 shadow-xs',
                className,
            )}
        >
            <div className="flex items-start justify-between gap-3">
                <span className="text-xs font-medium tracking-wide text-muted-foreground uppercase">{label}</span>
                {icon && (
                    <span
                        className={cn(
                            'flex h-8 w-8 shrink-0 items-center justify-center rounded-md',
                            iconToneClasses[tone],
                        )}
                        aria-hidden="true"
                    >
                        {icon}
                    </span>
                )}
            </div>

            <div className="space-y-1">
                <div className={cn('text-2xl leading-tight font-semibold tabular-money', valueToneClasses[tone])}>
                    {value}
                </div>
                {(description || trend) && (
                    <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                        {trend && <span className="font-medium text-foreground">{trend}</span>}
                        {description && <span>{description}</span>}
                    </div>
                )}
            </div>
        </div>
    );
}
