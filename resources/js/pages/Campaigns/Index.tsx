import { Link, useForm } from '@inertiajs/react';
import { ArrowRight, Megaphone, Plus } from 'lucide-react';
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
    Dialog,
    DialogFooter,
    EmptyState,
    Input,
    Label,
    PageHeader,
    Select,
    Textarea,
    type BadgeVariant,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency, formatDate } from '@/lib/utils';

interface OptionItem {
    value: string;
    label: string;
}

interface EntityOption {
    id: number;
    name: string;
}

interface CampaignItem {
    id: number;
    name: string;
    description: string | null;
    status: string;
    status_label: string;
    schedule_type: string;
    schedule_label: string;
    assignment_scope: string;
    assignment_label: string;
    target_amount: number | null;
    amount_per_obligation: number;
    installment_count: number;
    starts_on: string;
    due_date: string;
    obligations_count: number;
    expected_total: number;
    collected_total: number;
    completion_rate: number;
}

interface CampaignsIndexProps {
    campaigns: CampaignItem[];
    can_manage: boolean;
    categories: EntityOption[];
    memberships: EntityOption[];
    households: EntityOption[];
    scopes: OptionItem[];
    schedule_types: OptionItem[];
    idempotencyKey: string;
}

function statusBadgeVariant(status: string): BadgeVariant {
    switch (status) {
        case 'active':
            return 'success';
        case 'closed':
            return 'info';
        case 'cancelled':
            return 'destructive';
        default:
            return 'secondary';
    }
}

