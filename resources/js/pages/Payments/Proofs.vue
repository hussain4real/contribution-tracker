<script setup lang="ts">
import {
    approve,
    download,
    index,
    reject,
    store,
} from '@/actions/App/Http/Controllers/PaymentProofController';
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
    CheckCircle2,
    Download,
    FileUp,
    Plus,
    Receipt,
    XCircle,
} from '@lucide/vue';
import { computed, ref } from 'vue';

type ProofStatus = 'pending' | 'approved' | 'rejected';

interface ProofRow {
    id: number;
    target_type: string;
    target_label: string;
    submitted_by_name: string;
    amount: number;
    paid_at: string;
    method_label: string;
    reference: string | null;
    notes: string | null;
    filename: string;
    mime_type: string;
    status: ProofStatus;
    status_label: string;
    reviewed_by_name: string | null;
    reviewed_at: string | null;
    rejection_reason: string | null;
    payment_batch_id: number | null;
    receipt_number: number | null;
    created_at: string | null;
}

interface PaymentMethodOption {
    value: string;
    label: string;
}

interface CampaignObligationOption {
    id: number;
    label: string;
    remaining_amount: number;
}

const props = defineProps<{
    proofs: ProofRow[];
    can_review: boolean;
    payment_methods: PaymentMethodOption[];
    campaign_obligations: CampaignObligationOption[];
    idempotencyKey: string;
}>();

const { formatCurrency } = useCurrencyFormatter({
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
});

const statusFilter = ref<'all' | ProofStatus>('all');
const uploadOpen = ref(false);
const rejectTarget = ref<ProofRow | null>(null);
const approvingId = ref<number | null>(null);

const today = new Date().toISOString().slice(0, 10);

const form = useForm<{
    target_type: 'contribution' | 'campaign_obligation';
    campaign_obligation_id: string;
    amount: number;
    paid_at: string;
    method: string;
    reference: string;
    notes: string;
    document: File | null;
    idempotency_key: string;
}>({
    target_type: 'contribution',
    campaign_obligation_id: props.campaign_obligations[0]?.id
        ? String(props.campaign_obligations[0].id)
        : '',
    amount: 5000,
    paid_at: today,
    method: props.payment_methods[0]?.value ?? 'bank_transfer',
    reference: '',
    notes: '',
    document: null,
    idempotency_key: props.idempotencyKey,
});

const rejectForm = useForm<{ reason: string }>({
    reason: '',
});

const filteredProofs = computed(() => {
    if (statusFilter.value === 'all') {
        return props.proofs;
    }

    return props.proofs.filter((proof) => proof.status === statusFilter.value);
});

const pendingCount = computed(
    () => props.proofs.filter((p) => p.status === 'pending').length,
);
const approvedCount = computed(
    () => props.proofs.filter((p) => p.status === 'approved').length,
);

function openUploadDialog(): void {
    form.clearErrors();
    form.target_type = 'contribution';
    form.campaign_obligation_id = props.campaign_obligations[0]?.id
        ? String(props.campaign_obligations[0].id)
        : '';
    form.amount = 5000;
    form.paid_at = today;
    form.method = props.payment_methods[0]?.value ?? 'bank_transfer';
    form.reference = '';
    form.notes = '';
    form.document = null;
    form.idempotency_key = props.idempotencyKey;
    uploadOpen.value = true;
}

function handleFileChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    form.document = input.files?.[0] ?? null;
}

function submitProof(): void {
    form.post(store().url, {
        forceFormData: true,
        preserveScroll: true,
        onSuccess: () => {
            uploadOpen.value = false;
        },
    });
}

function handleApprove(proof: ProofRow): void {
    if (approvingId.value !== null) {
        return;
    }

    approvingId.value = proof.id;
    router.post(
        approve({ payment_proof: proof.id }).url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                approvingId.value = null;
            },
        },
    );
}

function openRejectDialog(proof: ProofRow): void {
    rejectForm.clearErrors();
    rejectForm.reason = '';
    rejectTarget.value = proof;
}

function submitReject(): void {
    if (!rejectTarget.value) {
        return;
    }

    rejectForm.post(reject({ payment_proof: rejectTarget.value.id }).url, {
        preserveScroll: true,
        onSuccess: () => {
            rejectTarget.value = null;
            rejectForm.reset();
        },
    });
}

function badgeClass(status: ProofStatus): string {
    switch (status) {
        case 'pending':
            return 'bg-amber-500/15 text-amber-700 dark:text-amber-300';
        case 'approved':
            return 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300';
        case 'rejected':
            return 'bg-rose-500/15 text-rose-700 dark:text-rose-300';
    }
}
</script>

