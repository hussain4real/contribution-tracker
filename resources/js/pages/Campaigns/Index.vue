<script setup lang="ts">
import {
    index,
    show,
    store,
} from '@/actions/App/Http/Controllers/CampaignController';
import InputError from '@/components/InputError.vue';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { Head, Link, useForm } from '@inertiajs/vue3';
import { Calendar, Flag, Plus } from '@lucide/vue';
import { computed, ref } from 'vue';

type CampaignStatus = 'draft' | 'active' | 'closed' | 'cancelled';
type ScheduleType = 'one_time' | 'installment';
type AssignmentScope =
    'all_members' | 'selected_categories' | 'selected_members' | 'households';

interface CampaignListItem {
    id: number;
    name: string;
    description: string | null;
    status: CampaignStatus;
    status_label: string;
    schedule_type: ScheduleType;
    schedule_label: string;
    assignment_scope: AssignmentScope;
    assignment_label: string;
    target_amount: number | null;
    amount_per_obligation: number;
    installment_count: number;
    starts_on: string;
    due_date: string;
    obligations_count: number;
    expected_total: number;
    collected_total: number;
    completion_rate: number;
}

interface SelectOption {
    value: string;
    label: string;
}

interface NamedOption {
    id: number;
    name: string;
}

const props = defineProps<{
    campaigns: CampaignListItem[];
    can_manage: boolean;
    categories: NamedOption[];
    memberships: NamedOption[];
    households: NamedOption[];
    scopes: SelectOption[];
    schedule_types: SelectOption[];
    idempotencyKey: string;
}>();

const { formatCurrency } = useCurrencyFormatter({
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
});

const statusFilter = ref<'all' | CampaignStatus>('all');
const createDialogOpen = ref(false);

const todayString = new Date().toISOString().slice(0, 10);
const nextMonthString = new Date(Date.now() + 30 * 86400000)
    .toISOString()
    .slice(0, 10);

const form = useForm<{
    name: string;
    description: string;
    schedule_type: ScheduleType;
    target_amount: string;
    amount_per_obligation: number;
    installment_count: number;
    installment_interval: 'monthly' | 'quarterly';
    starts_on: string;
    due_date: string;
    assignment_scope: AssignmentScope;
    category_ids: number[];
    membership_ids: number[];
    household_ids: number[];
    idempotency_key: string;
}>({
    name: '',
    description: '',
    schedule_type: 'one_time',
    target_amount: '',
    amount_per_obligation: 5000,
    installment_count: 3,
    installment_interval: 'monthly',
    starts_on: todayString,
    due_date: nextMonthString,
    assignment_scope: 'all_members',
    category_ids: [],
    membership_ids: [],
    household_ids: [],
    idempotency_key: props.idempotencyKey,
});

const filteredCampaigns = computed(() => {
    if (statusFilter.value === 'all') {
        return props.campaigns;
    }

    return props.campaigns.filter((c) => c.status === statusFilter.value);
});

const filterTabs: { value: 'all' | CampaignStatus; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'active', label: 'Active' },
    { value: 'draft', label: 'Draft' },
    { value: 'closed', label: 'Closed' },
    { value: 'cancelled', label: 'Cancelled' },
];

function openCreateDialog(): void {
    form.clearErrors();
    form.name = '';
    form.description = '';
    form.schedule_type = 'one_time';
    form.target_amount = '';
    form.amount_per_obligation = 5000;
    form.installment_count = 3;
    form.installment_interval = 'monthly';
    form.starts_on = todayString;
    form.due_date = nextMonthString;
    form.assignment_scope = 'all_members';
    form.category_ids = [];
    form.membership_ids = [];
    form.household_ids = [];
    form.idempotency_key = props.idempotencyKey;
    createDialogOpen.value = true;
}

function toggleId(list: number[], id: number): void {
    const idx = list.indexOf(id);
    if (idx === -1) {
        list.push(id);
    } else {
        list.splice(idx, 1);
    }
}

