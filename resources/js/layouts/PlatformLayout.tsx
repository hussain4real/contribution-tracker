import { Head, Link, router, usePage } from '@inertiajs/react';
import {
    ArrowLeft,
    Building2,
    CreditCard,
    LayoutDashboard,
    LogOut,
    Menu,
    MessageCircle,
    Shield,
    Sparkles,
    ToggleRight,
    Users,
    X,
} from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { AppLogo } from '@/components/AppLogo';
import { FlashMessages } from '@/components/FlashMessages';
import { ImpersonationBanner } from '@/components/ImpersonationBanner';
import { ThemeToggle } from '@/components/ThemeToggle';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';
import { cn, getInitials } from '@/lib/utils';

export interface PlatformLayoutProps {
    title?: string;
    children: ReactNode;
}

interface PlatformNavItem {
    label: string;
    href: string;
    icon: typeof LayoutDashboard;
    exact?: boolean;
}

const PLATFORM_NAV: PlatformNavItem[] = [
    { label: 'Dashboard', href: routes.platform.dashboard(), icon: LayoutDashboard, exact: true },
    { label: 'Users', href: routes.platform.users.index(), icon: Users },
    { label: 'Families', href: routes.platform.families.index(), icon: Building2 },
    { label: 'Plans', href: routes.platform.plans.index(), icon: CreditCard },
    { label: 'WhatsApp', href: routes.platform.whatsapp.index(), icon: MessageCircle },
    { label: 'AI Usage', href: routes.platform.aiUsage(), icon: Sparkles },
    { label: 'Feature Flags', href: routes.platform.featureFlags.index(), icon: ToggleRight },
];

function isPlatformActive(currentUrl: string, item: PlatformNavItem): boolean {
    const pathname = currentUrl.split('?')[0] ?? '/';
    if (item.exact) {
        return pathname === item.href;
    }
    return pathname === item.href || pathname.startsWith(`${item.href}/`);
}