<template>
    <div>
        <Head title="Payment Proofs" />

        <AppLayout
            :breadcrumbs="[{ title: 'Payment Proofs', href: index().url }]"
        >
            <main class="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-8">
                <header
                    class="flex flex-wrap items-start justify-between gap-4"
                >
                    <div>
                        <h1 class="text-3xl font-semibold tracking-tight">
                            Payment proofs
                        </h1>
                        <p class="mt-2 text-muted-foreground">
                            Submit offline transfer receipts for officer
                            verification. Approved proofs post to the ledger and
                            issue a canonical receipt.
                        </p>
                    </div>
                    <Button @click="openUploadDialog">
                        <Plus class="size-4" aria-hidden="true" />
                        Submit proof
                    </Button>
                </header>

                <section
                    aria-label="Proof summary"
                    class="grid gap-4 sm:grid-cols-3"
                >
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Total submissions
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ proofs.length }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Pending review
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ pendingCount }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">Approved</p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ approvedCount }}
                        </p>
                    </div>
                </section>

                <div
                    class="flex flex-wrap items-center gap-2"
                    role="tablist"
                    aria-label="Filter proofs by status"
                >
                    <button
                        v-for="tab in [
                            { value: 'all' as const, label: 'All' },
                            { value: 'pending' as const, label: 'Pending' },
                            { value: 'approved' as const, label: 'Approved' },
                            { value: 'rejected' as const, label: 'Rejected' },
                        ]"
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
                    v-if="filteredProofs.length === 0"
                    class="rounded-xl border border-dashed p-10 text-center"
                >
                    <FileUp
                        class="mx-auto mb-4 size-9 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <h2 class="font-semibold">No payment proofs found</h2>
                    <p class="mt-2 text-sm text-muted-foreground">
                        Upload a bank transfer slip or receipt so a family
                        officer can verify and credit your balance.
                    </p>
                </section>

                <section
                    v-else
                    class="overflow-hidden rounded-xl border bg-card"
                >
                    <div class="overflow-x-auto">
                        <table class="w-full text-left text-sm">
                            <thead
                                class="border-b bg-muted/40 text-xs uppercase"
                            >
                                <tr>
                                    <th class="px-4 py-3">Member</th>
                                    <th class="px-4 py-3">Target</th>
                                    <th class="px-4 py-3 text-right">Amount</th>
                                    <th class="px-4 py-3">Paid date</th>
                                    <th class="px-4 py-3">Method</th>
                                    <th class="px-4 py-3">Status</th>
                                    <th class="px-4 py-3">Document</th>
                                    <th class="px-4 py-3 text-right">
                                        Actions
                                    </th>
                                </tr>
                            </thead>
                            <tbody class="divide-y">
                                <tr
                                    v-for="proof in filteredProofs"
                                    :key="proof.id"
                                >
                                    <td class="px-4 py-3 font-medium">
                                        {{ proof.submitted_by_name }}
                                    </td>
                                    <td class="px-4 py-3">
                                        <p>{{ proof.target_label }}</p>
                                        <p
                                            v-if="proof.reference"
                                            class="text-xs text-muted-foreground"
                                        >
                                            Ref: {{ proof.reference }}
                                        </p>
                                        <p
                                            v-if="proof.rejection_reason"
                                            class="text-xs text-rose-600 dark:text-rose-400"
                                        >
                                            Reason:
                                            {{ proof.rejection_reason }}
                                        </p>
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right font-semibold tabular-nums"
                                    >
                                        {{ formatCurrency(proof.amount) }}
                                    </td>
                                    <td class="px-4 py-3 whitespace-nowrap">
                                        {{ proof.paid_at }}
                                    </td>
                                    <td class="px-4 py-3">
                                        {{ proof.method_label }}
                                    </td>
                                    <td class="px-4 py-3">
                                        <span
                                            class="rounded-full px-2.5 py-0.5 text-xs font-medium"
                                            :class="badgeClass(proof.status)"
                                        >
                                            {{ proof.status_label }}
                                        </span>
                                    </td>
                                    <td class="px-4 py-3">
                                        <a
                                            :href="
                                                download.url({
                                                    payment_proof: proof.id,
                                                })
                                            "
                                            class="inline-flex items-center gap-1 text-xs font-medium underline underline-offset-4"
                                        >
                                            <Download
                                                class="size-3.5"
                                                aria-hidden="true"
                                            />
                                            {{ proof.filename }}
                                        </a>
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right whitespace-nowrap"
                                    >
                                        <div
                                            v-if="
                                                can_review &&
                                                proof.status === 'pending'
                                            "
                                            class="inline-flex items-center gap-1.5"
                                        >
                                            <Button
                                                size="sm"
                                                variant="outline"
                                                :disabled="
                                                    approvingId === proof.id
                                                "
                                                @click="handleApprove(proof)"
                                            >
                                                <CheckCircle2
                                                    class="size-3.5"
                                                    aria-hidden="true"
                                                />
                                                Approve
                                            </Button>
                                            <Button
                                                size="sm"
                                                variant="ghost"
                                                class="text-destructive hover:text-destructive"
                                                @click="openRejectDialog(proof)"
                                            >
                                                <XCircle
                                                    class="size-3.5"
                                                    aria-hidden="true"
                                                />
                                                Reject
                                            </Button>
                                        </div>
                                        <a
                                            v-else-if="proof.payment_batch_id"
                                            :href="
                                                PaymentReceiptController.url({
                                                    payment_batch:
                                                        proof.payment_batch_id,
                                                })
                                            "
                                            class="inline-flex items-center gap-1 text-xs font-medium underline underline-offset-4"
                                        >
                                            <Receipt
                                                class="size-3.5"
                                                aria-hidden="true"
                                            />
                                            Receipt #{{ proof.receipt_number }}
                                        </a>
                                        <span
                                            v-else
                                            class="text-xs text-muted-foreground"
                                        >
                                            —
                                        </span>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </section>
            </main>

            <Dialog v-model:open="uploadOpen">
                <DialogContent class="sm:max-w-lg">
                    <DialogHeader>
                        <DialogTitle>Submit payment proof</DialogTitle>
                        <DialogDescription>
                            Attach a PDF, JPG, or PNG transfer confirmation.
                            Pending submissions stay separate from the canonical
                            balance until approved.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitProof">
                        <div
                            v-if="campaign_obligations.length > 0"
                            class="space-y-2"
                        >
                            <Label for="proof-target-type">Apply to</Label>
                            <select
                                id="proof-target-type"
                                v-model="form.target_type"
                                class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                            >
                                <option value="contribution">
                                    Monthly contributions
                                </option>
                                <option value="campaign_obligation">
                                    Campaign obligation
                                </option>
                            </select>
                            <InputError :message="form.errors.target_type" />
                        </div>

                        <div
                            v-if="form.target_type === 'campaign_obligation'"
                            class="space-y-2"
                        >
                            <Label for="proof-campaign-obligation">
                                Campaign obligation
                            </Label>
                            <select
                                id="proof-campaign-obligation"
                                v-model="form.campaign_obligation_id"
                                class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                required
                            >
                                <option
                                    v-for="item in campaign_obligations"
                                    :key="item.id"
                                    :value="String(item.id)"
                                >
                                    {{ item.label }} ({{
                                        formatCurrency(item.remaining_amount)
                                    }}
                                    due)
                                </option>
                            </select>
                            <InputError
                                :message="form.errors.campaign_obligation_id"
                            />
                        </div>

                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="proof-amount">Amount</Label>
                                <Input
                                    id="proof-amount"
                                    v-model.number="form.amount"
                                    type="number"
                                    min="1"
                                    required
                                />
                                <InputError :message="form.errors.amount" />
                            </div>
                            <div class="space-y-2">
                                <Label for="proof-paid-at">Paid date</Label>
                                <Input
                                    id="proof-paid-at"
                                    v-model="form.paid_at"
                                    type="date"
                                    :max="today"
                                    required
                                />
                                <InputError :message="form.errors.paid_at" />
                            </div>
                        </div>

                        <div class="grid gap-4 sm:grid-cols-2">
                            <div class="space-y-2">
                                <Label for="proof-method">Method</Label>
                                <select
                                    id="proof-method"
                                    v-model="form.method"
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
                                <InputError :message="form.errors.method" />
                            </div>
                            <div class="space-y-2">
                                <Label for="proof-reference">
                                    Bank reference (optional)
                                </Label>
                                <Input
                                    id="proof-reference"
                                    v-model="form.reference"
                                    type="text"
                                />
                                <InputError :message="form.errors.reference" />
                            </div>
                        </div>

                        <div class="space-y-2">
                            <Label for="proof-file">
                                Proof document (PDF, JPG, or PNG)
                            </Label>
                            <Input
                                id="proof-file"
                                type="file"
                                accept=".pdf,.jpg,.jpeg,.png"
                                required
                                @change="handleFileChange"
                            />
                            <InputError :message="form.errors.document" />
                        </div>

                        <div class="space-y-2">
                            <Label for="proof-notes">Notes (optional)</Label>
                            <Input
                                id="proof-notes"
                                v-model="form.notes"
                                type="text"
                            />
                            <InputError :message="form.errors.notes" />
                        </div>

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="uploadOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button type="submit" :disabled="form.processing">
                                Submit for review
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog
                :open="rejectTarget !== null"
                @update:open="(val) => !val && (rejectTarget = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Reject payment proof</DialogTitle>
                        <DialogDescription>
                            Explain why this payment proof cannot be accepted so
                            {{ rejectTarget?.submitted_by_name }} can resubmit.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitReject">
                        <div class="space-y-2">
                            <Label for="reject-reason">Reason</Label>
                            <Input
                                id="reject-reason"
                                v-model="rejectForm.reason"
                                type="text"
                                required
                                minlength="3"
                                placeholder="e.g. Amount or reference could not be verified on bank statement"
                            />
                            <InputError :message="rejectForm.errors.reason" />
                        </div>
                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="rejectTarget = null"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                variant="destructive"
                                :disabled="rejectForm.processing"
                            >
                                Reject proof
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </AppLayout>
    </div>
</template>
