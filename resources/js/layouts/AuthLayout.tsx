import { Head, Link } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { AppLogo } from '@/components/AppLogo';
import { FlashMessages } from '@/components/FlashMessages';
import { ThemeToggle } from '@/components/ThemeToggle';
import { routes } from '@/lib/routes';

export interface AuthLayoutProps {
    title: string;
    heading?: string;
    description?: string;
    children: ReactNode;
    notice?: ReactNode;
    footer?: ReactNode;
}

export function AuthLayout({ title, heading, description, children, footer, notice }: AuthLayoutProps) {
    return (
        <>
            <Head title={title} />

            <div className="flex min-h-dvh flex-col bg-background text-foreground">
                <header className="flex items-center justify-between px-4 py-4 sm:px-6">
                    <Link href={routes.home()} className="inline-flex items-center">
                        <AppLogo compact />
                    </Link>
                    <ThemeToggle />
                </header>
                {notice}

                <main className="flex flex-1 flex-col items-center justify-center px-4 py-8 sm:px-6">
                    <div className="w-full max-w-md space-y-6">
                        <div className="rounded-xl border border-border bg-card p-6 shadow-xs sm:p-8">
                            {(heading || description) && (
                                <div className="mb-6 space-y-1.5 text-center">
                                    {heading && (
                                        <h1 className="text-xl font-semibold tracking-tight text-foreground">
                                            {heading}
                                        </h1>
                                    )}
                                    {description && (
                                        <p className="text-sm leading-relaxed text-muted-foreground">{description}</p>
                                    )}
                                </div>
                            )}

                            <FlashMessages className="mb-4" />
                            {children}
                        </div>

                        {footer && <div className="text-center text-sm text-muted-foreground">{footer}</div>}
                    </div>
                </main>

                <footer className="flex flex-wrap items-center justify-center gap-x-4 gap-y-1 px-4 py-5 text-xs text-muted-foreground">
                    <Link href={routes.privacy()} className="hover:text-foreground">
                        Privacy
                    </Link>
                    <Link href={routes.terms()} className="hover:text-foreground">
                        Terms
                    </Link>
                    <Link href={routes.pricing()} className="hover:text-foreground">
                        Pricing
                    </Link>
                </footer>
            </div>
        </>
    );
}