export function PlatformLayout({ title = 'Platform Admin', children }: PlatformLayoutProps) {
    const { url } = usePage();
    const { auth, family } = useAppProps();
    const [mobileOpen, setMobileOpen] = useState(false);

    useEffect(() => {
        setMobileOpen(false);
    }, [url]);

    useEffect(() => {
        if (!mobileOpen) return;
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') setMobileOpen(false);
        };
        const prev = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        window.addEventListener('keydown', onKey);
        return () => {
            document.body.style.overflow = prev;
            window.removeEventListener('keydown', onKey);
        };
    }, [mobileOpen]);

    const backHref = family?.slug ? routes.family.dashboard(family.slug) : routes.legacyDashboard();

    const renderNav = () => (
        <nav aria-label="Platform administration navigation" className="flex-1 space-y-1 overflow-y-auto px-3 py-4">
            <p className="px-2.5 pb-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                Platform Operations
            </p>
            {PLATFORM_NAV.map((item) => {
                const Icon = item.icon;
                const active = isPlatformActive(url, item);
                return (
                    <Link
                        key={item.href}
                        href={item.href}
                        aria-current={active ? 'page' : undefined}
                        className={cn(
                            'group flex items-center gap-2.5 rounded-md px-2.5 py-2 text-sm font-medium transition-colors',
                            'focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                            active
                                ? 'bg-accent text-accent-foreground'
                                : 'text-sidebar-foreground/80 hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
                        )}
                    >
                        <Icon
                            className={cn(
                                'h-4 w-4 shrink-0',
                                active ? 'text-primary' : 'text-muted-foreground group-hover:text-foreground',
                            )}
                            aria-hidden="true"
                        />
                        <span className="truncate">{item.label}</span>
                    </Link>
                );
            })}
        </nav>
    );

    const renderFooter = () => (
        <div className="space-y-2 border-t border-sidebar-border p-3">
            <Link
                href={backHref}
                className="flex items-center gap-2 rounded-md border border-sidebar-border bg-card px-3 py-2 text-xs font-medium text-foreground transition-colors hover:bg-muted"
            >
                <ArrowLeft className="h-3.5 w-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span className="truncate">Back to family dashboard</span>
            </Link>
            <button
                type="button"
                onClick={() => router.post(routes.logout())}
                className="flex w-full cursor-pointer items-center gap-2 rounded-md px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-destructive"
            >
                <LogOut className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span>Sign out</span>
            </button>
        </div>
    );

    return (
        <>
            <Head title={`${title} · Platform Admin`} />

            <div className="flex min-h-dvh flex-col bg-background text-foreground">
                <ImpersonationBanner />

                <div className="flex flex-1">
                    {/* Desktop Sidebar */}
                    <aside className="sticky top-0 hidden h-dvh w-64 shrink-0 flex-col border-r border-sidebar-border bg-sidebar md:flex">
                        <div className="flex h-14 shrink-0 items-center justify-between border-b border-sidebar-border px-4">
                            <Link href={routes.platform.dashboard()} className="flex items-center gap-2">
                                <AppLogo showWordmark={false} compact />
                                <div className="min-w-0 leading-tight">
                                    <p className="truncate text-sm font-semibold text-foreground">FamilyFund</p>
                                    <p className="flex items-center gap-1 text-[11px] font-medium text-primary">
                                        <Shield className="h-3 w-3" aria-hidden="true" />
                                        Platform Admin
                                    </p>
                                </div>
                            </Link>
                        </div>

                        {renderNav()}
                        {renderFooter()}
                    </aside>

                    {/* Mobile Drawer */}
                    {mobileOpen && (
                        <div
                            className="fixed inset-0 z-50 flex md:hidden"
                            role="dialog"
                            aria-modal="true"
                            aria-label="Platform navigation menu"
                        >
                            <div
                                className="fixed inset-0 bg-black/45 backdrop-blur-[1px]"
                                aria-hidden="true"
                                onClick={() => setMobileOpen(false)}
                            />
                            <aside className="relative z-10 flex h-full w-72 max-w-[85vw] flex-col bg-sidebar shadow-xl">
                                <div className="flex h-14 shrink-0 items-center justify-between border-b border-sidebar-border px-4">
                                    <div className="flex items-center gap-2">
                                        <AppLogo showWordmark={false} compact />
                                        <span className="text-sm font-semibold text-foreground">Platform Admin</span>
                                    </div>
                                    <button
                                        type="button"
                                        onClick={() => setMobileOpen(false)}
                                        aria-label="Close navigation menu"
                                        className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent hover:text-foreground"
                                    >
                                        <X className="h-5 w-5" aria-hidden="true" />
                                    </button>
                                </div>
                                {renderNav()}
                                {renderFooter()}
                            </aside>
                        </div>
                    )}

                    {/* Main Area */}
                    <div className="flex min-w-0 flex-1 flex-col">
                        <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-card/90 px-4 backdrop-blur-sm sm:px-6">
                            <div className="flex min-w-0 items-center gap-2.5">
                                <button
                                    type="button"
                                    onClick={() => setMobileOpen(true)}
                                    aria-label="Open platform menu"
                                    className="inline-flex h-9 w-9 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground md:hidden"
                                >
                                    <Menu className="h-5 w-5" aria-hidden="true" />
                                </button>
                                <span className="truncate text-sm font-semibold text-foreground">{title}</span>
                            </div>

                            <div className="flex shrink-0 items-center gap-2">
                                <ThemeToggle />
                                <div className="flex items-center gap-2 rounded-full border border-border bg-muted/40 py-1 pr-1 pl-1 sm:pr-3">
                                    <span className="flex h-6 w-6 items-center justify-center rounded-full bg-primary/15 text-[11px] font-semibold text-primary">
                                        {getInitials(auth.user?.name)}
                                    </span>
                                    <span className="hidden text-xs font-medium text-foreground sm:inline">
                                        {auth.user?.name ?? 'Admin'}
                                    </span>
                                </div>
                            </div>
                        </header>

                        <main className="mx-auto w-full max-w-7xl flex-1 px-4 pt-6 pb-12 sm:px-6">
                            <FlashMessages className="mb-5" />
                            {children}
                        </main>
                    </div>
                </div>
            </div>
        </>
    );
}
