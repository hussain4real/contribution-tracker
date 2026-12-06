<script setup lang="ts">
import {
    activate,
    cancel,
    close,
    index,
    show,
    update,
} from '@/actions/App/Http/Controllers/CampaignController';
import { store as waiveObligation } from '@/actions/App/Http/Controllers/CampaignObligationWaiverController';
import { store as recordCampaignPayment } from '@/actions/App/Http/Controllers/CampaignPaymentController';
import PaymentReceiptController from '@/actions/App/Http/Controllers/PaymentReceiptController';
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
import { Head, router, useForm } from '@inertiajs/vue3';
import {
    AlertTriangle,
    Ban,
    CheckCircle2,
    CreditCard,
    Download,
    Pencil,
    Play,
    ShieldOff,
} from '@lucide/vue';
import { ref } from 'vue';

type CampaignStatus = 'draft' | 'active' | 'closed' | 'cancelled';

interface CampaignDetail {
    id: number;
    name: string;
    description: string | null;
    status: CampaignStatus;
    status_label: string;
    schedule_type: 'one_time' | 'installment';
    schedule_label: string;
    assignment_scope: string;
    assignment_label: string;
    target_amount: number | null;
    amount_per_obligation: number;
    installment_count: number;
    installment_interval: string | null;
    starts_on: string;
    due_date: string;
    activated_at: string | null;
    closed_at: string | null;
    cancelled_at: string | null;
    cancellation_reason: string | null;
}

interface ObligationRow {
    id: number;
    installment_number: number;
    subject_type: string;
    subject_name: string;
    expected_amount: number;
    paid_amount: number;
    waived_amount: number;
    remaining_amount: number;
    due_date: string;
    status: 'waived' | 'settled' | 'overdue' | 'partial' | 'pending';
}

interface AllocationRow {
    id: number;
    payment_batch_id: number;
    receipt_number: number;
    subject_name: string;
    installment_number: number;
    amount: number;
    paid_at: string;
    method_label: string;
    recorded_by: string | null;
    is_reversed: boolean;
}

interface CampaignReport {
    progress: {
        expected: number;
        waived: number;
        net_expected: number;
        collected: number;
        outstanding: number;
        completion_rate: number;
        target_amount: number | null;
        obligation_count: number;
        settled_count: number;
    };
    overdue_obligations: {
        id: number;
        subject_type: string;
        subject_name: string;
        installment_number: number;
        expected_amount: number;
        paid_amount: number;
        waived_amount: number;
        remaining_amount: number;
        due_date: string;
    }[];
    household_progress: {
        household_id: number;
        household_name: string;
        obligations_count: number;
        expected: number;
        waived: number;
        collected: number;
        outstanding: number;
        completion_rate: number;
    }[];
    collection_velocity: {
        total_collected: number;
        active_days: number;
        average_per_day: number;
    };
}

interface PaymentMethodOption {
    value: string;
    label: string;
}

const props = defineProps<{
    campaign: CampaignDetail;
    obligations: ObligationRow[];
    allocations: AllocationRow[];
    report: CampaignReport | null;
    can: {
        update: boolean;
        activate: boolean;
        record_payment: boolean;
        waive: boolean;
        close: boolean;
        cancel: boolean;
    };
    payment_methods: PaymentMethodOption[];
    idempotencyKey: string;
}>();

const { formatCurrency } = useCurrencyFormatter({
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
});

const editDialogOpen = ref(false);
const editForm = useForm<{
    name: string;
    description: string;
    target_amount: string;
    amount_per_obligation: number;
    due_date: string;
}>({
    name: props.campaign.name,
    description: props.campaign.description ?? '',
    target_amount:
        props.campaign.target_amount !== null
            ? String(props.campaign.target_amount)
            : '',
    amount_per_obligation: props.campaign.amount_per_obligation,
    due_date: props.campaign.due_date,
});

const cancelDialogOpen = ref(false);
const cancelForm = useForm<{ reason: string }>({
    reason: '',
});

