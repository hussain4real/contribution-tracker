<script setup lang="ts">
import { formatCurrencyAmount, useCurrencyFormatter } from '@/lib/currency';
import { computed } from 'vue';

const props = withDefaults(
    defineProps<{
        amount: number | null | undefined;
        currency?: string | null;
        minimumFractionDigits?: number;
        maximumFractionDigits?: number;
    }>(),
    {
        currency: undefined,
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
    },
);

const { formatCurrency } = useCurrencyFormatter();

const formatted = computed(() => {
    const options = {
        minimumFractionDigits: props.minimumFractionDigits,
        maximumFractionDigits: props.maximumFractionDigits,
    };

    if (props.currency !== undefined) {
        return formatCurrencyAmount(props.amount, props.currency, options);
    }

    return formatCurrency(props.amount, options);
});
</script>

<template>
    <span class="tabular-nums">{{ formatted }}</span>
</template>
