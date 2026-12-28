import type { HTMLAttributes, TdHTMLAttributes, ThHTMLAttributes } from 'react';
import { cn } from '@/lib/utils';

const stackedLayout = {
    compact: '@max-[40rem]:stacked-table',
    register: '@max-[53rem]:stacked-table',
    receipts: '@max-[66rem]:stacked-table',
};

interface TableProps extends HTMLAttributes<HTMLTableElement> {
    stackBelow?: keyof typeof stackedLayout;
}

export function Table({ className, stackBelow, ...props }: TableProps) {
    return (
        <div className={cn('relative w-full overflow-x-auto', !!stackBelow && '@container')}>
            <table
                className={cn('w-full caption-bottom text-sm', stackBelow && stackedLayout[stackBelow], className)}
                {...props}
            />
        </div>
    );
}

export function TableHeader({ className, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
    return <thead className={cn('border-b border-border bg-muted/40', className)} {...props} />;
}

export function TableBody({ className, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
    return <tbody className={cn('divide-y divide-border/70 [&_tr:last-child]:border-0', className)} {...props} />;
}

export function TableFooter({ className, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
    return <tfoot className={cn('border-t border-border bg-muted/40 font-medium', className)} {...props} />;
}

export function TableRow({ className, ...props }: HTMLAttributes<HTMLTableRowElement>) {
    return (
        <tr
            className={cn('transition-colors hover:bg-muted/40 data-[state=selected]:bg-accent/50', className)}
            {...props}
        />
    );
}

export function TableHead({ className, ...props }: ThHTMLAttributes<HTMLTableCellElement>) {
    return (
        <th
            scope="col"
            className={cn(
                'h-10 px-4 text-left align-middle text-xs font-medium tracking-wide whitespace-nowrap text-muted-foreground uppercase',
                className,
            )}
            {...props}
        />
    );
}

interface TableCellProps extends TdHTMLAttributes<HTMLTableCellElement> {
    stackLabel?: string;
    stackFullWidth?: boolean;
}

export function TableCell({ className, stackLabel, stackFullWidth, children, ...props }: TableCellProps) {
    return (
        <td
            className={cn('px-4 py-3 align-middle text-foreground', className)}
            data-full-width={stackFullWidth || undefined}
            {...props}
        >
            {stackLabel && (
                <span aria-hidden="true" className="stack-label hidden">
                    {stackLabel}
                </span>
            )}
            {children}
        </td>
    );
}
