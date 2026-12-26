import type { HTMLAttributes, ReactNode } from 'react';
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from 'lucide-react';
import { cn } from '@/lib/utils';

export type AlertVariant = 'info' | 'success' | 'warning' | 'destructive';

export interface AlertProps extends Omit<HTMLAttributes<HTMLDivElement>, 'title'> {
    variant?: AlertVariant;
    title?: ReactNode;
    onDismiss?: () => void;
}

const variantClasses: Record<AlertVariant, string> = {
    info: 'border-blue-200 bg-blue-50/80 text-blue-950 dark:border-blue-900/70 dark:bg-blue-950/40 dark:text-blue-100',
    success:
        'border-emerald-200 bg-emerald-50/80 text-emerald-950 dark:border-emerald-900/70 dark:bg-emerald-950/40 dark:text-emerald-100',
    warning:
        'border-amber-200 bg-amber-50/80 text-amber-950 dark:border-amber-900/70 dark:bg-amber-950/40 dark:text-amber-100',
    destructive: 'border-red-200 bg-red-50/80 text-red-950 dark:border-red-900/70 dark:bg-red-950/40 dark:text-red-100',
};

const iconClasses: Record<AlertVariant, string> = {
    info: 'text-blue-700 dark:text-blue-300',
    success: 'text-emerald-700 dark:text-emerald-300',
    warning: 'text-amber-700 dark:text-amber-300',
    destructive: 'text-red-700 dark:text-red-300',
};

const icons: Record<AlertVariant, typeof Info> = {
    info: Info,
    success: CheckCircle2,
    warning: AlertTriangle,
    destructive: AlertCircle,
};

export function Alert({ className, variant = 'info', title, children, onDismiss, ...props }: AlertProps) {
    const Icon = icons[variant];
    const role = variant === 'destructive' ? 'alert' : 'status';

    return (
        <div
            role={role}
            className={cn(
                'relative flex items-start gap-3 rounded-lg border px-4 py-3 text-sm',
                variantClasses[variant],
                className,
            )}
            {...props}
        >
            <Icon className={cn('mt-0.5 h-4 w-4 shrink-0', iconClasses[variant])} aria-hidden="true" />
            <div className="min-w-0 flex-1 space-y-1">
                {title && <p className="leading-snug font-medium">{title}</p>}
                {children && <div className="leading-relaxed opacity-90">{children}</div>}
            </div>
            {onDismiss && (
                <button
                    type="button"
                    onClick={onDismiss}
                    aria-label="Dismiss message"
                    className="-mt-0.5 -mr-1 inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-md opacity-70 transition-opacity hover:opacity-100 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                >
                    <X className="h-4 w-4" aria-hidden="true" />
                </button>
            )}
        </div>
    );
}
