<script setup lang="ts">
import {
    initiate,
    callback as payCallback,
} from '@/actions/App/Http/Controllers/MemberPaymentController';
import StatusBadge from '@/components/contributions/StatusBadge.vue';
import HeadingSmall from '@/components/HeadingSmall.vue';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { dashboard } from '@/routes';
import type { BreadcrumbItem } from '@/types';
import { Head, router } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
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

interface PaystackFeeConfig {
    policy: string;
    basis_points: number;
    fixed_kobo: number;
    waiver_threshold_kobo: number;
    cap_kobo: number;
}

interface Props {
    pending_contributions?: PendingContribution[];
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
}

const props = withDefaults(defineProps<Props>(), {
    pending_contributions: () => [],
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
});

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Dashboard', href: dashboard().url },
    { title: 'Pay Contributions', href: '#' },
];

const selectedIds = ref<number[]>([]);
const processing = ref(false);
const paymentUnconfirmed = ref(false);
const { formatCurrency: formatAmount } = useCurrencyFormatter();
const payableContributions = computed(() =>
    props.pending_contributions.filter(
        (contribution) => contribution.can_pay_online,
    ),
);

const totalSelected = computed(() => {
    return props.pending_contributions
        .filter((c) => selectedIds.value.includes(c.id))
        .reduce((sum, c) => sum + c.balance, 0);
});

const selectedContributionKobo = computed(() => {
    return Math.max(0, Math.round(totalSelected.value * 100));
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
    if (selectedIds.value.length === 0) {
        toast.error('Please select at least one contribution to pay.');
        return;
    }

    paymentUnconfirmed.value = false;
    processing.value = true;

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
            body: JSON.stringify({
                contribution_ids: selectedIds.value,
                expected_contribution_amount_kobo:
                    selectedContributionKobo.value,
                expected_gross_amount_kobo: grossAmountKobo.value,
            }),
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

            <!-- No Pending Contributions -->
            <div
                v-else-if="pending_contributions.length === 0"
                class="rounded-lg border p-8 text-center"
            >
                <p class="text-muted-foreground">
                    You have no pending contributions. You're all caught up! 🎉
                </p>
            </div>

            <!-- Contributions List -->
            <div v-else class="space-y-4">
                <p class="text-sm text-muted-foreground">
                    The periods you select set the payment amount. Payments are
                    applied to your oldest unpaid contributions first, which may
                    be different periods. Check your receipt to see which
                    periods were paid.
                </p>
                <div class="flex items-center justify-between">
                    <button
                        type="button"
                        class="text-sm text-primary hover:underline disabled:opacity-50"
                        :disabled="payableContributions.length === 0"
                        @click="selectAll"
                    >
                        {{ allSelected ? 'Deselect All' : 'Select All' }}
                    </button>
                    <p
                        v-if="selectedIds.length > 0"
                        class="text-sm font-medium"
                    >
                        Contribution:
                        {{ formatAmount(totalSelected) }}
                    </p>
                </div>

                <div
                    v-if="selectedIds.length > 0"
                    class="space-y-2 rounded-lg border bg-muted/30 p-4 text-sm"
                >
                    <div class="flex items-center justify-between gap-4">
                        <span class="text-muted-foreground">
                            Contribution due
                        </span>
                        <span class="font-medium">
                            {{ formatAmount(totalSelected) }}
                        </span>
                    </div>
                    <div class="flex items-center justify-between gap-4">
                        <span class="text-muted-foreground">
                            Paystack fee
                        </span>
                        <span class="font-medium">
                            {{ formatKobo(estimatedFeeKobo) }}
                        </span>
                    </div>
                    <div
                        class="flex items-center justify-between gap-4 border-t pt-2 text-base font-semibold"
                    >
                        <span>Total to pay</span>
                        <span>{{ formatKobo(grossAmountKobo) }}</span>
                    </div>
                </div>

                <div class="space-y-2">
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
                        :disabled="selectedIds.length === 0 || processing"
                        @click="payWithPaystack"
                    >
                        {{
                            processing
                                ? 'Processing...'
                                : selectedIds.length === 0
                                  ? 'Select contributions to pay'
                                  : `Pay ${formatKobo(grossAmountKobo)} with Paystack`
                        }}
                    </Button>
                </div>
            </div>
        </div>
    </AppLayout>
</template>
