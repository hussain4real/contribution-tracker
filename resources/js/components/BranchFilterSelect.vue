<script setup lang="ts">
import type { AppPageProps } from '@/types';
import { router, usePage } from '@inertiajs/vue3';
import { Building2 } from '@lucide/vue';
import { computed } from 'vue';

const page = usePage<AppPageProps>();

const branches = computed(() => page.props.branches ?? []);
const showFilter = computed(
    () =>
        page.props.family?.branches_enabled === true &&
        branches.value.length > 1,
);

const selectedBranchId = computed(() => {
    const url = page.url ?? '';
    const queryIndex = url.indexOf('?');

    if (queryIndex === -1) {
        return '';
    }

    const params = new URLSearchParams(url.slice(queryIndex + 1));

    return params.get('branch_id') ?? '';
});

function handleBranchChange(event: Event): void {
    const target = event.target as HTMLSelectElement;
    const value = target.value;

    const params = new URLSearchParams(window.location.search);

    if (value) {
        params.set('branch_id', value);
    } else {
        params.delete('branch_id');
    }

    const query: Record<string, string> = {};
    params.forEach((paramValue, key) => {
        query[key] = paramValue;
    });

    router.get(window.location.pathname, query, {
        preserveState: true,
        preserveScroll: true,
        replace: true,
    });
}
</script>

<template>
    <div v-if="showFilter" class="flex items-center gap-2">
        <label
            for="branch-filter-select"
            class="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground"
        >
            <Building2 class="size-3.5" aria-hidden="true" />
            <span>Branch</span>
        </label>
        <select
            id="branch-filter-select"
            :value="selectedBranchId"
            aria-label="Filter by branch"
            class="h-9 rounded-md border border-input bg-background px-2.5 text-sm text-foreground focus:ring-2 focus:ring-ring focus:outline-none"
            @change="handleBranchChange"
        >
            <option value="">All accessible branches</option>
            <option
                v-for="branch in branches"
                :key="branch.id"
                :value="String(branch.id)"
            >
                {{ branch.name
                }}{{ branch.is_head_office ? ' (Head Office)' : '' }}
            </option>
        </select>
    </div>
</template>
