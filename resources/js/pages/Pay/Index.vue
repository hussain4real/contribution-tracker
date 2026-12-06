<script setup lang="ts">
import {
    initiate,
    callback as payCallback,
} from '@/actions/App/Http/Controllers/MemberPaymentController';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import HeadingSmall from '@/components/HeadingSmall.vue';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { dashboard } from '@/routes';
import type { BreadcrumbItem } from '@/types';
import { Head, router } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
import { toast } from 'vue-sonner';

interface PendingContribution {
    id: number;
    year: number;
    month: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: 'paid' | 'partial' | 'unpaid' | 'overdue';
    period_label: string;
    can_pay_online: boolean;
}

interface PendingCampaignObligation {
    id: number;
    campaign_id: number;
    campaign_name: string;
    installment_number: number;
    subject_type: string;
    subject_name: string;
    expected_amount: number;
    paid_amount: number;
    waived_amount: number;
    remaining_amount: number;
    due_date: string;
}

interface PaystackFeeConfig {
    policy: string;
    basis_points: number;
    fixed_kobo: number;
    waiver_threshold_kobo: number;
    cap_kobo: number;
}

interface Props {
    pending_contributions?: PendingContribution[];
    pending_campaign_obligations?: PendingCampaignObligation[];
    category_amount?: number;
    formatted_amount?: string;
    has_paystack?: boolean;
    bank_setup_status?:
        | 'ready'
        | 'missing_bank_details'
        | 'incomplete_bank_details'
        | 'missing_paystack_key';
    paystack_public_key?: string;
    paystack_fee?: PaystackFeeConfig;
    can_save_card?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
    pending_contributions: () => [],
    pending_campaign_obligations: () => [],
    category_amount: 0,
    formatted_amount: '',
    has_paystack: false,
    bank_setup_status: 'missing_bank_details',
    paystack_public_key: '',
    paystack_fee: () => ({
        policy: 'payer_pays',
        basis_points: 150,
        fixed_kobo: 10000,
        waiver_threshold_kobo: 250000,
        cap_kobo: 200000,
    }),
    can_save_card: false,
});

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Dashboard', href: dashboard().url },
    { title: 'Pay Contributions', href: '#' },
];

const mode = ref<'contributions' | 'campaign'>(
    props.pending_contributions.length === 0 &&
        props.pending_campaign_obligations.length > 0
        ? 'campaign'
        : 'contributions',
);
const selectedIds = ref<number[]>([]);
const selectedCampaignObligationId = ref<number | null>(
    props.pending_campaign_obligations[0]?.id ?? null,
);
const usePartialAmount = ref(false);
const customAmount = ref<number>(0);
const saveAuthorization = ref(false);
const processing = ref(false);
const paymentUnconfirmed = ref(false);
const { formatCurrency: formatAmount } = useCurrencyFormatter();
const payableContributions = computed(() =>
    props.pending_contributions.filter(
        (contribution) => contribution.can_pay_online,
    ),
);

const totalSelectedBalance = computed(() => {
    return props.pending_contributions
        .filter((c) => selectedIds.value.includes(c.id))
        .reduce((sum, c) => sum + c.balance, 0);
});

const selectedCampaignObligation = computed(
    () =>
        props.pending_campaign_obligations.find(
            (o) => o.id === selectedCampaignObligationId.value,
        ) ?? null,
);

const maxPayableAmount = computed(() =>
    mode.value === 'campaign'
        ? (selectedCampaignObligation.value?.remaining_amount ?? 0)
        : totalSelectedBalance.value,
);

const minPartialAmount = computed(() =>
    maxPayableAmount.value > 0 ? Math.min(100, maxPayableAmount.value) : 0,
);

watch(maxPayableAmount, (maxVal) => {
    if (!usePartialAmount.value) {
        customAmount.value = maxVal;
    } else if (customAmount.value > maxVal) {
        customAmount.value = maxVal;
    }
});

watch(usePartialAmount, (enabled) => {
    if (enabled) {
        customAmount.value = maxPayableAmount.value;
    }
});

