<script setup lang="ts">
import {
    generate,
    show as showContribution,
} from '@/actions/App/Http/Controllers/ContributionController';
import { index as expenseRequests } from '@/actions/App/Http/Controllers/ExpenseRequestController';
import { index as activity } from '@/actions/App/Http/Controllers/FamilyActivityController';
import { index as onboardingIndex } from '@/actions/App/Http/Controllers/FamilyOnboardingController';
import { create as createPayment } from '@/actions/App/Http/Controllers/PaymentController';
import AccountDetails from '@/components/AccountDetails.vue';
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
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { dashboard } from '@/routes';
import { type BreadcrumbItem } from '@/types';
import type { MonthlyBreakdown, PaymentStatus } from '@/types/dashboard';
import { Head, Link, router, usePage, usePoll } from '@inertiajs/vue3';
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
            <Link
                v-if="
                    onboarding &&
                    (onboarding.next ||
                        onboarding.invitations.pending ||
                        onboarding.invitations.expired)
                "
                :href="onboardingIndex()"
                class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-emerald-600/30 bg-emerald-50/50 p-5 dark:bg-emerald-950/20"
            >
                <div>
                    <h2 class="font-semibold">Get your family ready</h2>
                    <p class="mt-1 text-sm text-muted-foreground">
                        <template v-if="onboarding.next">
                            {{ onboarding.completed }} of
                            {{ onboarding.total }} essentials ready. Next ·
                            {{ onboarding.next.title }}
                        </template>
                        <template v-else-if="onboarding.invitations.pending">
                            Setup complete. {{ onboarding.invitations.pending }}
                            awaiting acceptance.
                        </template>
                        <template v-else>
                            Setup complete. Review expired invitations.
                        </template>
                    </p>
                </div>
                <span
                    class="text-sm font-semibold underline underline-offset-4"
                    >{{
                        onboarding.next ? 'Continue setup' : 'View setup'
                    }}</span
                >
            </Link>
            <FamilyTrialNotice
                v-if="page.props.subscription?.trial"
                :trial="page.props.subscription.trial"
            />
            <!-- Family totals follow the family visibility setting. -->
            <div
                v-if="fund_balance !== undefined"
                class="rounded-xl border border-sidebar-border/70 bg-white p-6 dark:border-sidebar-border dark:bg-neutral-900"
            >
                <p class="text-sm text-neutral-600 dark:text-neutral-400">
                    Family Fund Balance
                </p>
                <p
                    class="mt-1 text-3xl font-bold"
                    :class="
                        (fund_balance ?? 0) >= 0
                            ? 'text-green-600 dark:text-green-400'
                            : 'text-red-600 dark:text-red-400'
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
                class="inline-flex min-h-11 items-center underline"
                >View family transactions and activity</Link
            >
            <Link
                v-if="expense_requests_pending"
                :href="expenseRequests().url"
                class="block rounded-md border p-4 underline"
            >
                {{ expense_requests_pending }} expense requests awaiting review
                or payment
            </Link>
            <!-- Admin/Financial Secretary View -->
            <template v-if="isAdminView">
                <!-- Generate Contributions Banner -->
                <div
                    v-if="
                        can_generate_contributions && has_pending_contributions
                    "
                    class="flex flex-col items-start justify-between gap-4 rounded-xl border border-amber-200 bg-amber-50 p-6 sm:flex-row sm:items-center dark:border-amber-800 dark:bg-amber-900/20"
                >
                    <div>
                        <h3
                            class="font-semibold text-amber-800 dark:text-amber-200"
                        >
                            Members without contributions this month
                        </h3>
                        <p
                            class="mt-1 text-sm text-amber-700 dark:text-amber-300"
                        >
                            Some active members don't have contribution records
                            yet. Generate them to start tracking payments.
                        </p>
                    </div>
                    <button
                        :disabled="generating"
                        class="shrink-0 rounded-lg bg-amber-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-amber-700 disabled:opacity-50 dark:bg-amber-500 dark:hover:bg-amber-600"
                        @click="generateContributions"
                    >
                        {{
                            generating
                                ? 'Generating...'
                                : 'Generate Contributions'
                        }}
                    </button>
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
                        class="rounded-xl border border-sidebar-border/70 bg-white p-4 sm:p-6 dark:border-sidebar-border dark:bg-neutral-900"
                    >
                        <h2
                            class="mb-4 text-lg font-semibold text-neutral-900 dark:text-neutral-100"
                        >
                            Member Contribution Status
                        </h2>
                        <div
                            class="divide-y divide-neutral-100 md:hidden dark:divide-neutral-800"
                        >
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
                                                formatCategory(member.category)
                                            }}
                                        </p>
                                    </div>
                                    <StatusBadge
                                        :status="member.current_month_status"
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
                                            class="font-semibold"
                                            :class="{
                                                'text-neutral-900 dark:text-neutral-100':
                                                    member.accrued_balance ===
                                                    0,
                                                'text-amber-600 dark:text-amber-400':
                                                    member.accrued_balance >
                                                        0 &&
                                                    member.current_month_status !==
                                                        'overdue',
                                                'text-red-600 dark:text-red-400':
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
                                            member.current_month_balance > 0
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
                    class="rounded-xl border border-sidebar-border/70 bg-white p-6 dark:border-sidebar-border dark:bg-neutral-900"
                >
                    <h2
                        class="mb-4 text-lg font-semibold text-neutral-900 dark:text-neutral-100"
                    >
                        Your Contribution Status
                    </h2>
                    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        <div
                            class="rounded-lg bg-neutral-50 p-4 dark:bg-neutral-800"
                        >
                            <p
                                class="text-sm text-neutral-600 dark:text-neutral-400"
                            >
                                Expected
                            </p>
                            <p
                                class="mt-1 text-2xl font-semibold text-neutral-900 dark:text-neutral-100"
                            >
                                {{ formatCurrency(personal.expected_amount) }}
                            </p>
                        </div>
                        <div
                            class="rounded-lg bg-neutral-50 p-4 dark:bg-neutral-800"
                        >
                            <p
                                class="text-sm text-neutral-600 dark:text-neutral-400"
                            >
                                Paid
                            </p>
                            <p
                                class="mt-1 text-2xl font-semibold text-green-600 dark:text-green-400"
                            >
                                {{ formatCurrency(personal.total_paid) }}
                            </p>
                        </div>
                        <div
                            class="rounded-lg bg-neutral-50 p-4 dark:bg-neutral-800"
                        >
                            <p
                                class="text-sm text-neutral-600 dark:text-neutral-400"
                            >
                                Balance
                            </p>
                            <p
                                class="mt-1 text-2xl font-semibold"
                                :class="
                                    personal.current_month_balance > 0
                                        ? 'text-amber-600 dark:text-amber-400'
                                        : 'text-green-600 dark:text-green-400'
                                "
                            >
                                {{
                                    formatCurrency(
                                        personal.current_month_balance,
                                    )
                                }}
                            </p>
                        </div>
                        <div
                            class="rounded-lg bg-neutral-50 p-4 dark:bg-neutral-800"
                        >
                            <p
                                class="text-sm text-neutral-600 dark:text-neutral-400"
                            >
                                Status
                            </p>
                            <p
                                class="mt-1 text-lg font-semibold capitalize"
                                :class="{
                                    'text-green-600 dark:text-green-400':
                                        personal.current_month_status ===
                                        'paid',
                                    'text-amber-600 dark:text-amber-400':
                                        personal.current_month_status ===
                                        'partial',
                                    'text-neutral-600 dark:text-neutral-400':
                                        personal.current_month_status ===
                                        'unpaid',
                                    'text-red-600 dark:text-red-400':
                                        personal.current_month_status ===
                                        'overdue',
                                }"
                            >
                                {{ personal.current_month_status }}
                            </p>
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
