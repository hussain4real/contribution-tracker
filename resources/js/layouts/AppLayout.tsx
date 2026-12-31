import { Head, Link, router, usePage } from '@inertiajs/react';
import {
    Activity,
    AlertTriangle,
    ArrowLeftRight,
    BarChart3,
    Bell,
    Building2,
    CalendarCheck2,
    CheckSquare,
    ChevronDown,
    CreditCard,
    FileCheck2,
    Flag,
    GitBranch,
    History,
    Home,
    LayoutDashboard,
    LogOut,
    Megaphone,
    Menu,
    MessageCircle,
    PanelLeftClose,
    PanelLeftOpen,
    Receipt,
    Repeat,
    Scale,
    Settings,
    Shield,
    ShieldCheck,
    SlidersHorizontal,
    Sparkles,
    Target,
    UserPlus,
    Users,
    Wallet,
    X,
} from 'lucide-react';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { AppLogo } from '@/components/AppLogo';
import { FamilySwitcher } from '@/components/FamilySwitcher';
import { FlashMessages } from '@/components/FlashMessages';
import { ImpersonationBanner } from '@/components/ImpersonationBanner';
import { NotificationBell } from '@/components/NotificationBell';
import { ThemeToggle } from '@/components/ThemeToggle';
import { useAppProps } from '@/hooks/useAppProps';
import { routes } from '@/lib/routes';
import { cn, getInitials } from '@/lib/utils';

export interface AppLayoutProps {
    title?: string;
    children: ReactNode;
    fullWidth?: boolean;
    fitViewport?: boolean;
}

interface NavItem {
    label: string;
    href: string;
    icon: typeof LayoutDashboard;
    matchPrefix?: string;
    exact?: boolean;
    badge?: number;
}

interface NavGroup {
    label: string;
    items: NavItem[];
}

function writeSidebarCookie(open: boolean) {
    if (typeof document === 'undefined') return;
    document.cookie = `sidebar_state=${open ? 'true' : 'false'}; path=/; max-age=31536000; SameSite=Lax`;
}

function isNavActive(currentUrl: string, item: NavItem): boolean {
    const pathname = currentUrl.split('?')[0] ?? '/';
    const target = item.matchPrefix ?? item.href;
    if (item.exact) {
        return pathname === target;
    }
    return pathname === target || pathname.startsWith(`${target}/`);
}

function hasPlanFeature(features: string[] | undefined, feature: string): boolean {
    if (!features) return true;
    return features.includes(feature);
}

