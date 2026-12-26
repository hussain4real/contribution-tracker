import { Link } from '@inertiajs/react';
import { Plus, Search, UserPlus, Users } from 'lucide-react';
import { useMemo, useState } from 'react';
import {
    Badge,
    buttonClasses,
    Card,
    EmptyState,
    Input,
    PageHeader,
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
import { formatCurrency, formatDate, getInitials } from '@/lib/utils';

interface MemberRow {
    id: number;
    name: string;
    email: string;
    role: string;
    role_label: string;
    category: string | null;
    family_category_id: number | null;
    category_label: string | null;
    monthly_amount: number | null;
    is_archived: boolean;
    archived_at?: string | null;
    archive_reason?: string | null;
}

interface MembersIndexProps {
    members: MemberRow[];
    archivedMembers: MemberRow[];
    canAddMembers: boolean;
    canManageMembers: boolean;
}

export default function MembersIndex({ members, archivedMembers, canAddMembers, canManageMembers }: MembersIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const [activeTab, setActiveTab] = useState<'active' | 'archived'>('active');
    const [search, setSearch] = useState('');

    const filtered = useMemo(() => {
        const list = activeTab === 'active' ? members : archivedMembers;
        const term = search.trim().toLowerCase();
        if (!term) return list;
        return list.filter(
            (m) =>
                m.name.toLowerCase().includes(term) ||
                m.email.toLowerCase().includes(term) ||
                (m.category_label ?? '').toLowerCase().includes(term) ||
                m.role_label.toLowerCase().includes(term),
        );
    }, [activeTab, members, archivedMembers, search]);

    const roleVariant = (role: string): 'default' | 'info' | 'secondary' => {
        if (role === 'admin') return 'default';
        if (role === 'financial_secretary') return 'info';
        return 'secondary';
    };

    return (
        <AppLayout title="Members">
            <PageHeader
                title="Members"
                description="View active and archived family members, contribution tiers, and assigned roles."
                actions={
                    canAddMembers && (
                        <>
                            <Link
                                href={routes.family.settings.invitations(slug)}
                                className={buttonClasses({ variant: 'outline' })}
                            >
                                <UserPlus className="h-4 w-4" aria-hidden="true" />
                                Invite member
                            </Link>
                            <Link href={routes.family.members.create(slug)} className={buttonClasses()}>
                                <Plus className="h-4 w-4" aria-hidden="true" />
                                Add member
                            </Link>
                        </>
                    )
                }
            />

            <div className="space-y-4">
                <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
                    <Tabs
                        ariaLabel="Member status filter"
                        activeId={activeTab}
                        onChange={(id) => setActiveTab(id as 'active' | 'archived')}
                        tabs={[
                            { id: 'active', label: 'Active', count: members.length },
                            { id: 'archived', label: 'Archived', count: archivedMembers.length },
                        ]}
                    />

                    <div className="relative w-full sm:w-72">
                        <Search
                            className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                            aria-hidden="true"
                        />
                        <Input
                            type="search"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder="Search members..."
                            className="pl-9"
                            aria-label="Search members"
                        />
                    </div>
                </div>

                {filtered.length === 0 ? (
                    <EmptyState
                        icon={<Users className="h-5 w-5" />}
                        title={
                            search
                                ? 'No matching members found'
                                : activeTab === 'archived'
                                  ? 'No archived members'
                                  : 'No active members yet'
                        }
                        description={
                            search
                                ? 'Try a different name, email, or category search.'
                                : activeTab === 'archived'
                                  ? 'Members you archive will appear here with their full history intact.'
                                  : 'Add members directly or send them an invitation link.'
                        }
                        action={
                            !search && activeTab === 'active' && canAddMembers ? (
                                <Link href={routes.family.members.create(slug)} className={buttonClasses()}>
                                    <Plus className="h-4 w-4" aria-hidden="true" />
                                    Add first member
                                </Link>
                            ) : undefined
                        }
                    />
                ) : (
                    <Card className="overflow-hidden">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Member</TableHead>
                                    <TableHead>Role</TableHead>
                                    <TableHead>Category</TableHead>
                                    <TableHead className="text-right">Monthly Due</TableHead>
                                    {activeTab === 'archived' && <TableHead>Archived</TableHead>}
                                    <TableHead className="text-right">Actions</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {filtered.map((member) => (
                                    <TableRow key={member.id}>
                                        <TableCell>
                                            <Link
                                                href={routes.family.members.show(slug, member.id)}
                                                className="flex items-center gap-3 group"
                                            >
                                                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-primary/12 text-xs font-semibold text-primary">
                                                    {getInitials(member.name)}
                                                </span>
                                                <div className="min-w-0">
                                                    <p className="truncate font-medium text-foreground group-hover:text-primary">
                                                        {member.name}
                                                    </p>
                                                    <p className="truncate text-xs text-muted-foreground">
                                                        {member.email}
                                                    </p>
                                                </div>
                                            </Link>
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant={roleVariant(member.role)}>{member.role_label}</Badge>
                                        </TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {member.category_label ?? '—'}
                                        </TableCell>
                                        <TableCell className="text-right font-medium tabular-money">
                                            {member.monthly_amount !== null
                                                ? formatCurrency(member.monthly_amount, currency)
                                                : '—'}
                                        </TableCell>
                                        {activeTab === 'archived' && (
                                            <TableCell>
                                                <div className="text-xs text-muted-foreground">
                                                    <p>{formatDate(member.archived_at)}</p>
                                                    {member.archive_reason && (
                                                        <p className="max-w-[200px] truncate">
                                                            {member.archive_reason}
                                                        </p>
                                                    )}
                                                </div>
                                            </TableCell>
                                        )}
                                        <TableCell className="text-right">
                                            <div className="inline-flex items-center gap-3">
                                                <Link
                                                    href={routes.family.members.show(slug, member.id)}
                                                    className="text-xs font-medium text-primary hover:underline"
                                                >
                                                    View
                                                </Link>
                                                {canManageMembers && !member.is_archived && (
                                                    <Link
                                                        href={routes.family.members.edit(slug, member.id)}
                                                        className="text-xs font-medium text-muted-foreground hover:text-foreground hover:underline"
                                                    >
                                                        Edit
                                                    </Link>
                                                )}
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </Card>
                )}
            </div>
        </AppLayout>
    );
}
