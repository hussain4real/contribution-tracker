<script setup lang="ts">
import {
    generate,
    my as myContributions,
    show as showContribution,
} from '@/actions/App/Http/Controllers/ContributionController';
import { index as expenseRequests } from '@/actions/App/Http/Controllers/ExpenseRequestController';
import { index as activity } from '@/actions/App/Http/Controllers/FamilyActivityController';
import { index as onboardingIndex } from '@/actions/App/Http/Controllers/FamilyOnboardingController';
import { show as payContributions } from '@/actions/App/Http/Controllers/MemberPaymentController';
import {
    create as createPayment,
    index as paymentsIndex,
} from '@/actions/App/Http/Controllers/PaymentController';
import AccountDetails from '@/components/AccountDetails.vue';
import BranchFilterSelect from '@/components/BranchFilterSelect.vue';
import AggregateStats from '@/components/contributions/AggregateStats.vue';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import FinancialOverviewCard, {
    type FinancialOverview,
} from '@/components/dashboard/FinancialOverview.vue';
import MemberContributionStatus from '@/components/dashboard/MemberContributionStatus.vue';
import type {
    OverdueContent,
    OverdueMember,
} from '@/components/dashboard/OverdueMembersModal.vue';
import OverdueMembersModal from '@/components/dashboard/OverdueMembersModal.vue';
import RecentPayments from '@/components/dashboard/RecentPayments.vue';
import SummaryCards from '@/components/dashboard/SummaryCards.vue';
import FamilyTrialNotice from '@/components/FamilyTrialNotice.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { dashboard } from '@/routes';
import { type BreadcrumbItem } from '@/types';
import type { MonthlyBreakdown, PaymentStatus } from '@/types/dashboard';
import { Head, Link, router, usePage, usePoll } from '@inertiajs/vue3';
import {
    ArrowRight,
    BellRing,
    CreditCard,
    Plus,
    ReceiptText,
} from '@lucide/vue';
import { computed, ref } from 'vue';

// Auto-refresh dashboard every 30 seconds (T052)
const page = usePage();

usePoll(30000, { except: ['overdue_members'] });

// Props types
interface Summary {
    total_members: number;
    total_expected: number;
    total_collected: number;
    current_month_collected: number;
    total_outstanding: number;
    overdue_count: number;
    current_month_collection_rate: number;
    monthly_breakdown: MonthlyBreakdown[];
}

interface MemberStatus {
    id: number;
    name: string;
    category: string | null;
    category_label: string | null;
    expected_amount: number;
    total_paid: number;
    current_month_status: PaymentStatus;
    current_month_balance: number;
    accrued_balance: number;
    contribution_id: number;
}

interface RecentPayment {
    id: number;
    amount: number;
    paid_at: string;
    member_name: string;
    category: string;
    recorded_by: string | null;
    month: number;
    year: number;
}

interface FamilyAggregate {
    total_expected: number;
    total_collected: number;
    total_outstanding: number;
    collection_rate: number;
}

interface Personal {
    expected_amount: number;
    total_paid: number;
    current_month_balance: number;
    current_month_status: PaymentStatus;
}

// Admin/FS view
interface AdminProps {
    summary: Summary;
    member_statuses: MemberStatus[];
    recent_payments: RecentPayment[];
    can_record_payments: boolean;
}

// Member view
interface MemberProps {
    family_aggregate: FamilyAggregate;
    personal: Personal;
    can_record_payments: boolean;
}

type Props = Partial<AdminProps & MemberProps> & {
    fund_balance?: number;
    financial_overview?: FinancialOverview;
    can_view_financial_activity?: boolean;
    expense_requests_pending?: number;
    can_generate_contributions?: boolean;
    has_pending_contributions?: boolean;
    onboarding?: {
        completed: number;
        total: number;
        next: { title: string; url: string } | null;
        invitations: { pending: number; expired: number };
    };
    overdue_members?: OverdueMember[];
};

const props = defineProps<Props>();

const breadcrumbs: BreadcrumbItem[] = [
    {
        title: 'Dashboard',
        href: dashboard().url,
    },
];

// Check if this is an admin/FS view
const isAdminView = computed(() => !!props.summary);
const canPayOnline = computed(() =>
    (page.props.subscription?.features ?? []).includes('online_payments'),
);

// Generate contributions
const generating = ref(false);
const showOverdueModal = ref(false);
const overdueLoadState = ref<'idle' | 'loading' | 'ready' | 'failed'>('idle');
const overdueContent = computed<OverdueContent>(() =>
    overdueLoadState.value === 'ready'
        ? { kind: 'ready', members: props.overdue_members ?? [] }
        : {
              kind:
                  overdueLoadState.value === 'idle'
                      ? 'loading'
                      : overdueLoadState.value,
          },
);

