import type { ReactNode } from 'react';
import { Link } from '@inertiajs/react';
import { ArrowLeft } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface PageHeaderProps {
    title: ReactNode;
    description?: ReactNode;
    backHref?: string;
    backLabel?: string;
    badge?: ReactNode;
    actions?: ReactNode;
    className?: string;
}

export function PageHeader({
    title,
    description,
    backHref,
    backLabel = 'Back',
    badge,
    actions,
    className,
}: PageHeaderProps) {
    return (
        <header className={cn('flex flex-col gap-3 pb-6 sm:flex-row sm:items-end sm:justify-between', className)}>
            <div className="min-w-0 space-y-1.5">
                {backHref && (
                    <Link
                        href={backHref}
                        className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                    >
                        <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{backLabel}</span>
                    </Link>
                )}
                <div className="flex flex-wrap items-center gap-2.5">
                    <h1 className="text-2xl leading-tight font-semibold tracking-tight text-foreground sm:text-[1.65rem]">
                        {title}
                    </h1>
                    {badge}
                </div>
                {description && (
                    <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">{description}</p>
                )}
            </div>

            {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
        </header>
    );
}
