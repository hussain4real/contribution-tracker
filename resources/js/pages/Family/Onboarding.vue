<script setup lang="ts">
import { index as aiIndex } from '@/actions/App/Http/Controllers/AiChatController';
import {
    index as onboarding,
    review,
} from '@/actions/App/Http/Controllers/FamilyOnboardingController';
import { create as createMember } from '@/actions/App/Http/Controllers/MemberController';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
    DialogTrigger,
} from '@/components/ui/dialog';
import AppLayout from '@/layouts/AppLayout.vue';
import { useCurrencyFormatter } from '@/lib/currency';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { ArrowRight, CheckCircle2, Circle } from '@lucide/vue';
import { nextTick } from 'vue';

type SetupStep = {
    key: string;
    title: string;
    description: string;
    completed: boolean;
    optional: boolean;
    url: string;
};
defineProps<{
    guide: {
        completed: number;
        total: number;
        next: { title: string; url: string } | null;
        steps: SetupStep[];
        rules: { name: string; monthly_amount: number }[];
        invitations: { pending: number; expired: number; accepted: number };
    };
}>();
const page = usePage();
const form = useForm({ step: '' });
const reviewLabels: Record<string, string> = {
    workspace: 'Mark family details as reviewed',
    rules: 'Mark contribution rules as reviewed',
};
const { formatCurrency } = useCurrencyFormatter();

function markReviewed(step: string): void {
    if (form.processing) {
        return;
    }

    form.step = step;
    form.patch(review().url, {
        preserveScroll: true,
        onSuccess: async () => {
            await nextTick();
            document.getElementById(`setup-status-${step}`)?.focus();
        },
    });
}
</script>

