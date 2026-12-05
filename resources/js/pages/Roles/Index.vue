<script setup lang="ts">
import {
    assignMember,
    destroy,
    index,
    store,
    update,
} from '@/actions/App/Http/Controllers/FamilyRoleController';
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
import { Lock, Pencil, Plus, ShieldCheck, Trash2, Users } from '@lucide/vue';
import { computed, ref } from 'vue';

interface RoleItem {
    id: number;
    name: string;
    slug: string;
    is_system: boolean;
    system_key: string | null;
    all_branches: boolean;
    permissions: string[];
    members_count: number;
}

interface PermissionGroup {
    group: string;
    permissions: Array<{
        value: string;
        label: string;
    }>;
}

interface RoleMemberItem {
    membership_id: number;
    user_id: number;
    name: string;
    email: string;
    family_role_id: number | null;
    role_name: string;
}

const props = defineProps<{
    roles: RoleItem[];
    permission_groups: PermissionGroup[];
    members: RoleMemberItem[];
}>();

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Roles & Permissions', href: index().url },
];

const systemRoles = computed(() =>
    props.roles.filter((role) => role.is_system),
);
const customRoles = computed(() =>
    props.roles.filter((role) => !role.is_system),
);

const roleDialogOpen = ref(false);
const editingRole = ref<RoleItem | null>(null);
const roleForm = useForm<{
    name: string;
    all_branches: boolean;
    permissions: string[];
}>({
    name: '',
    all_branches: false,
    permissions: [],
});

const deleteTarget = ref<RoleItem | null>(null);
const deleting = ref(false);

const memberRoleSelections = ref<Record<number, string>>(
    Object.fromEntries(
        props.members.map((member) => [
            member.membership_id,
            String(member.family_role_id ?? ''),
        ]),
    ),
);
const assigningMembershipId = ref<number | null>(null);

function openCreateDialog(): void {
    roleForm.clearErrors();
    editingRole.value = null;
    roleForm.name = '';
    roleForm.all_branches = false;
    roleForm.permissions = [];
    roleDialogOpen.value = true;
}

function openEditDialog(role: RoleItem): void {
    roleForm.clearErrors();
    editingRole.value = role;
    roleForm.name = role.name;
    roleForm.all_branches = role.all_branches;
    roleForm.permissions = [...role.permissions];
    roleDialogOpen.value = true;
}

function togglePermission(permissionValue: string): void {
    if (roleForm.permissions.includes(permissionValue)) {
        roleForm.permissions = roleForm.permissions.filter(
            (item) => item !== permissionValue,
        );
    } else {
        roleForm.permissions = [...roleForm.permissions, permissionValue];
    }
}

function submitRole(): void {
    if (editingRole.value) {
        roleForm.put(update({ family_role: editingRole.value.id }).url, {
            preserveScroll: true,
            onSuccess: () => {
                roleDialogOpen.value = false;
            },
        });

        return;
    }

    roleForm.post(store().url, {
        preserveScroll: true,
        onSuccess: () => {
            roleDialogOpen.value = false;
            roleForm.reset();
        },
    });
}

function confirmDelete(): void {
    if (!deleteTarget.value || deleting.value) {
        return;
    }

    deleting.value = true;
    router.delete(destroy({ family_role: deleteTarget.value.id }).url, {
        preserveScroll: true,
        onSuccess: () => {
            deleteTarget.value = null;
        },
        onFinish: () => {
            deleting.value = false;
        },
    });
}

function assignRoleToMember(member: RoleMemberItem): void {
    const selectedRoleId = Number(
        memberRoleSelections.value[member.membership_id] ??
            member.family_role_id ??
            0,
    );

    if (!selectedRoleId) {
        return;
    }

    assigningMembershipId.value = member.membership_id;
    router.put(
        assignMember({ membership: member.membership_id }).url,
        { family_role_id: selectedRoleId },
        {
            preserveScroll: true,
            onFinish: () => {
                assigningMembershipId.value = null;
            },
        },
    );
}
</script>

