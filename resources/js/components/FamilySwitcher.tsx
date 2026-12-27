import { router } from '@inertiajs/react';
import { Building2, Check, ChevronsUpDown } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';
import { cn } from '@/lib/utils';

export interface FamilySwitcherProps {
    collapsed?: boolean;
    className?: string;
}

export function FamilySwitcher({ collapsed = false, className }: FamilySwitcherProps) {
    const { family, families = [] } = useAppProps();
    const [open, setOpen] = useState(false);
    const [switchingSlug, setSwitchingSlug] = useState<string | null>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!open) return;
        const onClickOutside = (event: MouseEvent) => {
            if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
                setOpen(false);
            }
        };
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') setOpen(false);
        };
        document.addEventListener('mousedown', onClickOutside);
        document.addEventListener('keydown', onKeyDown);
        return () => {
            document.removeEventListener('mousedown', onClickOutside);
            document.removeEventListener('keydown', onKeyDown);
        };
    }, [open]);

    if (!family) return null;

    const canSwitch = families.length > 1;

    const handleSwitch = (slug: string) => {
        if (slug === family.slug) {
            setOpen(false);
            return;
        }
        setSwitchingSlug(slug);
        router.post(
            routes.settings.families.switch(slug),
            {},
            {
                onFinish: () => {
                    setSwitchingSlug(null);
                    setOpen(false);
                },
            },
        );
    };

    if (!canSwitch) {
        return (
            <div
                className={cn(
                    'flex items-center gap-2.5 rounded-lg border border-sidebar-border/80 bg-card/70 px-2.5 py-2 text-left',
                    collapsed && 'justify-center px-2',
                    className,
                )}
            >
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-accent text-accent-foreground">
                    <Building2 className="h-4 w-4" aria-hidden="true" />
                </span>
                {!collapsed && (
                    <div className="min-w-0 flex-1">
                        <p className="truncate text-sm leading-tight font-medium text-foreground">{family.name}</p>
                        <p className="truncate text-xs text-muted-foreground">{family.currency}</p>
                    </div>
                )}
            </div>
        );
    }

    return (
        <div ref={containerRef} className={cn('relative', className)}>
            <button
                type="button"
                aria-haspopup="listbox"
                aria-expanded={open}
                onClick={() => setOpen((prev) => !prev)}
                className={cn(
                    'flex w-full cursor-pointer items-center gap-2.5 rounded-lg border border-sidebar-border bg-card px-2.5 py-2 text-left transition-colors hover:bg-muted/70',
                    'focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                    collapsed && 'justify-center px-2',
                )}
            >
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-accent text-accent-foreground">
                    <Building2 className="h-4 w-4" aria-hidden="true" />
                </span>
                {!collapsed && (
                    <>
                        <div className="min-w-0 flex-1">
                            <p className="truncate text-sm leading-tight font-medium text-foreground">{family.name}</p>
                            <p className="truncate text-xs text-muted-foreground">Switch family</p>
                        </div>
                        <ChevronsUpDown className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                    </>
                )}
            </button>

            {open && (
                <div
                    role="listbox"
                    aria-label="Select family"
                    className={cn(
                        'absolute z-40 mt-1.5 min-w-[220px] overflow-hidden rounded-lg border border-border bg-popover p-1 shadow-md',
                        collapsed ? 'left-full top-0 ml-2 mt-0' : 'right-0 left-0',
                    )}
                >
                    <p className="px-2.5 py-1.5 text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                        Your families
                    </p>
                    {families.map((option) => {
                        const active = option.slug === family.slug;
                        return (
                            <button
                                key={option.id}
                                type="button"
                                role="option"
                                aria-selected={active}
                                disabled={switchingSlug !== null}
                                onClick={() => handleSwitch(option.slug)}
                                className={cn(
                                    'flex w-full cursor-pointer items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left text-sm transition-colors',
                                    active
                                        ? 'bg-accent/70 font-medium text-accent-foreground'
                                        : 'text-foreground hover:bg-muted',
                                    switchingSlug === option.slug && 'opacity-60',
                                )}
                            >
                                <div className="min-w-0">
                                    <p className="truncate leading-tight">{option.name}</p>
                                    <p className="truncate text-xs font-normal text-muted-foreground">
                                        {option.role_label}
                                    </p>
                                </div>
                                {active && <Check className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />}
                            </button>
                        );
                    })}
                </div>
            )}
        </div>
    );
}
