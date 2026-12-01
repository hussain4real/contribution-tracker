<script setup lang="ts">
import FamilyWorkflowReview from '@/components/ai/FamilyWorkflowReview.vue';
import AppLayout from '@/layouts/app/AppSidebarLayout.vue';
import type { BreadcrumbItemType } from '@/types';
import { usePage } from '@inertiajs/vue3';

const page = usePage();

interface Props {
    breadcrumbs?: BreadcrumbItemType[];
}

withDefaults(defineProps<Props>(), {
    breadcrumbs: () => [],
});
</script>

<template>
    <AppLayout :breadcrumbs="breadcrumbs">
        <FamilyWorkflowReview
            v-if="
                page.props.aiWorkflowReview &&
                'input' in page.props.aiWorkflowReview
            "
            :key="page.url"
            :review="page.props.aiWorkflowReview"
        />
        <p
            v-else-if="page.props.aiWorkflowReview"
            class="mx-4 mt-4 rounded-xl border p-4 text-sm text-muted-foreground"
            role="status"
        >
            {{ page.props.aiWorkflowReview.problem }}
        </p>
        <slot />
    </AppLayout>
</template>