export default function CampaignsIndex({
    campaigns,
    can_manage,
    categories,
    memberships,
    households,
    scopes,
    schedule_types,
    idempotencyKey,
}: CampaignsIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const today = new Date().toISOString().slice(0, 10);

    const [showCreate, setShowCreate] = useState(false);

    const form = useForm({
        name: '',
        description: '',
        schedule_type: schedule_types[0]?.value ?? 'one_time',
        assignment_scope: scopes[0]?.value ?? 'all_active_members',
        target_amount: '',
        amount_per_obligation: '',
        installment_count: '2',
        installment_interval: 'monthly',
        starts_on: today,
        due_date: today,
        category_ids: [] as number[],
        membership_ids: [] as number[],
        household_ids: [] as number[],
        idempotency_key: idempotencyKey,
    });

    const toggleId = (field: 'category_ids' | 'membership_ids' | 'household_ids', id: number) => {
        const current = form.data[field];
        form.setData(field, current.includes(id) ? current.filter((x) => x !== id) : [...current, id]);
    };

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.transform((data) => ({
            name: data.name,
            description: data.description || null,
            schedule_type: data.schedule_type,
            assignment_scope: data.assignment_scope,
            target_amount: data.target_amount ? Number.parseInt(data.target_amount, 10) : null,
            amount_per_obligation: Number.parseInt(data.amount_per_obligation, 10) || 0,
            installment_count:
                data.schedule_type === 'installment' ? Number.parseInt(data.installment_count, 10) || 2 : null,
            installment_interval: data.schedule_type === 'installment' ? data.installment_interval : null,
            starts_on: data.starts_on,
            due_date: data.due_date,
            category_ids: data.category_ids,
            membership_ids: data.membership_ids,
            household_ids: data.household_ids,
            idempotency_key: data.idempotency_key,
        }));
        form.post(routes.family.campaigns.store(slug), {
            onSuccess: () => setShowCreate(false),
        });
    };

    return (
        <AppLayout title="Campaigns">
            <PageHeader
                title="Special campaigns"
                description="Organize one-time levies, event fundraisers, and installment drives alongside monthly contributions."
                actions={
                    can_manage && (
                        <Button
                            onClick={() => {
                                form.clearErrors();
                                setShowCreate(true);
                            }}
                            leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        >
                            New campaign
                        </Button>
                    )
                }
            />

            {campaigns.length === 0 ? (
                <EmptyState
                    icon={<Megaphone className="h-5 w-5" aria-hidden="true" />}
                    title="No campaigns yet"
                    description="Launch a campaign draft for a special project, burial levy, reunion, or emergency fund drive."
                    action={can_manage && <Button onClick={() => setShowCreate(true)}>Create first campaign</Button>}
                />
            ) : (
                <div className="grid gap-4 md:grid-cols-2">
                    {campaigns.map((c) => (
                        <Card key={c.id} className="flex flex-col">
                            <CardHeader>
                                <div className="flex items-start justify-between gap-2">
                                    <div className="min-w-0">
                                        <CardTitle className="truncate text-lg">{c.name}</CardTitle>
                                        <CardDescription className="mt-1">
                                            {c.schedule_label} · {c.assignment_label}
                                        </CardDescription>
                                    </div>
                                    <Badge variant={statusBadgeVariant(c.status)}>{c.status_label}</Badge>
                                </div>
                            </CardHeader>
                            <CardContent className="flex flex-1 flex-col justify-between gap-4">
                                <div className="space-y-3">
                                    {c.description && (
                                        <p className="line-clamp-2 text-sm text-muted-foreground">{c.description}</p>
                                    )}

                                    <div className="space-y-1.5">
                                        <div className="flex items-center justify-between text-xs tabular-money">
                                            <span className="text-muted-foreground">
                                                Collected:{' '}
                                                <span className="font-semibold text-foreground">
                                                    {formatCurrency(c.collected_total, currency)}
                                                </span>{' '}
                                                of {formatCurrency(c.expected_total, currency)}
                                            </span>
                                            <span className="font-semibold text-primary">
                                                {c.completion_rate.toFixed(1)}%
                                            </span>
                                        </div>
                                        <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
                                            <div
                                                className="h-full rounded-full bg-primary transition-all"
                                                style={{ width: `${Math.min(100, c.completion_rate)}%` }}
                                            />
                                        </div>
                                    </div>

                                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
                                        <span>
                                            {formatCurrency(c.amount_per_obligation, currency)} / obligation ·{' '}
                                            {c.obligations_count} obligations
                                        </span>
                                        <span>Due {formatDate(c.due_date)}</span>
                                    </div>
                                </div>

                                <div className="border-t border-border/70 pt-3">
                                    <Link
                                        href={routes.family.campaigns.show(slug, c.id)}
                                        className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
                                    >
                                        <span>View campaign</span>
                                        <ArrowRight className="h-4 w-4" aria-hidden="true" />
                                    </Link>
                                </div>
                            </CardContent>
                        </Card>
                    ))}
                </div>
            )}

            <Dialog
                open={showCreate}
                onClose={() => setShowCreate(false)}
                title="Create campaign draft"
                description="Drafts generate obligations only after you review and activate the campaign."
                size="lg"
            >
                <form onSubmit={submit} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="camp-name" required>
                            Campaign name
                        </Label>
                        <Input
                            id="camp-name"
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            placeholder="e.g. Annual Family Reunion 2026"
                            invalid={Boolean(form.errors.name)}
                            required
                        />
                        <InputError message={form.errors.name} />
                    </div>

                    <div className="space-y-1.5">
                        <Label htmlFor="camp-desc">Description</Label>
                        <Textarea
                            id="camp-desc"
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            maxLength={2000}
                        />
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="camp-schedule" required>
                                Schedule type
                            </Label>
                            <Select
                                id="camp-schedule"
                                value={form.data.schedule_type}
                                onChange={(e) => form.setData('schedule_type', e.target.value)}
                            >
                                {schedule_types.map((t) => (
                                    <option key={t.value} value={t.value}>
                                        {t.label}
                                    </option>
                                ))}
                            </Select>
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="camp-scope" required>
                                Who contributes?
                            </Label>
                            <Select
                                id="camp-scope"
                                value={form.data.assignment_scope}
                                onChange={(e) => form.setData('assignment_scope', e.target.value)}
                            >
                                {scopes.map((s) => (
                                    <option key={s.value} value={s.value}>
                                        {s.label}
                                    </option>
                                ))}
                            </Select>
                        </div>
                    </div>

                    {form.data.schedule_type === 'installment' && (
                        <div className="grid gap-4 sm:grid-cols-2">
                            <div className="space-y-1.5">
                                <Label htmlFor="camp-inst-count">Number of installments</Label>
                                <Input
                                    id="camp-inst-count"
                                    type="number"
                                    min={2}
                                    max={24}
                                    value={form.data.installment_count}
                                    onChange={(e) => form.setData('installment_count', e.target.value)}
                                />
                            </div>
                            <div className="space-y-1.5">
                                <Label htmlFor="camp-inst-interval">Interval</Label>
                                <Select
                                    id="camp-inst-interval"
                                    value={form.data.installment_interval}
                                    onChange={(e) => form.setData('installment_interval', e.target.value)}
                                >
                                    <option value="weekly">Weekly</option>
                                    <option value="monthly">Monthly</option>
                                    <option value="quarterly">Quarterly</option>
                                </Select>
                            </div>
                        </div>
                    )}

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="camp-amount" required>
                                Amount per obligation ({currency})
                            </Label>
                            <Input
                                id="camp-amount"
                                type="number"
                                min={1}
                                value={form.data.amount_per_obligation}
                                onChange={(e) => form.setData('amount_per_obligation', e.target.value)}
                                invalid={Boolean(form.errors.amount_per_obligation)}
                                required
                            />
                            <InputError message={form.errors.amount_per_obligation} />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="camp-target">Overall target ({currency}, optional)</Label>
                            <Input
                                id="camp-target"
                                type="number"
                                min={1}
                                value={form.data.target_amount}
                                onChange={(e) => form.setData('target_amount', e.target.value)}
                            />
                        </div>
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="camp-start" required>
                                Starts on
                            </Label>
                            <Input
                                id="camp-start"
                                type="date"
                                value={form.data.starts_on}
                                onChange={(e) => form.setData('starts_on', e.target.value)}
                                required
                            />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="camp-due" required>
                                Due date
                            </Label>
                            <Input
                                id="camp-due"
                                type="date"
                                value={form.data.due_date}
                                onChange={(e) => form.setData('due_date', e.target.value)}
                                required
                            />
                        </div>
                    </div>

                    {form.data.assignment_scope === 'selected_categories' && categories.length > 0 && (
                        <div className="space-y-2 rounded-md border border-border p-3">
                            <Label>Select categories</Label>
                            <div className="grid gap-2 sm:grid-cols-2">
                                {categories.map((cat) => (
                                    <Checkbox
                                        key={cat.id}
                                        id={`camp-cat-${cat.id}`}
                                        label={cat.name}
                                        checked={form.data.category_ids.includes(cat.id)}
                                        onChange={() => toggleId('category_ids', cat.id)}
                                    />
                                ))}
                            </div>
                        </div>
                    )}

                    {form.data.assignment_scope === 'selected_members' && memberships.length > 0 && (
                        <div className="max-h-48 space-y-2 overflow-y-auto rounded-md border border-border p-3">
                            <Label>Select members</Label>
                            <div className="grid gap-2 sm:grid-cols-2">
                                {memberships.map((m) => (
                                    <Checkbox
                                        key={m.id}
                                        id={`camp-mem-${m.id}`}
                                        label={m.name}
                                        checked={form.data.membership_ids.includes(m.id)}
                                        onChange={() => toggleId('membership_ids', m.id)}
                                    />
                                ))}
                            </div>
                        </div>
                    )}

                    {form.data.assignment_scope === 'households' && households.length > 0 && (
                        <div className="max-h-48 space-y-2 overflow-y-auto rounded-md border border-border p-3">
                            <Label>Select households</Label>
                            <div className="grid gap-2 sm:grid-cols-2">
                                {households.map((h) => (
                                    <Checkbox
                                        key={h.id}
                                        id={`camp-hh-${h.id}`}
                                        label={h.name}
                                        checked={form.data.household_ids.includes(h.id)}
                                        onChange={() => toggleId('household_ids', h.id)}
                                    />
                                ))}
                            </div>
                        </div>
                    )}

                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowCreate(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={form.processing}>
                            Create draft
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
