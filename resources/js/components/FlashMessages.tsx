import { useEffect, useState } from 'react';
import { useToast } from '@/hooks/useToast';
import { Alert } from './ui/Alert';
import { cn } from '@/lib/utils';

export interface FlashMessagesProps {
    className?: string;
}

export function FlashMessages({ className }: FlashMessagesProps) {
    const { flash, toasts, dismiss } = useToast();
    const [dismissedFlash, setDismissedFlash] = useState<string>('');

    const flashKey = `${flash.success ?? ''}|${flash.error ?? ''}|${flash.warning ?? ''}`;

    useEffect(() => {
        setDismissedFlash('');
    }, [flashKey]);

    const showSuccess =
        typeof flash.success === 'string' && flash.success.length > 0 && dismissedFlash !== `s:${flash.success}`;
    const showError =
        typeof flash.error === 'string' && flash.error.length > 0 && dismissedFlash !== `e:${flash.error}`;
    const showWarning =
        typeof flash.warning === 'string' && flash.warning.length > 0 && dismissedFlash !== `w:${flash.warning}`;

    const hasInline = showSuccess || showError || showWarning;

    return (
        <>
            {hasInline && (
                <div className={cn('space-y-2', className)}>
                    {showSuccess && (
                        <Alert variant="success" onDismiss={() => setDismissedFlash(`s:${flash.success}`)}>
                            {flash.success}
                        </Alert>
                    )}
                    {showWarning && (
                        <Alert variant="warning" onDismiss={() => setDismissedFlash(`w:${flash.warning}`)}>
                            {flash.warning}
                        </Alert>
                    )}
                    {showError && (
                        <Alert variant="destructive" onDismiss={() => setDismissedFlash(`e:${flash.error}`)}>
                            {flash.error}
                        </Alert>
                    )}
                </div>
            )}

            {toasts.length > 0 && (
                <div
                    aria-live="polite"
                    className="pointer-events-none fixed right-4 bottom-20 z-50 flex w-[calc(100%-2rem)] max-w-sm flex-col gap-2 md:bottom-4"
                >
                    {toasts.map((item) => (
                        <Alert
                            key={item.id}
                            variant={item.variant === 'error' ? 'destructive' : item.variant}
                            onDismiss={() => dismiss(item.id)}
                            className="pointer-events-auto shadow-md"
                        >
                            {item.message}
                        </Alert>
                    ))}
                </div>
            )}
        </>
    );
}
