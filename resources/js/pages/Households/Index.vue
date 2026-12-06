<script setup lang="ts">
import {
    archive,
    index,
    store,
    syncMembers,
    update,
} from '@/actions/App/Http/Controllers/HouseholdController';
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
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import { Head, router, useForm } from '@inertiajs/vue3';
import { Archive, Home, Pencil, Plus, Users } from '@lucide/vue';
import { computed, ref } from 'vue';

interface HouseholdMember {
    id: number;
    name: string;
}

interface HouseholdItem {
    id: number;
    name: string;
    primary_payer_membership_id: number | null;
    primary_payer_name: string | null;
    members: HouseholdMember[];
}

interface MembershipOption {
    id: number;
    name: string;
    household_id: number | null;
    household_name: string | null;
}

const props = defineProps<{
    households: HouseholdItem[];
    memberships: MembershipOption[];
    can_manage: boolean;
}>();

const assignedCount = computed(
    () => props.memberships.filter((m) => m.household_id !== null).length,
);
const unassignedCount = computed(
    () => props.memberships.filter((m) => m.household_id === null).length,
);

const editDialogOpen = ref(false);
const editingHousehold = ref<HouseholdItem | null>(null);
const householdForm = useForm<{
    name: string;
    primary_payer_membership_id: string;
}>({
    name: '',
    primary_payer_membership_id: '',
});

const membersDialogOpen = ref(false);
const managingHousehold = ref<HouseholdItem | null>(null);
const membersForm = useForm<{
    membership_ids: number[];
}>({
    membership_ids: [],
});

const archiveTarget = ref<HouseholdItem | null>(null);
const archiving = ref(false);

function openCreateDialog(): void {
    householdForm.clearErrors();
    editingHousehold.value = null;
    householdForm.name = '';
    householdForm.primary_payer_membership_id = '';
    editDialogOpen.value = true;
}

function openEditDialog(household: HouseholdItem): void {
    householdForm.clearErrors();
    editingHousehold.value = household;
    householdForm.name = household.name;
    householdForm.primary_payer_membership_id =
        household.primary_payer_membership_id !== null
            ? String(household.primary_payer_membership_id)
            : '';
    editDialogOpen.value = true;
}

function submitHousehold(): void {
    householdForm
        .transform((data) => ({
            name: data.name.trim(),
            primary_payer_membership_id:
                data.primary_payer_membership_id !== ''
                    ? Number(data.primary_payer_membership_id)
                    : null,
        }))
        [editingHousehold.value ? 'put' : 'post'](
            editingHousehold.value
                ? update({ household: editingHousehold.value.id }).url
                : store().url,
            {
                preserveScroll: true,
                onSuccess: () => {
                    editDialogOpen.value = false;
                    householdForm.reset();
                },
            },
        );
}

function openMembersDialog(household: HouseholdItem): void {
    membersForm.clearErrors();
    managingHousehold.value = household;
    membersForm.membership_ids = household.members.map((m) => m.id);
    membersDialogOpen.value = true;
}

function toggleMembershipSelection(membershipId: number): void {
    const idx = membersForm.membership_ids.indexOf(membershipId);
    if (idx === -1) {
        membersForm.membership_ids.push(membershipId);
    } else {
        membersForm.membership_ids.splice(idx, 1);
    }
}

function submitMembers(): void {
    if (!managingHousehold.value) {
        return;
    }

    membersForm.put(
        syncMembers({ household: managingHousehold.value.id }).url,
        {
            preserveScroll: true,
            onSuccess: () => {
                membersDialogOpen.value = false;
            },
        },
    );
}