export function AppLayout({ title, children, fullWidth = false, fitViewport = false }: AppLayoutProps) {
    const { url } = usePage();
    const { auth, family, sidebarOpen: initialSidebarOpen, subscription, featureFlags, notifications } = useAppProps();
    const [sidebarOpen, setSidebarOpen] = useState<boolean>(initialSidebarOpen ?? true);
    const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
    const [userMenuOpen, setUserMenuOpen] = useState(false);
    const userMenuRef = useRef<HTMLDivElement>(null);
    const layout = useRef<HTMLDivElement>(null);

    const slug = family?.slug ?? null;
    const can = auth.can;
    const user = auth.user;
    const features = subscription?.features;
    const unreadCount = notifications?.unread_count ?? 0;

    useEffect(() => {
        const viewport = window.visualViewport;
        const frame = layout.current;
        if (!fitViewport || !viewport || !frame) return;

        // A phone keyboard can move and shrink the visible area without changing 100dvh.
        const resize = () => {
            if (viewport.scale !== 1) return;
            frame.style.height = `${viewport.height}px`;
            frame.style.top = `${viewport.offsetTop}px`;
            frame.toggleAttribute('data-compact', viewport.height < 480 || window.innerHeight - viewport.height > 100);
        };
        resize();
        viewport.addEventListener('resize', resize);
        viewport.addEventListener('scroll', resize);
        return () => {
            viewport.removeEventListener('resize', resize);
            viewport.removeEventListener('scroll', resize);
            frame.style.removeProperty('height');
            frame.style.removeProperty('top');
            frame.removeAttribute('data-compact');
        };
    }, [fitViewport]);

    useEffect(() => {
        setMobileMenuOpen(false);
        setUserMenuOpen(false);
    }, [url]);

    useEffect(() => {
        if (!userMenuOpen) return;
        const onClick = (event: MouseEvent) => {
            if (userMenuRef.current && !userMenuRef.current.contains(event.target as Node)) {
                setUserMenuOpen(false);
            }
        };
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') setUserMenuOpen(false);
        };
        document.addEventListener('mousedown', onClick);
        document.addEventListener('keydown', onKey);
        return () => {
            document.removeEventListener('mousedown', onClick);
            document.removeEventListener('keydown', onKey);
        };
    }, [userMenuOpen]);

    useEffect(() => {
        if (!mobileMenuOpen) return;
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') setMobileMenuOpen(false);
        };
        const prev = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        window.addEventListener('keydown', onKey);
        return () => {
            document.body.style.overflow = prev;
            window.removeEventListener('keydown', onKey);
        };
    }, [mobileMenuOpen]);

    const toggleSidebar = () => {
        setSidebarOpen((prev) => {
            const next = !prev;
            writeSidebarCookie(next);
            return next;
        });
    };

    const navGroups = useMemo<NavGroup[]>(() => {
        if (!slug) {
            return [
                {
                    label: 'Account',
                    items: [
                        { label: 'Profile', href: routes.settings.profile.edit(), icon: Settings },
                        { label: 'Security', href: routes.settings.security.edit(), icon: ShieldCheck },
                        { label: 'Appearance', href: routes.settings.appearance.edit(), icon: SlidersHorizontal },
                    ],
                },
            ];
        }

        const groups: NavGroup[] = [
            {
                label: 'Overview',
                items: [
                    { label: 'Dashboard', href: routes.family.dashboard(slug), icon: LayoutDashboard, exact: true },
                    { label: 'Get Started', href: routes.family.onboarding(slug), icon: Flag },
                    { label: 'Goals', href: routes.family.goals.index(slug), icon: Target },
                    { label: 'Activity', href: routes.family.activity(slug), icon: Activity },
                    {
                        label: 'Notifications',
                        href: routes.family.notifications.index(slug),
                        icon: Bell,
                        badge: unreadCount > 0 ? unreadCount : undefined,
                    },
                ],
            },
            {
                label: 'Contributions',
                items: [
                    {
                        label: 'Contributions',
                        href: routes.family.contributions.index(slug),
                        icon: CalendarCheck2,
                        exact: true,
                    },
                    { label: 'My Contributions', href: routes.family.contributions.my(slug), icon: Wallet },
                    { label: 'Payments', href: routes.family.payments.index(slug), icon: Receipt },
                    ...(hasPlanFeature(features, 'online_payments')
                        ? [{ label: 'Self-Pay', href: routes.family.pay.index(slug), icon: CreditCard, exact: true }]
                        : []),
                    ...(hasPlanFeature(features, 'autopay') && featureFlags?.paystack_autopay !== false
                        ? [{ label: 'Autopay', href: routes.family.pay.autopay.index(slug), icon: Repeat }]
                        : []),
                    ...(hasPlanFeature(features, 'payment_proofs')
                        ? [{ label: 'Payment Proofs', href: routes.family.proofs.index(slug), icon: FileCheck2 }]
                        : []),
                    ...(hasPlanFeature(features, 'disputes')
                        ? [{ label: 'Disputes', href: routes.family.disputes.index(slug), icon: AlertTriangle }]
                        : []),
                ],
            },
            {
                label: 'Governance & Org',
                items: [
                    { label: 'Members', href: routes.family.members.index(slug), icon: Users },
                    { label: 'Households', href: routes.family.households.index(slug), icon: Home },
                    { label: 'Expenses', href: routes.family.expenses.index(slug), icon: ArrowLeftRight },
                    { label: 'Expense Requests', href: routes.family.expenseRequests.index(slug), icon: CheckSquare },
                    { label: 'Expense Budgets', href: routes.family.expenseBudgets.index(slug), icon: Scale },
                    {
                        label: 'Fund Adjustments',
                        href: routes.family.fundAdjustments.index(slug),
                        icon: SlidersHorizontal,
                    },
                    ...(hasPlanFeature(features, 'reconciliation')
                        ? [{ label: 'Reconciliation', href: routes.family.reconciliation.index(slug), icon: Scale }]
                        : []),
                    ...(hasPlanFeature(features, 'campaigns')
                        ? [{ label: 'Campaigns', href: routes.family.campaigns.index(slug), icon: Megaphone }]
                        : []),
                    ...(can?.manage_branches && hasPlanFeature(features, 'branches')
                        ? [{ label: 'Branches', href: routes.family.branches.index(slug), icon: GitBranch }]
                        : []),
                    ...(can?.manage_roles && hasPlanFeature(features, 'custom_roles')
                        ? [{ label: 'Custom Roles', href: routes.family.roles.index(slug), icon: Shield }]
                        : []),
                ],
            },
            {
                label: 'Reports & AI',
                items: [
                    ...(hasPlanFeature(features, 'reports')
                        ? [{ label: 'Reports', href: routes.family.reports.index(slug), icon: BarChart3 }]
                        : []),
                    ...(can?.generate_reports &&
                    hasPlanFeature(features, 'reports') &&
                    featureFlags?.predictive_analytics === true
                        ? [{ label: 'Payment Risk', href: routes.family.paymentRisk.index(slug), icon: AlertTriangle }]
                        : []),
                    ...(hasPlanFeature(features, 'ai_assistant') && featureFlags?.ai_assistant !== false
                        ? [{ label: 'AI Assistant', href: routes.family.ai.index(slug), icon: Sparkles }]
                        : []),
                    ...(hasPlanFeature(features, 'whatsapp_messaging')
                        ? [
                              {
                                  label: 'WhatsApp Inbox',
                                  href: routes.family.inbox.whatsapp.index(slug),
                                  icon: MessageCircle,
                              },
                          ]
                        : []),
                ],
            },
            {
                label: 'Family',
                items: [
                    { label: 'Family Settings', href: routes.family.settings.edit(slug), icon: Building2 },
                    { label: 'Invitations', href: routes.family.settings.invitations(slug), icon: UserPlus },
                    { label: 'Subscription', href: routes.family.subscription.index(slug), icon: CreditCard },
                    { label: 'Changelog', href: routes.family.changelog(slug), icon: History },
                ],
            },
        ];

        return groups.filter((g) => g.items.length > 0);
    }, [slug, can, features, featureFlags, unreadCount]);

    const mobileTabs = useMemo<NavItem[]>(() => {
        if (!slug) return [];
        return [
            { label: 'Home', href: routes.family.dashboard(slug), icon: LayoutDashboard, exact: true },
            { label: 'Dues', href: routes.family.contributions.index(slug), icon: CalendarCheck2, exact: true },
            can?.record_payments
                ? { label: 'Payments', href: routes.family.payments.index(slug), icon: Receipt }
                : { label: 'My Dues', href: routes.family.contributions.my(slug), icon: Wallet },
            { label: 'Members', href: routes.family.members.index(slug), icon: Users },
        ];
    }, [slug, can?.record_payments]);

    const handleLogout = () => {
        router.post(routes.logout());
    };

    const renderSidebarNav = (collapsed: boolean) => (
        <nav aria-label="Primary navigation" className="flex-1 space-y-5 overflow-y-auto px-2.5 py-4">
            {navGroups.map((group) => (
                <div key={group.label} className="space-y-1">
                    {!collapsed && (
                        <p className="px-2.5 pb-1 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                            {group.label}
                        </p>
                    )}
                    {group.items.map((item) => {
                        const Icon = item.icon;
                        const active = isNavActive(url, item);
                        return (
                            <Link
                                key={item.href}
                                href={item.href}
                                title={collapsed ? item.label : undefined}
                                aria-current={active ? 'page' : undefined}
                                className={cn(
                                    'group flex items-center gap-2.5 rounded-md px-2.5 py-2 text-sm font-medium transition-colors',
                                    'focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                                    active
                                        ? 'bg-accent text-accent-foreground'
                                        : 'text-sidebar-foreground/80 hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
                                    collapsed && 'justify-center px-2',
                                )}
                            >
                                <Icon
                                    className={cn(
                                        'h-4 w-4 shrink-0',
                                        active ? 'text-primary' : 'text-muted-foreground group-hover:text-foreground',
                                    )}
                                    aria-hidden="true"
                                />
                                {!collapsed && <span className="min-w-0 flex-1 truncate">{item.label}</span>}
                                {!collapsed && item.badge && (
                                    <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1.5 text-[11px] font-semibold text-primary-foreground tabular-money">
                                        {item.badge > 99 ? '99+' : item.badge}
                                    </span>
                                )}
                            </Link>
                        );
                    })}
                </div>
            ))}
        </nav>
    );

    return (
        <>
            {title && <Head title={title} />}

            <div
                ref={layout}
                className={cn(
                    'flex flex-col bg-background text-foreground',
                    fitViewport ? 'group/viewport fixed inset-x-0 top-0 h-dvh overflow-hidden' : 'min-h-dvh',
                )}
            >
                <ImpersonationBanner />

                <div className={cn('flex flex-1', fitViewport && 'min-h-0')}>
                    {/* Desktop Sidebar */}
                    <aside
                        className={cn(
                            'sticky top-0 hidden shrink-0 flex-col border-r border-sidebar-border bg-sidebar transition-[width] duration-200 md:flex',
                            fitViewport ? 'h-full' : 'h-dvh',
                            sidebarOpen ? 'w-64' : 'w-[68px]',
                        )}
                    >
                        <div
                            className={cn(
                                'flex h-14 shrink-0 items-center justify-between border-b border-sidebar-border px-3.5',
                                !sidebarOpen && 'justify-center px-2',
                            )}
                        >
                            <Link
                                href={slug ? routes.family.dashboard(slug) : routes.legacyDashboard()}
                                className="min-w-0"
                            >
                                <AppLogo showWordmark={sidebarOpen} compact />
                            </Link>
                        </div>

                        {slug && (
                            <div className="border-b border-sidebar-border/70 p-2.5">
                                <FamilySwitcher collapsed={!sidebarOpen} />
                            </div>
                        )}

                        {renderSidebarNav(!sidebarOpen)}

                        <div className="shrink-0 border-t border-sidebar-border p-2.5">
                            <button
                                type="button"
                                onClick={toggleSidebar}
                                aria-label={sidebarOpen ? 'Collapse sidebar' : 'Expand sidebar'}
                                className={cn(
                                    'flex w-full cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground',
                                    !sidebarOpen && 'justify-center px-2',
                                )}
                            >
                                {sidebarOpen ? (
                                    <>
                                        <PanelLeftClose className="h-4 w-4 shrink-0" aria-hidden="true" />
                                        <span>Collapse</span>
                                    </>
                                ) : (
                                    <PanelLeftOpen className="h-4 w-4 shrink-0" aria-hidden="true" />
                                )}
                            </button>
                        </div>
                    </aside>

                    {/* Mobile Drawer */}
                    {mobileMenuOpen && (
                        <div
                            className="fixed inset-0 z-50 flex md:hidden"
                            role="dialog"
                            aria-modal="true"
                            aria-label="Navigation menu"
                        >
                            <div
                                className="fixed inset-0 bg-black/45 backdrop-blur-[1px]"
                                aria-hidden="true"
                                onClick={() => setMobileMenuOpen(false)}
                            />
                            <aside className="relative z-10 flex h-full w-72 max-w-[85vw] flex-col bg-sidebar shadow-xl">
                                <div className="flex h-14 shrink-0 items-center justify-between border-b border-sidebar-border px-4">
                                    <AppLogo compact />
                                    <button
                                        type="button"
                                        onClick={() => setMobileMenuOpen(false)}
                                        aria-label="Close navigation menu"
                                        className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent hover:text-foreground"
                                    >
                                        <X className="h-5 w-5" aria-hidden="true" />
                                    </button>
                                </div>
                                {slug && (
                                    <div className="border-b border-sidebar-border/70 p-3">
                                        <FamilySwitcher />
                                    </div>
                                )}
                                {renderSidebarNav(false)}
                            </aside>
                        </div>
                    )}

                    {/* Main Column */}
                    <div className="flex min-w-0 flex-1 flex-col">
                        <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-card/90 px-4 backdrop-blur-sm sm:px-6">
                            <div className="flex min-w-0 items-center gap-2.5">
                                <button
                                    type="button"
                                    onClick={() => setMobileMenuOpen(true)}
                                    aria-label="Open navigation menu"
                                    className="inline-flex h-9 w-9 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground md:hidden"
                                >
                                    <Menu className="h-5 w-5" aria-hidden="true" />
                                </button>
                                <div className="min-w-0">
                                    {title ? (
                                        <span className="block truncate text-sm font-semibold text-foreground">
                                            {title}
                                        </span>
                                    ) : (
                                        <span className="block truncate text-sm font-semibold text-foreground">
                                            {family?.name ?? 'FamilyFund'}
                                        </span>
                                    )}
                                </div>
                            </div>

                            <div className="flex shrink-0 items-center gap-1.5">
                                <ThemeToggle />
                                <NotificationBell />

                                <div ref={userMenuRef} className="relative">
                                    <button
                                        type="button"
                                        aria-expanded={userMenuOpen}
                                        aria-haspopup="menu"
                                        onClick={() => setUserMenuOpen((prev) => !prev)}
                                        className="flex cursor-pointer items-center gap-2 rounded-full py-1 pr-2 pl-1 text-sm transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                                    >
                                        <span className="flex h-7 w-7 items-center justify-center rounded-full bg-primary/12 text-xs font-semibold text-primary">
                                            {getInitials(user?.name)}
                                        </span>
                                        <span className="hidden max-w-[140px] truncate text-xs font-medium text-foreground sm:block">
                                            {user?.name ?? 'Account'}
                                        </span>
                                        <ChevronDown
                                            className="hidden h-3.5 w-3.5 text-muted-foreground sm:block"
                                            aria-hidden="true"
                                        />
                                    </button>

                                    {userMenuOpen && (
                                        <div
                                            role="menu"
                                            className="absolute right-0 z-40 mt-2 w-60 overflow-hidden rounded-lg border border-border bg-popover p-1 shadow-lg"
                                        >
                                            <div className="border-b border-border/70 px-3 py-2.5">
                                                <p className="truncate text-sm font-semibold text-foreground">
                                                    {user?.name}
                                                </p>
                                                <p className="truncate text-xs text-muted-foreground">{user?.email}</p>
                                                {user?.role_label && (
                                                    <p className="mt-1 text-[11px] font-medium text-primary">
                                                        {user.role_label}
                                                    </p>
                                                )}
                                            </div>

                                            <div className="py-1">
                                                <Link
                                                    href={routes.settings.profile.edit()}
                                                    onClick={() => setUserMenuOpen(false)}
                                                    className="flex items-center gap-2.5 rounded-md px-3 py-2 text-sm text-foreground transition-colors hover:bg-muted"
                                                >
                                                    <Settings
                                                        className="h-4 w-4 text-muted-foreground"
                                                        aria-hidden="true"
                                                    />
                                                    <span>Account Settings</span>
                                                </Link>

                                                {user?.is_super_admin && (
                                                    <Link
                                                        href={routes.platform.dashboard()}
                                                        onClick={() => setUserMenuOpen(false)}
                                                        className="flex items-center gap-2.5 rounded-md px-3 py-2 text-sm text-foreground transition-colors hover:bg-muted"
                                                    >
                                                        <Shield className="h-4 w-4 text-primary" aria-hidden="true" />
                                                        <span>Platform Admin</span>
                                                    </Link>
                                                )}
                                            </div>

                                            <div className="border-t border-border/70 pt-1">
                                                <button
                                                    type="button"
                                                    onClick={handleLogout}
                                                    className="flex w-full cursor-pointer items-center gap-2.5 rounded-md px-3 py-2 text-left text-sm text-destructive transition-colors hover:bg-red-50 dark:hover:bg-red-950/40"
                                                >
                                                    <LogOut className="h-4 w-4" aria-hidden="true" />
                                                    <span>Sign out</span>
                                                </button>
                                            </div>
                                        </div>
                                    )}
                                </div>
                            </div>
                        </header>

                        <main
                            className={cn(
                                'mx-auto w-full flex-1',
                                fitViewport
                                    ? 'flex min-h-0 flex-col md:p-4 lg:px-6 lg:py-5'
                                    : 'px-4 pt-6 pb-24 sm:px-6 md:pb-10',
                                fullWidth ? 'max-w-none' : 'max-w-6xl',
                            )}
                        >
                            <FlashMessages className={fitViewport ? 'max-h-[25%] shrink-0 overflow-y-auto' : 'mb-5'} />
                            {children}
                        </main>
                    </div>
                </div>

                {/* Mobile Bottom Navigation */}
                {mobileTabs.length > 0 && (
                    <nav
                        aria-label="Mobile quick navigation"
                        className={cn(
                            'pb-safe z-30 border-t border-border bg-card/95 backdrop-blur-sm md:hidden',
                            fitViewport ? 'shrink-0 group-data-compact/viewport:hidden' : 'fixed inset-x-0 bottom-0',
                        )}
                    >
                        <div className="grid grid-cols-5">
                            {mobileTabs.map((item) => {
                                const Icon = item.icon;
                                const active = isNavActive(url, item);
                                return (
                                    <Link
                                        key={item.href}
                                        href={item.href}
                                        aria-current={active ? 'page' : undefined}
                                        className={cn(
                                            'app-tap flex flex-col items-center justify-center gap-1 py-2 text-[11px] font-medium',
                                            active ? 'text-primary' : 'text-muted-foreground',
                                        )}
                                    >
                                        <Icon className="h-5 w-5" aria-hidden="true" />
                                        <span className="truncate">{item.label}</span>
                                    </Link>
                                );
                            })}
                            <button
                                type="button"
                                onClick={() => setMobileMenuOpen(true)}
                                className="app-tap flex cursor-pointer flex-col items-center justify-center gap-1 py-2 text-[11px] font-medium text-muted-foreground"
                            >
                                <Menu className="h-5 w-5" aria-hidden="true" />
                                <span>More</span>
                            </button>
                        </div>
                    </nav>
                )}
            </div>
        </>
    );
}
