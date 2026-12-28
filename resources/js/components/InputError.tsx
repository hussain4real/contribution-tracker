import { cn } from '@/lib/utils';

export interface InputErrorProps {
    message?: string | null;
    className?: string;
    id?: string;
}

export function InputError({ message, className, id }: InputErrorProps) {
    if (!message) return null;

    return (
        <p id={id} role="alert" className={cn('mt-1.5 text-xs leading-snug text-destructive', className)}>
            {message}
        </p>
    );
}
