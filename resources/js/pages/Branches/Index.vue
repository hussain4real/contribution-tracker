<script setup lang="ts">
import {
    archive,
    enable,
    index,
    store,
    syncMembers,
    update,
} from '@/actions/App/Http/Controllers/BranchController';
import InputError from '@/components/InputError.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import { type BreadcrumbItem } from '@/types';
import { Head, router, useForm } from '@inertiajs/vue3';
import { Archive, Building2, Pencil, Plus, Shield, Users } from '@lucide/vue';
import { computed, ref } from 'vue';

interface BranchItem {
    id: number;
    name: string;
    slug: string;
    code: string | null;
    is_head_office: boolean;
    archived_at: string | null;
    members_count: number;
    member_user_ids: number[];
    officer_user_ids: number[];
}

interface BranchMemberOption {
    membership_id: number;
    user_id: number;
    name: string;
    email: string;
    primary_branch_id: number | null;
    primary_branch_name: string | null;
}

const props = defineProps<{
    branches_enabled: boolean;
    branches_list: BranchItem[];
    members: BranchMemberOption[];
}>();

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Branches', href: index().url },
];

const enabling = ref(false);
const activeBranches = computed(() =>
    props.branches_list.filter((branch) => branch.archived_at === null),
);
const archivedBranches = computed(() =>
    props.branches_list.filter((branch) => branch.archived_at !== null),
);
const unassignedCount = computed(() =>
    props.branches_enabled
        ? props.members.filter((member) => member.primary_branch_id === null)
              .length
        : 0,
);

const editDialogOpen = ref(false);
const editingBranch = ref<BranchItem | null>(null);
const branchForm = useForm<{
    name: string;
    code: string;
}>({
    name: '',
    code: '',
});

const membersDialogOpen = ref(false);
const managingBranch = ref<BranchItem | null>(null);
const membersForm = useForm<{
    member_user_ids: number[];
    officer_user_ids: number[];
    make_primary: boolean;
}>({
    member_user_ids: [],
    officer_user_ids: [],
    make_primary: true,
});

const archiveTarget = ref<BranchItem | null>(null);
const archiving = ref(false);

function enableBranches(): void {
    enabling.value = true;
    router.post(
        enable().url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                enabling.value = false;
            },
        },
    );
}

function openCreateDialog(): void {
    branchForm.clearErrors();
    editingBranch.value = null;
    branchForm.name = '';
    branchForm.code = '';
    editDialogOpen.value = true;
}

function openEditDialog(branch: BranchItem): void {
    branchForm.clearErrors();
    editingBranch.value = branch;
    branchForm.name = branch.name;
    branchForm.code = branch.code ?? '';
    editDialogOpen.value = true;
}

function submitBranch(): void {
    if (editingBranch.value) {
        branchForm.put(update({ branch: editingBranch.value.id }).url, {
            preserveScroll: true,
            onSuccess: () => {
                editDialogOpen.value = false;
            },
        });

        return;
    }

    branchForm.post(store().url, {
        preserveScroll: true,
        onSuccess: () => {
            editDialogOpen.value = false;
            branchForm.reset();
        },
    });
}

function openMembersDialog(branch: BranchItem): void {
    membersForm.clearErrors();
    managingBranch.value = branch;
    membersForm.member_user_ids = [...branch.member_user_ids];
    membersForm.officer_user_ids = [...branch.officer_user_ids];
    membersForm.make_primary = true;
    membersDialogOpen.value = true;
}

function toggleMemberUser(userId: number): void {
    if (membersForm.member_user_ids.includes(userId)) {
        membersForm.member_user_ids = membersForm.member_user_ids.filter(
            (id) => id !== userId,
        );
        membersForm.officer_user_ids = membersForm.officer_user_ids.filter(
            (id) => id !== userId,
        );
    } else {
        membersForm.member_user_ids = [...membersForm.member_user_ids, userId];
    }
}