function submitCampaign(): void {
    form.transform((data) => ({
        name: data.name.trim(),
        description: data.description.trim() !== '' ? data.description : null,
        schedule_type: data.schedule_type,
        target_amount:
            data.target_amount !== '' ? Number(data.target_amount) : null,
        amount_per_obligation: Number(data.amount_per_obligation),
        installment_count:
            data.schedule_type === 'installment'
                ? Number(data.installment_count)
                : 1,
        installment_interval:
            data.schedule_type === 'installment'
                ? data.installment_interval
                : null,
        starts_on: data.starts_on,
        due_date: data.due_date,
        assignment_scope: data.assignment_scope,
        category_ids:
            data.assignment_scope === 'selected_categories'
                ? data.category_ids
                : [],
        membership_ids:
            data.assignment_scope === 'selected_members'
                ? data.membership_ids
                : [],
        household_ids:
            data.assignment_scope === 'households' ? data.household_ids : [],
        idempotency_key: data.idempotency_key,
    })).post(store().url, {
        preserveScroll: true,
        onSuccess: () => {
            createDialogOpen.value = false;
        },
    });
}

function statusBadgeClass(status: CampaignStatus): string {
    switch (status) {
        case 'active':
            return 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300';
        case 'draft':
            return 'bg-amber-500/15 text-amber-700 dark:text-amber-300';
        case 'closed':
            return 'bg-slate-500/15 text-slate-700 dark:text-slate-300';
        case 'cancelled':
            return 'bg-rose-500/15 text-rose-700 dark:text-rose-300';
    }
}

function formatDate(value: string): string {
    return new Date(value).toLocaleDateString('en-GB', {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        timeZone: 'UTC',
    });
}
</script>

