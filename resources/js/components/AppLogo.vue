<script setup lang="ts">
import AppLogoIcon from '@/components/AppLogoIcon.vue';
</script>

<template>
    <div
        class="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground"
    >
        <AppLogoIcon class="size-5" />
    </div>
    <div class="ml-1 grid flex-1 text-left text-sm">
        <span class="truncate leading-tight font-semibold">FamilyFund</span>
        <span class="truncate text-xs text-muted-foreground">Quiet Ledger</span>
    </div>
</template>