const totalSelected = computed(() => {
    if (maxPayableAmount.value <= 0) {
        return 0;
    }

    if (!usePartialAmount.value) {
        return maxPayableAmount.value;
    }

    const parsed = Math.floor(Number(customAmount.value || 0));

    return parsed;
});

const isAmountValid = computed(() => {
    if (maxPayableAmount.value <= 0) {
        return false;
    }

    if (!usePartialAmount.value) {
        return true;
    }

    return (
        totalSelected.value >= minPartialAmount.value &&
        totalSelected.value <= maxPayableAmount.value
    );
});

const selectedContributionKobo = computed(() => {
    return isAmountValid.value
        ? Math.max(0, Math.round(totalSelected.value * 100))
        : 0;
});

const paystackFeeForGrossAmountKobo = (grossAmountKobo: number): number => {
    if (grossAmountKobo <= 0) {
        return 0;
    }

    const percentageFee = Math.ceil(
        (grossAmountKobo * props.paystack_fee.basis_points) / 10000,
    );
    const fixedFee =
        grossAmountKobo < props.paystack_fee.waiver_threshold_kobo
            ? 0
            : props.paystack_fee.fixed_kobo;

    return Math.min(percentageFee + fixedFee, props.paystack_fee.cap_kobo);
};

const grossAmountKobo = computed(() => {
    const targetAmountKobo = selectedContributionKobo.value;

    if (targetAmountKobo <= 0) {
        return 0;
    }

    let low = targetAmountKobo;
    let high =
        targetAmountKobo +
        Math.max(
            paystackFeeForGrossAmountKobo(targetAmountKobo),
            props.paystack_fee.fixed_kobo,
            props.paystack_fee.cap_kobo,
        );
    let attempts = 0;

    while (
        high - paystackFeeForGrossAmountKobo(high) < targetAmountKobo &&
        attempts < 32
    ) {
        high *= 2;
        attempts += 1;
    }

    while (low < high) {
        const midpoint = Math.floor((low + high) / 2);

        if (
            midpoint - paystackFeeForGrossAmountKobo(midpoint) >=
            targetAmountKobo
        ) {
            high = midpoint;
        } else {
            low = midpoint + 1;
        }
    }

    return low;
});

const estimatedFeeKobo = computed(() => {
    return Math.max(0, grossAmountKobo.value - selectedContributionKobo.value);
});

const formatKobo = (amountKobo: number) => {
    return formatAmount(amountKobo / 100);
};

const toggleContribution = (id: number, checked: boolean) => {
    if (checked) {
        selectedIds.value.push(id);
    } else {
        selectedIds.value = selectedIds.value.filter((i) => i !== id);
    }
};

const selectAll = () => {
    if (allSelected.value) {
        selectedIds.value = [];
    } else {
        selectedIds.value = payableContributions.value.map((c) => c.id);
    }
};

const allSelected = computed(
    () =>
        payableContributions.value.length > 0 &&
        selectedIds.value.length === payableContributions.value.length,
);

const setupMessage = computed(() => {
    if (props.bank_setup_status === 'incomplete_bank_details') {
        return 'Bank details are saved, but the Paystack bank code is missing. Ask your family admin to reselect the bank and save changes.';
    }

    if (props.bank_setup_status === 'missing_paystack_key') {
        return 'Online payments are temporarily unavailable because Paystack is not fully configured for this app.';
    }

    return 'Online payments are not yet available. Your family admin needs to configure bank details to enable Paystack payments.';
});