const paymentTarget = ref<ObligationRow | null>(null);
const paymentForm = useForm<{
    amount: number;
    paid_at: string;
    method: string;
    reference: string;
    notes: string;
    idempotency_key: string;
}>({
    amount: 0,
    paid_at: new Date().toISOString().slice(0, 10),
    method: props.payment_methods[0]?.value ?? 'cash',
    reference: '',
    notes: '',
    idempotency_key: props.idempotencyKey,
});

const waiveTarget = ref<ObligationRow | null>(null);
const waiveForm = useForm<{
    amount: number;
    reason: string;
}>({
    amount: 0,
    reason: '',
});

const runningAction = ref(false);

function openEditDialog(): void {
    editForm.clearErrors();
    editForm.name = props.campaign.name;
    editForm.description = props.campaign.description ?? '';
    editForm.target_amount =
        props.campaign.target_amount !== null
            ? String(props.campaign.target_amount)
            : '';
    editForm.amount_per_obligation = props.campaign.amount_per_obligation;
    editForm.due_date = props.campaign.due_date;
    editDialogOpen.value = true;
}

function submitEdit(): void {
    editForm
        .transform((data) => ({
            name: data.name.trim(),
            description:
                data.description.trim() !== '' ? data.description : null,
            target_amount:
                data.target_amount !== '' ? Number(data.target_amount) : null,
            amount_per_obligation: Number(data.amount_per_obligation),
            due_date: data.due_date,
        }))
        .put(update({ campaign: props.campaign.id }).url, {
            preserveScroll: true,
            onSuccess: () => {
                editDialogOpen.value = false;
            },
        });
}

function handleActivate(): void {
    if (runningAction.value) {
        return;
    }

    runningAction.value = true;
    router.post(
        activate({ campaign: props.campaign.id }).url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                runningAction.value = false;
            },
        },
    );
}

function handleClose(): void {
    if (runningAction.value) {
        return;
    }

    runningAction.value = true;
    router.post(
        close({ campaign: props.campaign.id }).url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                runningAction.value = false;
            },
        },
    );
}

function submitCancel(): void {
    cancelForm.post(cancel({ campaign: props.campaign.id }).url, {
        preserveScroll: true,
        onSuccess: () => {
            cancelDialogOpen.value = false;
            cancelForm.reset();
        },
    });
}

function openPaymentDialog(obligation: ObligationRow): void {
    paymentForm.clearErrors();
    paymentTarget.value = obligation;
    paymentForm.amount = obligation.remaining_amount;
    paymentForm.paid_at = new Date().toISOString().slice(0, 10);
    paymentForm.method = props.payment_methods[0]?.value ?? 'cash';
    paymentForm.reference = '';
    paymentForm.notes = '';
    paymentForm.idempotency_key = props.idempotencyKey;
}

function submitPayment(): void {
    if (!paymentTarget.value) {
        return;
    }

    paymentForm.post(
        recordCampaignPayment({
            campaign_obligation: paymentTarget.value.id,
        }).url,
        {
            preserveScroll: true,
            onSuccess: () => {
                paymentTarget.value = null;
            },
        },
    );
}

function openWaiveDialog(obligation: ObligationRow): void {
    waiveForm.clearErrors();
    waiveTarget.value = obligation;
    waiveForm.amount = obligation.remaining_amount;
    waiveForm.reason = '';
}

function submitWaive(): void {
    if (!waiveTarget.value) {
        return;
    }

    waiveForm.post(
        waiveObligation({
            campaign_obligation: waiveTarget.value.id,
        }).url,
        {
            preserveScroll: true,
            onSuccess: () => {
                waiveTarget.value = null;
            },
        },
    );
}

