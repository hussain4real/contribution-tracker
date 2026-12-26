import type { ButtonHTMLAttributes, ReactNode, Ref } from 'react';
import { Loader2 } from 'lucide-react';
import { cn } from '@/lib/utils';

export type ButtonVariant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'destructive' | 'link';
export type ButtonSize = 'sm' | 'md' | 'lg' | 'icon';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
    variant?: ButtonVariant;
    size?: ButtonSize;
    loading?: boolean;
    leftIcon?: ReactNode;
    rightIcon?: ReactNode;
    ref?: Ref<HTMLButtonElement>;
}

const variantClasses: Record<ButtonVariant, string> = {
    primary: 'bg-primary text-primary-foreground shadow-xs hover:bg-primary/90 focus-visible:ring-ring',
    secondary:
        'bg-secondary text-secondary-foreground border border-border hover:bg-secondary/80 focus-visible:ring-ring',
    outline: 'border border-input bg-card text-foreground shadow-xs hover:bg-muted/70 focus-visible:ring-ring',
    ghost: 'text-foreground hover:bg-muted hover:text-foreground focus-visible:ring-ring',
    destructive:
        'bg-destructive text-destructive-foreground shadow-xs hover:bg-destructive/90 focus-visible:ring-destructive',
    link: 'text-primary underline-offset-4 hover:underline p-0 h-auto focus-visible:ring-ring',
};

const sizeClasses: Record<ButtonSize, string> = {
    sm: 'h-8 px-3 text-xs gap-1.5 rounded-md',
    md: 'h-10 px-4 text-sm gap-2 rounded-md',
    lg: 'h-11 px-6 text-sm gap-2 rounded-md',
    icon: 'h-10 w-10 rounded-md p-0',
};

export function buttonClasses({
    variant = 'primary',
    size = 'md',
    className,
}: {
    variant?: ButtonVariant;
    size?: ButtonSize;
    className?: string;
} = {}): string {
    return cn(
        'app-tap inline-flex shrink-0 cursor-pointer items-center justify-center font-medium whitespace-nowrap transition-colors',
        'focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none',
        'disabled:pointer-events-none disabled:opacity-50',
        variantClasses[variant],
        variant === 'link' ? '' : sizeClasses[size],
        className,
    );
}

export function Button({
    className,
    variant = 'primary',
    size = 'md',
    type = 'button',
    loading = false,
    disabled,
    leftIcon,
    rightIcon,
    children,
    ref,
    ...props
}: ButtonProps) {
    return (
        <button
            ref={ref}
            type={type}
            disabled={disabled || loading}
            aria-busy={loading || undefined}
            className={buttonClasses({ variant, size, className })}
            {...props}
        >
            {loading ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : leftIcon}
            {children}
            {!loading && rightIcon}
        </button>
    );
}
