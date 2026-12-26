import type { ReactNode } from 'react';
import { Link } from '@inertiajs/react';
import { cn } from '@/lib/utils';

export interface TabItem {
    id: string;
    label: ReactNode;
    href?: string;
    count?: number;
    disabled?: boolean;
}

export interface TabsProps {
    tabs: TabItem[];
    activeId: string;
    onChange?: (id: string) => void;
    className?: string;
    ariaLabel?: string;
}

export function Tabs({ tabs, activeId, onChange, className, ariaLabel = 'Tabs' }: TabsProps) {
    return (
        <nav
            aria-label={ariaLabel}
            className={cn('flex items-center gap-1 overflow-x-auto border-b border-border', className)}
        >
            {tabs.map((tab) => {
                const isActive = tab.id === activeId;
                const sharedClass = cn(
                    'inline-flex shrink-0 items-center gap-2 border-b-2 px-3.5 py-2.5 text-sm font-medium whitespace-nowrap transition-colors',
                    'focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:outline-none',
                    isActive
                        ? 'border-primary text-primary'
                        : 'border-transparent text-muted-foreground hover:border-border hover:text-foreground',
                    tab.disabled && 'pointer-events-none opacity-50',
                );

                const inner = (
                    <>
                        <span>{tab.label}</span>
                        {typeof tab.count === 'number' && (
                            <span
                                className={cn(
                                    'rounded-full px-2 py-0.5 text-xs tabular-money',
                                    isActive ? 'bg-accent text-accent-foreground' : 'bg-muted text-muted-foreground',
                                )}
                            >
                                {tab.count}
                            </span>
                        )}
                    </>
                );

                if (tab.href) {
                    return (
                        <Link
                            key={tab.id}
                            href={tab.href}
                            aria-current={isActive ? 'page' : undefined}
                            className={sharedClass}
                        >
                            {inner}
                        </Link>
                    );
                }

                return (
                    <button
                        key={tab.id}
                        type="button"
                        disabled={tab.disabled}
                        aria-current={isActive ? 'page' : undefined}
                        onClick={() => onChange?.(tab.id)}
                        className={cn(sharedClass, 'cursor-pointer')}
                    >
                        {inner}
                    </button>
                );
            })}
        </nav>
    );
}
