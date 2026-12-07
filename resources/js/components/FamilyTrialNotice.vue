<script setup lang="ts">
import type { FamilyTrial } from '@/types';
import { computed } from 'vue';

const props = defineProps<{ trial: FamilyTrial }>();

const endDate = computed(() =>
    new Intl.DateTimeFormat('en', {
        dateStyle: 'long',
        timeZone: 'UTC',
    }).format(new Date(props.trial.ends_at)),
);
</script>

<template>
    <section
        class="rounded-xl border bg-muted/30 p-4"
        aria-label="Family plan trial"
    >
        <h2 class="font-semibold">
            {{ trial.active ? 'Family plan trial' : 'Family plan trial ended' }}
        </h2>
        <p class="mt-1 text-sm text-muted-foreground">
            <template v-if="trial.active">
                Your trial ends {{ endDate }}. Your family will then use the
                {{ trial.fallback_plan }} plan unless you choose another plan.
            </template>
            <template v-else>
                Your trial ended {{ endDate }}. Your family is on the
                {{ trial.fallback_plan }} plan.
            </template>
        </p>
    </section>
</template>