<template>
    <AppLayout :breadcrumbs="breadcrumbs">
        <Head title="Roles & Permissions" />

        <div class="flex h-full flex-1 flex-col gap-6 p-4 md:p-6">
            <div
                class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
            >
                <div class="flex items-center gap-3">
                    <ShieldCheck
                        class="h-6 w-6 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <div>
                        <h1
                            class="text-xl font-semibold text-foreground sm:text-2xl"
                        >
                            Roles & Permissions
                        </h1>
                        <p class="text-sm text-muted-foreground">
                            Review built-in templates, define custom officer
                            roles, and control branch scope.
                        </p>
                    </div>
                </div>

                <Button type="button" @click="openCreateDialog">
                    <Plus class="mr-1.5 h-4 w-4" aria-hidden="true" />
                    New Custom Role
                </Button>
            </div>

            <!-- Built-in Immutable Templates -->
            <section class="space-y-3">
                <div class="flex items-center gap-2">
                    <Lock
                        class="size-4 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <h2 class="text-base font-semibold text-foreground">
                        Built-in Templates
                    </h2>
                </div>
                <div class="grid gap-4 md:grid-cols-2">
                    <div
                        v-for="role in systemRoles"
                        :key="role.id"
                        class="rounded-xl border border-border bg-card p-5"
                    >
                        <div class="flex items-start justify-between gap-2">
                            <div>
                                <div class="flex items-center gap-2">
                                    <h3 class="font-semibold text-foreground">
                                        {{ role.name }}
                                    </h3>
                                    <Badge variant="secondary">Built-in</Badge>
                                    <Badge
                                        v-if="role.all_branches"
                                        variant="outline"
                                    >
                                        All Branches
                                    </Badge>
                                </div>
                                <p class="mt-1 text-xs text-muted-foreground">
                                    {{ role.members_count }} assigned ·
                                    {{ role.permissions.length }} permissions
                                </p>
                            </div>
                        </div>
                    </div>
                </div>
            </section>

            <!-- Custom Roles -->
            <section class="space-y-3">
                <h2 class="text-base font-semibold text-foreground">
                    Custom Roles
                </h2>

                <div
                    v-if="customRoles.length === 0"
                    class="rounded-xl border border-dashed border-border bg-card p-6 text-center"
                >
                    <p class="text-sm text-muted-foreground">
                        No custom roles created yet. Create a role to grant
                        branch-level or task-specific permissions.
                    </p>
                </div>

                <div v-else class="grid gap-4 md:grid-cols-2">
                    <div
                        v-for="role in customRoles"
                        :key="role.id"
                        class="flex flex-col justify-between rounded-xl border border-border bg-card p-5"
                    >
                        <div>
                            <div class="flex items-center gap-2">
                                <h3 class="font-semibold text-foreground">
                                    {{ role.name }}
                                </h3>
                                <Badge
                                    :variant="
                                        role.all_branches
                                            ? 'secondary'
                                            : 'outline'
                                    "
                                >
                                    {{
                                        role.all_branches
                                            ? 'All Branches'
                                            : 'Branch-Scoped'
                                    }}
                                </Badge>
                            </div>
                            <p class="mt-1 text-xs text-muted-foreground">
                                {{ role.members_count }} assigned ·
                                {{ role.permissions.length }} permissions
                            </p>
                        </div>

                        <div
                            class="mt-4 flex items-center gap-2 border-t border-border pt-3"
                        >
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                @click="openEditDialog(role)"
                            >
                                <Pencil
                                    class="mr-1.5 h-3.5 w-3.5"
                                    aria-hidden="true"
                                />
                                Edit Permissions
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                class="text-destructive hover:text-destructive"
                                :disabled="role.members_count > 0"
                                @click="deleteTarget = role"
                            >
                                <Trash2
                                    class="mr-1.5 h-3.5 w-3.5"
                                    aria-hidden="true"
                                />
                                Delete
                            </Button>
                        </div>
                    </div>
                </div>
            </section>

            <!-- Member Role Assignments -->
            <section class="rounded-xl border border-border bg-card">
                <div
                    class="flex items-center gap-2 border-b border-border px-5 py-4"
                >
                    <Users
                        class="size-4 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <h2 class="text-base font-semibold text-foreground">
                        Member Role Assignments
                    </h2>
                </div>
                <div class="divide-y divide-border">
                    <div
                        v-for="member in members"
                        :key="member.membership_id"
                        class="flex flex-col gap-3 px-5 py-3 sm:flex-row sm:items-center sm:justify-between"
                    >
                        <div>
                            <p class="font-medium text-foreground">
                                {{ member.name }}
                            </p>
                            <p class="text-xs text-muted-foreground">
                                {{ member.email }} · Current:
                                {{ member.role_name }}
                            </p>
                        </div>
                        <div class="flex items-center gap-2">
                            <select
                                v-model="
                                    memberRoleSelections[member.membership_id]
                                "
                                :aria-label="`Role for ${member.name}`"
                                class="h-9 rounded-md border border-input bg-background px-2.5 text-sm text-foreground"
                            >
                                <option
                                    v-for="role in roles"
                                    :key="role.id"
                                    :value="String(role.id)"
                                >
                                    {{ role.name }}
                                </option>
                            </select>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                :disabled="
                                    assigningMembershipId ===
                                    member.membership_id
                                "
                                @click="assignRoleToMember(member)"
                            >
                                {{
                                    assigningMembershipId ===
                                    member.membership_id
                                        ? 'Saving…'
                                        : 'Assign'
                                }}
                            </Button>
                        </div>
                    </div>
                </div>
            </section>

            <!-- Create / Edit Role Dialog -->
            <Dialog v-model:open="roleDialogOpen">
                <DialogContent class="max-w-2xl">
                    <DialogHeader>
                        <DialogTitle>
                            {{
                                editingRole
                                    ? `Edit Role: ${editingRole.name}`
                                    : 'Create Custom Role'
                            }}
                        </DialogTitle>
                        <DialogDescription>
                            Choose which permissions this role grants and
                            whether members can access all branches or only
                            their assigned chapters.
                        </DialogDescription>
                    </DialogHeader>

                    <form class="space-y-4" @submit.prevent="submitRole">
                        <div class="space-y-2">
                            <Label for="role-name">Role Name</Label>
                            <Input
                                id="role-name"
                                v-model="roleForm.name"
                                type="text"
                                placeholder="e.g. Branch Auditor"
                                required
                            />
                            <InputError :message="roleForm.errors.name" />
                        </div>

                        <label
                            class="flex items-center gap-2.5 rounded-lg border border-border p-3 text-sm"
                        >
                            <input
                                v-model="roleForm.all_branches"
                                type="checkbox"
                                class="size-4 rounded border-input"
                            />
                            <span>
                                Allow access across all organization branches
                                (leave unchecked to scope strictly to assigned
                                branches)
                            </span>
                        </label>

                        <div
                            class="max-h-72 space-y-4 overflow-y-auto rounded-lg border border-border p-4"
                        >
                            <div
                                v-for="group in permission_groups"
                                :key="group.group"
                                class="space-y-2"
                            >
                                <p
                                    class="text-xs font-semibold tracking-wider text-muted-foreground uppercase"
                                >
                                    {{ group.group }}
                                </p>
                                <div class="grid gap-2 sm:grid-cols-2">
                                    <label
                                        v-for="permission in group.permissions"
                                        :key="permission.value"
                                        class="flex items-center gap-2 text-sm"
                                    >
                                        <input
                                            type="checkbox"
                                            :checked="
                                                roleForm.permissions.includes(
                                                    permission.value,
                                                )
                                            "
                                            class="size-4 rounded border-input"
                                            @change="
                                                togglePermission(
                                                    permission.value,
                                                )
                                            "
                                        />
                                        <span>{{ permission.label }}</span>
                                    </label>
                                </div>
                            </div>
                        </div>

                        <InputError :message="roleForm.errors.permissions" />

                        <DialogFooter>
                            <Button
                                type="button"
                                variant="outline"
                                @click="roleDialogOpen = false"
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                :disabled="roleForm.processing"
                            >
                                {{
                                    roleForm.processing
                                        ? 'Saving…'
                                        : editingRole
                                          ? 'Save Changes'
                                          : 'Create Role'
                                }}
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <!-- Delete Confirmation Dialog -->
            <Dialog
                :open="deleteTarget !== null"
                @update:open="
                    (open) => {
                        if (!open) deleteTarget = null;
                    }
                "
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Delete Custom Role</DialogTitle>
                        <DialogDescription>
                            Delete "{{ deleteTarget?.name }}"? Only roles with
                            zero assigned members can be removed.
                        </DialogDescription>
                    </DialogHeader>
                    <DialogFooter>
                        <Button
                            type="button"
                            variant="outline"
                            @click="deleteTarget = null"
                        >
                            Cancel
                        </Button>
                        <Button
                            type="button"
                            variant="destructive"
                            :disabled="deleting"
                            @click="confirmDelete"
                        >
                            {{ deleting ? 'Deleting…' : 'Delete Role' }}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    </AppLayout>
</template>
