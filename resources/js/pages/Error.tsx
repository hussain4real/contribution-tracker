import { Head, Link } from '@inertiajs/react';
import { AlertCircle, ArrowLeft, Clock, Lock, SearchX, ServerCrash, ShieldOff } from 'lucide-react';
import { AppLogo } from '@/components/AppLogo';
import { ThemeToggle } from '@/components/ThemeToggle';
import { buttonClasses } from '@/components/ui/Button';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';
import type { ErrorPageProps } from '@/types';

interface ErrorCopy {
    title: string;
    description: string;
    icon: typeof AlertCircle;
}

const ERROR_COPY: Record<number, ErrorCopy> = {
    403: {
        title: 'Access restricted',
        description: "You don't have permission to view this page or perform this action.",
        icon: ShieldOff,
    },
    404: {
        title: 'Page not found',
        description: "The page you're looking for doesn't exist or may have been moved.",
        icon: SearchX,
    },
    410: {
        title: 'No longer available',
        description: 'This resource has been removed or its link is no longer active.',
        icon: Clock,
    },
    419: {
        title: 'Session expired',
        description: 'Your session timed out for security. Please refresh the page and try again.',
        icon: Lock,
    },
    500: {
        title: 'Something went wrong',
        description: 'We ran into an unexpected problem on our end. Your financial records are safe.',
        icon: ServerCrash,
    },
    503: {
        title: 'Temporarily unavailable',
        description: 'FamilyFund is undergoing brief maintenance. Please check back in a few moments.',
        icon: Clock,
    },
};

export default function ErrorPage({ error }: ErrorPageProps) {
    const { auth, family } = useAppProps();
    const status = error?.status ?? 500;
    const copy = ERROR_COPY[status] ?? {
        title: 'Unexpected error',
        description: error?.message || 'An error occurred while loading this page.',
        icon: AlertCircle,
    };
    const Icon = copy.icon;

    const showServerMessage = status === 403 && error?.message && error.message !== 'Forbidden';
    const primaryHref = family?.slug
        ? routes.family.dashboard(family.slug)
        : auth?.user
          ? routes.legacyDashboard()
          : routes.home();
    const primaryLabel = family?.slug || auth?.user ? 'Go to dashboard' : 'Go home';

    return (
        <>
            <Head title={`${status} · ${copy.title}`} />

            <div className="flex min-h-dvh flex-col bg-background text-foreground">
                <header className="flex items-center justify-between px-4 py-4 sm:px-6">
                    <Link href={primaryHref}>
                        <AppLogo compact />
                    </Link>
                    <ThemeToggle />
                </header>

                <main className="flex flex-1 items-center justify-center px-4 py-12 sm:px-6">
                    <div className="w-full max-w-md rounded-xl border border-border bg-card p-8 text-center shadow-xs">
                        <div className="mx-auto mb-5 flex h-12 w-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
                            <Icon className="h-6 w-6" aria-hidden="true" />
                        </div>

                        <p className="text-xs font-semibold tracking-widest text-primary uppercase tabular-money">
                            Error {status}
                        </p>
                        <h1 className="mt-2 text-2xl font-semibold tracking-tight text-foreground">{copy.title}</h1>
                        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                            {showServerMessage ? error.message : copy.description}
                        </p>

                        <div className="mt-6 flex flex-col justify-center gap-2 sm:flex-row">
                            <Link href={primaryHref} className={buttonClasses({ variant: 'primary' })}>
                                {primaryLabel}
                            </Link>
                            <button
                                type="button"
                                onClick={() => {
                                    if (status === 419) {
                                        window.location.reload();
                                    } else if (window.history.length > 1) {
                                        window.history.back();
                                    } else {
                                        window.location.assign(primaryHref);
                                    }
                                }}
                                className={buttonClasses({ variant: 'outline' })}
                            >
                                <ArrowLeft className="h-4 w-4" aria-hidden="true" />
                                <span>{status === 419 ? 'Refresh page' : 'Go back'}</span>
                            </button>
                        </div>
                    </div>
                </main>
            </div>
        </>
    );
}
