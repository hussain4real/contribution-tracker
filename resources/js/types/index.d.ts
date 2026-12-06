import { InertiaLinkProps } from '@inertiajs/vue3';
import type { LucideIcon } from '@lucide/vue';

export interface Auth {
    user: User | null;
    can: Permissions | null;
}

export interface Permissions {
    add_members: boolean;
    manage_members: boolean;
    record_payments: boolean;
    view_financial_transactions: boolean;
    view_family_totals: boolean;
    generate_reports: boolean;
    manage_branches?: boolean;
    manage_roles?: boolean;
    cross_branch_reports?: boolean;
}

export interface BreadcrumbItem {
    title: string;
    href: string;
}

export interface NavItem {
    title: string;
    href: NonNullable<InertiaLinkProps['href']>;
    icon?: LucideIcon;
    isActive?: boolean;
    component?: string;
    fullPageLoad?: boolean;
    exact?: boolean;
    badge?: 'notifications';
    section?: string;
}

export interface Family {
    id: number;
    name: string;
    slug: string;
    currency: string;
    due_day: number;
    branches_enabled?: boolean;
}

export interface BranchOption {
    id: number;
    name: string;
    code: string | null;
    is_head_office: boolean;
}

export interface UserFamily {
    id: number;
    name: string;
    slug: string;
    role: string | null;
    role_label: string | null;
    category_label: string | null;
    is_current: boolean;
}

export interface AppNotification {
    id: string;
    type: string;
    data: {
        contribution_id: number;
        family_name: string;
        period_label: string;
        amount_owed: number;
        total_outstanding?: number;
        due_date: string;
        type: 'reminder' | 'follow_up';
    };
    read_at: string | null;
    created_at: string;
}

export interface Notifications {
    unread_count: number;
    recent: AppNotification[];
}

export interface Flash {
    success?: string | null;
    error?: string | null;
    warning?: string | null;
}

export interface FeatureFlags {
    ai_assistant: boolean;
    predictive_analytics?: boolean;
    paystack_autopay?: boolean;
}

export interface AiWorkflowReview {
    title: string;
    url: string;
    method: 'post' | 'put' | 'patch' | 'delete';
    targets: Record<string, string | number>;
    input: Record<
        string,
        | string
        | number
        | boolean
        | null
        | string[]
        | number[]
        | Record<string, string | number | boolean | null>
    >;
}

export interface FamilyTrial {
    active: boolean;
    ends_at: string;
    fallback_plan: string;
}

export interface AiWorkflowReview {
    title: string;
    url: string;
    method: 'post' | 'put' | 'patch' | 'delete';
    targets: Record<string, string | number>;
    input: Record<
        string,
        | string
        | number
        | boolean
        | null
        | string[]
        | number[]
        | Record<string, string | number | boolean | null>
    >;
}

export interface FamilyTrial {
    active: boolean;
    ends_at: string;
    fallback_plan: string;
}

export interface Subscription {
    plan_name: string | null;
    member_count: number;
    max_members: number | null;
    can_add_members: boolean;
    features: string[];
    trial?: FamilyTrial | null;
}

export interface WebPush {
    enabled: boolean;
    publicKey: string | null;
    subscribed: boolean;
}

export interface ChangelogRelease {
    id: number;
    name: string;
    tag_name: string;
    body: string;
    html_url: string;
    published_at: string;
    prerelease: boolean;
}

export interface ChangelogUpdate {
    latest: ChangelogRelease | null;
    unseen: boolean;
}

export type AppPageProps<
    T extends Record<string, unknown> = Record<string, unknown>,
> = T & {
    name: string;
    quote: { message: string; author: string };
    auth: Auth;
    family: Family | null;
    branches?: BranchOption[];
    families: UserFamily[];
    sidebarOpen: boolean;
    notifications: Notifications | null;
    flash?: Flash;
    featureFlags?: FeatureFlags | null;
    subscription?: Subscription | null;
    aiWorkflowReview?: AiWorkflowReview | { problem: string } | null;
    webPush?: WebPush | null;
    changelogUpdate?: ChangelogUpdate | null;
};

export interface User {
    id: number;
    name: string;
    email: string;
    avatar?: string;
    email_verified_at: string | null;
    role: string;
    role_label: string;
    category: string | null;
    category_label: string | null;
    family_id: number | null;
    current_family_id: number | null;
    is_super_admin: boolean;
    whatsapp_phone: string | null;
    whatsapp_verified_at: string | null;
    created_at?: string;
    updated_at?: string;
}

export type BreadcrumbItemType = BreadcrumbItem;
