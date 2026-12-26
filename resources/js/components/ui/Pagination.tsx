import { Link } from '@inertiajs/react';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { Paginated } from '@/types';
import { cn } from '@/lib/utils';

export interface PaginationProps<T = unknown> {
    paginated?: Pick<
        Paginated<T>,
        'current_page' | 'last_page' | 'total' | 'from' | 'to' | 'prev_page_url' | 'next_page_url' | 'links'
    >;
    className?: string;
}

function cleanLabel(raw: string): string {
    return raw
        .replace(/&laquo;/g, '')
        .replace(/&raquo;/g, '')
        .replace(/&amp;/g, '&')
        .trim();
}

export function Pagination<T>({ paginated, className }: PaginationProps<T>) {
    if (!paginated || paginated.last_page <= 1) return null;

    const { current_page, last_page, total, from, to, prev_page_url, next_page_url, links } = paginated;

    return (
        <nav
            aria-label="Pagination"
            className={cn('flex flex-col items-center justify-between gap-3 pt-4 sm:flex-row', className)}
        >
            <p className="text-xs text-muted-foreground tabular-money">
                {from !== null && to !== null ? (
                    <>
                        Showing <span className="font-medium text-foreground">{from}</span>–
                        <span className="font-medium text-foreground">{to}</span> of{' '}
                        <span className="font-medium text-foreground">{total}</span>
                    </>
                ) : (
                    <>
                        Page <span className="font-medium text-foreground">{current_page}</span> of{' '}
                        <span className="font-medium text-foreground">{last_page}</span>
                    </>
                )}
            </p>

            <div className="flex items-center gap-1">
                {prev_page_url ? (
                    <Link
                        href={prev_page_url}
                        preserveScroll
                        className="inline-flex h-8 items-center gap-1 rounded-md border border-input bg-card px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
                    >
                        <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>Previous</span>
                    </Link>
                ) : (
                    <span className="inline-flex h-8 items-center gap-1 rounded-md border border-border bg-muted/40 px-2.5 text-xs font-medium text-muted-foreground opacity-60">
                        <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>Previous</span>
                    </span>
                )}

                {links && links.length > 2 && (
                    <div className="hidden items-center gap-1 sm:flex">
                        {links.slice(1, -1).map((link, idx) => {
                            const label = cleanLabel(link.label);
                            if (!link.url) {
                                return (
                                    <span
                                        key={`${label}-${idx}`}
                                        className="inline-flex h-8 min-w-8 items-center justify-center rounded-md px-2 text-xs text-muted-foreground"
                                    >
                                        {label}
                                    </span>
                                );
                            }
                            return (
                                <Link
                                    key={`${label}-${idx}`}
                                    href={link.url}
                                    preserveScroll
                                    aria-current={link.active ? 'page' : undefined}
                                    className={cn(
                                        'inline-flex h-8 min-w-8 items-center justify-center rounded-md border px-2 text-xs font-medium tabular-money transition-colors',
                                        link.active
                                            ? 'border-primary bg-primary text-primary-foreground'
                                            : 'border-input bg-card text-foreground hover:bg-muted',
                                    )}
                                >
                                    {label}
                                </Link>
                            );
                        })}
                    </div>
                )}

                {next_page_url ? (
                    <Link
                        href={next_page_url}
                        preserveScroll
                        className="inline-flex h-8 items-center gap-1 rounded-md border border-input bg-card px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
                    >
                        <span>Next</span>
                        <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
                    </Link>
                ) : (
                    <span className="inline-flex h-8 items-center gap-1 rounded-md border border-border bg-muted/40 px-2.5 text-xs font-medium text-muted-foreground opacity-60">
                        <span>Next</span>
                        <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
                    </span>
                )}
            </div>
        </nav>
    );
}