const payWithPaystack = async () => {
    if (mode.value === 'contributions' && selectedIds.value.length === 0) {
        toast.error('Please select at least one contribution to pay.');
        return;
    }

    if (mode.value === 'campaign' && !selectedCampaignObligation.value) {
        toast.error('Please select a campaign obligation to pay.');
        return;
    }

    if (!isAmountValid.value) {
        toast.error(
            `Enter a valid amount between ${formatAmount(minPartialAmount.value)} and ${formatAmount(maxPayableAmount.value)}.`,
        );
        return;
    }

    paymentUnconfirmed.value = false;
    processing.value = true;

    const payload: Record<string, unknown> = {
        expected_contribution_amount_kobo: selectedContributionKobo.value,
        expected_gross_amount_kobo: grossAmountKobo.value,
        save_authorization: props.can_save_card && saveAuthorization.value,
    };

    if (mode.value === 'campaign' && selectedCampaignObligation.value) {
        payload.campaign_obligation_id = selectedCampaignObligation.value.id;
    } else {
        payload.contribution_ids = selectedIds.value;
    }

    if (usePartialAmount.value) {
        payload.custom_amount = totalSelected.value;
    }

    try {
        const response = await fetch(initiate.url(), {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-XSRF-TOKEN': decodeURIComponent(
                    document.cookie
                        .split('; ')
                        .find((row) => row.startsWith('XSRF-TOKEN='))
                        ?.split('=')
                        .slice(1)
                        .join('=') ?? '',
                ),
                Accept: 'application/json',
            },
            credentials: 'same-origin',
            body: JSON.stringify(payload),
        });

        const contentType = response.headers.get('content-type') ?? '';
        const data = contentType.includes('application/json')
            ? await response.json()
            : {};

        if (!response.ok || !data.access_code) {
            toast.error(
                data.message ||
                    'Failed to initialize payment. Please refresh and try again.',
            );
            processing.value = false;
            return;
        }

        // Open Paystack Popup (dynamic import to avoid SSR window error)
        const { default: PaystackPop } = await import('@paystack/inline-js');
        const popup = new PaystackPop();
        let verificationStarted = false;
        const verifyPayment = () => {
            if (verificationStarted) return;
            verificationStarted = true;

            const showUnconfirmed = () => {
                paymentUnconfirmed.value = true;
                return false;
            };

            router.visit(
                payCallback.url(undefined, {
                    query: { reference: data.reference },
                }),
                {
                    onNetworkError: showUnconfirmed,
                    onHttpException: showUnconfirmed,
                    onFinish: () => {
                        processing.value = false;
                    },
                },
            );
        };
        popup.resumeTransaction(data.access_code, {
            onSuccess: verifyPayment,
            onCancel: () => {
                processing.value = false;
                toast.info('Payment cancelled.');
            },
            onError: verifyPayment,
        });
    } catch {
        toast.error(
            'Could not reach payment service. Please check your connection and try again.',
        );
        processing.value = false;
    }
};
</script>

