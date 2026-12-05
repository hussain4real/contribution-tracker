<script setup lang="ts">
import {
    index,
    reject,
    reply,
    resolve,
    show,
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
import { Head, useForm } from '@inertiajs/vue3';
import { CheckCircle2, Send, XCircle } from '@lucide/vue';
import { ref } from 'vue';

type DisputeStatus = 'open' | 'responded' | 'resolved' | 'rejected';

interface DisputeDetail {
    id: number;
    subject: string;
    description: string;
    disputable_type: string;
    disputable_id: number;
    status: DisputeStatus;
    status_label: string;
    is_closed: boolean;
    opened_by_name: string;
    resolution_note: string | null;
    resolved_by_name: string | null;
    resolved_at: string | null;
    created_at: string | null;
}

interface DisputeMessageRow {
    id: number;
    author_name: string;
    is_officer: boolean;
    body: string;
    created_at: string | null;
}

const props = defineProps<{
    dispute: DisputeDetail;
    messages: DisputeMessageRow[];
    can: {
        reply: boolean;
        resolve: boolean;
    };
}>();

const replyForm = useForm<{ body: string }>({
    body: '',
});

const decisionMode = ref<'resolve' | 'reject' | null>(null);
const decisionForm = useForm<{ resolution_note: string }>({
    resolution_note: '',
});

function submitReply(): void {
    replyForm.post(reply({ payment_dispute: props.dispute.id }).url, {
        preserveScroll: true,
        onSuccess: () => {
            replyForm.reset();
        },
    });
}

function openDecision(mode: 'resolve' | 'reject'): void {
    decisionForm.clearErrors();
    decisionForm.resolution_note = '';
    decisionMode.value = mode;
}

function submitDecision(): void {
    if (!decisionMode.value) {
        return;
    }

    const endpoint =
        decisionMode.value === 'resolve'
            ? resolve({ payment_dispute: props.dispute.id }).url
            : reject({ payment_dispute: props.dispute.id }).url;

    decisionForm.post(endpoint, {
        preserveScroll: true,
        onSuccess: () => {
            decisionMode.value = null;
        },
    });
}
</script>

<template>
    <div>
        <Head :title="dispute.subject" />

        <AppLayout
            :breadcrumbs="[
                { title: 'Disputes', href: index().url },
                {
                    title: dispute.subject,
                    href: show({ payment_dispute: dispute.id }).url,
                },
            ]"
        >
            <main class="mx-auto w-full max-w-4xl space-y-6 p-4 md:p-8">
                <header
                    class="flex flex-wrap items-start justify-between gap-4"
                >
                    <div class="space-y-2">
                        <div class="flex flex-wrap items-center gap-3">
                            <h1 class="text-2xl font-semibold tracking-tight">
                                {{ dispute.subject }}
                            </h1>
                            <span
                                class="rounded-full bg-muted px-3 py-1 text-xs font-medium"
                            >
                                {{ dispute.status_label }}
                            </span>
                        </div>
                        <p class="text-sm text-muted-foreground">
                            Opened by {{ dispute.opened_by_name }} on
                            {{ dispute.created_at }} ·
                            {{ dispute.disputable_type.replace('_', ' ') }} #{{
                                dispute.disputable_id
                            }}
                        </p>
                    </div>

                    <div v-if="can.resolve" class="flex items-center gap-2">
                        <Button
                            variant="outline"
                            @click="openDecision('resolve')"
                        >
                            <CheckCircle2 class="size-4" aria-hidden="true" />
                            Resolve
                        </Button>
                        <Button
                            variant="ghost"
                            class="text-destructive hover:text-destructive"
                            @click="openDecision('reject')"
                        >
                            <XCircle class="size-4" aria-hidden="true" />
                            Reject
                        </Button>
                    </div>
                </header>

                <section class="space-y-2 rounded-xl border bg-card p-5">
                    <p
                        class="text-xs font-medium text-muted-foreground uppercase"
                    >
                        Dispute description
                    </p>
                    <p class="text-sm leading-relaxed whitespace-pre-line">
                        {{ dispute.description }}
                    </p>
                </section>

                <section
                    v-if="dispute.resolution_note"
                    class="space-y-1 rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-5"
                >
                    <p class="text-xs font-semibold uppercase">
                        {{ dispute.status_label }} by
                        {{ dispute.resolved_by_name }} on
                        {{ dispute.resolved_at }}
                    </p>
                    <p class="text-sm">{{ dispute.resolution_note }}</p>
                </section>

                <section class="space-y-4">
                    <h2 class="text-lg font-semibold">Private thread</h2>

                    <div
                        v-if="messages.length === 0"
                        class="rounded-xl border border-dashed p-6 text-center text-sm text-muted-foreground"
                    >
                        No replies yet. Add context below or wait for an officer
                        response.
                    </div>

                    <div v-else class="space-y-3">
                        <article
                            v-for="msg in messages"
                            :key="msg.id"
                            class="space-y-1.5 rounded-xl border bg-card p-4"
                        >
                            <div
                                class="flex items-center justify-between gap-2"
                            >
                                <p class="text-sm font-semibold">
                                    {{ msg.author_name }}
                                    <span
                                        v-if="msg.is_officer"
                                        class="ml-1.5 rounded bg-muted px-2 py-0.5 text-xs font-normal text-muted-foreground"
                                    >
                                        Officer
                                    </span>
                                </p>
                                <span class="text-xs text-muted-foreground">
                                    {{ msg.created_at }}
                                </span>
                            </div>
                            <p
                                class="text-sm leading-relaxed whitespace-pre-line"
                            >
                                {{ msg.body }}
                            </p>
                        </article>
                    </div>

                    <form
                        v-if="can.reply"
                        class="space-y-3 rounded-xl border bg-card p-4"
                        @submit.prevent="submitReply"
                    >
                        <Label for="dispute-reply-body">Add reply</Label>
                        <textarea
                            id="dispute-reply-body"
                            v-model="replyForm.body"
                            rows="3"
                            required
                            minlength="2"
                            class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                            placeholder="Write a message in this private dispute thread..."
                        />
                        <InputError :message="replyForm.errors.body" />
                        <div class="flex justify-end">
                            <Button
                                type="submit"
                                :disabled="replyForm.processing"
                            >
                                <Send class="size-4" aria-hidden="true" />
                                Send reply
                            </Button>
                        </div>
                    </form>
                </section>
            </main>

            <Dialog
                :open="decisionMode !== null"
                @update:open="(val) => !val && (decisionMode = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            {{
                                decisionMode === 'resolve'
                                    ? 'Resolve dispute'
                                    : 'Reject dispute'
                            }}
                        </DialogTitle>
                        <DialogDescription>
                            Add a closing resolution note recorded in the audit
                            trail and visible on this thread.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitDecision">
                        <div class="space-y-2">
                            <Label for="dispute-resolution-note">
                                Resolution note
                            </Label>
                            <Input
                                id="dispute-resolution-note"
                                v-model="decisionForm.resolution_note"
                                type="text"
                                required
                                minlength="3"
                                placeholder="e.g. Verified transfer and posted manual receipt"
                            />
                            <InputError
                                :message="decisionForm.errors.resolution_note"
                            />
                        </div>
                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="decisionMode = null"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :variant="
                                    decisionMode === 'reject'
                                        ? 'destructive'
                                        : 'default'
                                "
                                :disabled="decisionForm.processing"
                            >
                                Confirm
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </AppLayout>
    </div>
</template>
