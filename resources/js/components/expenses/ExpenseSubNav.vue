<script setup lang="ts">
import { index as budgetsIndex } from '@/actions/App/Http/Controllers/ExpenseBudgetController';
import { index as expensesIndex } from '@/actions/App/Http/Controllers/ExpenseController';
import { index as requestsIndex } from '@/actions/App/Http/Controllers/ExpenseRequestController';
import { index as templatesIndex } from '@/actions/App/Http/Controllers/ExpenseTemplateController';
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

const props = withDefaults(
    defineProps<{
        current: 'index' | 'requests' | 'budgets' | 'templates';
        showTemplates?: boolean;
    }>(),
    {
        showTemplates: true,
    },
);

const tabs = computed(() => [
    {
        key: 'index' as const,
        label: 'Posted expenses',
        href: expensesIndex().url,
    },
    {
        key: 'requests' as const,
        label: 'Expense requests and approvals',
        href: requestsIndex().url,
    },
    {
        key: 'budgets' as const,
        label: 'Monthly expense budgets',
        href: budgetsIndex().url,
    },
    ...(props.showTemplates
        ? [
              {
                  key: 'templates' as const,
                  label: 'Recurring expense templates',
                  href: templatesIndex().url,
              },
          ]
        : []),
]);
</script>

<template>
    <nav
        aria-label="Expense tools"
        class="flex flex-wrap gap-1.5 rounded-xl border border-border bg-muted/40 p-1.5"
    >
        <Link
            v-for="tab in tabs"
            :key="tab.key"
            :href="tab.href"
            :aria-current="current === tab.key ? 'page' : undefined"
            class="app-tap inline-flex min-h-10 items-center rounded-lg px-3 py-2 text-sm font-medium transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            :class="
                current === tab.key
                    ? 'bg-card font-semibold text-primary shadow-xs'
                    : 'text-muted-foreground hover:bg-card/60 hover:text-foreground'
            "
        >
            {{ tab.label }}
        </Link>
    </nav>
</template>