function toggleOfficerUser(userId: number): void {
    if (membersForm.officer_user_ids.includes(userId)) {
        membersForm.officer_user_ids = membersForm.officer_user_ids.filter(
            (id) => id !== userId,
        );
    } else {
        membersForm.officer_user_ids = [
            ...membersForm.officer_user_ids,
            userId,
        ];
        if (!membersForm.member_user_ids.includes(userId)) {
            membersForm.member_user_ids = [
                ...membersForm.member_user_ids,
                userId,
            ];
        }
    }
}

function submitMembers(): void {
    if (!managingBranch.value) {
        return;
    }

    membersForm.post(syncMembers({ branch: managingBranch.value.id }).url, {
        preserveScroll: true,
        onSuccess: () => {
            membersDialogOpen.value = false;
        },
    });
}

function confirmArchive(): void {
    if (!archiveTarget.value || archiving.value) {
        return;
    }

    archiving.value = true;
    router.post(
        archive({ branch: archiveTarget.value.id }).url,
        {},
        {
            preserveScroll: true,
            onSuccess: () => {
                archiveTarget.value = null;
            },
            onFinish: () => {
                archiving.value = false;
            },
        },
    );
}
</script>

<template>
    <AppLayout :breadcrumbs="breadcrumbs">
        <Head title="Organization Branches" />

        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <div
                class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
            >
                <div class="flex items-center gap-3">
                    <Building2
                        class="h-6 w-6 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <div>
                        <h1
                            class="text-xl font-semibold text-foreground sm:text-2xl"
                        >
                            Organization Branches
                        </h1>
                        <p class="text-sm text-muted-foreground">
                            Organize chapters or regional chapters with strict
                            branch-scoped ledgers and officers.
                        </p>
                    </div>
                </div>

                <Button
                    v-if="branches_enabled"
                    type="button"
                    @click="openCreateDialog"
                >
                    <Plus class="mr-1.5 h-4 w-4" aria-hidden="true" />
                    New Branch
                </Button>
            </div>

            <!-- Enable Branches Onboarding Card -->
            <div
                v-if="!branches_enabled"
                class="rounded-xl border border-border bg-card p-6 shadow-xs"
            >
                <div
                    class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between"
                >
                    <div class="max-w-2xl space-y-2">
                        <h2 class="text-lg font-semibold text-foreground">
                            Enable Multi-Branch Operations
                        </h2>
                        <p class="text-sm text-muted-foreground">
                            Enabling branches creates a default
                            <strong class="font-medium text-foreground"
                                >Head Office</strong
                            >
                            branch and automatically backfills all existing
                            members, contributions, payments, expenses,
                            campaigns, and reports into it. You can then create
                            additional chapters and assign branch officers.
                        </p>
                    </div>
                    <Button
                        type="button"
                        :disabled="enabling"
                        @click="enableBranches"
                    >
                        {{
                            enabling ? 'Enabling Branches…' : 'Enable Branches'
                        }}
                    </Button>
                </div>
            </div>

            <template v-else>
                <!-- Summary Strip -->
                <div class="grid gap-4 sm:grid-cols-3">
                    <div class="rounded-xl border border-border bg-card p-4">
                        <p class="text-xs font-medium text-muted-foreground">
                            Active Branches
                        </p>
                        <p
                            class="mt-1 text-2xl font-semibold text-foreground tabular-nums"
                        >
                            {{ activeBranches.length }}
                        </p>
                    </div>
                    <div class="rounded-xl border border-border bg-card p-4">
                        <p class="text-xs font-medium text-muted-foreground">
                            Assigned Members
                        </p>
                        <p
                            class="mt-1 text-2xl font-semibold text-foreground tabular-nums"
                        >
                            {{ members.length - unassignedCount }}
                        </p>
                    </div>
                    <div class="rounded-xl border border-border bg-card p-4">
                        <p class="text-xs font-medium text-muted-foreground">
                            Unassigned Members
                        </p>
                        <p
                            class="mt-1 text-2xl font-semibold text-foreground tabular-nums"
                        >
                            {{ unassignedCount }}
                        </p>
                    </div>
                </div>

                <!-- Active Branches Grid -->
                <div class="grid gap-4 md:grid-cols-2">
                    <div
                        v-for="branch in activeBranches"
                        :key="branch.id"
                        class="flex flex-col justify-between rounded-xl border border-border bg-card p-5"
                    >
                        <div class="space-y-3">
                            <div
                                class="flex flex-wrap items-start justify-between gap-2"
                            >
                                <div>
                                    <div class="flex items-center gap-2">
                                        <h2
                                            class="text-base font-semibold text-foreground"
                                        >
                                            {{ branch.name }}
                                        </h2>
                                        <Badge
                                            v-if="branch.is_head_office"
                                            variant="secondary"
                                        >
                                            Head Office
                                        </Badge>
                                        <Badge
                                            v-if="branch.code"
                                            variant="outline"
                                        >
                                            {{ branch.code }}
                                        </Badge>
                                    </div>
                                    <p
                                        class="mt-1 text-xs text-muted-foreground"
                                    >
                                        Slug: {{ branch.slug }}
                                    </p>
                                </div>
                            </div>

                            <div
                                class="flex flex-wrap gap-4 text-sm text-muted-foreground"
                            >
                                <span class="inline-flex items-center gap-1.5">
                                    <Users class="size-4" aria-hidden="true" />
                                    {{ branch.members_count }} primary
                                    {{
                                        branch.members_count === 1
                                            ? 'member'
                                            : 'members'
                                    }}
                                </span>
                                <span class="inline-flex items-center gap-1.5">
                                    <Shield class="size-4" aria-hidden="true" />
                                    {{ branch.officer_user_ids.length }}
                                    {{
                                        branch.officer_user_ids.length === 1
                                            ? 'officer'
                                            : 'officers'
                                    }}
                                </span>
                            </div>
                        </div>

                        <div
                            class="mt-5 flex flex-wrap items-center gap-2 border-t border-border pt-4"
                        >
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                @click="openMembersDialog(branch)"
                            >
                                <Users
                                    class="mr-1.5 h-3.5 w-3.5"
                                    aria-hidden="true"
                                />
                                Manage Members & Officers
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                @click="openEditDialog(branch)"
                            >
                                <Pencil
                                    class="mr-1.5 h-3.5 w-3.5"
                                    aria-hidden="true"
                                />
                                Edit
                            </Button>
                            <Button
                                v-if="!branch.is_head_office"
                                type="button"
                                variant="ghost"
                                size="sm"
                                class="text-destructive hover:text-destructive"
                                @click="archiveTarget = branch"
                            >
                                <Archive
                                    class="mr-1.5 h-3.5 w-3.5"
                                    aria-hidden="true"
                                />
                                Archive
                            </Button>
                        </div>
                    </div>
                </div>

                <!-- Archived Branches -->
                <div
                    v-if="archivedBranches.length > 0"
                    class="rounded-xl border border-border bg-card p-5"
                >
                    <h2 class="text-sm font-semibold text-foreground">
                        Archived Branches
                    </h2>
                    <div class="mt-3 divide-y divide-border">
                        <div
                            v-for="branch in archivedBranches"
                            :key="branch.id"
                            class="flex items-center justify-between py-2.5 text-sm"
                        >
                            <div>
                                <span class="font-medium text-foreground">
                                    {{ branch.name }}
                                </span>
                                <span
                                    v-if="branch.code"
                                    class="ml-2 text-xs text-muted-foreground"
                                >
                                    ({{ branch.code }})
                                </span>
                            </div>
                            <Badge variant="outline">Archived</Badge>
                        </div>
                    </div>
                </div>
            </template>

            <!-- Create / Edit Branch Dialog -->
            <Dialog v-model:open="editDialogOpen">
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            {{
                                editingBranch
                                    ? 'Edit Branch'
                                    : 'Create Organization Branch'
                            }}
                        </DialogTitle>
                        <DialogDescription>
                            Give this chapter a clear display name and optional
                            short code.
                        </DialogDescription>
                    </DialogHeader>

                    <form class="space-y-4" @submit.prevent="submitBranch">
                        <div class="space-y-2">
                            <Label for="branch-name">Branch Name</Label>
                            <Input
                                id="branch-name"
                                v-model="branchForm.name"
                                type="text"
                                placeholder="e.g. West Regional Chapter"
                                required
                            />
                            <InputError :message="branchForm.errors.name" />
                        </div>

                        <div class="space-y-2">
                            <Label for="branch-code"
                                >Branch Code (optional)</Label
                            >
                            <Input
                                id="branch-code"
                                v-model="branchForm.code"
                                type="text"
                                placeholder="e.g. WEST"
                                maxlength="20"
                            />
                            <InputError :message="branchForm.errors.code" />
                        </div>

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="editDialogOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="branchForm.processing"
                            >
                                {{
                                    branchForm.processing
                                        ? 'Saving…'
                                        : editingBranch
                                          ? 'Save Changes'
                                          : 'Create Branch'
                                }}
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <!-- Manage Members & Officers Dialog -->
            <Dialog v-model:open="membersDialogOpen">
                <DialogContent class="max-w-xl">
                    <DialogHeader>
                        <DialogTitle>
                            Members for {{ managingBranch?.name }}
                        </DialogTitle>
                        <DialogDescription>
                            Select members assigned to this branch and mark
                            branch officers who manage records within this
                            branch.
                        </DialogDescription>
                    </DialogHeader>

                    <form class="space-y-4" @submit.prevent="submitMembers">
                        <label class="flex items-center gap-2 text-sm">
                            <input
                                v-model="membersForm.make_primary"
                                type="checkbox"
                                class="size-4 rounded border-input"
                            />
                            <span
                                >Set as primary branch for checked members (new
                                contributions & payments stamp to this
                                branch)</span
                            >
                        </label>

                        <div
                            class="max-h-72 divide-y divide-border overflow-y-auto rounded-lg border border-border"
                        >
                            <div
                                v-for="member in members"
                                :key="member.user_id"
                                class="flex items-center justify-between gap-3 px-3 py-2.5 text-sm"
                            >
                                <label
                                    class="flex min-w-0 flex-1 items-center gap-2.5"
                                >
                                    <input
                                        type="checkbox"
                                        :checked="
                                            membersForm.member_user_ids.includes(
                                                member.user_id,
                                            )
                                        "
                                        class="size-4 rounded border-input"
                                        @change="
                                            toggleMemberUser(member.user_id)
                                        "
                                    />
                                    <div class="min-w-0">
                                        <p
                                            class="truncate font-medium text-foreground"
                                        >
                                            {{ member.name }}
                                        </p>
                                        <p
                                            class="truncate text-xs text-muted-foreground"
                                        >
                                            Primary:
                                            {{
                                                member.primary_branch_name ??
                                                'Unassigned'
                                            }}
                                        </p>
                                    </div>
                                </label>
                                <label
                                    class="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground"
                                >
                                    <input
                                        type="checkbox"
                                        :checked="
                                            membersForm.officer_user_ids.includes(
                                                member.user_id,
                                            )
                                        "
                                        class="size-3.5 rounded border-input"
                                        @change="
                                            toggleOfficerUser(member.user_id)
                                        "
                                    />
                                    <span>Officer</span>
                                </label>
                            </div>
                        </div>

                        <InputError
                            :message="membersForm.errors.member_user_ids"
                        />

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="membersDialogOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="membersForm.processing"
                            >
                                {{
                                    membersForm.processing
                                        ? 'Saving…'
                                        : 'Save Assignments'
                                }}
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <!-- Archive Confirmation Dialog -->
            <Dialog
                :open="archiveTarget !== null"
                @update:open="
                    (open) => {
                        if (!open) archiveTarget = null;
                    }
                "
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Archive Branch</DialogTitle>
                        <DialogDescription>
                            Archive "{{ archiveTarget?.name }}"? Historical
                            records remain intact and linked to this branch, but
                            new members cannot be assigned to it.
                        </DialogDescription>
                    </DialogHeader>
                    <DialogFooter>
                        <Button
                            type="button"
                            variant="outline"
                            @click="archiveTarget = null"
                        >
                            Cancel
                        </Button>
                        <Button
                            type="button"
                            variant="destructive"
                            :disabled="archiving"
                            @click="confirmArchive"
                        >
                            {{ archiving ? 'Archiving…' : 'Archive Branch' }}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    </AppLayout>
</template>
