<script setup lang="ts">
import { Badge } from '@/components/ui/badge';
import type { PaymentStatus } from '@/types/dashboard';
import { AlertCircle, Check, Clock, Minus } from '@lucide/vue';
import { computed } from 'vue';

interface Props {
    status: PaymentStatus;
}

const props = defineProps<Props>();

const statusConfig = computed(() => {
    switch (props.status) {
        case 'paid':
            return {
                label: 'Paid',
                icon: Check,
                class: 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800/60 dark:bg-emerald-950/60 dark:text-emerald-300',
            };
        case 'partial':
            return {
                label: 'Partial',
                icon: Clock,
                class: 'border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-800/60 dark:bg-amber-950/60 dark:text-amber-300',
            };
        case 'unpaid':
            return {
                label: 'Unpaid',
                icon: Minus,
                class: 'border-border bg-muted text-muted-foreground',
            };
        case 'overdue':
            return {
                label: 'Overdue',
                icon: AlertCircle,
                class: 'border-red-200 bg-red-50 text-red-800 dark:border-red-800/60 dark:bg-red-950/60 dark:text-red-300',
            };
        default:
            return {
                label: 'Unknown',
                icon: Minus,
                class: 'border-border bg-muted text-muted-foreground',
            };
    }
});
</script>

<template>
    <Badge variant="outline" :class="['gap-1 font-medium', statusConfig.class]">
        <component
            :is="statusConfig.icon"
            class="size-3 shrink-0"
            aria-hidden="true"
        />
        <span>{{ statusConfig.label }}</span>
    </Badge>
</template>