<template>
    <div>
        <Head title="Campaigns" />

        <AppLayout :breadcrumbs="[{ title: 'Campaigns', href: index().url }]">
            <main class="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-8">
                <header
                    class="flex flex-wrap items-start justify-between gap-4"
                >
                    <div>
                        <h1 class="text-3xl font-semibold tracking-tight">
                            Campaigns &amp; special contributions
                        </h1>
                        <p class="mt-2 text-muted-foreground">
                            Launch one-time levies or installment drives across
                            members, categories, or households.
                        </p>
                    </div>
                    <Button v-if="can_manage" @click="openCreateDialog">
                        <Plus class="size-4" aria-hidden="true" />
                        New campaign
                    </Button>
                </header>

                <div
                    class="flex flex-wrap items-center gap-2"
                    role="tablist"
                    aria-label="Filter campaigns by status"
                >
                    <button
                        v-for="tab in filterTabs"
                        :key="tab.value"
                        type="button"
                        role="tab"
                        :aria-selected="statusFilter === tab.value"
                        class="min-h-9 rounded-full border px-4 py-1.5 text-sm font-medium transition"
                        :class="
                            statusFilter === tab.value
                                ? 'border-foreground bg-foreground text-background'
                                : 'border-border bg-card text-muted-foreground hover:text-foreground'
                        "
                        @click="statusFilter = tab.value"
                    >
                        {{ tab.label }}
                    </button>
                </div>

                <section
                    v-if="filteredCampaigns.length === 0"
                    class="rounded-xl border border-dashed p-10 text-center"
                >
                    <Flag
                        class="mx-auto mb-4 size-9 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <h2 class="font-semibold">
                        {{
                            statusFilter === 'all'
                                ? 'No campaigns yet'
                                : `No ${statusFilter} campaigns`
                        }}
                    </h2>
                    <p class="mt-2 text-sm text-muted-foreground">
                        {{
                            can_manage
                                ? 'Create a draft campaign, preview scope, and activate it to generate member or household obligations.'
                                : 'Special family contribution drives will appear here once launched.'
                        }}
                    </p>
                </section>

                <div v-else class="grid gap-5 md:grid-cols-2">
                    <Link
                        v-for="campaign in filteredCampaigns"
                        :key="campaign.id"
                        :href="show({ campaign: campaign.id }).url"
                        class="group flex flex-col justify-between gap-5 rounded-xl border bg-card p-5 transition hover:border-foreground/30"
                    >
                        <div class="space-y-3">
                            <div class="flex items-start justify-between gap-3">
                                <h2
                                    class="text-lg font-semibold group-hover:underline"
                                >
                                    {{ campaign.name }}
                                </h2>
                                <span
                                    class="shrink-0 rounded-full px-3 py-1 text-xs font-medium"
                                    :class="statusBadgeClass(campaign.status)"
                                >
                                    {{ campaign.status_label }}
                                </span>
                            </div>

                            <p
                                v-if="campaign.description"
                                class="line-clamp-2 text-sm text-muted-foreground"
                            >
                                {{ campaign.description }}
                            </p>

                            <p class="text-xs text-muted-foreground">
                                {{ campaign.schedule_label }} ·
                                {{ campaign.assignment_label }}
                                <span
                                    v-if="
                                        campaign.schedule_type === 'installment'
                                    "
                                >
                                    ({{ campaign.installment_count }}
                                    installments)
                                </span>
                            </p>
                        </div>

                        <div class="space-y-3 border-t pt-4">
                            <div
                                class="flex items-baseline justify-between gap-3"
                            >
                                <div>
                                    <p
                                        class="text-xl font-semibold tracking-tight tabular-nums"
                                    >
                                        {{
                                            formatCurrency(
                                                campaign.collected_total,
                                            )
                                        }}
                                    </p>
                                    <p class="text-xs text-muted-foreground">
                                        of
                                        <span class="tabular-nums">
                                            {{
                                                formatCurrency(
                                                    campaign.expected_total ||
                                                        campaign.target_amount ||
                                                        campaign.amount_per_obligation,
                                                )
                                            }}
                                        </span>
                                        {{
                                            campaign.status === 'draft'
                                                ? 'per-obligation base'
                                                : 'expected'
                                        }}
                                    </p>
                                </div>
                                <span class="text-sm font-medium tabular-nums">
                                    {{ campaign.completion_rate.toFixed(1) }}%
                                </span>
                            </div>

                            <progress
                                :value="campaign.completion_rate"
                                max="100"
                                :aria-label="`${campaign.name} completion`"
                                class="h-2 w-full accent-emerald-600"
                            />

                            <div
                                class="flex items-center justify-between text-xs text-muted-foreground"
                            >
                                <span class="tabular-nums">
                                    {{ campaign.obligations_count }}
                                    {{
                                        campaign.obligations_count === 1
                                            ? 'obligation'
                                            : 'obligations'
                                    }}
                                </span>
                                <span class="inline-flex items-center gap-1">
                                    <Calendar
                                        class="size-3.5"
                                        aria-hidden="true"
                                    />
                                    Due {{ formatDate(campaign.due_date) }}
                                </span>
                            </div>
                        </div>
                    </Link>
                </div>
            </main>

            <Dialog v-model:open="createDialogOpen">
                <DialogContent class="max-h-[90vh] overflow-y-auto sm:max-w-xl">
                    <DialogHeader>
                        <DialogTitle>New campaign</DialogTitle>
                        <DialogDescription>
                            Draft a special contribution campaign. Obligations
                            are materialized when you activate it.
                        </DialogDescription>
                    </DialogHeader>

                    <form class="space-y-4" @submit.prevent="submitCampaign">
                        <div class="space-y-2">
                            <Label for="campaign-name">Campaign name</Label>
                            <Input
                                id="campaign-name"
                                v-model="form.name"
                                type="text"
                                required
                                placeholder="e.g. Annual Reunion Fund 2026"
                            />
                            <InputError :message="form.errors.name" />
                        </div>

                        <div class="space-y-2">
                            <Label for="campaign-description">
                                Description (optional)
                            </Label>
                            <textarea
                                id="campaign-description"
                                v-model="form.description"
                                rows="2"
                                class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                                placeholder="Context or purpose shown to family members"
                            />
                            <InputError :message="form.errors.description" />
                        </div>

                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="campaign-schedule">Schedule</Label>
                                <select
                                    id="campaign-schedule"
                                    v-model="form.schedule_type"
                                    class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                >
                                    <option
                                        v-for="item in schedule_types"
                                        :key="item.value"
                                        :value="item.value"
                                    >
                                        {{ item.label }}
                                    </option>
                                </select>
                                <InputError
                                    :message="form.errors.schedule_type"
                                />
                            </div>

                            <div class="space-y-2">
                                <Label for="campaign-scope">
                                    Assignment scope
                                </Label>
                                <select
                                    id="campaign-scope"
                                    v-model="form.assignment_scope"
                                    class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                >
                                    <option
                                        v-for="item in scopes"
                                        :key="item.value"
                                        :value="item.value"
                                    >
                                        {{ item.label }}
                                    </option>
                                </select>
                                <InputError
                                    :message="form.errors.assignment_scope"
                                />
                            </div>
                        </div>

                        <div
                            v-if="
                                form.assignment_scope === 'selected_categories'
                            "
                            class="space-y-2 rounded-lg border p-3"
                        >
                            <p class="text-sm font-medium">Select categories</p>
                            <div class="grid gap-2 sm:grid-cols-2">
                                <label
                                    v-for="cat in categories"
                                    :key="cat.id"
                                    class="flex items-center gap-2 text-sm"
                                >
                                    <input
                                        type="checkbox"
                                        :checked="
                                            form.category_ids.includes(cat.id)
                                        "
                                        @change="
                                            toggleId(form.category_ids, cat.id)
                                        "
                                    />
                                    <span>{{ cat.name }}</span>
                                </label>
                            </div>
                        </div>

                        <div
                            v-if="form.assignment_scope === 'selected_members'"
                            class="space-y-2 rounded-lg border p-3"
                        >
                            <p class="text-sm font-medium">Select members</p>
                            <div
                                class="grid max-h-40 gap-2 overflow-y-auto sm:grid-cols-2"
                            >
                                <label
                                    v-for="member in memberships"
                                    :key="member.id"
                                    class="flex items-center gap-2 text-sm"
                                >
                                    <input
                                        type="checkbox"
                                        :checked="
                                            form.membership_ids.includes(
                                                member.id,
                                            )
                                        "
                                        @change="
                                            toggleId(
                                                form.membership_ids,
                                                member.id,
                                            )
                                        "
                                    />
                                    <span>{{ member.name }}</span>
                                </label>
                            </div>
                        </div>

                        <div
                            v-if="form.assignment_scope === 'households'"
                            class="space-y-2 rounded-lg border p-3"
                        >
                            <p class="text-sm font-medium">Select households</p>
                            <div
                                v-if="households.length > 0"
                                class="grid max-h-40 gap-2 overflow-y-auto sm:grid-cols-2"
                            >
                                <label
                                    v-for="household in households"
                                    :key="household.id"
                                    class="flex items-center gap-2 text-sm"
                                >
                                    <input
                                        type="checkbox"
                                        :checked="
                                            form.household_ids.includes(
                                                household.id,
                                            )
                                        "
                                        @change="
                                            toggleId(
                                                form.household_ids,
                                                household.id,
                                            )
                                        "
                                    />
                                    <span>{{ household.name }}</span>
                                </label>
                            </div>
                            <p v-else class="text-xs text-muted-foreground">
                                No active households exist yet. Create
                                households first.
                            </p>
                        </div>

                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="campaign-amount">
                                    Amount per obligation
                                </Label>
                                <Input
                                    id="campaign-amount"
                                    v-model.number="form.amount_per_obligation"
                                    type="number"
                                    min="1"
                                    required
                                />
                                <InputError
                                    :message="form.errors.amount_per_obligation"
                                />
                            </div>

                            <div class="space-y-2">
                                <Label for="campaign-target">
                                    Overall target (optional)
                                </Label>
                                <Input
                                    id="campaign-target"
                                    v-model="form.target_amount"
                                    type="number"
                                    min="1"
                                    placeholder="Optional fund target"
                                />
                                <InputError
                                    :message="form.errors.target_amount"
                                />
                            </div>
                        </div>

                        <div
                            v-if="form.schedule_type === 'installment'"
                            class="grid gap-4 sm:grid-cols-2"
                        >
                            <div class="space-y-2">
                                <Label for="campaign-installments">
                                    Number of installments
                                </Label>
                                <Input
                                    id="campaign-installments"
                                    v-model.number="form.installment_count"
                                    type="number"
                                    min="1"
                                    max="36"
                                    required
                                />
                                <InputError
                                    :message="form.errors.installment_count"
                                />
                            </div>

                            <div class="space-y-2">
                                <Label for="campaign-interval">Interval</Label>
                                <select
                                    id="campaign-interval"
                                    v-model="form.installment_interval"
                                    class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                >
                                    <option value="monthly">Monthly</option>
                                    <option value="quarterly">Quarterly</option>
                                </select>
                                <InputError
                                    :message="form.errors.installment_interval"
                                />
                            </div>
                        </div>

                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="campaign-starts-on">
                                    Starts on
                                </Label>
                                <Input
                                    id="campaign-starts-on"
                                    v-model="form.starts_on"
                                    type="date"
                                    required
                                />
                                <InputError :message="form.errors.starts_on" />
                            </div>

                            <div class="space-y-2">
                                <Label for="campaign-due-date">Due date</Label>
                                <Input
                                    id="campaign-due-date"
                                    v-model="form.due_date"
                                    type="date"
                                    required
                                />
                                <InputError :message="form.errors.due_date" />
                            </div>
                        </div>

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="createDialogOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button type="submit" :disabled="form.processing">
                                Create draft campaign
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </AppLayout>
    </div>
</template>
