<script setup lang="ts">
import {
    annual,
    index,
    monthly,
} from '@/actions/App/Http/Controllers/ReportController';
import {
    destroy,
    store,
} from '@/actions/App/Http/Controllers/ReportScheduleController';
import { index as subscriptionIndex } from '@/actions/App/Http/Controllers/SubscriptionController';
import BranchFilterSelect from '@/components/BranchFilterSelect.vue';
import InputError from '@/components/InputError.vue';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import AppLayout from '@/layouts/AppLayout.vue';
import { exportMethod } from '@/routes/reports';
import { type BreadcrumbItem } from '@/types';
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import {
    ArrowRight,
    Calendar,
    CalendarClock,
    Download,
    FileBarChart2,
    Trash2,
} from '@lucide/vue';
import { computed, ref, watch } from 'vue';

interface Option {
    value: string;
    label: string;
}
interface Schedule {
    id: number;
    name: string;
    report_type: string;
    format: string;
    frequency: string;
    next_run_at: string;
    deliveries_count: number;
    is_active: boolean;
}

interface Props {
    report_types: Option[];
    formats: Option[];
    frequencies: Option[];
    members: Array<{ id: number; name: string }>;
    schedules: Schedule[];
}

const props = defineProps<Props>();
const page = usePage();
const canExport = computed(() => {
    const subscription = page.props.subscription;
    if (!subscription) {
        return true;
    }

    return subscription.features.includes('exports');
});
const today = new Date();
const yearStart = `${today.getFullYear()}-01-01`;
const yearEnd = `${today.getFullYear()}-12-31`;

function toDatetimeLocalValue(date: Date): string {
    const timezoneOffset = date.getTimezoneOffset() * 60 * 1000;

    return new Date(date.getTime() - timezoneOffset).toISOString().slice(0, 16);
}

const defaultRun = toDatetimeLocalValue(
    new Date(today.getTime() + 60 * 60 * 1000),
);
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;

const exportFilters = useForm({
    type: props.report_types[0]?.value ?? 'contribution_register',
    format: 'pdf',
    date_from: yearStart,
    date_to: yearEnd,
    member_id: '',
    category: '',
    status: '',
    min_outstanding: '',
    search: '',
});

const scheduleForm = useForm({
    name: '',
    report_type: props.report_types[0]?.value ?? 'contribution_register',
    format: 'pdf',
    filters: { date_from: yearStart, date_to: yearEnd, member_id: '' },
    channels: ['email'] as string[],
    recipients_text: '',
    recipients: [] as string[],
    frequency: 'monthly',
    timezone,
    next_run_at: defaultRun,
});

const breadcrumbs: BreadcrumbItem[] = [{ title: 'Reports', href: index().url }];
const exportError = ref('');
const deleteTarget = ref<Schedule | null>(null);
const deletingSchedule = ref(false);
const deleteDialogOpen = computed({
    get: () => deleteTarget.value !== null,
    set: (open: boolean) => {
        if (!open) {
            deleteTarget.value = null;
        }
    },
});

watch(
    () => [exportFilters.type, exportFilters.member_id],
    () => {
        exportError.value = '';
    },
);

function handleExportSubmit(event: Event): void {
    if (!canExport.value) {
        event.preventDefault();
        exportError.value =
            'CSV & PDF exports require the Growth plan or higher.';
        return;
    }

    if (exportFilters.type === 'member_statement' && !exportFilters.member_id) {
        event.preventDefault();
        exportError.value =
            'Select a member before generating a member statement.';
        return;
    }

    exportError.value = '';
}

watch(
    () => scheduleForm.report_type,
    (reportType) => {
        if (reportType !== 'member_statement') {
            scheduleForm.filters.member_id = '';
        }
    },
);

function submitSchedule(): void {
    scheduleForm
        .transform((data) => ({
            ...data,
            recipients: data.recipients_text
                .split(',')
                .map((value) => value.trim())
                .filter(Boolean),
        }))
        .post(store().url, {
            preserveScroll: true,
            onSuccess: () => scheduleForm.reset('name', 'recipients_text'),
        });
}

function removeSchedule(schedule: Schedule): void {
    deleteTarget.value = schedule;
}