<template>
    <Head title="Get started" />
    <AppLayout
        :breadcrumbs="[{ title: 'Get started', href: onboarding().url }]"
    >
        <main class="mx-auto flex w-full max-w-4xl flex-col gap-8 p-4 md:p-8">
            <header class="space-y-3">
                <p
                    class="text-sm font-medium text-emerald-700 dark:text-emerald-400"
                >
                    Your family workspace
                </p>
                <h1 class="text-3xl font-semibold tracking-tight">
                    Get your family ready
                </h1>
                <p class="max-w-2xl text-muted-foreground">
                    Start with the essentials, then add what your family needs.
                    Progress comes from your current records, so you can leave
                    and resume at any time.
                </p>
                <p class="text-sm font-medium">
                    {{
                        guide.next
                            ? `${guide.completed} of ${guide.total} essentials ready`
                            : 'Setup complete'
                    }}
                </p>
                <progress
                    :value="guide.completed"
                    :max="guide.total"
                    aria-label="Family setup progress"
                    class="h-2 w-full accent-emerald-600"
                />
            </header>
            <ol class="divide-y rounded-xl border">
                <li
                    v-for="step in guide.steps"
                    :key="step.key"
                    class="flex items-start gap-4 p-5"
                >
                    <component
                        :is="step.completed ? CheckCircle2 : Circle"
                        aria-hidden="true"
                        class="mt-1 size-5 shrink-0"
                        :class="
                            step.completed
                                ? 'text-emerald-600'
                                : 'text-muted-foreground'
                        "
                    />
                    <div class="min-w-0 flex-1 space-y-1">
                        <Link
                            :href="step.url"
                            class="inline-flex min-h-10 items-center gap-2 font-medium underline-offset-4 hover:underline"
                            >{{ step.title
                            }}<ArrowRight
                                class="size-4 shrink-0"
                                aria-hidden="true"
                        /></Link>
                        <p class="text-sm text-muted-foreground">
                            {{ step.description }}
                        </p>
                        <p
                            :id="`setup-status-${step.key}`"
                            tabindex="-1"
                            class="w-fit rounded-sm text-xs font-medium focus-visible:ring-2 focus-visible:ring-ring"
                            :class="
                                step.completed
                                    ? 'text-emerald-700 dark:text-emerald-400'
                                    : 'text-muted-foreground'
                            "
                        >
                            <span class="sr-only">{{ step.title }}. </span>
                            {{
                                step.completed
                                    ? 'Ready'
                                    : step.key === 'payment'
                                      ? 'Follow-up'
                                      : step.optional
                                        ? 'Optional'
                                        : 'Pending'
                            }}<span
                                v-if="
                                    step.completed &&
                                    step.optional &&
                                    step.key !== 'payment'
                                "
                            >
                                · Optional</span
                            >
                        </p>
                        <ul
                            v-if="
                                step.key === 'rules' &&
                                !step.completed &&
                                guide.rules.length
                            "
                            class="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground"
                        >
                            <li v-for="rule in guide.rules" :key="rule.name">
                                {{ rule.name }} ·
                                {{ formatCurrency(rule.monthly_amount) }}
                            </li>
                        </ul>
                        <Button
                            v-if="!step.completed && reviewLabels[step.key]"
                            variant="outline"
                            size="sm"
                            :aria-disabled="form.processing"
                            class="aria-disabled:opacity-50"
                            @click="markReviewed(step.key)"
                            >{{ reviewLabels[step.key] }}</Button
                        >
                        <p
                            v-if="form.step === step.key && form.errors.step"
                            class="text-sm text-destructive"
                            role="alert"
                        >
                            {{ form.errors.step }}
                        </p>
                        <div
                            v-if="step.key === 'members'"
                            class="mt-3 flex flex-wrap items-center gap-2"
                        >
                            <Button as-child size="sm">
                                <Link :href="step.url">Invite a member</Link>
                            </Button>
                            <Button
                                v-if="
                                    page.props.featureFlags?.ai_assistant &&
                                    page.props.subscription?.features.includes(
                                        'ai_assistant',
                                    )
                                "
                                as-child
                                variant="outline"
                                size="sm"
                            >
                                <Link
                                    :href="
                                        aiIndex.url(undefined, {
                                            query: { prompt: 'invite' },
                                        })
                                    "
                                    >Invite with AI</Link
                                >
                            </Button>
                            <Button
                                v-if="page.props.subscription?.can_add_members"
                                as-child
                                variant="ghost"
                                size="sm"
                            >
                                <Link :href="createMember()"
                                    >Add a managed member</Link
                                >
                            </Button>
                        </div>
                        <ul
                            v-if="step.key === 'members'"
                            class="mt-2 space-y-1 text-sm text-muted-foreground"
                        >
                            <li v-if="guide.invitations.pending">
                                {{ guide.invitations.pending }} awaiting
                                acceptance
                            </li>
                            <li v-if="guide.invitations.accepted">
                                {{ guide.invitations.accepted }} accepted
                            </li>
                            <li v-if="guide.invitations.expired">
                                {{ guide.invitations.expired }} expired · send a
                                new invitation if needed
                            </li>
                        </ul>
                    </div>
                </li>
            </ol>
            <section class="rounded-xl bg-muted/40 p-6">
                <h2 class="text-lg font-semibold">See the member experience</h2>
                <p class="mt-2 mb-4 text-sm text-muted-foreground">
                    Preview a sample contribution summary before inviting
                    anyone. The preview does not add members or transactions.
                </p>
                <Dialog>
                    <DialogTrigger as-child
                        ><Button variant="outline"
                            >Preview member view</Button
                        ></DialogTrigger
                    >
                    <DialogContent>
                        <DialogHeader
                            ><DialogTitle>Example member view</DialogTitle
                            ><DialogDescription
                                >Preview only. These example amounts are not
                                saved to your family ledger.</DialogDescription
                            ></DialogHeader
                        >
                        <div class="space-y-4 py-4">
                            <h3 class="font-semibold">My Contributions</h3>
                            <dl class="grid grid-cols-1 gap-3 sm:grid-cols-3">
                                <div class="rounded-lg border p-3">
                                    <dt class="text-sm text-muted-foreground">
                                        Expected
                                    </dt>
                                    <dd class="mt-1 font-semibold">
                                        {{ formatCurrency(4000) }}
                                    </dd>
                                </div>
                                <div class="rounded-lg border p-3">
                                    <dt class="text-sm text-muted-foreground">
                                        Paid
                                    </dt>
                                    <dd class="mt-1 font-semibold">
                                        {{ formatCurrency(1000) }}
                                    </dd>
                                </div>
                                <div class="rounded-lg border p-3">
                                    <dt class="text-sm text-muted-foreground">
                                        Outstanding
                                    </dt>
                                    <dd class="mt-1 font-semibold">
                                        {{ formatCurrency(3000) }}
                                    </dd>
                                </div>
                            </dl>
                            <p class="text-sm text-muted-foreground">
                                Members can review their own payment history,
                                open receipt links and choose reminder
                                preferences. This preview has no payment
                                controls.
                            </p>
                        </div>
                    </DialogContent>
                </Dialog>
            </section>
        </main>
    </AppLayout>
</template>
