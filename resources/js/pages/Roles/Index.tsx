import { router, useForm } from '@inertiajs/react';
import { Edit2, Plus, Shield, Trash2 } from 'lucide-react';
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
    Input,
    Label,
    PageHeader,
    Select,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Tabs,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';

interface RoleItem {
    id: number;
    name: string;
    slug: string;
    is_system: boolean;
    system_key: string | null;
    all_branches: boolean | null;
    permissions: string[];
    members_count: number;
}

interface PermissionOption {
    value: string;
    label: string;
}

interface PermissionGroup {
    group: string;
    permissions: PermissionOption[];
}

interface MemberItem {
    membership_id: number;
    user_id: number;
    name: string;
    email: string;
    family_role_id: number | null;
    role_name: string;
}

interface RolesIndexProps {
    roles: RoleItem[];
    permission_groups: PermissionGroup[];
    members: MemberItem[];
}

export default function RolesIndex({ roles, permission_groups, members }: RolesIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [activeTab, setActiveTab] = useState<'roles' | 'assignments'>('roles');
    const [showDialog, setShowDialog] = useState(false);
    const [editingRole, setEditingRole] = useState<RoleItem | null>(null);
    const [deletingRole, setDeletingRole] = useState<RoleItem | null>(null);

    const form = useForm<{
        name: string;
        permissions: string[];
        all_branches: boolean;
    }>({
        name: '',
        permissions: [],
        all_branches: false,
    });

    const openCreate = () => {
        setEditingRole(null);
        form.clearErrors();
        form.setData({ name: '', permissions: [], all_branches: false });
        setShowDialog(true);
    };

    const openEdit = (role: RoleItem) => {
        setEditingRole(role);
        form.clearErrors();
        form.setData({
            name: role.name,
            permissions: [...role.permissions],
            all_branches: Boolean(role.all_branches),
        });
        setShowDialog(true);
    };

    const togglePermission = (value: string) => {
        const next = form.data.permissions.includes(value)
            ? form.data.permissions.filter((p) => p !== value)
            : [...form.data.permissions, value];
        form.setData('permissions', next);
    };

    const submitRole = (e: FormEvent) => {
        e.preventDefault();
        const url = editingRole ? routes.family.roles.update(slug, editingRole.id) : routes.family.roles.store(slug);
        const options = {
            preserveScroll: true,
            onSuccess: () => setShowDialog(false),
        };
        if (editingRole) {
            form.put(url, options);
        } else {
            form.post(url, options);
        }
    };

    const assignRole = (membershipId: number, familyRoleId: number) => {
        router.put(
            routes.family.roles.assignMember(slug, membershipId),
            { family_role_id: familyRoleId },
            { preserveScroll: true },
        );
    };

    return (
        <AppLayout title="Roles & Permissions">
            <PageHeader
                title="Roles & permissions"
                description="Review built-in roles, create custom permission sets, and assign roles to family members."
                actions={
                    <Button onClick={openCreate} leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}>
                        New custom role
                    </Button>
                }
            />

            <Tabs
                activeId={activeTab}
                onChange={(id) => setActiveTab(id as 'roles' | 'assignments')}
                className="mb-6"
                tabs={[
                    { id: 'roles', label: 'Roles', count: roles.length },
                    { id: 'assignments', label: 'Member assignments', count: members.length },
                ]}
            />

            {activeTab === 'roles' && (
                <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                    {roles.map((role) => (
                        <Card key={role.id} className="flex flex-col">
                            <CardHeader>
                                <div className="flex items-start justify-between gap-2">
                                    <CardTitle className="flex items-center gap-2 text-base">
                                        <Shield className="h-4 w-4 text-primary" aria-hidden="true" />
                                        {role.name}
                                    </CardTitle>
                                    <Badge variant={role.is_system ? 'secondary' : 'default'}>
                                        {role.is_system ? 'Built-in' : 'Custom'}
                                    </Badge>
                                </div>
                                <CardDescription>
                                    {role.members_count} members · {role.permissions.length} permissions
                                    {role.all_branches ? ' · All branches' : ''}
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="flex flex-1 flex-col justify-between gap-4">
                                <div className="flex flex-wrap gap-1.5">
                                    {role.permissions.slice(0, 6).map((perm) => (
                                        <Badge key={perm} variant="outline" className="text-[11px]">
                                            {perm}
                                        </Badge>
                                    ))}
                                    {role.permissions.length > 6 && (
                                        <Badge variant="secondary" className="text-[11px]">
                                            +{role.permissions.length - 6} more
                                        </Badge>
                                    )}
                                </div>
                                {!role.is_system && (
                                    <div className="flex items-center gap-2 border-t border-border/70 pt-3">
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            onClick={() => openEdit(role)}
                                            leftIcon={<Edit2 className="h-3.5 w-3.5" aria-hidden="true" />}
                                        >
                                            Edit
                                        </Button>
                                        <Button
                                            variant="ghost"
                                            size="sm"
                                            disabled={role.members_count > 0}
                                            onClick={() => setDeletingRole(role)}
                                            aria-label={`Delete ${role.name}`}
                                        >
                                            <Trash2 className="h-3.5 w-3.5 text-destructive" aria-hidden="true" />
                                        </Button>
                                    </div>
                                )}
                            </CardContent>
                        </Card>
                    ))}
                </div>
            )}

            {activeTab === 'assignments' && (
                <Card>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Member</TableHead>
                                <TableHead>Email</TableHead>
                                <TableHead>Current role</TableHead>
                                <TableHead className="w-56">Assign role</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {members.map((m) => (
                                <TableRow key={m.membership_id}>
                                    <TableCell className="font-medium text-foreground">{m.name}</TableCell>
                                    <TableCell className="text-muted-foreground">{m.email}</TableCell>
                                    <TableCell>
                                        <Badge variant="secondary">{m.role_name}</Badge>
                                    </TableCell>
                                    <TableCell>
                                        <Select
                                            value={m.family_role_id ? String(m.family_role_id) : ''}
                                            aria-label={`Role for ${m.name}`}
                                            onChange={(e) => {
                                                const nextId = Number.parseInt(e.target.value, 10);
                                                if (Number.isFinite(nextId) && nextId > 0) {
                                                    assignRole(m.membership_id, nextId);
                                                }
                                            }}
                                        >
                                            {roles.map((r) => (
                                                <option key={r.id} value={r.id}>
                                                    {r.name}
                                                </option>
                                            ))}
                                        </Select>
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </Card>
            )}

            <Dialog
                open={showDialog}
                onClose={() => setShowDialog(false)}
                title={editingRole ? `Edit ${editingRole.name}` : 'Create custom role'}
                description="Choose fine-grained permissions granted to members holding this role."
                size="lg"
            >
                <form onSubmit={submitRole} className="space-y-5">
                    <div className="space-y-1.5">
                        <Label htmlFor="role-name" required>
                            Role name
                        </Label>
                        <Input
                            id="role-name"
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            placeholder="e.g. Auditor or Event Coordinator"
                            maxLength={100}
                            invalid={Boolean(form.errors.name)}
                            required
                        />
                        <InputError message={form.errors.name} />
                    </div>

                    {family?.branches_enabled && (
                        <Checkbox
                            id="role-all-branches"
                            label="Allow access across all branches"
                            description="Otherwise members are scoped to their assigned branches."
                            checked={form.data.all_branches}
                            onChange={(e) => form.setData('all_branches', e.target.checked)}
                        />
                    )}

                    <div className="space-y-4">
                        {permission_groups.map((group) => (
                            <div key={group.group} className="space-y-2 rounded-md border border-border p-3.5">
                                <p className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                    {group.group}
                                </p>
                                <div className="grid gap-2.5 sm:grid-cols-2">
                                    {group.permissions.map((perm) => (
                                        <Checkbox
                                            key={perm.value}
                                            id={`perm-${perm.value}`}
                                            label={perm.label}
                                            checked={form.data.permissions.includes(perm.value)}
                                            onChange={() => togglePermission(perm.value)}
                                        />
                                    ))}
                                </div>
                            </div>
                        ))}
                    </div>
                    <InputError message={form.errors.permissions} />

                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowDialog(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={form.processing}>
                            {editingRole ? 'Save changes' : 'Create role'}
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>

            <ConfirmDialog
                open={deletingRole !== null}
                onClose={() => setDeletingRole(null)}
                onConfirm={() => {
                    if (!deletingRole) return;
                    router.delete(routes.family.roles.destroy(slug, deletingRole.id), {
                        preserveScroll: true,
                        onSuccess: () => setDeletingRole(null),
                    });
                }}
                destructive
                title={deletingRole ? `Delete ${deletingRole.name}?` : 'Delete role?'}
                description="This custom role has no assigned members and will be permanently removed."
                confirmLabel="Delete role"
            />
        </AppLayout>
    );
}
