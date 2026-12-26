import { router, useForm } from '@inertiajs/react';
import { Archive, Edit2, GitBranch, Plus, Users } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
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
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';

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

interface MemberItem {
    membership_id: number;
    user_id: number;
    name: string;
    email: string;
    primary_branch_id: number | null;
    primary_branch_name: string | null;
}

interface BranchesIndexProps {
    branches_enabled: boolean;
    branches_list: BranchItem[];
    members: MemberItem[];
}

export default function BranchesIndex({ branches_enabled, branches_list, members }: BranchesIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [showCreate, setShowCreate] = useState(false);
    const [editing, setEditing] = useState<BranchItem | null>(null);
    const [syncing, setSyncing] = useState<BranchItem | null>(null);
    const [archiving, setArchiving] = useState<BranchItem | null>(null);

    const createForm = useForm({ name: '', code: '' });
    const editForm = useForm({ name: '', code: '' });
    const syncForm = useForm<{
        member_user_ids: number[];
        officer_user_ids: number[];
        make_primary: boolean;
    }>({
        member_user_ids: [],
        officer_user_ids: [],
        make_primary: true,
    });

    const submitCreate = (e: FormEvent) => {
        e.preventDefault();
        createForm.transform((data) => ({
            name: data.name,
            code: data.code || null,
        }));
        createForm.post(routes.family.branches.store(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowCreate(false);
                createForm.reset();
            },
        });
    };

    const openEdit = (branch: BranchItem) => {
        editForm.clearErrors();
        editForm.setData({ name: branch.name, code: branch.code ?? '' });
        setEditing(branch);
    };

    const submitEdit = (e: FormEvent) => {
        e.preventDefault();
        if (!editing) return;
        editForm.transform((data) => ({
            name: data.name,
            code: data.code || null,
        }));
        editForm.put(routes.family.branches.update(slug, editing.id), {
            preserveScroll: true,
            onSuccess: () => setEditing(null),
        });
    };

    const openSync = (branch: BranchItem) => {
        syncForm.clearErrors();
        syncForm.setData({
            member_user_ids: [...branch.member_user_ids],
            officer_user_ids: [...branch.officer_user_ids],
            make_primary: false,
        });
        setSyncing(branch);
    };

    const toggleId = (field: 'member_user_ids' | 'officer_user_ids', userId: number) => {
        const current = syncForm.data[field];
        const next = current.includes(userId) ? current.filter((id) => id !== userId) : [...current, userId];
        syncForm.setData(field, next);
    };

    const submitSync = (e: FormEvent) => {
        e.preventDefault();
        if (!syncing) return;
        syncForm.post(routes.family.branches.syncMembers(slug, syncing.id), {
            preserveScroll: true,
            onSuccess: () => setSyncing(null),
        });
    };

    return (
        <AppLayout title="Branches">
            <PageHeader
                title="Branches"
                description="Manage regional chapters or units with scoped member assignments and branch officers."
                actions={
                    <div className="flex flex-wrap items-center gap-2">
                        {!branches_enabled && (
                            <Button
                                variant="outline"
                                onClick={() =>
                                    router.post(routes.family.branches.enable(slug), {}, { preserveScroll: true })
                                }
                            >
                                Enable multi-branch mode
                            </Button>
                        )}
                        <Button
                            onClick={() => {
                                createForm.reset();
                                createForm.clearErrors();
                                setShowCreate(true);
                            }}
                            leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        >
                            New branch
                        </Button>
                    </div>
                }
            />

            {!branches_enabled && (
                <Alert variant="info" className="mb-6">
                    Multi-branch mode is not enabled yet. Enabling it creates a Head Office branch and assigns all
                    existing active members there automatically.
                </Alert>
            )}

            {branches_list.length === 0 ? (
                <EmptyState
                    icon={<GitBranch className="h-5 w-5" aria-hidden="true" />}
                    title="No branches configured"
                    description="Enable multi-branch mode or create your first chapter to organize members by location."
                    action={
                        <Button onClick={() => router.post(routes.family.branches.enable(slug))}>
                            Enable multi-branch mode
                        </Button>
                    }
                />
            ) : (
                <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                    {branches_list.map((branch) => {
                        const isArchived = branch.archived_at !== null;
                        return (
                            <Card key={branch.id} className={isArchived ? 'opacity-70' : undefined}>
                                <CardHeader>
                                    <div className="flex items-start justify-between gap-2">
                                        <CardTitle className="text-base">{branch.name}</CardTitle>
                                        <div className="flex items-center gap-1.5">
                                            {branch.code && (
                                                <Badge variant="outline" className="font-mono">
                                                    {branch.code}
                                                </Badge>
                                            )}
                                            {branch.is_head_office && <Badge variant="default">HQ</Badge>}
                                            {isArchived && <Badge variant="secondary">Archived</Badge>}
                                        </div>
                                    </div>
                                    <CardDescription>
                                        {branch.members_count} primary members · {branch.officer_user_ids.length}{' '}
                                        officers
                                    </CardDescription>
                                </CardHeader>
                                {!isArchived && (
                                    <CardContent>
                                        <div className="flex flex-wrap items-center gap-2 border-t border-border/70 pt-3">
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                onClick={() => openSync(branch)}
                                                leftIcon={<Users className="h-3.5 w-3.5" aria-hidden="true" />}
                                            >
                                                Assignments
                                            </Button>
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                onClick={() => openEdit(branch)}
                                                leftIcon={<Edit2 className="h-3.5 w-3.5" aria-hidden="true" />}
                                            >
                                                Edit
                                            </Button>
                                            {!branch.is_head_office && (
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    onClick={() => setArchiving(branch)}
                                                    aria-label={`Archive ${branch.name}`}
                                                >
                                                    <Archive
                                                        className="h-3.5 w-3.5 text-destructive"
                                                        aria-hidden="true"
                                                    />
                                                </Button>
                                            )}
                                        </div>
                                    </CardContent>
                                )}
                            </Card>
                        );
                    })}
                </div>
            )}

            {/* Create Branch Dialog */}
            <Dialog open={showCreate} onClose={() => setShowCreate(false)} title="Create branch" size="sm">
                <form onSubmit={submitCreate} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="br-name" required>
                            Branch name
                        </Label>
                        <Input
                            id="br-name"
                            value={createForm.data.name}
                            onChange={(e) => createForm.setData('name', e.target.value)}
                            placeholder="e.g. Lagos Chapter"
                            invalid={Boolean(createForm.errors.name)}
                            required
                        />
                        <InputError message={createForm.errors.name} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="br-code">Short code (optional)</Label>
                        <Input
                            id="br-code"
                            value={createForm.data.code}
                            onChange={(e) => createForm.setData('code', e.target.value.toUpperCase())}
                            placeholder="e.g. LOS"
                            maxLength={32}
                            invalid={Boolean(createForm.errors.code)}
                        />
                        <InputError message={createForm.errors.code} />
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCreate(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={createForm.processing}>
                            Create branch
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            {/* Edit Branch Dialog */}
            <Dialog
                open={editing !== null}
                onClose={() => setEditing(null)}
                title={editing ? `Edit ${editing.name}` : 'Edit branch'}
                size="sm"
            >
                <form onSubmit={submitEdit} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="br-edit-name" required>
                            Branch name
                        </Label>
                        <Input
                            id="br-edit-name"
                            value={editForm.data.name}
                            onChange={(e) => editForm.setData('name', e.target.value)}
                            invalid={Boolean(editForm.errors.name)}
                            required
                        />
                        <InputError message={editForm.errors.name} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="br-edit-code">Short code</Label>
                        <Input
                            id="br-edit-code"
                            value={editForm.data.code}
                            onChange={(e) => editForm.setData('code', e.target.value.toUpperCase())}
                            maxLength={32}
                        />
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

            {/* Sync Members & Officers Dialog */}
            <Dialog
                open={syncing !== null}
                onClose={() => setSyncing(null)}
                title={syncing ? `Assign members — ${syncing.name}` : 'Assign members'}
                description="Choose which members belong to this branch and who serves as a branch officer."
                size="lg"
            >
                <form onSubmit={submitSync} className="space-y-4">
                    <Checkbox
                        id="br-make-primary"
                        label="Set as primary branch for selected members"
                        checked={syncForm.data.make_primary}
                        onChange={(e) => syncForm.setData('make_primary', e.target.checked)}
                    />
                    <div className="max-h-80 divide-y divide-border/70 overflow-y-auto rounded-md border border-border">
                        {members.map((m) => (
                            <div
                                key={m.user_id}
                                className="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5"
                            >
                                <div className="min-w-0">
                                    <p className="truncate text-sm font-medium text-foreground">{m.name}</p>
                                    <p className="truncate text-xs text-muted-foreground">
                                        {m.primary_branch_name ? `Primary: ${m.primary_branch_name}` : m.email}
                                    </p>
                                </div>
                                <div className="flex items-center gap-4">
                                    <Checkbox
                                        id={`br-mem-${m.user_id}`}
                                        label="Member"
                                        checked={syncForm.data.member_user_ids.includes(m.user_id)}
                                        onChange={() => toggleId('member_user_ids', m.user_id)}
                                    />
                                    <Checkbox
                                        id={`br-off-${m.user_id}`}
                                        label="Officer"
                                        checked={syncForm.data.officer_user_ids.includes(m.user_id)}
                                        onChange={() => toggleId('officer_user_ids', m.user_id)}
                                    />
                                </div>
                            </div>
                        ))}
                    </div>
                    <DialogFooter>
                        <Button variant="outline" onClick={() => setSyncing(null)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={syncForm.processing}>
                            Save assignments
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            <ConfirmDialog
                open={archiving !== null}
                onClose={() => setArchiving(null)}
                onConfirm={() => {
                    if (!archiving) return;
                    router.post(
                        routes.family.branches.archive(slug, archiving.id),
                        {},
                        { preserveScroll: true, onSuccess: () => setArchiving(null) },
                    );
                }}
                destructive
                title={archiving ? `Archive ${archiving.name}?` : 'Archive branch?'}
                description="Archived branches keep historical records intact but stop accepting new member assignments."
                confirmLabel="Archive branch"
            />
        </AppLayout>
    );
}
