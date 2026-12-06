import { index as aiIndex } from '@/actions/App/Http/Controllers/AiChatController';
import { index as autopayIndex } from '@/actions/App/Http/Controllers/AutopayController';
import { index as branchesIndex } from '@/actions/App/Http/Controllers/BranchController';
import { index as campaignsIndex } from '@/actions/App/Http/Controllers/CampaignController';
import {
    index as contributionsIndex,
    my as myContributions,
} from '@/actions/App/Http/Controllers/ContributionController';
import { index as expensesIndex } from '@/actions/App/Http/Controllers/ExpenseController';
import { index as activityIndex } from '@/actions/App/Http/Controllers/FamilyActivityController';
import { index as goalsIndex } from '@/actions/App/Http/Controllers/FamilyGoalController';
import { index as onboardingIndex } from '@/actions/App/Http/Controllers/FamilyOnboardingController';
import { index as rolesIndex } from '@/actions/App/Http/Controllers/FamilyRoleController';
import { edit as familySettings } from '@/actions/App/Http/Controllers/FamilySettingsController';
import { index as fundAdjustmentsIndex } from '@/actions/App/Http/Controllers/FundAdjustmentController';
import { index as householdsIndex } from '@/actions/App/Http/Controllers/HouseholdController';
import { index as invitationsIndex } from '@/actions/App/Http/Controllers/InvitationController';
import { index as membersIndex } from '@/actions/App/Http/Controllers/MemberController';
import { show as payContributions } from '@/actions/App/Http/Controllers/MemberPaymentController';
import { index as notificationsIndex } from '@/actions/App/Http/Controllers/NotificationController';
import { index as paymentsIndex } from '@/actions/App/Http/Controllers/PaymentController';
import { index as disputesIndex } from '@/actions/App/Http/Controllers/PaymentDisputeController';
import { index as paymentProofsIndex } from '@/actions/App/Http/Controllers/PaymentProofController';
import { index as reconciliationIndex } from '@/actions/App/Http/Controllers/ReconciliationController';
import { index as reportsIndex } from '@/actions/App/Http/Controllers/ReportController';
import { index as subscriptionIndex } from '@/actions/App/Http/Controllers/SubscriptionController';
import { index as whatsappInboxIndex } from '@/actions/App/Http/Controllers/WhatsAppInboxController';
import { toUrl, urlIsActive } from '@/lib/utils';
import { changelog, dashboard } from '@/routes';
import { index as paymentRiskIndex } from '@/routes/payment-risk';
import { edit as editProfile } from '@/routes/profile';
import type { AppPageProps, NavItem } from '@/types';
import { usePage } from '@inertiajs/vue3';
import {
    Activity,
    Bell,
    Building2,
    ClipboardList,
    CreditCard,
    FileBarChart2,
    FileText,
    Flag,
    Globe,
    Home,
    Landmark,
    LayoutGrid,
    Mail,
    MessageCircle,
    MessageSquare,
    Receipt,
    Rocket,
    Scale,
    ScanSearch,
    Settings,
    Shield,
    ShieldCheck,
    Sparkles,
    Target,
    User,
    Users,
    Wallet,
} from '@lucide/vue';
import { computed } from 'vue';

type NavigationGroup = {
    label?: string;
    items: NavItem[];
};

export function navItemIsActive(
    item: NavItem,
    currentUrl: string,
    currentComponent: string,
): boolean {
    if (urlIsActive(item.href, currentUrl, item.exact ?? false)) {
        return true;
    }

    if (!item.component) {
        return false;
    }

    return (
        currentComponent === item.component ||
        currentComponent.startsWith(`${item.component}/`)
    );
}

