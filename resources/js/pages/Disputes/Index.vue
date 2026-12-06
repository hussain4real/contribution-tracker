<script setup lang="ts">
import {
    index,
    show,
    store,
} from '@/actions/App/Http/Controllers/PaymentDisputeController';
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
import { Head, Link, useForm } from '@inertiajs/vue3';
import { MessageSquare, Plus } from '@lucide/vue';
import { computed, ref, watch } from 'vue';

type DisputeStatus = 'open' | 'responded' | 'resolved' | 'rejected';
type DisputableType = 'contribution' | 'payment_batch' | 'campaign_obligation';

interface DisputeRow {
    id: number;
    subject: string;
    disputable_type: DisputableType;
    disputable_id: number;
    status: DisputeStatus;
    status_label: string;
    opened_by_name: string;
    messages_count: number;
    created_at: string | null;
}

interface DisputableOption {
    id: number;
    label: string;
}

const props = defineProps<{
    disputes: DisputeRow[];
    can_manage: boolean;
    disputable_options: Record<DisputableType, DisputableOption[]>;
}>();

const statusFilter = ref<'all' | DisputeStatus>('all');
const createOpen = ref(false);

const availableTypes: { value: DisputableType; label: string }[] = [
    { value: 'contribution', label: 'Monthly contribution' },
    { value: 'payment_batch', label: 'Payment receipt' },
    { value: 'campaign_obligation', label: 'Campaign obligation' },
];

const form = useForm<{
    disputable_type: DisputableType;
    disputable_id: string;
    subject: string;
    description: string;
}>({
    disputable_type: 'contribution',
    disputable_id: props.disputable_options.contribution?.[0]?.id
        ? String(props.disputable_options.contribution[0].id)
        : '',
    subject: '',
    description: '',
});

const currentOptions = computed(
    () => props.disputable_options[form.disputable_type] ?? [],
);

watch(
    () => form.disputable_type,
    () => {
        const first = currentOptions.value[0];
        form.disputable_id = first ? String(first.id) : '';
    },
);

const filteredDisputes = computed(() => {
    if (statusFilter.value === 'all') {
        return props.disputes;
    }

    return props.disputes.filter((d) => d.status === statusFilter.value);
});

const openCount = computed(
    () =>
        props.disputes.filter(
            (d) => d.status === 'open' || d.status === 'responded',
        ).length,
);

const resolvedCount = computed(
    () => props.disputes.filter((d) => d.status === 'resolved').length,
);

function openCreateDialog(): void {
    form.clearErrors();
    form.disputable_type = 'contribution';
    const first = props.disputable_options.contribution?.[0];
    form.disputable_id = first ? String(first.id) : '';
    form.subject = '';
    form.description = '';
    createOpen.value = true;
}

function submitDispute(): void {
    form.transform((data) => ({
        disputable_type: data.disputable_type,
        disputable_id: Number(data.disputable_id),
        subject: data.subject.trim(),
        description: data.description.trim(),
    })).post(store().url, {
        preserveScroll: true,
        onSuccess: () => {
            createOpen.value = false;
        },
    });
}

function badgeClass(status: DisputeStatus): string {
    switch (status) {
        case 'open':
            return 'bg-amber-500/15 text-amber-700 dark:text-amber-300';
        case 'responded':
            return 'bg-sky-500/15 text-sky-700 dark:text-sky-300';
        case 'resolved':
            return 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300';
        case 'rejected':
            return 'bg-rose-500/15 text-rose-700 dark:text-rose-300';
    }
}
</script>

