import { useEffect, useId, type HTMLAttributes, type ReactNode } from 'react';
import { X } from 'lucide-react';
import { cn } from '@/lib/utils';

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl';

export interface DialogProps {
    open: boolean;
    onClose: () => void;
    title?: ReactNode;
    description?: ReactNode;
    size?: DialogSize;
    children: ReactNode;
    footer?: ReactNode;
    className?: string;
    hideCloseButton?: boolean;
}

const sizeClasses: Record<DialogSize, string> = {
    sm: 'max-w-md',
    md: 'max-w-lg',
    lg: 'max-w-2xl',
    xl: 'max-w-4xl',
};

export function Dialog({
    open,
    onClose,
    title,
    description,
    size = 'md',
    children,
    footer,
    className,
    hideCloseButton = false,
}: DialogProps) {
    const titleId = useId();
    const descriptionId = useId();

    useEffect(() => {
        if (!open) return;

        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.preventDefault();
                onClose();
            }
        };

        const previousOverflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        window.addEventListener('keydown', onKeyDown);

        return () => {
            document.body.style.overflow = previousOverflow;
            window.removeEventListener('keydown', onKeyDown);
        };
    }, [open, onClose]);

    if (!open) return null;

    return (
        <div
            className="fixed inset-0 z-50 flex items-end justify-center p-0 sm:items-center sm:p-4"
            role="presentation"
        >
            <div
                className="fixed inset-0 bg-black/45 backdrop-blur-[1px] transition-opacity dark:bg-black/65"
                aria-hidden="true"
                onClick={onClose}
            />

            <div
                role="dialog"
                aria-modal="true"
                aria-labelledby={title ? titleId : undefined}
                aria-describedby={description ? descriptionId : undefined}
                className={cn(
                    'relative z-10 flex max-h-[90dvh] w-full flex-col overflow-hidden rounded-t-xl border border-border bg-popover text-popover-foreground shadow-lg sm:rounded-xl',
                    sizeClasses[size],
                    className,
                )}
            >
                {(title || description || !hideCloseButton) && (
                    <div className="flex items-start justify-between gap-4 border-b border-border/70 px-5 py-4 sm:px-6">
                        <div className="min-w-0 space-y-1">
                            {title && (
                                <h2 id={titleId} className="text-base leading-snug font-semibold text-foreground">
                                    {title}
                                </h2>
                            )}
                            {description && (
                                <p id={descriptionId} className="text-sm leading-relaxed text-muted-foreground">
                                    {description}
                                </p>
                            )}
                        </div>
                        {!hideCloseButton && (
                            <button
                                type="button"
                                onClick={onClose}
                                aria-label="Close dialog"
                                className="-mt-0.5 -mr-1 inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                            >
                                <X className="h-4 w-4" aria-hidden="true" />
                            </button>
                        )}
                    </div>
                )}

                <div className="flex-1 overflow-y-auto px-5 py-4 sm:px-6">{children}</div>

                {footer && (
                    <div className="flex flex-col-reverse gap-2 border-t border-border/70 bg-muted/30 px-5 py-3.5 sm:flex-row sm:items-center sm:justify-end sm:px-6">
                        {footer}
                    </div>
                )}
            </div>
        </div>
    );
}

export function DialogFooter({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
    return (
        <div
            className={cn('mt-6 flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-end', className)}
            {...props}
        />
    );
}