function openOverdueMembers() {
    showOverdueModal.value = true;
    if (overdueLoadState.value === 'loading') {
        return;
    }
    overdueLoadState.value = 'loading';
    router.reload({
        only: ['overdue_members'],
        onSuccess: () => {
            overdueLoadState.value = 'ready';
        },
        onFinish: () => {
            if (overdueLoadState.value === 'loading') {
                overdueLoadState.value = 'failed';
            }
        },
    });
}

function generateContributions() {
    generating.value = true;
    router.post(
        generate().url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                generating.value = false;
            },
        },
    );
}

const { formatCurrency } = useCurrencyFormatter();

function formatCategory(category: string | null): string {
    if (!category) {
        return 'Contribution';
    }

    return category.charAt(0).toUpperCase() + category.slice(1);
}
</script>

<template>
    <Head title="Dashboard" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <!-- Role-Specific Header Action Strip -->
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div>
                    <h1
                        class="text-xl font-semibold tracking-tight text-foreground sm:text-2xl"
                    >
                        {{ page.props.family?.name ?? 'Dashboard' }}
                    </h1>
                    <p class="text-sm text-muted-foreground">
                        <template v-if="isAdminView && summary">
                            {{ summary.total_members }} active members ·
                            {{ summary.current_month_collection_rate }}%
                            collected this month
                        </template>
                        <template v-else>
                            Your contribution status and family fund summary
                        </template>
                    </p>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                    <BranchFilterSelect />
                    <template v-if="isAdminView">
                        <Button
                            v-if="can_record_payments"
                            as-child
                            class="min-h-10"
                        >
                            <Link :href="paymentsIndex().url">
                                <Plus class="size-4" aria-hidden="true" />
                                Record Payment
                            </Link>
                        </Button>
                        <Button
                            v-if="summary && summary.overdue_count > 0"
                            variant="outline"
                            class="min-h-10"
                            @click="openOverdueMembers"
                        >
                            <BellRing class="size-4" aria-hidden="true" />
                            Remind Overdue ({{ summary.overdue_count }})
                        </Button>
                    </template>
                    <template v-else>
                        <Button
                            v-if="
                                canPayOnline &&
                                personal &&
                                personal.current_month_balance > 0
                            "
                            as-child
                            class="min-h-10"
                        >
                            <Link :href="payContributions().url">
                                <CreditCard class="size-4" aria-hidden="true" />
                                Pay Balance
                            </Link>
                        </Button>
                        <Button
                            v-else
                            variant="outline"
                            as-child
                            class="min-h-10"
                        >
                            <Link :href="myContributions().url">
                                My Contributions
                                <ArrowRight class="size-4" aria-hidden="true" />
                            </Link>
                        </Button>
                    </template>
                </div>
            </div>

            <Link
                v-if="onboarding && onboarding.next"
                :href="onboardingIndex()"
                class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-primary/30 bg-accent/50 p-5"
            >
                <div>
                    <h2 class="font-semibold text-foreground">
                        Get your family ready
                    </h2>
                    <p class="mt-1 text-sm text-muted-foreground">
                        {{ onboarding.completed }} of
                        {{ onboarding.total }} essentials ready. Next ·
                        {{ onboarding.next.title }}
                    </p>
                </div>
                <span
                    class="text-sm font-semibold text-primary underline underline-offset-4"
                    >Continue setup</span
                >
            </Link>
            <FamilyTrialNotice
                v-if="page.props.subscription?.trial"
                :trial="page.props.subscription.trial"
            />
            <!-- Family totals follow the family visibility setting. -->
            <div
                v-if="fund_balance !== undefined"
                class="rounded-xl border border-border bg-card p-6"
            >
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <p class="text-sm text-muted-foreground">
                        Family Fund Balance
                    </p>
                    <Badge
                        variant="outline"
                        :class="
                            (fund_balance ?? 0) >= 0
                                ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800/60 dark:bg-emerald-950/60 dark:text-emerald-300'
                                : 'border-red-200 bg-red-50 text-red-800 dark:border-red-800/60 dark:bg-red-950/60 dark:text-red-300'
                        "
                    >
                        {{
                            (fund_balance ?? 0) >= 0
                                ? 'In surplus'
                                : 'In deficit'
                        }}
                    </Badge>
                </div>
                <p
                    class="mt-1 text-3xl font-bold tabular-nums"
                    :class="
                        (fund_balance ?? 0) >= 0
                            ? 'text-emerald-700 dark:text-emerald-400'
                            : 'text-red-700 dark:text-red-400'
                    "
                >
                    {{ formatCurrency(fund_balance ?? 0) }}
                </p>
                <p class="mt-2 text-sm text-muted-foreground">
                    All recorded payments plus fund adjustments minus expenses,
                    excluding reversed entries. Includes all transaction dates.
                </p>
            </div>

            <FinancialOverviewCard
                v-if="financial_overview"
                :overview="financial_overview"
            />

            <Link
                v-if="can_view_financial_activity && !financial_overview"
                :href="activity().url"
                class="inline-flex min-h-11 items-center gap-1.5 text-sm font-medium text-primary underline underline-offset-4"
                >View family transactions and activity
                <ArrowRight class="size-4" aria-hidden="true"
            /></Link>
            <Link
                v-if="expense_requests_pending"
                :href="expenseRequests().url"
                class="flex items-center justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50/70 p-4 transition hover:bg-amber-50 dark:border-amber-800/60 dark:bg-amber-950/30 dark:hover:bg-amber-950/50"
            >
                <div class="flex items-center gap-3">
                    <ReceiptText
                        class="size-5 shrink-0 text-amber-800 dark:text-amber-300"
                        aria-hidden="true"
                    />
                    <span
                        class="text-sm font-medium text-amber-950 dark:text-amber-100"
                    >
                        {{ expense_requests_pending }} expense
                        {{
                            expense_requests_pending === 1
                                ? 'request'
                                : 'requests'
                        }}
                        awaiting review or payment
                    </span>
                </div>
                <span
                    class="inline-flex items-center gap-1 text-xs font-semibold text-amber-900 dark:text-amber-200"
                >
                    Review
                    <ArrowRight class="size-3.5" aria-hidden="true" />
                </span>
            </Link>
            <!-- Admin/Financial Secretary View -->
            <template v-if="isAdminView">
                <!-- Generate Contributions Banner -->
                <div
                    v-if="
                        can_generate_contributions && has_pending_contributions
                    "
                    class="flex flex-col items-start justify-between gap-4 rounded-xl border border-amber-200 bg-amber-50/80 p-6 sm:flex-row sm:items-center dark:border-amber-800/60 dark:bg-amber-950/30"
                >
                    <div>
                        <h3
                            class="font-semibold text-amber-950 dark:text-amber-100"
                        >
                            Members without contributions this month
                        </h3>
                        <p
                            class="mt-1 text-sm text-amber-900/90 dark:text-amber-200"
                        >
                            Some active members don't have contribution records
                            yet. Generate them to start tracking payments.
                        </p>
                    </div>
                    <Button
                        :disabled="generating"
                        class="shrink-0"
                        @click="generateContributions"
                    >
                        {{
                            generating
                                ? 'Generating...'
                                : 'Generate Contributions'
                        }}
                    </Button>
                </div>

                <SummaryCards
                    v-if="summary"
                    :total-members="summary.total_members"
                    :total-expected="summary.total_expected"
                    :total-collected="summary.total_collected"
                    :current-month-collected="summary.current_month_collected"
                    :total-outstanding="summary.total_outstanding"
                    :overdue-count="summary.overdue_count"
                    :collection-rate="summary.current_month_collection_rate"
                    :monthly-breakdown="summary.monthly_breakdown"
                    :can-record-payments="can_record_payments ?? false"
                    @overdue-click="openOverdueMembers"
                />

                <div class="grid gap-6 lg:grid-cols-2">
                    <!-- Member Statuses Table -->
                    <div
                        v-if="member_statuses"
                        class="rounded-xl border border-border bg-card p-4 sm:p-6"
                    >
                        <h2 class="mb-4 text-lg font-semibold text-foreground">
                            Member Contribution Status
                        </h2>
                        <div
                            v-if="member_statuses.length === 0"
                            class="py-8 text-center text-sm text-muted-foreground"
                        >
                            No member contribution records for this period yet.
                        </div>
                        <template v-else>
                            <div class="divide-y divide-border md:hidden">
                                <div
                                    v-for="member in member_statuses"
                                    :key="member.id"
                                    class="py-3"
                                >
                                    <div
                                        class="flex items-start justify-between gap-3"
                                    >
                                        <div class="min-w-0">
                                            <Link
                                                :href="
                                                    showContribution({
                                                        contribution:
                                                            member.contribution_id,
                                                    }).url
                                                "
                                                class="font-medium text-neutral-900 dark:text-neutral-100"
                                            >
                                                {{ member.name }}
                                            </Link>
                                            <p
                                                class="mt-1 text-xs text-muted-foreground"
                                            >
                                                {{
                                                    member.category_label ??
                                                    formatCategory(
                                                        member.category,
                                                    )
                                                }}
                                            </p>
                                        </div>
                                        <StatusBadge
                                            :status="
                                                member.current_month_status
                                            "
                                        />
                                    </div>
                                    <div
                                        class="mt-3 flex items-end justify-between gap-3"
                                    >
                                        <div>
                                            <p
                                                class="text-xs text-muted-foreground"
                                            >
                                                Outstanding
                                            </p>
                                            <p
                                                class="font-semibold tabular-nums"
                                                :class="{
                                                    'text-foreground':
                                                        member.accrued_balance ===
                                                        0,
                                                    'text-amber-700 dark:text-amber-400':
                                                        member.accrued_balance >
                                                            0 &&
                                                        member.current_month_status !==
                                                            'overdue',
                                                    'text-red-700 dark:text-red-400':
                                                        member.current_month_status ===
                                                        'overdue',
                                                }"
                                            >
                                                {{
                                                    member.accrued_balance > 0
                                                        ? formatCurrency(
                                                              member.accrued_balance,
                                                          )
                                                        : '-'
                                                }}
                                            </p>
                                        </div>
                                        <Link
                                            v-if="
                                                can_record_payments &&
                                                member.accrued_balance > 0
                                            "
                                            :href="
                                                createPayment({
                                                    member: member.id,
                                                }).url
                                            "
                                            class="app-tap rounded-md bg-primary px-3 py-2 text-xs font-medium text-primary-foreground"
                                        >
                                            Record payment
                                        </Link>
                                    </div>
                                </div>
                            </div>

                            <div class="hidden overflow-x-auto md:block">
                                <table class="w-full text-left text-sm">
                                    <thead>
                                        <tr
                                            class="border-b border-neutral-200 dark:border-neutral-700"
                                        >
                                            <th
                                                class="px-3 py-3 font-medium text-neutral-600 sm:px-4 dark:text-neutral-400"
                                            >
                                                Member
                                            </th>
                                            <th
                                                class="hidden px-3 py-3 font-medium text-neutral-600 sm:table-cell sm:px-4 dark:text-neutral-400"
                                            >
                                                Category
                                            </th>
                                            <th
                                                class="px-3 py-3 font-medium text-neutral-600 sm:px-4 dark:text-neutral-400"
                                            >
                                                Status
                                            </th>
                                            <th
                                                class="px-3 py-3 text-right font-medium text-neutral-600 sm:px-4 dark:text-neutral-400"
                                            >
                                                Balance
                                            </th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        <MemberContributionStatus
                                            v-for="member in member_statuses"
                                            :key="member.id"
                                            :member="member"
                                            :can-record-payments="
                                                can_record_payments ?? false
                                            "
                                        />
                                    </tbody>
                                </table>
                            </div>
                        </template>
                    </div>

                    <!-- Recent Payments -->
                    <RecentPayments
                        v-if="recent_payments"
                        :payments="recent_payments"
                    />
                </div>
            </template>

            <!-- Member View -->
            <template v-else>
                <AccountDetails />

                <!-- Personal Status -->
                <div
                    v-if="personal"
                    class="rounded-xl border border-border bg-card p-6"
                >
                    <h2 class="mb-4 text-lg font-semibold text-foreground">
                        Your Contribution Status
                    </h2>
                    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        <div class="rounded-lg bg-muted/60 p-4">
                            <p class="text-sm text-muted-foreground">
                                Expected
                            </p>
                            <p
                                class="mt-1 text-2xl font-semibold text-foreground tabular-nums"
                            >
                                {{ formatCurrency(personal.expected_amount) }}
                            </p>
                        </div>
                        <div class="rounded-lg bg-muted/60 p-4">
                            <p class="text-sm text-muted-foreground">Paid</p>
                            <p
                                class="mt-1 text-2xl font-semibold text-emerald-700 tabular-nums dark:text-emerald-400"
                            >
                                {{ formatCurrency(personal.total_paid) }}
                            </p>
                        </div>
                        <div class="rounded-lg bg-muted/60 p-4">
                            <p class="text-sm text-muted-foreground">Balance</p>
                            <p
                                class="mt-1 text-2xl font-semibold tabular-nums"
                                :class="
                                    personal.current_month_balance > 0
                                        ? 'text-amber-700 dark:text-amber-400'
                                        : 'text-emerald-700 dark:text-emerald-400'
                                "
                            >
                                {{
                                    formatCurrency(
                                        personal.current_month_balance,
                                    )
                                }}
                            </p>
                        </div>
                        <div class="rounded-lg bg-muted/60 p-4">
                            <p class="text-sm text-muted-foreground">Status</p>
                            <div class="mt-2">
                                <StatusBadge
                                    :status="personal.current_month_status"
                                />
                            </div>
                        </div>
                    </div>
                </div>

                <!-- Family Aggregate Stats -->
                <AggregateStats
                    v-if="family_aggregate"
                    :total-expected="family_aggregate.total_expected"
                    :total-collected="family_aggregate.total_collected"
                    :total-outstanding="family_aggregate.total_outstanding"
                    :collection-rate="family_aggregate.collection_rate"
                />
            </template>
        </div>

        <OverdueMembersModal
            v-if="isAdminView"
            v-model:is-open="showOverdueModal"
            :content="overdueContent"
            @retry="openOverdueMembers"
        />
    </AppLayout>
</template>