<template>
    <div>
        <Head title="Disputes" />

        <AppLayout :breadcrumbs="[{ title: 'Disputes', href: index().url }]">
            <main class="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-8">
                <header
                    class="flex flex-wrap items-start justify-between gap-4"
                >
                    <div>
                        <h1 class="text-3xl font-semibold tracking-tight">
                            Member disputes
                        </h1>
                        <p class="mt-2 text-muted-foreground">
                            Raise private questions or discrepancies on your own
                            contributions, receipts, or campaign dues.
                        </p>
                    </div>
                    <Button @click="openCreateDialog">
                        <Plus class="size-4" aria-hidden="true" />
                        Open dispute
                    </Button>
                </header>

                <section
                    aria-label="Dispute summary"
                    class="grid gap-4 sm:grid-cols-3"
                >
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">Total</p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ disputes.length }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Open / Responded
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ openCount }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">Resolved</p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ resolvedCount }}
                        </p>
                    </div>
                </section>

                <div
                    class="flex flex-wrap items-center gap-2"
                    role="tablist"
                    aria-label="Filter disputes by status"
                >
                    <button
                        v-for="tab in [
                            { value: 'all' as const, label: 'All' },
                            { value: 'open' as const, label: 'Open' },
                            { value: 'responded' as const, label: 'Responded' },
                            { value: 'resolved' as const, label: 'Resolved' },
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
                    v-if="filteredDisputes.length === 0"
                    class="rounded-xl border border-dashed p-10 text-center"
                >
                    <MessageSquare
                        class="mx-auto mb-4 size-9 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <h2 class="font-semibold">No disputes recorded</h2>
                    <p class="mt-2 text-sm text-muted-foreground">
                        When you open a dispute on a contribution or receipt,
                        private correspondence with family officers stays here.
                    </p>
                </section>

                <div v-else class="grid gap-4">
                    <Link
                        v-for="dispute in filteredDisputes"
                        :key="dispute.id"
                        :href="show({ payment_dispute: dispute.id }).url"
                        class="flex flex-wrap items-center justify-between gap-4 rounded-xl border bg-card p-5 transition hover:border-foreground/30"
                    >
                        <div class="space-y-1">
                            <div class="flex flex-wrap items-center gap-2.5">
                                <h2 class="font-semibold">
                                    {{ dispute.subject }}
                                </h2>
                                <span
                                    class="rounded-full px-2.5 py-0.5 text-xs font-medium"
                                    :class="badgeClass(dispute.status)"
                                >
                                    {{ dispute.status_label }}
                                </span>
                            </div>
                            <p class="text-xs text-muted-foreground">
                                Opened by {{ dispute.opened_by_name }} ·
                                {{ dispute.disputable_type.replace('_', ' ') }}
                                #{{ dispute.disputable_id }} ·
                                {{ dispute.created_at }}
                            </p>
                        </div>

                        <span
                            class="text-xs font-medium text-muted-foreground tabular-nums"
                        >
                            {{ dispute.messages_count }}
                            {{
                                dispute.messages_count === 1
                                    ? 'reply'
                                    : 'replies'
                            }}
                        </span>
                    </Link>
                </div>
            </main>

            <Dialog v-model:open="createOpen">
                <DialogContent class="sm:max-w-lg">
                    <DialogHeader>
                        <DialogTitle>Open a dispute</DialogTitle>
                        <DialogDescription>
                            Select one of your records to start a private thread
                            with your family officers.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitDispute">
                        <div class="space-y-2">
                            <Label for="dispute-type">Record type</Label>
                            <select
                                id="dispute-type"
                                v-model="form.disputable_type"
                                class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                            >
                                <option
                                    v-for="item in availableTypes"
                                    :key="item.value"
                                    :value="item.value"
                                >
                                    {{ item.label }}
                                </option>
                            </select>
                            <InputError
                                :message="form.errors.disputable_type"
                            />
                        </div>

                        <div class="space-y-2">
                            <Label for="dispute-record">Select record</Label>
                            <select
                                id="dispute-record"
                                v-model="form.disputable_id"
                                class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                required
                            >
                                <option
                                    v-if="currentOptions.length === 0"
                                    disabled
                                    value=""
                                >
                                    No eligible records found
                                </option>
                                <option
                                    v-for="opt in currentOptions"
                                    :key="opt.id"
                                    :value="String(opt.id)"
                                >
                                    {{ opt.label }}
                                </option>
                            </select>
                            <InputError :message="form.errors.disputable_id" />
                        </div>

                        <div class="space-y-2">
                            <Label for="dispute-subject">Subject</Label>
                            <Input
                                id="dispute-subject"
                                v-model="form.subject"
                                type="text"
                                required
                                minlength="3"
                                placeholder="e.g. Payment missing from December balance"
                            />
                            <InputError :message="form.errors.subject" />
                        </div>

                        <div class="space-y-2">
                            <Label for="dispute-description"> Details </Label>
                            <textarea
                                id="dispute-description"
                                v-model="form.description"
                                rows="3"
                                required
                                minlength="5"
                                class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                placeholder="Explain what looks wrong or what reference officers should check"
                            />
                            <InputError :message="form.errors.description" />
                        </div>

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="createOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="
                                    form.processing ||
                                    currentOptions.length === 0
                                "
                            >
                                Submit dispute
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </AppLayout>
    </div>
</template>