function confirmArchive(): void {
    if (!archiveTarget.value || archiving.value) {
        return;
    }

    archiving.value = true;
    router.post(
        archive({ household: archiveTarget.value.id }).url,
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
    <div>
        <Head title="Households" />

        <AppLayout :breadcrumbs="[{ title: 'Households', href: index().url }]">
            <main class="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-8">
                <header
                    class="flex flex-wrap items-start justify-between gap-4"
                >
                    <div>
                        <h1 class="text-3xl font-semibold tracking-tight">
                            Households
                        </h1>
                        <p class="mt-2 text-muted-foreground">
                            Group family members into households with a
                            designated primary payer for special campaigns.
                        </p>
                    </div>
                    <Button v-if="can_manage" @click="openCreateDialog">
                        <Plus class="size-4" aria-hidden="true" />
                        New household
                    </Button>
                </header>

                <section
                    aria-label="Household summary"
                    class="grid gap-4 sm:grid-cols-3"
                >
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Active households
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ households.length }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Assigned members
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ assignedCount }}
                        </p>
                    </div>
                    <div class="rounded-xl border bg-card p-5">
                        <p class="text-sm text-muted-foreground">
                            Unassigned members
                        </p>
                        <p
                            class="mt-2 text-2xl font-semibold tracking-tight tabular-nums"
                        >
                            {{ unassignedCount }}
                        </p>
                    </div>
                </section>

                <section
                    v-if="households.length === 0"
                    class="rounded-xl border border-dashed p-10 text-center"
                >
                    <Home
                        class="mx-auto mb-4 size-9 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <h2 class="font-semibold">No households configured yet</h2>
                    <p class="mt-2 text-sm text-muted-foreground">
                        {{
                            can_manage
                                ? 'Create households to group related members under a single billing contact for campaigns.'
                                : 'A family officer can organize members into households.'
                        }}
                    </p>
                </section>

                <div v-else class="grid gap-5 md:grid-cols-2">
                    <article
                        v-for="household in households"
                        :key="household.id"
                        class="flex flex-col justify-between gap-5 rounded-xl border bg-card p-5"
                    >
                        <div class="space-y-4">
                            <div class="flex items-start justify-between gap-3">
                                <div>
                                    <h2 class="text-lg font-semibold">
                                        {{ household.name }}
                                    </h2>
                                    <p
                                        class="mt-1 text-sm text-muted-foreground"
                                    >
                                        Primary payer:
                                        <span
                                            class="font-medium text-foreground"
                                        >
                                            {{
                                                household.primary_payer_name ??
                                                'Not assigned'
                                            }}
                                        </span>
                                    </p>
                                </div>
                                <span
                                    class="rounded-full bg-muted px-3 py-1 text-xs font-medium tabular-nums"
                                >
                                    {{ household.members.length }}
                                    {{
                                        household.members.length === 1
                                            ? 'member'
                                            : 'members'
                                    }}
                                </span>
                            </div>

                            <div
                                v-if="household.members.length > 0"
                                class="flex flex-wrap gap-2"
                            >
                                <span
                                    v-for="member in household.members"
                                    :key="member.id"
                                    class="inline-flex items-center rounded-md border bg-muted/40 px-2.5 py-1 text-xs font-medium"
                                >
                                    {{ member.name }}
                                </span>
                            </div>
                            <p
                                v-else
                                class="text-sm text-muted-foreground italic"
                            >
                                No members assigned to this household yet.
                            </p>
                        </div>

                        <div
                            v-if="can_manage"
                            class="flex flex-wrap items-center gap-2 border-t pt-4"
                        >
                            <Button
                                variant="outline"
                                size="sm"
                                @click="openMembersDialog(household)"
                            >
                                <Users class="size-4" aria-hidden="true" />
                                Manage members
                            </Button>
                            <Button
                                variant="ghost"
                                size="sm"
                                @click="openEditDialog(household)"
                            >
                                <Pencil class="size-4" aria-hidden="true" />
                                Edit
                            </Button>
                            <Button
                                variant="ghost"
                                size="sm"
                                class="text-destructive hover:text-destructive"
                                @click="archiveTarget = household"
                            >
                                <Archive class="size-4" aria-hidden="true" />
                                Archive
                            </Button>
                        </div>
                    </article>
                </div>
            </main>

            <Dialog v-model:open="editDialogOpen">
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            {{
                                editingHousehold
                                    ? 'Edit household'
                                    : 'Create household'
                            }}
                        </DialogTitle>
                        <DialogDescription>
                            Name the household and optionally choose its primary
                            payer for campaign receipts.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitHousehold">
                        <div class="space-y-2">
                            <Label for="household-name">Household name</Label>
                            <Input
                                id="household-name"
                                v-model="householdForm.name"
                                type="text"
                                required
                                placeholder="e.g. Bala Household"
                            />
                            <InputError :message="householdForm.errors.name" />
                        </div>

                        <div class="space-y-2">
                            <Label for="household-primary-payer">
                                Primary payer
                            </Label>
                            <select
                                id="household-primary-payer"
                                v-model="
                                    householdForm.primary_payer_membership_id
                                "
                                class="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                            >
                                <option value="">None selected</option>
                                <option
                                    v-for="m in memberships"
                                    :key="m.id"
                                    :value="String(m.id)"
                                >
                                    {{ m.name }}
                                </option>
                            </select>
                            <InputError
                                :message="
                                    householdForm.errors
                                        .primary_payer_membership_id
                                "
                            />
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
                                :disabled="householdForm.processing"
                            >
                                {{
                                    editingHousehold
                                        ? 'Save changes'
                                        : 'Create household'
                                }}
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog v-model:open="membersDialogOpen">
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            Manage members — {{ managingHousehold?.name }}
                        </DialogTitle>
                        <DialogDescription>
                            Select the family members belonging to this
                            household. A member can belong to one active
                            household at a time.
                        </DialogDescription>
                    </DialogHeader>
                    <form class="space-y-4" @submit.prevent="submitMembers">
                        <div class="max-h-72 space-y-2 overflow-y-auto pr-1">
                            <label
                                v-for="member in memberships"
                                :key="member.id"
                                class="flex cursor-pointer items-center justify-between gap-3 rounded-lg border px-3 py-2.5 text-sm transition hover:bg-muted/40"
                            >
                                <span class="flex items-center gap-3">
                                    <input
                                        type="checkbox"
                                        :checked="
                                            membersForm.membership_ids.includes(
                                                member.id,
                                            )
                                        "
                                        class="size-4 rounded border-input"
                                        @change="
                                            toggleMembershipSelection(member.id)
                                        "
                                    />
                                    <span class="font-medium">
                                        {{ member.name }}
                                    </span>
                                </span>
                                <span
                                    v-if="
                                        member.household_name &&
                                        member.household_id !==
                                            managingHousehold?.id
                                    "
                                    class="text-xs text-muted-foreground"
                                >
                                    In {{ member.household_name }}
                                </span>
                            </label>
                        </div>
                        <InputError
                            :message="membersForm.errors.membership_ids"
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
                                Save members
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog
                :open="archiveTarget !== null"
                @update:open="(val) => !val && (archiveTarget = null)"
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            Archive {{ archiveTarget?.name }}?
                        </DialogTitle>
                        <DialogDescription>
                            Archiving removes this household from active billing
                            selection while preserving existing campaign
                            records.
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
                            variant="destructive"
                            :disabled="archiving"
                            @click="confirmArchive"
                        >
                            Archive household
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </AppLayout>
    </div>
</template>
