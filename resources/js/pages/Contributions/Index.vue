<script setup lang="ts">
import {
    generate,
    index,
    show as showContribution,
} from '@/actions/App/Http/Controllers/ContributionController';
import { create as createPayment } from '@/actions/App/Http/Controllers/PaymentController';
import { index as reportsIndex } from '@/actions/App/Http/Controllers/ReportController';
import BranchFilterSelect from '@/components/BranchFilterSelect.vue';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { type BreadcrumbItem } from '@/types';
import type { PaymentStatus } from '@/types/dashboard';
import { Deferred, Form, Head, Link, router } from '@inertiajs/vue3';
import { ClipboardList, Download, Filter, Search } from '@lucide/vue';
import { reactive } from 'vue';

interface ContributionRow {
    id: number;
    member_id: number;
    member_name: string;
    period: string;
    due_date: string;
    category_label: string;
    expected_amount: number;
    paid_amount: number;
    outstanding_amount: number;
    status: PaymentStatus;
    status_label: string;
}

interface PageLink {
    url: string | null;
    label: string;
    active: boolean;
}

interface Paginator {
    data: ContributionRow[];
    links: PageLink[];
    from: number | null;
    to: number | null;
    total: number;
}

interface Summary {
    total_expected: number;
    total_collected: number;
    total_outstanding: number;
    collection_rate: number;
    record_count: number;
}

interface Props {
    aiDraft: { year: number; month: number } | null;
    contributions: Paginator;
    filters: Record<string, string | number | null>;
    summary?: Summary;
    members: Array<{ id: number; name: string }>;
    categories: Array<{ slug: string; name: string }>;
    statuses: Array<{ value: string; label: string }>;
}

const props = defineProps<Props>();
const form = reactive({
    date_from: String(props.filters.date_from ?? ''),
    date_to: String(props.filters.date_to ?? ''),
    member_id: String(props.filters.member_id ?? ''),
    category: String(props.filters.category ?? ''),
    status: String(props.filters.status ?? ''),
    min_outstanding: String(props.filters.min_outstanding ?? ''),
    search: String(props.filters.search ?? ''),
    per_page: String(props.filters.per_page ?? 25),
});

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Contributions', href: index().url },
];
const { formatCurrency } = useCurrencyFormatter();

function applyFilters(): void {
    router.get(index().url, form, { preserveState: true, replace: true });
}

function resetFilters(): void {
    router.get(index().url);
}
</script>

