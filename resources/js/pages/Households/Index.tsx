import { router, useForm } from '@inertiajs/react';
import { Archive, Edit2, Home, Plus, Users } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Checkbox,
    ConfirmDialog,
    Dialog,
    DialogFooter,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Select,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';

interface HouseholdMemberItem {
    id: number;
    name: string;
}

interface HouseholdItem {
    id: number;
    name: string;
    primary_payer_membership_id: number | null;
    primary_payer_name: string | null;
    members: HouseholdMemberItem[];
}

interface MembershipOption {
    id: number;
    name: string;
    household_id: number | null;
    household_name: string | null;
}

interface HouseholdsIndexProps {
    households: HouseholdItem[];
    memberships: MembershipOption[];
    can_manage: boolean;
}

export default function HouseholdsIndex({ households, memberships, can_manage }: HouseholdsIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [showCreate, setShowCreate] = useState(false);
    const [editing, setEditing] = useState<HouseholdItem | null>(null);
    const [syncing, setSyncing] = useState<HouseholdItem | null>(null);
    const [archiving, setArchiving] = useState<HouseholdItem | null>(null);

    const createForm = useForm({ name: '', primary_payer_membership_id: '' });
    const editForm = useForm({ name: '', primary_payer_membership_id: '' });
    const syncForm = useForm<{ membership_ids: number[] }>({ membership_ids: [] });

    const submitCreate = (e: FormEvent) => {
        e.preventDefault();
        createForm.transform((data) => ({
            name: data.name,
            primary_payer_membership_id: data.primary_payer_membership_id
                ? Number(data.primary_payer_membership_id)
                : null,
        }));
        createForm.post(routes.family.households.store(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowCreate(false);
                createForm.reset();
            },
        });
    };

    const openEdit = (h: HouseholdItem) => {
        editForm.clearErrors();
        editForm.setData({
            name: h.name,
            primary_payer_membership_id: h.primary_payer_membership_id ? String(h.primary_payer_membership_id) : '',
        });
        setEditing(h);
    };

    const submitEdit = (e: FormEvent) => {
        e.preventDefault();
        if (!editing) return;
        editForm.transform((data) => ({
            name: data.name,
            primary_payer_membership_id: data.primary_payer_membership_id
                ? Number(data.primary_payer_membership_id)
                : null,
        }));
        editForm.put(routes.family.households.update(slug, editing.id), {
            preserveScroll: true,
            onSuccess: () => setEditing(null),
        });
    };

    const openSync = (h: HouseholdItem) => {
        syncForm.clearErrors();
        syncForm.setData({ membership_ids: h.members.map((m) => m.id) });
        setSyncing(h);
    };

    const toggleMember = (id: number) => {
        const next = syncForm.data.membership_ids.includes(id)
            ? syncForm.data.membership_ids.filter((mid) => mid !== id)
            : [...syncForm.data.membership_ids, id];
        syncForm.setData('membership_ids', next);
    };

    const submitSync = (e: FormEvent) => {
        e.preventDefault();
        if (!syncing) return;
        syncForm.put(routes.family.households.syncMembers(slug, syncing.id), {
            preserveScroll: true,
            onSuccess: () => setSyncing(null),
        });
    };

    const confirmArchive = () => {
        if (!archiving) return;
        router.post(
            routes.family.households.archive(slug, archiving.id),
            {},
            {
                preserveScroll: true,
                onSuccess: () => setArchiving(null),
            },
        );
    };

    return (
        <AppLayout title="Households">
            <PageHeader
                title="Households"
                description="Group related members into households with an optional primary payer for campaigns and tracking."
                actions={
                    can_manage && (
                        <Button
                            onClick={() => {
                                createForm.reset();
                                createForm.clearErrors();
                                setShowCreate(true);
                            }}
                            leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        >
                            New household
                        </Button>
                    )
                }
            />

            {households.length === 0 ? (
                <EmptyState
                    icon={<Home className="h-5 w-5" aria-hidden="true" />}
                    title="No households yet"
                    description="Create households to organize family branches, nuclear units, or shared-payer groups."
                    action={can_manage && <Button onClick={() => setShowCreate(true)}>Create first household</Button>}
                />
            ) : (
                <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                    {households.map((h) => (
                        <Card key={h.id} className="flex flex-col">
                            <CardHeader>
                                <div className="flex items-start justify-between gap-2">
                                    <CardTitle className="text-base">{h.name}</CardTitle>
                                    <Badge variant="outline">{h.members.length} members</Badge>
                                </div>
                                <CardDescription>
                                    Primary payer:{' '}
                                    <span className="font-medium text-foreground">
                                        {h.primary_payer_name ?? 'Not assigned'}
                                    </span>
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="flex flex-1 flex-col justify-between gap-4">
                                <div className="flex flex-wrap gap-1.5">
                                    {h.members.length === 0 ? (
                                        <span className="text-xs text-muted-foreground">No members assigned.</span>
                                    ) : (
                                        h.members.map((m) => (
                                            <Badge key={m.id} variant="secondary">
                                                {m.name}
                                            </Badge>
                                        ))
                                    )}
                                </div>
                                {can_manage && (
                                    <div className="flex flex-wrap items-center gap-2 border-t border-border/70 pt-3">
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            onClick={() => openSync(h)}
                                            leftIcon={<Users className="h-3.5 w-3.5" aria-hidden="true" />}
                                        >
                                            Members
                                        </Button>
                                        <Button
                                            variant="ghost"
                                            size="sm"
                                            onClick={() => openEdit(h)}
                                            leftIcon={<Edit2 className="h-3.5 w-3.5" aria-hidden="true" />}
                                        >
                                            Edit
                                        </Button>
                                        <Button
                                            variant="ghost"
                                            size="sm"
                                            onClick={() => setArchiving(h)}
                                            aria-label={`Archive ${h.name}`}
                                        >
                                            <Archive className="h-3.5 w-3.5 text-destructive" aria-hidden="true" />
                                        </Button>
                                    </div>
                                )}
                            </CardContent>
                        </Card>
                    ))}
                </div>
            )}

            {/* Create Dialog */}
            <Dialog open={showCreate} onClose={() => setShowCreate(false)} title="Create household" size="sm">
                <form onSubmit={submitCreate} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="hh-create-name" required>
                            Household name
                        </Label>
                        <Input
                            id="hh-create-name"
                            value={createForm.data.name}
                            onChange={(e) => createForm.setData('name', e.target.value)}
                            placeholder="e.g. The Adeyemi Household"
                            invalid={Boolean(createForm.errors.name)}
                            required
                        />
                        <InputError message={createForm.errors.name} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="hh-create-payer">Primary payer (optional)</Label>
                        <Select
                            id="hh-create-payer"
                            value={createForm.data.primary_payer_membership_id}
                            onChange={(e) => createForm.setData('primary_payer_membership_id', e.target.value)}
                        >
                            <option value="">None</option>
                            {memberships
                                .filter((m) => m.household_id === null)
                                .map((m) => (
                                    <option key={m.id} value={m.id}>
                                        {m.name}
                                    </option>
                                ))}
                        </Select>
                        <InputError message={createForm.errors.primary_payer_membership_id} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCreate(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={createForm.processing}>
                            Create household
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Edit Dialog */}
            <Dialog
                open={editing !== null}
                onClose={() => setEditing(null)}
                title={editing ? `Edit ${editing.name}` : 'Edit household'}
                size="sm"
            >
                <form onSubmit={submitEdit} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="hh-edit-name" required>
                            Household name
                        </Label>
                        <Input
                            id="hh-edit-name"
                            value={editForm.data.name}
                            onChange={(e) => editForm.setData('name', e.target.value)}
                            invalid={Boolean(editForm.errors.name)}
                            required
                        />
                        <InputError message={editForm.errors.name} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="hh-edit-payer">Primary payer</Label>
                        <Select
                            id="hh-edit-payer"
                            value={editForm.data.primary_payer_membership_id}
                            onChange={(e) => editForm.setData('primary_payer_membership_id', e.target.value)}
                        >
                            <option value="">None</option>
                            {memberships
                                .filter((m) => m.household_id === null || m.household_id === editing?.id)
                                .map((m) => (
                                    <option key={m.id} value={m.id}>
                                        {m.name}
                                    </option>
                                ))}
                        </Select>
                        <InputError message={editForm.errors.primary_payer_membership_id} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setEditing(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={editForm.processing}>
                            Save changes
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Sync Members Dialog */}
            <Dialog
                open={syncing !== null}
                onClose={() => setSyncing(null)}
                title={syncing ? `Manage members — ${syncing.name}` : 'Manage members'}
                description="Select members belonging to this household. Each member may belong to one household."
            >
                <form onSubmit={submitSync} className="space-y-4">
                    <div className="max-h-72 space-y-2 overflow-y-auto rounded-md border border-border p-3">
                        {memberships.map((m) => {
                            const inOther = m.household_id !== null && m.household_id !== syncing?.id;
                            return (
                                <Checkbox
                                    key={m.id}
                                    id={`hh-mem-${m.id}`}
                                    label={m.name}
                                    description={inOther ? `Currently in ${m.household_name}` : undefined}
                                    disabled={inOther}
                                    checked={syncForm.data.membership_ids.includes(m.id)}
                                    onChange={() => toggleMember(m.id)}
                                />
                            );
                        })}
                    </div>
                    <InputError message={syncForm.errors.membership_ids} />
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setSyncing(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={syncForm.processing}>
                            Save members
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            <ConfirmDialog
                open={archiving !== null}
                onClose={() => setArchiving(null)}
                onConfirm={confirmArchive}
                destructive
                title={archiving ? `Archive ${archiving.name}?` : 'Archive household?'}
                description="All members will be detached from this household. Historical contributions and payments remain unaffected."
                confirmLabel="Archive household"
            />
        </AppLayout>
    );
}
