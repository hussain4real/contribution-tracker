<script setup lang="ts">
import {
    index,
    pause,
    resume,
    revoke,
    revokeAuthorization,
    store,
} from '@/actions/App/Http/Controllers/AutopayController';
import { show as payShow } from '@/actions/App/Http/Controllers/MemberPaymentController';
import InputError from '@/components/InputError.vue';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { Head, Link, router, useForm } from '@inertiajs/vue3';
import {
    Ban,
    CalendarClock,
    CreditCard,
    Pause,
    Play,
    ShieldCheck,
    Trash2,
} from '@lucide/vue';
import { ref } from 'vue';

interface MaskedAuthorization {
    id: number;
    card_type: string | null;
    last4: string | null;
    exp_month: string | null;
    exp_year: string | null;
    bank: string | null;
    authorization_email: string;
    last_used_at: string | null;
}

interface AutopayMandateItem {
    id: number;
    paystack_authorization_id: number;
    status: 'active' | 'paused' | 'cancelled';
    status_label: string;
    amount_policy: string;
    amount_policy_label: string;
    fixed_amount: number | null;
    max_charge_amount: number;
    charge_day_of_month: number;
    next_attempt_at: string | null;
    consecutive_failures: number;
    consented_at: string;
}

interface AutopayAttemptItem {
    id: number;
    billing_period: string;
    attempt_number: number;
    reference: string;
    amount: number;
    status: string;
    status_label: string;
    challenge_url: string | null;
    failure_reason: string | null;
    attempted_at: string | null;
}

interface ConsentEventItem {
    id: number;
    event_type: string;
    metadata: Record<string, unknown> | null;
    created_at: string | null;
}

interface PolicyOption {
    value: string;
    label: string;
}

const props = defineProps<{
    authorizations: MaskedAuthorization[];
    mandate: AutopayMandateItem | null;
    attempts: AutopayAttemptItem[];
    consent_events: ConsentEventItem[];
    policies: PolicyOption[];
    monthly_amount: number;
}>();

const { formatCurrency } = useCurrencyFormatter({
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
});

const defaultCap = Math.max(props.monthly_amount || 5000, 5000);

const form = useForm<{
    paystack_authorization_id: string;
    amount_policy: string;
    fixed_amount: number;
    max_charge_amount: number;
    charge_day_of_month: number;
    consent_accepted: boolean;
}>({
    paystack_authorization_id: props.mandate
        ? String(props.mandate.paystack_authorization_id)
        : props.authorizations[0]?.id
          ? String(props.authorizations[0].id)
          : '',
    amount_policy: props.mandate?.amount_policy ?? 'monthly_due',
    fixed_amount: props.mandate?.fixed_amount ?? defaultCap,
    max_charge_amount: props.mandate?.max_charge_amount ?? defaultCap,
    charge_day_of_month: props.mandate?.charge_day_of_month ?? 1,
    consent_accepted: false,
});

const runningAction = ref(false);

function submitEnrollment(): void {
    form.transform((data) => ({
        paystack_authorization_id: Number(data.paystack_authorization_id),
        amount_policy: data.amount_policy,
        fixed_amount:
            data.amount_policy === 'fixed_amount'
                ? Number(data.fixed_amount)
                : null,
        max_charge_amount: Number(data.max_charge_amount),
        charge_day_of_month: Number(data.charge_day_of_month),
        consent_accepted: data.consent_accepted,
    })).post(store().url, {
        preserveScroll: true,
        onSuccess: () => {
            form.consent_accepted = false;
        },
    });
}

function runMandateAction(action: 'pause' | 'resume' | 'revoke'): void {
    if (!props.mandate || runningAction.value) {
        return;
    }

    const endpoint =
        action === 'pause'
            ? pause({ autopay_mandate: props.mandate.id }).url
            : action === 'resume'
              ? resume({ autopay_mandate: props.mandate.id }).url
              : revoke({ autopay_mandate: props.mandate.id }).url;

    runningAction.value = true;
    router.post(
        endpoint,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                runningAction.value = false;
            },
        },
    );
}