function obligationBadgeClass(status: ObligationRow['status']): string {
    switch (status) {
        case 'settled':
            return 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300';
        case 'waived':
            return 'bg-slate-500/15 text-slate-700 dark:text-slate-300';
        case 'overdue':
            return 'bg-rose-500/15 text-rose-700 dark:text-rose-300';
        case 'partial':
            return 'bg-amber-500/15 text-amber-700 dark:text-amber-300';
        case 'pending':
            return 'bg-muted text-muted-foreground';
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
        <Head :title="campaign.name" />

        <AppLayout
            :breadcrumbs="[
                { title: 'Campaigns', href: index().url },
                {
                    title: campaign.name,
                    href: show({ campaign: campaign.id }).url,
                },
            ]"
        >
            <main class="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-8">
                <header
                    class="flex flex-wrap items-start justify-between gap-4"
                >
                    <div class="space-y-2">
                        <div class="flex flex-wrap items-center gap-3">
                            <h1 class="text-3xl font-semibold tracking-tight">
                                {{ campaign.name }}
                            </h1>
                            <span
                                class="rounded-full bg-muted px-3 py-1 text-xs font-medium"
                            >
                                {{ campaign.status_label }}
                            </span>
                        </div>
                        <p
                            v-if="campaign.description"
                            class="max-w-2xl text-muted-foreground"
                        >
                            {{ campaign.description }}
                        </p>
                        <p class="text-sm text-muted-foreground">
                            {{ campaign.schedule_label }} ·
                            {{ campaign.assignment_label }} · Starts
                            {{ formatDate(campaign.starts_on) }} · Due
                            {{ formatDate(campaign.due_date) }}
                        </p>
                        <p
                            v-if="campaign.cancellation_reason"
                            class="text-sm text-rose-600 dark:text-rose-400"
                        >
                            Cancellation reason:
                            {{ campaign.cancellation_reason }}
                        </p>
                    </div>

                    <div class="flex flex-wrap items-center gap-2">
                        <Button
                            v-if="can.update"
                            variant="outline"
                            @click="openEditDialog"
                        >
                            <Pencil class="size-4" aria-hidden="true" />
                            Edit
                        </Button>
                        <Button
                            v-if="can.activate"
                            :disabled="runningAction"
                            @click="handleActivate"
                        >
                            <Play class="size-4" aria-hidden="true" />
                            Activate campaign
                        </Button>
                        <Button
                            v-if="can.close"
                            variant="outline"
                            :disabled="runningAction"
                            @click="handleClose"
                        >
                            <CheckCircle2 class="size-4" aria-hidden="true" />
                            Close campaign
                        </Button>
                        <Button
                            v-if="can.cancel"
                            variant="outline"
                            class="text-destructive hover:text-destructive"
                            @click="cancelDialogOpen = true"
                        >
                            <Ban class="size-4" aria-hidden="true" />
                            Cancel
                        </Button>
                    </div>
                </header>

                <section
                    v-if="report"
                    aria-label="Campaign financial summary"
                    class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4"
                >
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">Collected</p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ formatCurrency(report.progress.collected) }}
                        </p>
                        <p
                            class="mt-1 text-xs text-muted-foreground tabular-nums"
                        >
                            {{ report.progress.completion_rate.toFixed(1) }}% of
                            {{ formatCurrency(report.progress.net_expected) }}
                            net
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">Outstanding</p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ formatCurrency(report.progress.outstanding) }}
                        </p>
                        <p
                            class="mt-1 text-xs text-muted-foreground tabular-nums"
                        >
                            {{ report.progress.settled_count }} /
                            {{ report.progress.obligation_count }} obligations
                            settled
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">Waived</p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ formatCurrency(report.progress.waived) }}
                        </p>
                        <p
                            class="mt-1 text-xs text-muted-foreground tabular-nums"
                        >
                            Original expected:
                            {{ formatCurrency(report.progress.expected) }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Collection velocity
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{
                                formatCurrency(
                                    report.collection_velocity.average_per_day,
                                )
                            }}/day
                        </p>
                        <p
                            class="mt-1 text-xs text-muted-foreground tabular-nums"
                        >
                            Across
                            {{ report.collection_velocity.active_days }}
                            active
                            {{
                                report.collection_velocity.active_days === 1
                                    ? 'day'
                                    : 'days'
                            }}
                        </p>
                    </div>
                </section>

                <section
                    v-if="report && report.overdue_obligations.length > 0"
                    class="rounded-xl border border-amber-500/30 bg-amber-500/5 p-5"
                >
                    <div class="flex items-center gap-2 font-semibold">
                        <AlertTriangle
                            class="size-4 text-amber-600"
                            aria-hidden="true"
                        />
                        <h2>
                            Overdue obligations ({{
                                report.overdue_obligations.length
                            }})
                        </h2>
                    </div>
                    <div class="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                        <div
                            v-for="item in report.overdue_obligations"
                            :key="item.id"
                            class="flex items-center justify-between rounded-lg border bg-background px-3 py-2 text-sm"
                        >
                            <div>
                                <p class="font-medium">
                                    {{ item.subject_name }}
                                </p>
                                <p class="text-xs text-muted-foreground">
                                    #{{ item.installment_number }} · Due
                                    {{ formatDate(item.due_date) }}
                                </p>
                            </div>
                            <span class="font-semibold tabular-nums">
                                {{ formatCurrency(item.remaining_amount) }}
                            </span>
                        </div>
                    </div>
                </section>

                <section
                    v-if="report && report.household_progress.length > 0"
                    class="overflow-hidden rounded-xl border bg-card"
                >
                    <div class="border-b px-5 py-4">
                        <h2 class="text-lg font-semibold">
                            Household breakdown
                        </h2>
                    </div>
                    <div class="overflow-x-auto">
                        <table class="w-full text-left text-sm">
                            <thead
                                class="border-b bg-muted/40 text-xs uppercase"
                            >
                                <tr>
                                    <th class="px-4 py-3">Household</th>
                                    <th class="px-4 py-3 text-right">
                                        Expected
                                    </th>
                                    <th class="px-4 py-3 text-right">Waived</th>
                                    <th class="px-4 py-3 text-right">
                                        Collected
                                    </th>
                                    <th class="px-4 py-3 text-right">
                                        Outstanding
                                    </th>
                                    <th class="px-4 py-3 text-right">
                                        Progress
                                    </th>
                                </tr>
                            </thead>
                            <tbody class="divide-y">
                                <tr
                                    v-for="row in report.household_progress"
                                    :key="row.household_id"
                                >
                                    <td class="px-4 py-3 font-medium">
                                        {{ row.household_name }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{ formatCurrency(row.expected) }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{ formatCurrency(row.waived) }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{ formatCurrency(row.collected) }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{ formatCurrency(row.outstanding) }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{ row.completion_rate.toFixed(1) }}%
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </section>

                <section class="overflow-hidden rounded-xl border bg-card">
                    <div class="border-b px-5 py-4">
                        <h2 class="text-lg font-semibold">Obligations</h2>
                    </div>

                    <div
                        v-if="obligations.length === 0"
                        class="p-8 text-center text-sm text-muted-foreground"
                    >
                        {{
                            campaign.status === 'draft'
                                ? 'Obligations will be materialized once you activate this campaign.'
                                : 'No obligations found for your account in this campaign.'
                        }}
                    </div>

                    <div v-else class="overflow-x-auto">
                        <table class="w-full text-left text-sm">
                            <thead
                                class="border-b bg-muted/40 text-xs uppercase"
                            >
                                <tr>
                                    <th class="px-4 py-3">Subject</th>
                                    <th class="px-4 py-3">Installment</th>
                                    <th class="px-4 py-3">Due</th>
                                    <th class="px-4 py-3 text-right">
                                        Expected
                                    </th>
                                    <th class="px-4 py-3 text-right">Paid</th>
                                    <th class="px-4 py-3 text-right">Waived</th>
                                    <th class="px-4 py-3 text-right">
                                        Remaining
                                    </th>
                                    <th class="px-4 py-3">Status</th>
                                    <th
                                        v-if="can.record_payment || can.waive"
                                        class="px-4 py-3 text-right"
                                    >
                                        Actions
                                    </th>
                                </tr>
                            </thead>
                            <tbody class="divide-y">
                                <tr
                                    v-for="obligation in obligations"
                                    :key="obligation.id"
                                >
                                    <td class="px-4 py-3">
                                        <p class="font-medium">
                                            {{ obligation.subject_name }}
                                        </p>
                                        <p
                                            class="text-xs text-muted-foreground capitalize"
                                        >
                                            {{ obligation.subject_type }}
                                        </p>
                                    </td>
                                    <td class="px-4 py-3 tabular-nums">
                                        #{{ obligation.installment_number }}
                                    </td>
                                    <td class="px-4 py-3 whitespace-nowrap">
                                        {{ formatDate(obligation.due_date) }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{
                                            formatCurrency(
                                                obligation.expected_amount,
                                            )
                                        }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{
                                            formatCurrency(
                                                obligation.paid_amount,
                                            )
                                        }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{
                                            formatCurrency(
                                                obligation.waived_amount,
                                            )
                                        }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right font-semibold tabular-nums"
                                    >
                                        {{
                                            formatCurrency(
                                                obligation.remaining_amount,
                                            )
                                        }}
                                    </td>
                                    <td class="px-4 py-3">
                                        <span
                                            class="rounded-full px-2.5 py-0.5 text-xs font-medium capitalize"
                                            :class="
                                                obligationBadgeClass(
                                                    obligation.status,
                                                )
                                            "
                                        >
                                            {{ obligation.status }}
                                        </span>
                                    </td>
                                    <td
                                        v-if="can.record_payment || can.waive"
                                        class="px-4 py-3 text-right whitespace-nowrap"
                                    >
                                        <div
                                            v-if="
                                                obligation.remaining_amount > 0
                                            "
                                            class="inline-flex items-center gap-1"
                                        >
                                            <Button
                                                v-if="can.record_payment"
                                                size="sm"
                                                variant="outline"
                                                @click="
                                                    openPaymentDialog(
                                                        obligation,
                                                    )
                                                "
                                            >
                                                <CreditCard
                                                    class="size-3.5"
                                                    aria-hidden="true"
                                                />
                                                Pay
                                            </Button>
                                            <Button
                                                v-if="can.waive"
                                                size="sm"
                                                variant="ghost"
                                                @click="
                                                    openWaiveDialog(obligation)
                                                "
                                            >
                                                <ShieldOff
                                                    class="size-3.5"
                                                    aria-hidden="true"
                                                />
                                                Waive
                                            </Button>
                                        </div>
                                        <span
                                            v-else
                                            class="text-xs text-muted-foreground"
                                        >
                                            Done
                                        </span>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </section>

                <section class="overflow-hidden rounded-xl border bg-card">
                    <div class="border-b px-5 py-4">
                        <h2 class="text-lg font-semibold">
                            Payments &amp; receipts
                        </h2>
                    </div>

                    <div
                        v-if="allocations.length === 0"
                        class="p-8 text-center text-sm text-muted-foreground"
                    >
                        No campaign payments recorded yet.
                    </div>

                    <div v-else class="overflow-x-auto">
                        <table class="w-full text-left text-sm">
                            <thead
                                class="border-b bg-muted/40 text-xs uppercase"
                            >
                                <tr>
                                    <th class="px-4 py-3">Receipt</th>
                                    <th class="px-4 py-3">Subject</th>
                                    <th class="px-4 py-3">Installment</th>
                                    <th class="px-4 py-3">Date</th>
                                    <th class="px-4 py-3">Method</th>
                                    <th class="px-4 py-3 text-right">Amount</th>
                                    <th class="px-4 py-3 text-right">PDF</th>
                                </tr>
                            </thead>
                            <tbody class="divide-y">
                                <tr
                                    v-for="item in allocations"
                                    :key="item.id"
                                    :class="
                                        item.is_reversed ? 'opacity-60' : ''
                                    "
                                >
                                    <td
                                        class="px-4 py-3 font-medium tabular-nums"
                                    >
                                        #{{ item.receipt_number }}
                                        <span
                                            v-if="item.is_reversed"
                                            class="ml-1.5 rounded bg-rose-500/15 px-1.5 py-0.5 text-xs text-rose-700 dark:text-rose-300"
                                        >
                                            Reversed
                                        </span>
                                    </td>
                                    <td class="px-4 py-3">
                                        {{ item.subject_name }}
                                    </td>
                                    <td class="px-4 py-3 tabular-nums">
                                        #{{ item.installment_number }}
                                    </td>
                                    <td class="px-4 py-3 whitespace-nowrap">
                                        {{ formatDate(item.paid_at) }}
                                    </td>
                                    <td class="px-4 py-3">
                                        {{ item.method_label }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right font-semibold tabular-nums"
                                    >
                                        {{ formatCurrency(item.amount) }}
                                    </td>
                                    <td class="px-4 py-3 text-right">
                                        <a
                                            :href="
                                                PaymentReceiptController.url({
                                                    payment_batch:
                                                        item.payment_batch_id,
                                                })
                                            "
                                            class="inline-flex items-center gap-1 text-xs font-medium underline underline-offset-4"
                                        >
                                            <Download
                                                class="size-3.5"
                                                aria-hidden="true"
                                            />
                                            Receipt
                                        </a>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </section>
            </main>

            <Dialog v-model:open="editDialogOpen">
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Edit campaign</DialogTitle>
                        <DialogDescription>
                            Update campaign details. Existing obligations remain
                            unchanged on active campaigns.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitEdit">
                        <div class="space-y-2">
                            <Label for="edit-campaign-name">Name</Label>
                            <Input
                                id="edit-campaign-name"
                                v-model="editForm.name"
                                type="text"
                                required
                            />
                            <InputError :message="editForm.errors.name" />
                        </div>
                        <div class="space-y-2">
                            <Label for="edit-campaign-description">
                                Description
                            </Label>
                            <textarea
                                id="edit-campaign-description"
                                v-model="editForm.description"
                                rows="2"
                                class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                            />
                            <InputError
                                :message="editForm.errors.description"
                            />
                        </div>
                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="edit-campaign-amount">
                                    Amount per obligation
                                </Label>
                                <Input
                                    id="edit-campaign-amount"
                                    v-model.number="
                                        editForm.amount_per_obligation
                                    "
                                    type="number"
                                    min="1"
                                    required
                                />
                                <InputError
                                    :message="
                                        editForm.errors.amount_per_obligation
                                    "
                                />
                            </div>
                            <div class="space-y-2">
                                <Label for="edit-campaign-due-date">
                                    Due date
                                </Label>
                                <Input
                                    id="edit-campaign-due-date"
                                    v-model="editForm.due_date"
                                    type="date"
                                    required
                                />
                                <InputError
                                    :message="editForm.errors.due_date"
                                />
                            </div>
                        </div>
                        <div class="space-y-2">
                            <Label for="edit-campaign-target">
                                Target amount (optional)
                            </Label>
                            <Input
                                id="edit-campaign-target"
                                v-model="editForm.target_amount"
                                type="number"
                                min="1"
                            />
                            <InputError
                                :message="editForm.errors.target_amount"
                            />
                        </div>
                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="editDialogOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="editForm.processing"
                            >
                                Save changes
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog v-model:open="cancelDialogOpen">
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Cancel campaign</DialogTitle>
                        <DialogDescription>
                            Provide a reason for cancelling this campaign.
                            Existing payment batches stay in the ledger.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitCancel">
                        <div class="space-y-2">
                            <Label for="cancel-reason">Reason</Label>
                            <Input
                                id="cancel-reason"
                                v-model="cancelForm.reason"
                                type="text"
                                required
                                minlength="3"
                                placeholder="e.g. Event postponed to next year"
                            />
                            <InputError :message="cancelForm.errors.reason" />
                        </div>
                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="cancelDialogOpen = false"
                            >
                                Keep campaign
                            </Button>
                            <Button
                                type="submit"
                                variant="destructive"
                                :disabled="cancelForm.processing"
                            >
                                Confirm cancellation
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog
                :open="paymentTarget !== null"
                @update:open="(val) => !val && (paymentTarget = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            Record payment — {{ paymentTarget?.subject_name }}
                        </DialogTitle>
                        <DialogDescription>
                            Installment #{{ paymentTarget?.installment_number }}
                            · Remaining:
                            {{
                                formatCurrency(paymentTarget?.remaining_amount)
                            }}
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitPayment">
                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="payment-amount">Amount</Label>
                                <Input
                                    id="payment-amount"
                                    v-model.number="paymentForm.amount"
                                    type="number"
                                    min="1"
                                    :max="paymentTarget?.remaining_amount"
                                    required
                                />
                                <InputError
                                    :message="paymentForm.errors.amount"
                                />
                            </div>
                            <div class="space-y-2">
                                <Label for="payment-paid-at">Paid date</Label>
                                <Input
                                    id="payment-paid-at"
                                    v-model="paymentForm.paid_at"
                                    type="date"
                                    required
                                />
                                <InputError
                                    :message="paymentForm.errors.paid_at"
                                />
                            </div>
                        </div>

                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="payment-method">Method</Label>
                                <select
                                    id="payment-method"
                                    v-model="paymentForm.method"
                                    class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                >
                                    <option
                                        v-for="method in payment_methods"
                                        :key="method.value"
                                        :value="method.value"
                                    >
                                        {{ method.label }}
                                    </option>
                                </select>
                                <InputError
                                    :message="paymentForm.errors.method"
                                />
                            </div>
                            <div class="space-y-2">
                                <Label for="payment-reference">
                                    Reference (optional)
                                </Label>
                                <Input
                                    id="payment-reference"
                                    v-model="paymentForm.reference"
                                    type="text"
                                />
                                <InputError
                                    :message="paymentForm.errors.reference"
                                />
                            </div>
                        </div>

                        <div class="space-y-2">
                            <Label for="payment-notes">Notes (optional)</Label>
                            <Input
                                id="payment-notes"
                                v-model="paymentForm.notes"
                                type="text"
                            />
                            <InputError :message="paymentForm.errors.notes" />
                        </div>

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="paymentTarget = null"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="paymentForm.processing"
                            >
                                Record payment
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog
                :open="waiveTarget !== null"
                @update:open="(val) => !val && (waiveTarget = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            Waive obligation — {{ waiveTarget?.subject_name }}
                        </DialogTitle>
                        <DialogDescription>
                            Remaining balance:
                            {{ formatCurrency(waiveTarget?.remaining_amount) }}.
                            Waivers are recorded permanently in the audit log.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitWaive">
                        <div class="space-y-2">
                            <Label for="waive-amount">Waiver amount</Label>
                            <Input
                                id="waive-amount"
                                v-model.number="waiveForm.amount"
                                type="number"
                                min="1"
                                :max="waiveTarget?.remaining_amount"
                                required
                            />
                            <InputError :message="waiveForm.errors.amount" />
                        </div>
                        <div class="space-y-2">
                            <Label for="waive-reason">Reason</Label>
                            <Input
                                id="waive-reason"
                                v-model="waiveForm.reason"
                                type="text"
                                required
                                minlength="3"
                                placeholder="e.g. Hardship exemption approved by admin"
                            />
                            <InputError :message="waiveForm.errors.reason" />
                        </div>
                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="waiveTarget = null"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="waiveForm.processing"
                            >
                                Apply waiver
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </AppLayout>
    </div>
</template>
