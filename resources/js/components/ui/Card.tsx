import type { HTMLAttributes, Ref } from 'react';
import { cn } from '@/lib/utils';

export interface CardProps extends HTMLAttributes<HTMLDivElement> {
    ref?: Ref<HTMLDivElement>;
}

export function Card({ className, ref, ...props }: CardProps) {
    return (
        <div
            ref={ref}
            className={cn('rounded-lg border border-border bg-card text-card-foreground shadow-xs', className)}
            {...props}
        />
    );
}

export function CardHeader({ className, ref, ...props }: CardProps) {
    return <div ref={ref} className={cn('flex flex-col gap-1.5 p-5 sm:p-6', className)} {...props} />;
}

export interface CardTitleProps extends HTMLAttributes<HTMLHeadingElement> {
    as?: 'h2' | 'h3';
    ref?: Ref<HTMLHeadingElement>;
}

export function CardTitle({ as: Heading = 'h3', className, ref, ...props }: CardTitleProps) {
    return (
        <Heading
            ref={ref}
            className={cn('text-base leading-tight font-semibold tracking-tight text-foreground', className)}
            {...props}
        />
    );
}

export interface CardDescriptionProps extends HTMLAttributes<HTMLParagraphElement> {
    ref?: Ref<HTMLParagraphElement>;
}

export function CardDescription({ className, ref, ...props }: CardDescriptionProps) {
    return <p ref={ref} className={cn('text-sm leading-relaxed text-muted-foreground', className)} {...props} />;
}

export function CardContent({ className, ref, ...props }: CardProps) {
    return <div ref={ref} className={cn('p-5 pt-0 sm:p-6 sm:pt-0', className)} {...props} />;
}

export function CardFooter({ className, ref, ...props }: CardProps) {
    return (
        <div
            ref={ref}
            className={cn('flex items-center gap-3 border-t border-border/70 px-5 py-4 sm:px-6', className)}
            {...props}
        />
    );
}