function handleRemoveCard(authorizationId: number): void {
    if (runningAction.value) {
        return;
    }

    runningAction.value = true;
    router.delete(
        revokeAuthorization({ paystack_authorization: authorizationId }).url,
        {
            preserveScroll: true,
            onFinish: () => {
                runningAction.value = false;
            },
        },
    );
}
</script>

<template>
    <div>
        <Head title="Paystack Autopay" />

        <AppLayout
            :breadcrumbs="[
                { title: 'Pay Contributions', href: payShow().url },
                { title: 'Autopay', href: index().url },
            ]"
        >
            <main class="mx-auto w-full max-w-5xl space-y-6 p-4 md:p-8">
                <header>
                    <h1 class="text-3xl font-semibold tracking-tight">
                        Paystack Autopay
                    </h1>
                    <p class="mt-2 text-muted-foreground">
                        Opt in to scheduled automatic contribution charges using
                        a saved Paystack card, with your own maximum cap and
                        instant revocation at any time.
                    </p>
                </header>

                <section
                    v-if="mandate"
                    class="space-y-4 rounded-xl border bg-card p-5"
                >
                    <div
                        class="flex flex-wrap items-start justify-between gap-4"
                    >
                        <div class="space-y-1">
                            <div class="flex items-center gap-2.5">
                                <h2 class="text-lg font-semibold">
                                    Current Autopay Mandate
                                </h2>
                                <span
                                    class="rounded-full bg-muted px-3 py-0.5 text-xs font-medium"
                                >
                                    {{ mandate.status_label }}
                                </span>
                            </div>
                            <p class="text-sm text-muted-foreground">
                                Policy: {{ mandate.amount_policy_label }} · Max
                                cap:
                                <span
                                    class="font-medium text-foreground tabular-nums"
                                >
                                    {{
                                        formatCurrency(
                                            mandate.max_charge_amount,
                                        )
                                    }}
                                </span>
                                · Day {{ mandate.charge_day_of_month }} each
                                month
                            </p>
                            <p
                                v-if="mandate.next_attempt_at"
                                class="text-xs text-muted-foreground"
                            >
                                Next scheduled attempt:
                                {{ mandate.next_attempt_at }}
                            </p>
                        </div>

                        <div class="flex flex-wrap items-center gap-2">
                            <Button
                                v-if="mandate.status === 'active'"
                                variant="outline"
                                size="sm"
                                :disabled="runningAction"
                                @click="runMandateAction('pause')"
                            >
                                <Pause class="size-4" aria-hidden="true" />
                                Pause
                            </Button>
                            <Button
                                v-if="mandate.status === 'paused'"
                                variant="outline"
                                size="sm"
                                :disabled="runningAction"
                                @click="runMandateAction('resume')"
                            >
                                <Play class="size-4" aria-hidden="true" />
                                Resume
                            </Button>
                            <Button
                                variant="ghost"
                                size="sm"
                                class="text-destructive hover:text-destructive"
                                :disabled="runningAction"
                                @click="runMandateAction('revoke')"
                            >
                                <Ban class="size-4" aria-hidden="true" />
                                Revoke consent
                            </Button>
                        </div>
                    </div>
                </section>

                <div class="grid gap-6 lg:grid-cols-2">
                    <section class="space-y-4 rounded-xl border bg-card p-5">
                        <div class="flex items-center justify-between gap-2">
                            <h2 class="text-lg font-semibold">Saved cards</h2>
                            <Link
                                :href="payShow().url"
                                class="text-xs font-medium underline underline-offset-4"
                            >
                                Save a card via checkout
                            </Link>
                        </div>

                        <div
                            v-if="authorizations.length === 0"
                            class="rounded-lg border border-dashed p-6 text-center text-sm text-muted-foreground"
                        >
                            <CreditCard
                                class="mx-auto mb-2 size-7"
                                aria-hidden="true"
                            />
                            No saved Paystack cards yet. Check “Save this card
                            securely for future Paystack Autopay enrollment”
                            when paying online.
                        </div>

                        <div v-else class="space-y-3">
                            <div
                                v-for="card in authorizations"
                                :key="card.id"
                                class="flex items-center justify-between gap-3 rounded-lg border p-3.5 text-sm"
                            >
                                <div>
                                    <p class="font-medium uppercase">
                                        {{ card.card_type ?? 'Card' }} ••••
                                        {{ card.last4 ?? '****' }}
                                    </p>
                                    <p class="text-xs text-muted-foreground">
                                        {{ card.bank ?? 'Paystack' }} · Exp
                                        {{ card.exp_month ?? '--' }}/{{
                                            card.exp_year ?? '----'
                                        }}
                                        · {{ card.authorization_email }}
                                    </p>
                                </div>
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    class="text-destructive hover:text-destructive"
                                    :disabled="runningAction"
                                    @click="handleRemoveCard(card.id)"
                                >
                                    <Trash2 class="size-4" aria-hidden="true" />
                                    Remove
                                </Button>
                            </div>
                        </div>
                    </section>

                    <section class="space-y-4 rounded-xl border bg-card p-5">
                        <div class="flex items-center gap-2">
                            <ShieldCheck
                                class="size-5 text-emerald-600"
                                aria-hidden="true"
                            />
                            <h2 class="text-lg font-semibold">
                                {{
                                    mandate
                                        ? 'Update Autopay Schedule'
                                        : 'Enable Autopay'
                                }}
                            </h2>
                        </div>

                        <form
                            class="space-y-4"
                            @submit.prevent="submitEnrollment"
                        >
                            <div class="space-y-2">
                                <Label for="autopay-card">Payment card</Label>
                                <select
                                    id="autopay-card"
                                    v-model="form.paystack_authorization_id"
                                    class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                    required
                                >
                                    <option
                                        v-if="authorizations.length === 0"
                                        disabled
                                        value=""
                                    >
                                        Save a card first via Paystack checkout
                                    </option>
                                    <option
                                        v-for="card in authorizations"
                                        :key="card.id"
                                        :value="String(card.id)"
                                    >
                                        {{ card.card_type ?? 'Card' }} ••••
                                        {{ card.last4 ?? '****' }}
                                    </option>
                                </select>
                                <InputError
                                    :message="
                                        form.errors.paystack_authorization_id
                                    "
                                />
                            </div>

                            <div class="space-y-2">
                                <Label for="autopay-policy">
                                    Charge amount rule
                                </Label>
                                <select
                                    id="autopay-policy"
                                    v-model="form.amount_policy"
                                    class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                                >
                                    <option
                                        v-for="policy in policies"
                                        :key="policy.value"
                                        :value="policy.value"
                                    >
                                        {{ policy.label }}
                                    </option>
                                </select>
                                <InputError
                                    :message="form.errors.amount_policy"
                                />
                            </div>

                            <div
                                v-if="form.amount_policy === 'fixed_amount'"
                                class="space-y-2"
                            >
                                <Label for="autopay-fixed">Fixed amount</Label>
                                <Input
                                    id="autopay-fixed"
                                    v-model.number="form.fixed_amount"
                                    type="number"
                                    min="100"
                                    required
                                />
                                <InputError
                                    :message="form.errors.fixed_amount"
                                />
                            </div>

                            <div class="grid gap-4 sm:grid-cols-2">
                                <div class="space-y-2">
                                    <Label for="autopay-max">
                                        Max charge cap
                                    </Label>
                                    <Input
                                        id="autopay-max"
                                        v-model.number="form.max_charge_amount"
                                        type="number"
                                        min="100"
                                        required
                                    />
                                    <InputError
                                        :message="form.errors.max_charge_amount"
                                    />
                                </div>
                                <div class="space-y-2">
                                    <Label for="autopay-day">
                                        Charge day (1–28)
                                    </Label>
                                    <Input
                                        id="autopay-day"
                                        v-model.number="
                                            form.charge_day_of_month
                                        "
                                        type="number"
                                        min="1"
                                        max="28"
                                        required
                                    />
                                    <InputError
                                        :message="
                                            form.errors.charge_day_of_month
                                        "
                                    />
                                </div>
                            </div>

                            <label class="flex items-start gap-2 text-xs">
                                <input
                                    v-model="form.consent_accepted"
                                    type="checkbox"
                                    class="mt-0.5 size-4 rounded border-input"
                                    required
                                />
                                <span>
                                    I explicitly authorize scheduled Paystack
                                    charges up to my maximum cap according to
                                    the selected rule. Charges are only posted
                                    after verified Paystack settlement, and I
                                    can pause or revoke consent immediately.
                                </span>
                            </label>
                            <InputError
                                :message="form.errors.consent_accepted"
                            />

                            <Button
                                type="submit"
                                class="w-full"
                                :disabled="
                                    form.processing ||
                                    authorizations.length === 0
                                "
                            >
                                <CalendarClock
                                    class="size-4"
                                    aria-hidden="true"
                                />
                                Save Autopay mandate
                            </Button>
                        </form>
                    </section>
                </div>

                <section class="overflow-hidden rounded-xl border bg-card">
                    <div class="border-b px-5 py-4">
                        <h2 class="text-lg font-semibold">
                            Scheduled charge history
                        </h2>
                    </div>
                    <div
                        v-if="attempts.length === 0"
                        class="p-6 text-center text-sm text-muted-foreground"
                    >
                        No scheduled autopay attempts yet.
                    </div>
                    <div v-else class="overflow-x-auto">
                        <table class="w-full text-left text-sm">
                            <thead
                                class="border-b bg-muted/40 text-xs uppercase"
                            >
                                <tr>
                                    <th class="px-4 py-3">Period</th>
                                    <th class="px-4 py-3">Attempt</th>
                                    <th class="px-4 py-3 text-right">Amount</th>
                                    <th class="px-4 py-3">Status</th>
                                    <th class="px-4 py-3">Details</th>
                                </tr>
                            </thead>
                            <tbody class="divide-y">
                                <tr
                                    v-for="attempt in attempts"
                                    :key="attempt.id"
                                >
                                    <td class="px-4 py-3 font-medium">
                                        {{ attempt.billing_period }}
                                    </td>
                                    <td class="px-4 py-3 tabular-nums">
                                        #{{ attempt.attempt_number }}
                                    </td>
                                    <td
                                        class="px-4 py-3 text-right tabular-nums"
                                    >
                                        {{ formatCurrency(attempt.amount) }}
                                    </td>
                                    <td class="px-4 py-3">
                                        {{ attempt.status_label }}
                                    </td>
                                    <td class="px-4 py-3 text-xs">
                                        <a
                                            v-if="attempt.challenge_url"
                                            :href="attempt.challenge_url"
                                            target="_blank"
                                            rel="noopener"
                                            class="underline"
                                        >
                                            Complete bank verification
                                        </a>
                                        <span
                                            v-else-if="attempt.failure_reason"
                                            class="text-muted-foreground"
                                        >
                                            {{ attempt.failure_reason }}
                                        </span>
                                        <span v-else>{{
                                            attempt.reference
                                        }}</span>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </section>

                <section class="space-y-3 rounded-xl border bg-card p-5">
                    <h2 class="text-lg font-semibold">Consent history</h2>
                    <p
                        v-if="consent_events.length === 0"
                        class="text-sm text-muted-foreground"
                    >
                        No consent events recorded yet.
                    </p>
                    <ul v-else class="space-y-2 text-sm">
                        <li
                            v-for="event in consent_events"
                            :key="event.id"
                            class="flex items-center justify-between gap-2 rounded-lg border px-3 py-2"
                        >
                            <span class="font-medium capitalize">
                                {{ event.event_type.replace('_', ' ') }}
                            </span>
                            <span class="text-xs text-muted-foreground">
                                {{ event.created_at }}
                            </span>
                        </li>
                    </ul>
                </section>
            </main>
        </AppLayout>
    </div>
</template>
