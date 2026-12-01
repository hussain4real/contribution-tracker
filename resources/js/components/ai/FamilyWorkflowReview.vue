<script setup lang="ts">
import { Button } from '@/components/ui/button';
import type { AiWorkflowReview } from '@/types';
import { useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

const props = defineProps<{ review: AiWorkflowReview }>();
const form = useForm({ ...props.review.input });
const finished = ref(false);
const dismissed = ref(false);

const fields = computed(() =>
    Object.entries({ ...props.review.targets, ...props.review.input }).filter(
        ([key]) => key !== 'idempotency_key',
    ),
);

function submit(): void {
    form.submit(props.review.method, props.review.url, {
        preserveScroll: true,
        onSuccess: () => {
            finished.value = true;
        },
    });
}
</script>

<template>
    <section
        v-if="!dismissed"
        class="mx-4 mt-4 space-y-3 rounded-xl border bg-muted/40 p-4 md:mx-6"
        aria-labelledby="ai-workflow-review-title"
    >
        <h2 id="ai-workflow-review-title" class="font-semibold">
            {{ review.title }}
        </h2>
        <p v-if="finished" class="text-sm text-muted-foreground" role="status">
            Check this page for the result.
        </p>
        <template v-else>
            <p class="text-sm text-muted-foreground">
                Review the proposal before submitting it.
            </p>
            <dl class="grid gap-2 text-sm">
                <div
                    v-for="[key, value] in fields"
                    :key="key"
                    class="flex flex-wrap gap-2"
                >
                    <dt class="font-medium capitalize">
                        {{ key.replaceAll('_', ' ') }}
                    </dt>
                    <dd class="break-all">
                        {{
                            typeof value === 'string'
                                ? value
                                : JSON.stringify(value)
                        }}
                    </dd>
                </div>
            </dl>
            <ul
                v-if="form.hasErrors"
                role="alert"
                class="space-y-1 text-sm text-destructive"
            >
                <li v-for="(error, key) in form.errors" :key="key">
                    {{ error }}
                </li>
            </ul>
        </template>
        <div class="flex flex-wrap gap-2">
            <Button
                v-if="!finished"
                size="sm"
                :disabled="form.processing"
                @click="submit"
            >
                Submit proposal
            </Button>
            <Button size="sm" variant="outline" @click="dismissed = true">
                {{ finished ? 'Close' : 'Dismiss' }}
            </Button>
        </div>
    </section>
</template>