export function useAppNavigation() {
    const page = usePage<AppPageProps>();
    const subscriptionFeatures = computed(
        () => page.props.subscription?.features ?? [],
    );
    const hasSubscriptionFeature = (feature: string) =>
        subscriptionFeatures.value.includes(feature);
    const canRecordPayments = computed(
        () => page.props.auth?.can?.record_payments === true,
    );

    const hasOnlinePayments = computed(() =>
        hasSubscriptionFeature('online_payments'),
    );

    const dashboardItem = computed<NavItem>(() => ({
        title: 'Dashboard',
        href: dashboard(),
        icon: LayoutGrid,
        component: 'Dashboard/Index',
        section: 'Overview',
    }));

    const goalsItem = computed<NavItem>(() => ({
        title: 'Goals',
        href: goalsIndex(),
        icon: Target,
        component: 'Family/Goals',
        section: 'Overview',
    }));

    const registerItem = computed<NavItem>(() => ({
        title: 'Register',
        href: contributionsIndex(),
        icon: ClipboardList,
        component: 'Contributions/Index',
        exact: true,
        section: 'Collections',
    }));

    const myContributionsItem = computed<NavItem>(() => ({
        title: 'My Contributions',
        href: myContributions(),
        icon: Wallet,
        component: 'Contributions/My',
        section: 'Collections',
    }));

    const paymentsItem = computed<NavItem>(() => ({
        title: 'Payments',
        href: paymentsIndex(),
        icon: CreditCard,
        component: 'Payments/Index',
        section: 'Collections',
    }));

    const payItem = computed<NavItem>(() => ({
        title: 'Pay',
        href: payContributions(),
        icon: CreditCard,
        component: 'Pay/Index',
        section: 'Collections',
    }));

    const autopayItem = computed<NavItem>(() => ({
        title: 'Autopay',
        href: autopayIndex(),
        icon: CreditCard,
        component: 'Pay/Autopay',
        section: 'Collections',
    }));

    const paymentProofsItem = computed<NavItem>(() => ({
        title: 'Payment Proofs',
        href: paymentProofsIndex(),
        icon: FileText,
        component: 'Payments/Proofs',
        section: 'Collections',
    }));

    const disputesItem = computed<NavItem>(() => ({
        title: 'Disputes',
        href: disputesIndex(),
        icon: MessageSquare,
        component: 'Disputes',
        section: 'Collections',
    }));

    const membersItem = computed<NavItem>(() => ({
        title: 'Members',
        href: membersIndex(),
        icon: Users,
        component: 'Members/Index',
        section: 'Collections',
    }));

    const householdsItem = computed<NavItem>(() => ({
        title: 'Households',
        href: householdsIndex(),
        icon: Home,
        component: 'Households/Index',
        section: 'Collections',
    }));

    const campaignsItem = computed<NavItem>(() => ({
        title: 'Campaigns',
        href: campaignsIndex(),
        icon: Flag,
        component: 'Campaigns',
        section: 'Collections',
    }));

    const notificationsItem = computed<NavItem>(() => ({
        title: 'Notifications',
        href: notificationsIndex(),
        icon: Bell,
        component: 'Notifications/Index',
        badge: 'notifications',
        section: 'Workspace',
    }));

    const sidebarGroups = computed<NavigationGroup[]>(() => {
        const canViewTotals = page.props.auth?.can?.view_family_totals === true;
        const canViewTransactions =
            page.props.auth?.can?.view_financial_transactions === true;
        const canGenerateReports =
            page.props.auth?.can?.generate_reports === true;

        const overviewItems: NavItem[] = [dashboardItem.value];
        if (canViewTotals) {
            overviewItems.push(goalsItem.value);
        }
        if (canViewTransactions) {
            overviewItems.push({
                title: 'Activity',
                href: activityIndex(),
                icon: Activity,
                component: 'Family/Activity',
                section: 'Overview',
            });
        }

        const collectionItems: NavItem[] = [];
        if (canRecordPayments.value) {
            collectionItems.push(registerItem.value);
            collectionItems.push(paymentsItem.value);
        }
        collectionItems.push(myContributionsItem.value);
        if (hasOnlinePayments.value) {
            collectionItems.push(payItem.value);
        }
        if (
            hasSubscriptionFeature('autopay') &&
            page.props.featureFlags?.paystack_autopay === true
        ) {
            collectionItems.push(autopayItem.value);
        }
        if (hasSubscriptionFeature('payment_proofs')) {
            collectionItems.push(paymentProofsItem.value);
        }
        if (hasSubscriptionFeature('disputes')) {
            collectionItems.push(disputesItem.value);
        }
        collectionItems.push(membersItem.value);
        collectionItems.push(householdsItem.value);
        if (hasSubscriptionFeature('campaigns')) {
            collectionItems.push(campaignsItem.value);
        }

        const treasuryItems: NavItem[] = [];
        if (canViewTransactions) {
            treasuryItems.push({
                title: 'Expenses',
                href: expensesIndex(),
                icon: Receipt,
                component: 'Expenses/Index',
                section: 'Treasury',
            });
            treasuryItems.push({
                title: 'Fund Adjustments',
                href: fundAdjustmentsIndex(),
                icon: Landmark,
                component: 'FundAdjustments/Index',
                section: 'Treasury',
            });
        }
        if (canGenerateReports && hasSubscriptionFeature('reconciliation')) {
            treasuryItems.push({
                title: 'Reconciliation',
                href: reconciliationIndex(),
                icon: Scale,
                component: 'Reconciliation/Index',
                section: 'Treasury',
            });
        }
        if (canGenerateReports && hasSubscriptionFeature('reports')) {
            treasuryItems.push({
                title: 'Reports',
                href: reportsIndex(),
                icon: FileBarChart2,
                component: 'Reports/Index',
                section: 'Treasury',
            });

            if (page.props.featureFlags?.predictive_analytics === true) {
                treasuryItems.push({
                    title: 'Payment Risk',
                    href: paymentRiskIndex(),
                    icon: ScanSearch,
                    component: 'PaymentRisk/Index',
                    section: 'Treasury',
                });
            }
        }

        const workspaceItems: NavItem[] = [];
        if (
            canGenerateReports &&
            hasSubscriptionFeature('whatsapp_messaging')
        ) {
            workspaceItems.push({
                title: 'WhatsApp Inbox',
                href: whatsappInboxIndex(),
                icon: MessageCircle,
                component: 'Inbox/Index',
                section: 'Workspace',
            });
        }
        if (
            page.props.featureFlags?.ai_assistant &&
            hasSubscriptionFeature('ai_assistant')
        ) {
            workspaceItems.push({
                title: 'AI Assistant',
                href: aiIndex(),
                icon: MessageSquare,
                component: 'Ai/Chat',
                section: 'Workspace',
            });
        }
        workspaceItems.push(notificationsItem.value);
        workspaceItems.push({
            title: "What's New",
            href: changelog(),
            icon: Rocket,
            component: 'Changelog/Index',
            section: 'Workspace',
        });

        const groups: NavigationGroup[] = [
            { label: 'Overview', items: overviewItems },
            { label: 'Collections', items: collectionItems },
        ];

        if (treasuryItems.length > 0) {
            groups.push({ label: 'Treasury', items: treasuryItems });
        }

        groups.push({ label: 'Workspace', items: workspaceItems });

        return groups;
    });

    const primaryItems = computed<NavItem[]>(() =>
        sidebarGroups.value.flatMap((group) => group.items),
    );

    const adminItems = computed<NavItem[]>(() => {
        const isAdmin = page.props.auth?.user?.role === 'admin';
        const canAddMembers = page.props.auth?.can?.add_members === true;
        const items: NavItem[] = [];

        if (isAdmin) {
            items.push({
                title: 'Get started',
                href: onboardingIndex(),
                icon: Rocket,
                component: 'Family/Onboarding',
                section: 'Family Admin',
            });
            items.push({
                title: 'Family Settings',
                href: familySettings(),
                icon: Settings,
                component: 'Family/Settings',
                section: 'Family Admin',
            });
        }

        if (canAddMembers) {
            items.push({
                title: 'Invitations',
                href: invitationsIndex(),
                icon: Mail,
                component: 'Family/Invitations',
                section: 'Family Admin',
            });
        }

        if (
            page.props.auth?.can?.manage_branches === true &&
            hasSubscriptionFeature('branches')
        ) {
            items.push({
                title: 'Branches',
                href: branchesIndex(),
                icon: Building2,
                component: 'Branches/Index',
                section: 'Family Admin',
            });
        }

        if (
            page.props.auth?.can?.manage_roles === true &&
            hasSubscriptionFeature('custom_roles')
        ) {
            items.push({
                title: 'Roles',
                href: rolesIndex(),
                icon: ShieldCheck,
                component: 'Roles/Index',
                section: 'Family Admin',
            });
        }

        if (isAdmin) {
            items.push({
                title: 'Subscription',
                href: subscriptionIndex(),
                icon: Sparkles,
                component: 'Subscription/Index',
                section: 'Family Admin',
            });
        }

        return items;
    });

    const platformItems = computed<NavItem[]>(() => {
        if (!page.props.auth?.user?.is_super_admin) {
            return [];
        }

        return [
            {
                title: 'Platform Admin',
                href: '/platform',
                icon: Globe,
                fullPageLoad: true,
                exact: true,
                section: 'Super Admin',
            },
        ];
    });

    const footerItems: NavItem[] = [
        {
            title: 'Privacy Policy',
            href: '/privacy',
            icon: Shield,
        },
        {
            title: 'Terms of Service',
            href: '/terms',
            icon: FileText,
        },
    ];

    const mobileTabs = computed<NavItem[]>(() => {
        if (canRecordPayments.value) {
            return [
                dashboardItem.value,
                registerItem.value,
                paymentsItem.value,
                notificationsItem.value,
            ];
        }

        const memberThirdTab = hasOnlinePayments.value
            ? payItem.value
            : page.props.auth?.can?.view_family_totals
              ? goalsItem.value
              : membersItem.value;

        return [
            dashboardItem.value,
            {
                ...myContributionsItem.value,
                title: 'My Dues',
            },
            memberThirdTab,
            notificationsItem.value,
        ];
    });

    const moreGroups = computed<NavigationGroup[]>(() => {
        const tabUrls = new Set(
            mobileTabs.value.map((item) => toUrl(item.href)),
        );
        const overflowGroups = sidebarGroups.value
            .map((group) => ({
                label: group.label,
                items: group.items.filter(
                    (item) => !tabUrls.has(toUrl(item.href)),
                ),
            }))
            .filter((group) => group.items.length > 0);

        return [
            ...overflowGroups,
            {
                items: [
                    {
                        title: 'Profile',
                        href: editProfile(),
                        icon: User,
                        component: 'settings/Profile',
                        section: 'Account',
                    },
                ],
            },
            { label: 'Family Admin', items: adminItems.value },
            { label: 'Super Admin', items: platformItems.value },
        ];
    });

    return {
        sidebarGroups,
        primaryItems,
        adminItems,
        platformItems,
        footerItems,
        mobileTabs,
        moreGroups,
    };
}