<template>
    <Head title="Contribution Register" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex items-center gap-3">
                    <ClipboardList class="h-6 w-6 text-neutral-500" />
                    <div>
                        <h1
                            class="text-xl font-semibold text-foreground sm:text-2xl"
                        >
                            Contribution register
                        </h1>
                        <p class="text-sm text-muted-foreground">
                            Search, reconcile, and export the family ledger.
                        </p>
                    </div>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                    <BranchFilterSelect />
                    <Button variant="outline" as-child>
                        <Link :href="reportsIndex().url"
                            ><Download class="h-4 w-4" /> Reports &
                            exports</Link
                        >
                    </Button>
                </div>
            </div>

            <Form
                v-if="aiDraft"
                :action="generate()"
                class="space-y-3 rounded-xl border bg-card p-4"
                #default="{ processing, errors }"
            >
                <h2 class="font-semibold">Review AI contribution draft</h2>
                <p class="text-sm text-muted-foreground">
                    Generate expected contributions for {{ aiDraft.year }}-{{
                        String(aiDraft.month).padStart(2, '0')
                    }}
                    using current member categories. This does not record a
                    payment. Existing contributions will be kept.
                </p>
                <input type="hidden" name="year" :value="aiDraft.year" />
                <input type="hidden" name="month" :value="aiDraft.month" />
                <p
                    v-for="(error, field) in errors"
                    :key="field"
                    role="alert"
                    class="text-sm text-destructive"
                >
                    {{ error }}
                </p>
                <Button type="submit" :disabled="processing">{{
                    processing
                        ? 'Generating…'
                        : 'Confirm contribution generation'
                }}</Button>
            </Form>
            <Deferred data="summary">
                <template #fallback>
                    <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                        <Skeleton
                            v-for="item in 4"
                            :key="item"
                            class="h-24 rounded-xl"
                        />
                    </div>
                </template>
                <div
                    v-if="summary"
                    class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4"
                >
                    <div class="rounded-xl border bg-card p-4">
                        <p class="text-xs text-muted-foreground">Expected</p>
                        <p class="text-xl font-semibold tabular-nums">
                            {{ formatCurrency(summary.total_expected) }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-4">
                        <p class="text-xs text-muted-foreground">Collected</p>
                        <p
                            class="text-xl font-semibold text-emerald-700 tabular-nums dark:text-emerald-300"
                        >
                            {{ formatCurrency(summary.total_collected) }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-4">
                        <p class="text-xs text-muted-foreground">Outstanding</p>
                        <p
                            class="text-xl font-semibold text-amber-700 tabular-nums dark:text-amber-300"
                        >
                            {{ formatCurrency(summary.total_outstanding) }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-4">
                        <p class="text-xs text-muted-foreground">
                            Collection rate
                        </p>
                        <p class="text-xl font-semibold tabular-nums">
                            {{ summary.collection_rate }}%
                        </p>
                        <p class="text-xs text-muted-foreground tabular-nums">
                            {{ summary.record_count }} records
                        </p>
                    </div>
                </div>
            </Deferred>

            <form
                class="rounded-xl border bg-card p-4"
                @submit.prevent="applyFilters"
            >
                <div class="mb-3 flex items-center gap-2 text-sm font-medium">
                    <Filter class="h-4 w-4" /> Register filters
                </div>
                <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >From<input
                            v-model="form.date_from"
                            type="date"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >To<input
                            v-model="form.date_to"
                            type="date"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Member<select
                            v-model="form.member_id"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option value="">All members</option>
                            <option
                                v-for="member in members"
                                :key="member.id"
                                :value="member.id"
                            >
                                {{ member.name }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Category<select
                            v-model="form.category"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option value="">All categories</option>
                            <option
                                v-for="category in categories"
                                :key="category.slug"
                                :value="category.slug"
                            >
                                {{ category.name }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Status<select
                            v-model="form.status"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option value="">All statuses</option>
                            <option
                                v-for="status in statuses"
                                :key="status.value"
                                :value="status.value"
                            >
                                {{ status.label }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Minimum outstanding<input
                            v-model="form.min_outstanding"
                            min="0"
                            type="number"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <label
                        class="grid gap-1 text-xs text-muted-foreground xl:col-span-2"
                        >Search
                        <div class="relative">
                            <Search
                                class="absolute top-3 left-3 h-4 w-4 text-muted-foreground"
                            /><input
                                v-model="form.search"
                                type="search"
                                placeholder="Member, email, or category"
                                class="min-h-10 w-full rounded-md border border-input bg-background py-2 pr-3 pl-9 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                            /></div
                    ></label>
                </div>
                <div
                    class="mt-4 flex flex-wrap items-end justify-between gap-3"
                >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Rows<select
                            v-model="form.per_page"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option value="25">25</option>
                            <option value="50">50</option>
                            <option value="100">100</option>
                        </select></label
                    >
                    <div class="flex gap-2">
                        <Button
                            type="button"
                            variant="ghost"
                            @click="resetFilters"
                            >Reset</Button
                        ><Button type="submit">Apply filters</Button>
                    </div>
                </div>
            </form>

            <div class="overflow-hidden rounded-xl border bg-card">
                <!-- Mobile Card Layout -->
                <div class="divide-y md:hidden">
                    <div
                        v-if="contributions.data.length === 0"
                        class="px-4 py-10 text-center text-sm text-muted-foreground"
                    >
                        No contributions match these filters.
                    </div>
                    <div
                        v-for="row in contributions.data"
                        :key="`card-${row.id}`"
                        class="space-y-3 p-4"
                    >
                        <div class="flex items-start justify-between gap-2">
                            <div class="min-w-0">
                                <Link
                                    :href="
                                        showContribution({
                                            contribution: row.id,
                                        }).url
                                    "
                                    class="font-semibold text-foreground hover:text-primary hover:underline"
                                >
                                    {{ row.member_name }}
                                </Link>
                                <p class="text-xs text-muted-foreground">
                                    {{ row.period }} ·
                                    {{ row.category_label }} · Due
                                    {{ row.due_date }}
                                </p>
                            </div>
                            <StatusBadge :status="row.status" />
                        </div>
                        <div class="grid grid-cols-3 gap-2 text-xs">
                            <div>
                                <span class="text-muted-foreground"
                                    >Expected</span
                                >
                                <p class="font-medium tabular-nums">
                                    {{ formatCurrency(row.expected_amount) }}
                                </p>
                            </div>
                            <div>
                                <span class="text-muted-foreground">Paid</span>
                                <p class="font-medium tabular-nums">
                                    {{ formatCurrency(row.paid_amount) }}
                                </p>
                            </div>
                            <div>
                                <span class="text-muted-foreground"
                                    >Outstanding</span
                                >
                                <p class="font-semibold tabular-nums">
                                    {{ formatCurrency(row.outstanding_amount) }}
                                </p>
                            </div>
                        </div>
                        <div class="flex flex-wrap gap-2">
                            <Button
                                size="sm"
                                variant="outline"
                                as-child
                                class="min-h-10 flex-1"
                            >
                                <Link
                                    :href="
                                        showContribution({
                                            contribution: row.id,
                                        }).url
                                    "
                                >
                                    View / Remind
                                </Link>
                            </Button>
                            <Button
                                v-if="row.outstanding_amount > 0"
                                size="sm"
                                as-child
                                class="min-h-10 flex-1"
                            >
                                <Link
                                    :href="
                                        createPayment({
                                            member: row.member_id,
                                        }).url
                                    "
                                >
                                    Record Payment
                                </Link>
                            </Button>
                        </div>
                    </div>
                </div>

                <!-- Desktop Table Layout -->
                <div class="hidden overflow-x-auto md:block">
                    <table class="w-full min-w-[920px] text-sm">
                        <thead
                            class="bg-muted/60 text-left text-xs text-muted-foreground"
                        >
                            <tr>
                                <th class="px-4 py-3">Member</th>
                                <th class="px-4 py-3">Period</th>
                                <th class="px-4 py-3">Category</th>
                                <th class="px-4 py-3 text-right">Expected</th>
                                <th class="px-4 py-3 text-right">Paid</th>
                                <th class="px-4 py-3 text-right">
                                    Outstanding
                                </th>
                                <th class="px-4 py-3">Due</th>
                                <th class="px-4 py-3">Status</th>
                                <th class="px-4 py-3 text-right">Actions</th>
                            </tr>
                        </thead>
                        <tbody class="divide-y">
                            <tr
                                v-for="row in contributions.data"
                                :key="row.id"
                                class="hover:bg-muted/30"
                            >
                                <td class="px-4 py-3 font-medium">
                                    <Link
                                        :href="
                                            showContribution({
                                                contribution: row.id,
                                            }).url
                                        "
                                        class="text-foreground hover:text-primary hover:underline"
                                    >
                                        {{ row.member_name }}
                                    </Link>
                                </td>
                                <td class="px-4 py-3">{{ row.period }}</td>
                                <td class="px-4 py-3">
                                    {{ row.category_label }}
                                </td>
                                <td class="px-4 py-3 text-right tabular-nums">
                                    {{ formatCurrency(row.expected_amount) }}
                                </td>
                                <td class="px-4 py-3 text-right tabular-nums">
                                    {{ formatCurrency(row.paid_amount) }}
                                </td>
                                <td
                                    class="px-4 py-3 text-right font-medium tabular-nums"
                                >
                                    {{ formatCurrency(row.outstanding_amount) }}
                                </td>
                                <td class="px-4 py-3 tabular-nums">
                                    {{ row.due_date }}
                                </td>
                                <td class="px-4 py-3">
                                    <StatusBadge :status="row.status" />
                                </td>
                                <td class="px-4 py-3 text-right">
                                    <div
                                        class="inline-flex items-center justify-end gap-1.5"
                                    >
                                        <Button
                                            size="sm"
                                            variant="ghost"
                                            as-child
                                        >
                                            <Link
                                                :href="
                                                    showContribution({
                                                        contribution: row.id,
                                                    }).url
                                                "
                                            >
                                                View
                                            </Link>
                                        </Button>
                                        <Button
                                            v-if="row.outstanding_amount > 0"
                                            size="sm"
                                            as-child
                                        >
                                            <Link
                                                :href="
                                                    createPayment({
                                                        member: row.member_id,
                                                    }).url
                                                "
                                            >
                                                Pay
                                            </Link>
                                        </Button>
                                    </div>
                                </td>
                            </tr>
                            <tr v-if="contributions.data.length === 0">
                                <td
                                    colspan="9"
                                    class="px-4 py-12 text-center text-muted-foreground"
                                >
                                    No contributions match these filters.
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
                <div
                    class="flex flex-wrap items-center justify-between gap-3 border-t px-4 py-3 text-sm text-muted-foreground"
                >
                    <span class="tabular-nums"
                        >Showing {{ contributions.from ?? 0 }}–{{
                            contributions.to ?? 0
                        }}
                        of {{ contributions.total }}</span
                    >
                    <div class="flex flex-wrap gap-1">
                        <template
                            v-for="link in contributions.links"
                            :key="link.label"
                        >
                            <Button
                                v-if="link.url"
                                as-child
                                size="sm"
                                :variant="link.active ? 'default' : 'outline'"
                            >
                                <Link
                                    :href="link.url"
                                    preserve-scroll
                                    preserve-state
                                >
                                    <span v-html="link.label" />
                                </Link>
                            </Button>
                            <Button v-else size="sm" variant="outline" disabled>
                                <span v-html="link.label" />
                            </Button>
                        </template>
                    </div>
                </div>
            </div>
        </div>
    </AppLayout>
</template>
