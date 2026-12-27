export type Role = 'admin' | 'financial_secretary' | 'member';
export type MemberCategory = 'employed' | 'unemployed' | 'student';
export type PaymentStatus = 'paid' | 'partial' | 'unpaid' | 'overdue';
export type PaymentMethod = 'cash' | 'bank_transfer' | 'paystack' | 'other';
export type DisputeStatus = 'open' | 'under_review' | 'resolved' | 'rejected';
export type PaymentProofStatus = 'pending' | 'approved' | 'rejected';
export type CampaignStatus = 'draft' | 'active' | 'closed' | 'cancelled';
export type AutopayStatus = 'active' | 'paused' | 'revoked';
export type ReconciliationStatus = 'unmatched' | 'matched' | 'ignored';
export type ThemeMode = 'light' | 'dark' | 'system';

export interface AuthUser {
    id: number;
    name: string;
    email: string;
    email_verified_at: string | null;
    role: Role;
    role_label: string;
    category: MemberCategory | (string & {}) | null;
    category_label: string | null;
    family_id: number | null;
    current_family_id: number | null;
    family_category_id: number | null;
    is_super_admin: boolean;
    whatsapp_phone: string | null;
    whatsapp_verified_at: string | null;
}

export interface Permissions {
    view_financial_transactions: boolean;
    view_family_totals: boolean;
    add_members: boolean;
    manage_members: boolean;
    record_payments: boolean;
    generate_reports: boolean;
    manage_branches: boolean;
    manage_roles: boolean;
    cross_branch_reports: boolean;
}

export interface FamilySummary {
    id: number;
    name: string;
    slug: string;
    currency: string;
    due_day: number;
    bank_name: string | null;
    account_name: string | null;
    account_number: string | null;
    branches_enabled: boolean;
}

export interface UserFamilyOption {
    id: number;
    name: string;
    slug: string;
    role: Role;
    role_label: string;
}

export interface BranchSummary {
    id: number;
    name: string;
    code: string | null;
    is_head_office: boolean;
}

export interface TrialInfo {
    active: boolean;
    ends_at?: string | null;
    days_remaining?: number;
}

export interface SubscriptionSummary {
    plan_name: string | null;
    member_count: number;
    max_members: number | null;
    can_add_members: boolean;
    features: string[];
    trial: TrialInfo | null;
}

export interface FeatureFlags {
    ai_assistant: boolean;
    paystack_autopay: boolean;
    predictive_analytics: boolean;
}

export interface WebPushConfig {
    enabled: boolean;
    publicKey: string | null;
    subscribed: boolean;
}

export interface NotificationItem {
    id: string;
    type: string;
    data: {
        title?: string;
        message?: string;
        body?: string;
        url?: string;
        action_url?: string;
        kind?: string;
        [key: string]: unknown;
    };
    read_at: string | null;
    created_at: string;
}

export interface NotificationsSharedProp {
    unread_count?: number;
    recent?: NotificationItem[];
}

export interface FlashMessages {
    success?: string | null;
    error?: string | null;
    warning?: string | null;
}

export interface SharedProps {
    [key: string]: unknown;
    name: string;
    quote: {
        message: string;
        author: string;
    };
    auth: {
        user: AuthUser | null;
        can: Permissions | null;
    };
    family: FamilySummary | null;
    branches?: BranchSummary[];
    families?: UserFamilyOption[];
    flash: FlashMessages;
    subscription?: SubscriptionSummary | null;
    sidebarOpen: boolean;
    impersonating: boolean;
    featureFlags?: FeatureFlags;
    webPush?: WebPushConfig;
    notifications?: NotificationsSharedProp;
    errors?: Record<string, string>;
}

export interface PaginationLink {
    url: string | null;
    label: string;
    active: boolean;
}

export interface Paginated<T> {
    data: T[];
    current_page: number;
    last_page: number;
    per_page: number;
    total: number;
    from: number | null;
    to: number | null;
    prev_page_url?: string | null;
    next_page_url?: string | null;
    links?: PaginationLink[];
}

export interface ErrorPageProps {
    error: {
        status: number;
        message: string;
    };
}

// Common Domain DTOs used across pages
export interface MemberDTO {
    id: number;
    user_id?: number;
    name: string;
    email: string;
    phone?: string | null;
    role: Role;
    role_label: string;
    category?: string | null;
    category_label?: string | null;
    family_category_id?: number | null;
    monthly_amount?: number;
    archived_at?: string | null;
    created_at?: string;
}

export interface ContributionDTO {
    id: number;
    user_id: number;
    member_name?: string;
    year: number;
    month: number;
    period_label?: string;
    expected_amount: number;
    paid_amount: number;
    balance: number;
    status: PaymentStatus;
    status_label?: string;
    due_date?: string | null;
    paid_at?: string | null;
}

export interface PaymentDTO {
    id: number;
    batch_id?: number | null;
    contribution_id?: number | null;
    member_name?: string;
    amount: number;
    method: PaymentMethod;
    method_label?: string;
    reference?: string | null;
    notes?: string | null;
    paid_at: string;
    reversed_at?: string | null;
}

export interface ExpenseDTO {
    id: number;
    title: string;
    description?: string | null;
    category?: string | null;
    amount: number;
    incurred_at: string;
    recorded_by?: string | null;
    reversed_at?: string | null;
}

export interface FamilyGoalDTO {
    id: number;
    title: string;
    description?: string | null;
    target_amount: number;
    current_amount: number;
    due_date?: string | null;
    measure?: string;
    archived_at?: string | null;
}

export interface PlanDTO {
    id: number;
    name: string;
    slug: string;
    description?: string | null;
    price_monthly?: number;
    price_yearly?: number;
    currency: string;
    max_members: number | null;
    features: string[];
    is_active: boolean;
}