<template>
    <Head title="Pay Contributions" />

    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="mx-auto max-w-2xl space-y-6 p-4">
            <HeadingSmall
                title="Pay Contributions"
                :description="`Monthly contribution: ${formatted_amount}`"
            />

            <div
                v-if="paymentUnconfirmed"
                role="alert"
                class="rounded-lg border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-200"
            >
                Could not confirm your payment. Check your payment history or
                contact your family admin before trying again.
            </div>

            <!-- No Paystack Setup -->
            <div
                v-if="!has_paystack"
                class="rounded-lg border border-amber-200 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950"
            >
                <p class="text-sm text-amber-800 dark:text-amber-200">
                    {{ setupMessage }}
                </p>
            </div>

            <!-- No Pending Obligations -->
            <div
                v-else-if="
                    pending_contributions.length === 0 &&
                    pending_campaign_obligations.length === 0
                "
                class="rounded-lg border p-8 text-center"
            >
                <p class="text-muted-foreground">
                    You have no pending contributions or campaign dues. You're
                    all caught up! 🎉
                </p>
            </div>

            <!-- Paystack Checkout Section -->
            <div v-else class="space-y-4">
                <div
                    v-if="pending_campaign_obligations.length > 0"
                    class="flex flex-wrap gap-2"
                    role="tablist"
                    aria-label="Payment target"
                >
                    <button
                        type="button"
                        role="tab"
                        :aria-selected="mode === 'contributions'"
                        class="min-h-9 rounded-full border px-4 py-1.5 text-sm font-medium transition"
                        :class="
                            mode === 'contributions'
                                ? 'border-foreground bg-foreground text-background'
                                : 'border-border bg-card text-muted-foreground hover:text-foreground'
                        "
                        @click="mode = 'contributions'"
                    >
                        Monthly contributions ({{
                            pending_contributions.length
                        }})
                    </button>
                    <button
                        type="button"
                        role="tab"
                        :aria-selected="mode === 'campaign'"
                        class="min-h-9 rounded-full border px-4 py-1.5 text-sm font-medium transition"
                        :class="
                            mode === 'campaign'
                                ? 'border-foreground bg-foreground text-background'
                                : 'border-border bg-card text-muted-foreground hover:text-foreground'
                        "
                        @click="mode = 'campaign'"
                    >
                        Campaign dues ({{
                            pending_campaign_obligations.length
                        }})
                    </button>
                </div>

                <div v-if="mode === 'contributions'" class="space-y-4">
                    <div
                        v-if="pending_contributions.length === 0"
                        class="rounded-lg border p-6 text-center text-sm text-muted-foreground"
                    >
                        No pending monthly contributions. Switch to Campaign
                        dues above.
                    </div>
                    <template v-else>
                        <p class="text-sm text-muted-foreground">
                            The periods you select set the payment amount. You
                            can pay the full balance or choose a partial amount
                            from
                            {{ formatAmount(100) }}.
                        </p>
                        <div class="flex items-center justify-between">
                            <button
                                type="button"
                                class="text-sm text-primary hover:underline disabled:opacity-50"
                                :disabled="payableContributions.length === 0"
                                @click="selectAll"
                            >
                                {{
                                    allSelected ? 'Deselect All' : 'Select All'
                                }}
                            </button>
                            <p
                                v-if="selectedIds.length > 0"
                                class="text-sm font-medium"
                            >
                                Selected balance:
                                {{ formatAmount(totalSelectedBalance) }}
                            </p>
                        </div>
                    </template>
                </div>

                <div v-else class="space-y-3">
                    <p class="text-sm text-muted-foreground">
                        Select an active campaign obligation to pay full or
                        partial dues online.
                    </p>
                    <label
                        v-for="obligation in pending_campaign_obligations"
                        :key="obligation.id"
                        class="flex cursor-pointer items-center justify-between gap-4 rounded-lg border p-4 transition hover:bg-muted/50"
                        :class="{
                            'border-primary bg-primary/5':
                                selectedCampaignObligationId === obligation.id,
                        }"
                    >
                        <div class="flex items-center gap-3">
                            <input
                                v-model="selectedCampaignObligationId"
                                type="radio"
                                name="campaign_obligation"
                                :value="obligation.id"
                                class="size-4"
                            />
                            <div>
                                <p class="font-medium">
                                    {{ obligation.campaign_name }}
                                </p>
                                <p class="text-xs text-muted-foreground">
                                    {{ obligation.subject_name }} · Installment
                                    #{{ obligation.installment_number }} · Due
                                    {{ obligation.due_date }}
                                </p>
                            </div>
                        </div>
                        <span class="font-semibold tabular-nums">
                            {{ formatAmount(obligation.remaining_amount) }}
                        </span>
                    </label>
                </div>

                <div
                    v-if="maxPayableAmount > 0"
                    class="space-y-3 rounded-lg border p-4"
                >
                    <label
                        class="flex cursor-pointer items-center gap-2 text-sm"
                    >
                        <input
                            v-model="usePartialAmount"
                            type="checkbox"
                            class="size-4 rounded border-input"
                        />
                        <span>Pay a partial amount instead</span>
                    </label>
                    <div v-if="usePartialAmount" class="space-y-1.5">
                        <Label for="partial-payment-amount">
                            Amount to pay (min
                            {{ formatAmount(minPartialAmount) }}, max
                            {{ formatAmount(maxPayableAmount) }})
                        </Label>
                        <Input
                            id="partial-payment-amount"
                            v-model.number="customAmount"
                            type="number"
                            :min="minPartialAmount"
                            :max="maxPayableAmount"
                        />
                    </div>
                </div>

                <div
                    v-if="isAmountValid"
                    class="space-y-2 rounded-lg border bg-muted/30 p-4 text-sm"
                >
                    <div class="flex items-center justify-between gap-4">
                        <span class="text-muted-foreground">
                            Payment amount
                        </span>
                        <span class="font-medium tabular-nums">
                            {{ formatAmount(totalSelected) }}
                        </span>
                    </div>
                    <div class="flex items-center justify-between gap-4">
                        <span class="text-muted-foreground">
                            Paystack fee
                        </span>
                        <span class="font-medium tabular-nums">
                            {{ formatKobo(estimatedFeeKobo) }}
                        </span>
                    </div>
                    <div
                        class="flex items-center justify-between gap-4 border-t pt-2 text-base font-semibold"
                    >
                        <span>Total to pay</span>
                        <span class="tabular-nums">{{
                            formatKobo(grossAmountKobo)
                        }}</span>
                    </div>
                    <label
                        v-if="can_save_card"
                        class="flex cursor-pointer items-center gap-2 border-t pt-3 text-xs text-muted-foreground"
                    >
                        <input
                            v-model="saveAuthorization"
                            type="checkbox"
                            class="size-4 rounded border-input"
                        />
                        <span>
                            Save this card securely for future Paystack Autopay
                            enrollment
                        </span>
                    </label>
                </div>

                <div
                    v-if="
                        mode === 'contributions' &&
                        pending_contributions.length > 0
                    "
                    class="space-y-2"
                >
                    <label
                        v-for="contribution in pending_contributions"
                        :key="contribution.id"
                        class="flex cursor-pointer items-center gap-4 rounded-lg border p-4 transition hover:bg-muted/50"
                        :class="{
                            'border-primary bg-primary/5': selectedIds.includes(
                                contribution.id,
                            ),
                        }"
                    >
                        <Checkbox
                            :model-value="selectedIds.includes(contribution.id)"
                            :disabled="!contribution.can_pay_online"
                            @update:model-value="
                                (v: boolean | 'indeterminate') =>
                                    toggleContribution(
                                        contribution.id,
                                        v === true,
                                    )
                            "
                        />

                        <div class="flex-1">
                            <div class="flex items-center justify-between">
                                <span class="font-medium">
                                    {{ contribution.period_label }}
                                </span>
                                <StatusBadge :status="contribution.status" />
                            </div>
                            <div
                                class="mt-1 flex items-center justify-between text-sm text-muted-foreground"
                            >
                                <span>
                                    Expected:
                                    {{
                                        formatAmount(
                                            contribution.expected_amount,
                                        )
                                    }}
                                </span>
                                <span class="font-medium text-foreground">
                                    {{ formatAmount(contribution.balance) }}
                                    remaining
                                </span>
                            </div>
                            <div
                                v-if="contribution.total_paid > 0"
                                class="mt-1 text-xs text-muted-foreground"
                            >
                                Paid so far:
                                {{ formatAmount(contribution.total_paid) }}
                            </div>
                            <p
                                v-if="!contribution.can_pay_online"
                                class="mt-1 text-xs text-muted-foreground"
                            >
                                Available when this period is within six months.
                            </p>
                        </div>
                    </label>
                </div>

                <!-- Pay Button -->
                <div class="sticky bottom-20 pt-4 md:bottom-4">
                    <Button
                        class="w-full"
                        size="lg"
                        :disabled="!isAmountValid || processing"
                        @click="payWithPaystack"
                    >
                        {{
                            processing
                                ? 'Processing...'
                                : !isAmountValid
                                  ? mode === 'campaign'
                                      ? 'Select a campaign obligation to pay'
                                      : 'Select contributions to pay'
                                  : `Pay ${formatKobo(grossAmountKobo)} with Paystack`
                        }}
                    </Button>
                </div>
            </div>
        </div>
    </AppLayout>
</template>