function confirmRemoveSchedule(): void {
    if (!deleteTarget.value || deletingSchedule.value) {
        return;
    }

    deletingSchedule.value = true;
    router.delete(destroy({ reportSchedule: deleteTarget.value.id }).url, {
        preserveScroll: true,
        onFinish: () => {
            deletingSchedule.value = false;
            deleteTarget.value = null;
        },
    });
}
</script>

<template>
    <Head title="Reports & Exports" />
    <AppLayout :breadcrumbs="breadcrumbs">
        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex items-center gap-3">
                    <FileBarChart2 class="h-6 w-6 text-primary" />
                    <div>
                        <h1
                            class="text-xl font-semibold text-foreground sm:text-2xl"
                        >
                            Reports & exports
                        </h1>
                        <p class="text-sm text-muted-foreground">
                            Explore interactive summaries, generate reconciled
                            files, or schedule recurring delivery.
                        </p>
                    </div>
                </div>
                <BranchFilterSelect />
            </div>

            <!-- Interactive Reports Hub Links -->
            <section
                aria-label="Interactive reports"
                class="grid gap-4 sm:grid-cols-2"
            >
                <Link
                    :href="monthly().url"
                    class="flex items-center justify-between gap-3 rounded-xl border border-border bg-card p-5 transition hover:border-primary/50"
                >
                    <div class="flex items-center gap-3">
                        <div
                            class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300"
                        >
                            <Calendar class="size-5" aria-hidden="true" />
                        </div>
                        <div>
                            <h2 class="font-semibold text-foreground">
                                Monthly interactive report
                            </h2>
                            <p class="text-xs text-muted-foreground">
                                Member-by-member breakdown, collection rate, and
                                payment progress.
                            </p>
                        </div>
                    </div>
                    <ArrowRight
                        class="size-4 shrink-0 text-muted-foreground"
                        aria-hidden="true"
                    />
                </Link>
                <Link
                    :href="annual().url"
                    class="flex items-center justify-between gap-3 rounded-xl border border-border bg-card p-5 transition hover:border-primary/50"
                >
                    <div class="flex items-center gap-3">
                        <div
                            class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300"
                        >
                            <FileBarChart2 class="size-5" aria-hidden="true" />
                        </div>
                        <div>
                            <h2 class="font-semibold text-foreground">
                                Annual interactive report
                            </h2>
                            <p class="text-xs text-muted-foreground">
                                12-month collection trends and category
                                performance overview.
                            </p>
                        </div>
                    </div>
                    <ArrowRight
                        class="size-4 shrink-0 text-muted-foreground"
                        aria-hidden="true"
                    />
                </Link>
            </section>

            <section class="rounded-xl border bg-card p-5">
                <div class="mb-4 flex items-center gap-2">
                    <Download class="h-5 w-5" />
                    <div>
                        <h2 class="font-semibold">Generate report</h2>
                        <p class="text-sm text-muted-foreground">
                            PDFs and CSVs use the same filtered ledger dataset.
                        </p>
                    </div>
                </div>
                <form
                    :action="exportMethod().url"
                    method="get"
                    target="_blank"
                    class="grid gap-3 md:grid-cols-2 xl:grid-cols-4"
                    @submit="handleExportSubmit"
                >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Report type<select
                            v-model="exportFilters.type"
                            name="type"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option
                                v-for="option in report_types"
                                :key="option.value"
                                :value="option.value"
                            >
                                {{ option.label }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Format<select
                            v-model="exportFilters.format"
                            name="format"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option
                                v-for="option in formats"
                                :key="option.value"
                                :value="option.value"
                            >
                                {{ option.label }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >From<input
                            v-model="exportFilters.date_from"
                            name="date_from"
                            type="date"
                            required
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >To<input
                            v-model="exportFilters.date_to"
                            name="date_to"
                            type="date"
                            required
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Member<select
                            v-model="exportFilters.member_id"
                            name="member_id"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option value="">All members</option>
                            <option
                                v-for="member in members"
                                :key="member.id"
                                :value="member.id"
                            >
                                {{ member.name }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Status<select
                            v-model="exportFilters.status"
                            name="status"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                            <option value="">All statuses</option>
                            <option value="paid">Paid</option>
                            <option value="partial">Partial</option>
                            <option value="unpaid">Unpaid</option>
                            <option value="overdue">Overdue</option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Minimum outstanding<input
                            v-model="exportFilters.min_outstanding"
                            name="min_outstanding"
                            min="0"
                            type="number"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Search<input
                            v-model="exportFilters.search"
                            name="search"
                            type="search"
                            class="min-h-10 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    /></label>
                    <p
                        v-if="exportError"
                        role="alert"
                        class="text-sm text-destructive md:col-span-2 xl:col-span-4"
                    >
                        {{ exportError }}
                    </p>
                    <div
                        class="flex flex-wrap items-center gap-3 md:col-span-2 xl:col-span-4"
                    >
                        <Button type="submit" :disabled="!canExport"
                            ><Download class="h-4 w-4" /> Generate &amp;
                            download</Button
                        >
                        <p
                            v-if="!canExport"
                            class="text-sm text-muted-foreground"
                        >
                            CSV &amp; PDF exports are available on the Growth
                            plan and above.
                            <Link
                                :href="subscriptionIndex().url"
                                class="font-medium text-primary underline underline-offset-2 hover:text-primary/80"
                            >
                                Upgrade plan
                            </Link>
                        </p>
                    </div>
                </form>
            </section>

            <section class="rounded-xl border bg-card p-5">
                <div class="mb-4 flex items-center gap-2">
                    <CalendarClock class="h-5 w-5" />
                    <div>
                        <h2 class="font-semibold">Schedule delivery</h2>
                        <p class="text-sm text-muted-foreground">
                            Email receives an attachment; WhatsApp receives a
                            seven-day signed link.
                        </p>
                    </div>
                </div>
                <form
                    class="grid gap-3 md:grid-cols-2 xl:grid-cols-4"
                    @submit.prevent="submitSchedule"
                >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Schedule name<input
                            v-model="scheduleForm.name"
                            name="schedule_name"
                            required
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground" /><InputError
                            :message="scheduleForm.errors.name"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Report type<select
                            v-model="scheduleForm.report_type"
                            name="schedule_report_type"
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground"
                        >
                            <option
                                v-for="option in report_types"
                                :key="option.value"
                                :value="option.value"
                            >
                                {{ option.label }}
                            </option>
                        </select></label
                    >
                    <label
                        v-if="scheduleForm.report_type === 'member_statement'"
                        class="grid gap-1 text-xs text-muted-foreground"
                        >Statement member<select
                            v-model="scheduleForm.filters.member_id"
                            name="schedule_member_id"
                            required
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground"
                        >
                            <option disabled value="">Select a member</option>
                            <option
                                v-for="member in members"
                                :key="member.id"
                                :value="member.id"
                            >
                                {{ member.name }}
                            </option>
                        </select>
                        <InputError
                            :message="scheduleForm.errors['filters.member_id']"
                        />
                    </label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Format<select
                            v-model="scheduleForm.format"
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground"
                        >
                            <option
                                v-for="option in formats"
                                :key="option.value"
                                :value="option.value"
                            >
                                {{ option.label }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Frequency<select
                            v-model="scheduleForm.frequency"
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground"
                        >
                            <option
                                v-for="option in frequencies"
                                :key="option.value"
                                :value="option.value"
                            >
                                {{ option.label }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Run first at<input
                            v-model="scheduleForm.next_run_at"
                            name="schedule_next_run_at"
                            required
                            type="datetime-local"
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground" /><InputError
                            :message="scheduleForm.errors.next_run_at"
                    /></label>
                    <label class="grid gap-1 text-xs text-muted-foreground"
                        >Recipients<input
                            v-model="scheduleForm.recipients_text"
                            name="schedule_recipients"
                            required
                            placeholder="email@example.com, 974..."
                            class="rounded-md border bg-background px-3 py-2 text-sm text-foreground" /><InputError
                            :message="scheduleForm.errors.recipients"
                    /></label>
                    <fieldset class="grid gap-1 text-xs text-muted-foreground">
                        <legend>Channels</legend>
                        <div
                            class="flex h-10 items-center gap-4 rounded-md border px-3 text-sm text-foreground"
                        >
                            <label class="flex items-center gap-2"
                                ><input
                                    v-model="scheduleForm.channels"
                                    value="email"
                                    type="checkbox"
                                />
                                Email</label
                            ><label class="flex items-center gap-2"
                                ><input
                                    v-model="scheduleForm.channels"
                                    value="whatsapp"
                                    type="checkbox"
                                />
                                WhatsApp</label
                            >
                        </div>
                    </fieldset>
                    <div class="flex items-end">
                        <Button
                            :disabled="scheduleForm.processing"
                            type="submit"
                            >Create schedule</Button
                        >
                    </div>
                </form>
            </section>

            <section class="overflow-hidden rounded-xl border bg-card">
                <div class="border-b px-5 py-4">
                    <h2 class="font-semibold">Delivery schedules</h2>
                </div>
                <div class="divide-y md:hidden">
                    <div
                        v-if="schedules.length === 0"
                        class="px-4 py-8 text-center text-sm text-muted-foreground"
                    >
                        No report schedules yet.
                    </div>
                    <div
                        v-for="schedule in schedules"
                        :key="`mobile-${schedule.id}`"
                        class="flex items-start justify-between gap-3 p-4"
                    >
                        <div class="min-w-0 space-y-1">
                            <p class="font-medium">{{ schedule.name }}</p>
                            <p class="text-xs text-muted-foreground">
                                {{ schedule.report_type }} ·
                                {{ schedule.format }} · {{ schedule.frequency }}
                            </p>
                            <p
                                class="text-xs text-muted-foreground tabular-nums"
                            >
                                Next:
                                {{
                                    new Date(
                                        schedule.next_run_at,
                                    ).toLocaleString()
                                }}
                                · {{ schedule.deliveries_count }} deliveries
                            </p>
                        </div>
                        <Button
                            size="icon"
                            variant="ghost"
                            aria-label="Delete schedule"
                            @click="removeSchedule(schedule)"
                            ><Trash2 class="h-4 w-4"
                        /></Button>
                    </div>
                </div>
                <div class="hidden overflow-x-auto md:block">
                    <table class="w-full min-w-[720px] text-sm">
                        <thead
                            class="bg-muted/60 text-left text-xs text-muted-foreground"
                        >
                            <tr>
                                <th class="px-4 py-3">Name</th>
                                <th class="px-4 py-3">Report</th>
                                <th class="px-4 py-3">Cadence</th>
                                <th class="px-4 py-3">Next run</th>
                                <th class="px-4 py-3">Deliveries</th>
                                <th class="px-4 py-3"></th>
                            </tr>
                        </thead>
                        <tbody class="divide-y">
                            <tr
                                v-for="schedule in schedules"
                                :key="schedule.id"
                            >
                                <td class="px-4 py-3 font-medium">
                                    {{ schedule.name }}
                                </td>
                                <td class="px-4 py-3">
                                    {{ schedule.report_type }} ·
                                    {{ schedule.format }}
                                </td>
                                <td class="px-4 py-3">
                                    {{ schedule.frequency }}
                                </td>
                                <td class="px-4 py-3 tabular-nums">
                                    {{
                                        new Date(
                                            schedule.next_run_at,
                                        ).toLocaleString()
                                    }}
                                </td>
                                <td class="px-4 py-3 tabular-nums">
                                    {{ schedule.deliveries_count }}
                                </td>
                                <td class="px-4 py-3 text-right">
                                    <Button
                                        size="icon"
                                        variant="ghost"
                                        aria-label="Delete schedule"
                                        @click="removeSchedule(schedule)"
                                        ><Trash2 class="h-4 w-4"
                                    /></Button>
                                </td>
                            </tr>
                            <tr v-if="schedules.length === 0">
                                <td
                                    colspan="6"
                                    class="px-4 py-10 text-center text-muted-foreground"
                                >
                                    No report schedules yet.
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </section>

            <Dialog v-model:open="deleteDialogOpen">
                <DialogContent class="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Delete report schedule</DialogTitle>
                        <DialogDescription>
                            Remove "{{ deleteTarget?.name }}"? Future scheduled
                            deliveries for this rule will stop.
                        </DialogDescription>
                    </DialogHeader>
                    <DialogFooter class="gap-2">
                        <Button
                            type="button"
                            variant="outline"
                            :disabled="deletingSchedule"
                            @click="deleteDialogOpen = false"
                        >
                            Cancel
                        </Button>
                        <Button
                            type="button"
                            variant="destructive"
                            :disabled="deletingSchedule"
                            @click="confirmRemoveSchedule"
                        >
                            {{
                                deletingSchedule
                                    ? 'Deleting...'
                                    : 'Delete schedule'
                            }}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    </AppLayout>
</template>
