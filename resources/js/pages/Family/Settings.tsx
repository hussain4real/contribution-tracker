import { Form, router, useForm } from '@inertiajs/react';
import { Archive, Building2, Plus, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    Checkbox,
    ConfirmDialog,
    Dialog,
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
    Textarea,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface CategoryItem {
    id: number;
    name: string;
    monthly_amount: number;
    sort_order: number;
    members_count: number;
}

interface BankOption {
    name: string;
    code: string;
}

interface FamilySettingsProps {
    family: {
        id: number;
        name: string;
        currency: string;
        due_day: number;
        bank_name: string | null;
        account_name: string | null;
        account_number: string | null;
        bank_code: string | null;
        has_paystack_subaccount: boolean;
    };
    financialGovernance: {
        member_financial_visibility: 'personal' | 'summary' | 'transactions' | (string & {});
        settings: {
            enabled?: boolean;
            threshold?: number;
            approvers?: number;
        };
        can_configure_approvals: boolean;
        organization: boolean;
    };
    categories: CategoryItem[];
    reminderSettings: {
        reminder_day: number;
        follow_up_day: number;
        time: string;
        channels: string[];
    };
}

export default function FamilySettings({
    family: currentFamily,
    financialGovernance,
    categories,
    reminderSettings,
}: FamilySettingsProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = currentFamily.currency || 'NGN';

    const [banks, setBanks] = useState<BankOption[]>([]);
    const [bankName, setBankName] = useState(currentFamily.bank_name ?? '');
    const [bankCode, setBankCode] = useState(currentFamily.bank_code ?? '');

    const [catModalOpen, setCatModalOpen] = useState(false);
    const [editingCat, setEditingCat] = useState<CategoryItem | null>(null);
    const [deletingCat, setDeletingCat] = useState<CategoryItem | null>(null);

    const [archiveOpen, setArchiveOpen] = useState(false);
    const [archiveReason, setArchiveReason] = useState('');
    const [busy, setBusy] = useState(false);

    const governanceForm = useForm({
        member_financial_visibility: financialGovernance.member_financial_visibility,
        enabled: Boolean(financialGovernance.settings.enabled),
        threshold: String(financialGovernance.settings.threshold ?? 1),
        approvers: String(financialGovernance.settings.approvers ?? 1),
    });

    const submitGovernance = (e: FormEvent) => {
        e.preventDefault();
        governanceForm.transform((data) => ({
            member_financial_visibility: data.member_financial_visibility,
            enabled: data.enabled,
            threshold: Number.parseInt(data.threshold, 10) || 1,
            approvers: Number.parseInt(data.approvers, 10) || 1,
        }));
        governanceForm.put(routes.family.financialGovernance.update(slug), {
            preserveScroll: true,
        });
    };

    useEffect(() => {
        let active = true;
        fetch(routes.family.settings.banks(slug), {
            credentials: 'same-origin',
            headers: { Accept: 'application/json' },
        })
            .then((res) => (res.ok ? (res.json() as Promise<BankOption[]>) : []))
            .then((data) => {
                if (active && Array.isArray(data)) setBanks(data);
            })
            .catch(() => {
                // Bank autocomplete optional
            });
        return () => {
            active = false;
        };
    }, [slug]);

    const handleBankSelect = (value: string) => {
        setBankName(value);
        const match = banks.find((b) => b.name.toLowerCase() === value.trim().toLowerCase());
        setBankCode(match?.code ?? '');
    };

    const handleDeleteCategory = () => {
        if (!deletingCat) return;
        setBusy(true);
        router.delete(routes.family.settings.categoriesDestroy(slug, deletingCat.id), {
            preserveScroll: true,
            onFinish: () => {
                setBusy(false);
                setDeletingCat(null);
            },
        });
    };

    const handleArchiveFamily = () => {
        if (!archiveReason.trim()) return;
        setBusy(true);
        router.post(
            routes.family.settings.archiveStore(slug),
            { reason: archiveReason.trim() },
            {
                onFinish: () => {
                    setBusy(false);
                    setArchiveOpen(false);
                },
            },
        );
    };

    return (
        <AppLayout title="Family Settings">
            <PageHeader
                title="Family Settings"
                description="Manage core details, payout bank account, contribution tiers, reminders, and governance."
                badge={
                    currentFamily.has_paystack_subaccount ? (
                        <Badge variant="success">Paystack payout connected</Badge>
                    ) : (
                        <Badge variant="secondary">Manual payout only</Badge>
                    )
                }
            />

            <div className="max-w-4xl space-y-6">
                {/* Core details & Bank */}
                <Card>
                    <CardHeader>
                        <CardTitle as="h2" className="flex items-center gap-2">
                            <Building2 className="h-5 w-5 text-muted-foreground" aria-hidden="true" />
                            General &amp; Payout Bank Details
                        </CardTitle>
                        <CardDescription>
                            Bank details enable automatic Paystack split settlements for online member payments.
                        </CardDescription>
                    </CardHeader>
                    <Form action={routes.family.settings.update(slug)} method="put">
                        {({ errors, processing }) => (
                            <>
                                <CardContent className="space-y-4">
                                    <div className="grid gap-4 sm:grid-cols-3">
                                        <div className="space-y-1.5 sm:col-span-2">
                                            <Label htmlFor="set-name" required>
                                                Family name
                                            </Label>
                                            <Input
                                                id="set-name"
                                                name="name"
                                                defaultValue={currentFamily.name}
                                                required
                                                invalid={Boolean(errors.name)}
                                            />
                                            <InputError message={errors.name} />
                                        </div>

                                        <div className="space-y-1.5">
                                            <Label htmlFor="set-currency" required>
                                                Currency
                                            </Label>
                                            <Select
                                                id="set-currency"
                                                required
                                                name="currency"
                                                defaultValue={currentFamily.currency}
                                            >
                                                {Array.from(
                                                    new Set([
                                                        currentFamily.currency,
                                                        'NGN',
                                                        'QAR',
                                                        'USD',
                                                        'GBP',
                                                        'EUR',
                                                        'GHS',
                                                        'KES',
                                                        'ZAR',
                                                        'CAD',
                                                    ]),
                                                )
                                                    .filter(Boolean)
                                                    .map((code) => (
                                                        <option key={code} value={code}>
                                                            {code}
                                                        </option>
                                                    ))}
                                            </Select>
                                            <InputError message={errors.currency} />
                                        </div>
                                    </div>

                                    <div className="max-w-xs space-y-1.5">
                                        <Label htmlFor="set-due-day" required>
                                            Monthly due day (1–31)
                                        </Label>
                                        <Input
                                            id="set-due-day"
                                            name="due_day"
                                            type="number"
                                            min={1}
                                            max={31}
                                            defaultValue={currentFamily.due_day}
                                            required
                                            invalid={Boolean(errors.due_day)}
                                        />
                                        <InputError message={errors.due_day} />
                                    </div>

                                    <div className="grid gap-4 border-t border-border/70 pt-4 sm:grid-cols-3">
                                        <div className="space-y-1.5">
                                            <Label htmlFor="set-bank-name">Bank name</Label>
                                            <Input
                                                id="set-bank-name"
                                                name="bank_name"
                                                list="paystack-bank-list"
                                                value={bankName}
                                                onChange={(e) => handleBankSelect(e.target.value)}
                                                placeholder="Select bank..."
                                                invalid={Boolean(errors.bank_name)}
                                            />
                                            <datalist id="paystack-bank-list">
                                                {banks.map((b) => (
                                                    <option key={b.code} value={b.name} />
                                                ))}
                                            </datalist>
                                            <input type="hidden" name="bank_code" value={bankCode} />
                                            <InputError message={errors.bank_name} />
                                        </div>

                                        <div className="space-y-1.5">
                                            <Label htmlFor="set-acct-name">Account name</Label>
                                            <Input
                                                id="set-acct-name"
                                                name="account_name"
                                                defaultValue={currentFamily.account_name ?? ''}
                                                placeholder="Family account name"
                                                invalid={Boolean(errors.account_name)}
                                            />
                                            <InputError message={errors.account_name} />
                                        </div>

                                        <div className="space-y-1.5">
                                            <Label htmlFor="set-acct-num">Account number</Label>
                                            <Input
                                                id="set-acct-num"
                                                name="account_number"
                                                defaultValue={currentFamily.account_number ?? ''}
                                                placeholder="0123456789"
                                                invalid={Boolean(errors.account_number)}
                                            />
                                            <InputError message={errors.account_number} />
                                        </div>
                                    </div>
                                </CardContent>
                                <CardFooter className="justify-end">
                                    <Button type="submit" loading={processing}>
                                        Save settings
                                    </Button>
                                </CardFooter>
                            </>
                        )}
                    </Form>
                </Card>

                {/* Contribution Categories */}
                <Card id="contribution-categories" className="overflow-hidden">
                    <CardHeader className="items-start justify-between sm:flex-row sm:items-center sm:gap-3">
                        <div>
                            <CardTitle as="h2">Contribution Categories</CardTitle>
                            <CardDescription>
                                Monthly dues tiers assigned to members (e.g. Employed, Student, Retired).
                            </CardDescription>
                        </div>
                        <Button
                            size="sm"
                            leftIcon={<Plus className="h-3.5 w-3.5" aria-hidden="true" />}
                            onClick={() => setCatModalOpen(true)}
                        >
                            Add tier
                        </Button>
                    </CardHeader>
                    <Table stackBelow="compact" aria-label="Contribution categories">
                        <TableHeader>
                            <TableRow>
                                <TableHead>Category</TableHead>
                                <TableHead className="text-right">Monthly Amount</TableHead>
                                <TableHead className="text-right">Active Members</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {categories.map((cat) => (
                                <TableRow key={cat.id}>
                                    <TableCell stackLabel="Category" className="font-medium">
                                        {cat.name}
                                    </TableCell>
                                    <TableCell
                                        stackLabel="Monthly amount"
                                        className="text-right font-semibold tabular-money"
                                    >
                                        {formatCurrency(cat.monthly_amount, currency)}
                                    </TableCell>
                                    <TableCell
                                        stackLabel="Active members"
                                        className="text-right text-muted-foreground tabular-money"
                                    >
                                        {cat.members_count}
                                    </TableCell>
                                    <TableCell className="text-right">
                                        <div className="inline-flex items-center gap-2">
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                aria-label={`Edit ${cat.name}`}
                                                onClick={() => setEditingCat(cat)}
                                            >
                                                Edit
                                            </Button>
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                aria-label={`Delete ${cat.name}`}
                                                onClick={() => setDeletingCat(cat)}
                                            >
                                                <Trash2 className="h-3.5 w-3.5 text-destructive" aria-hidden="true" />
                                            </Button>
                                        </div>
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </Card>

                {/* Reminder Schedule */}
                <Card id="reminder-settings">
                    <CardHeader>
                        <CardTitle as="h2">Automated Reminder Schedule</CardTitle>
                        <CardDescription>
                            Changes take effect from the next calendar month and preserve prior history.
                        </CardDescription>
                    </CardHeader>
                    <Form action={routes.family.settings.reminderSettingsUpdate(slug)} method="put">
                        {({ errors, processing }) => (
                            <>
                                <CardContent className="space-y-4">
                                    <div className="grid gap-4 sm:grid-cols-3">
                                        <div className="space-y-1.5">
                                            <Label htmlFor="rem-day" required>
                                                Reminder day (1–28)
                                            </Label>
                                            <Input
                                                id="rem-day"
                                                name="reminder_day"
                                                type="number"
                                                min={1}
                                                max={28}
                                                defaultValue={reminderSettings.reminder_day}
                                                required
                                            />
                                            <InputError message={errors.reminder_day} />
                                        </div>
                                        <div className="space-y-1.5">
                                            <Label htmlFor="rem-follow" required>
                                                Follow-up day (1–28)
                                            </Label>
                                            <Input
                                                id="rem-follow"
                                                name="follow_up_day"
                                                type="number"
                                                min={1}
                                                max={28}
                                                defaultValue={reminderSettings.follow_up_day}
                                                required
                                            />
                                            <InputError message={errors.follow_up_day} />
                                        </div>
                                        <div className="space-y-1.5">
                                            <Label htmlFor="rem-time" required>
                                                Send time (UTC)
                                            </Label>
                                            <Input
                                                id="rem-time"
                                                name="time"
                                                type="time"
                                                defaultValue={reminderSettings.time}
                                                required
                                            />
                                            <InputError message={errors.time} />
                                        </div>
                                    </div>

                                    <fieldset className="space-y-2">
                                        <legend className="text-sm font-medium text-foreground">
                                            Delivery channels
                                        </legend>
                                        <div className="flex flex-wrap gap-5">
                                            {[
                                                { value: 'mail', label: 'Email' },
                                                { value: 'whatsapp', label: 'WhatsApp' },
                                                { value: 'webpush', label: 'Web Push' },
                                            ].map((ch) => (
                                                <Checkbox
                                                    key={ch.value}
                                                    id={`ch-${ch.value}`}
                                                    name="channels[]"
                                                    value={ch.value}
                                                    defaultChecked={reminderSettings.channels.includes(ch.value)}
                                                    label={ch.label}
                                                />
                                            ))}
                                        </div>
                                        <InputError message={errors.channels} />
                                    </fieldset>
                                </CardContent>
                                <CardFooter className="justify-end">
                                    <Button type="submit" loading={processing}>
                                        Save schedule
                                    </Button>
                                </CardFooter>
                            </>
                        )}
                    </Form>
                </Card>

                {/* Financial Governance */}
                <Card>
                    <CardHeader>
                        <CardTitle as="h2">Financial Governance</CardTitle>
                        <CardDescription>
                            Control what regular members can see and configure multi-approver expense rules.
                        </CardDescription>
                    </CardHeader>
                    <form onSubmit={submitGovernance}>
                        <CardContent className="space-y-4">
                            <div className="max-w-md space-y-1.5">
                                <Label htmlFor="gov-vis" required>
                                    Member financial visibility
                                </Label>
                                <Select
                                    id="gov-vis"
                                    required
                                    name="member_financial_visibility"
                                    value={governanceForm.data.member_financial_visibility}
                                    onChange={(e) =>
                                        governanceForm.setData('member_financial_visibility', e.target.value)
                                    }
                                >
                                    <option value="personal">Personal contributions only</option>
                                    <option value="summary">Summary totals only</option>
                                    <option value="transactions">Full transaction activity</option>
                                </Select>
                                <InputError message={governanceForm.errors.member_financial_visibility} />
                            </div>

                            <div className="space-y-3 rounded-md border border-border/70 bg-muted/30 p-4">
                                <Checkbox
                                    id="gov-enabled"
                                    name="enabled"
                                    checked={governanceForm.data.enabled}
                                    onChange={(e) => governanceForm.setData('enabled', e.target.checked)}
                                    disabled={
                                        !financialGovernance.can_configure_approvals ||
                                        !financialGovernance.organization
                                    }
                                    label="Require independent approval for expenses"
                                    description={
                                        financialGovernance.organization
                                            ? 'Only the workspace owner can change approval thresholds.'
                                            : 'Available on the Organization plan.'
                                    }
                                />
                                <InputError message={governanceForm.errors.enabled} />

                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="gov-threshold">Approval threshold ({currency})</Label>
                                        <Input
                                            id="gov-threshold"
                                            name="threshold"
                                            type="number"
                                            min={1}
                                            value={governanceForm.data.threshold}
                                            onChange={(e) => governanceForm.setData('threshold', e.target.value)}
                                            disabled={!financialGovernance.can_configure_approvals}
                                        />
                                        <InputError message={governanceForm.errors.threshold} />
                                    </div>
                                    <div className="space-y-1.5">
                                        <Label htmlFor="gov-approvers">Required approvers</Label>
                                        <Input
                                            id="gov-approvers"
                                            name="approvers"
                                            type="number"
                                            min={1}
                                            max={10}
                                            value={governanceForm.data.approvers}
                                            onChange={(e) => governanceForm.setData('approvers', e.target.value)}
                                            disabled={!financialGovernance.can_configure_approvals}
                                        />
                                        <InputError message={governanceForm.errors.approvers} />
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                        <CardFooter className="justify-end">
                            <Button type="submit" loading={governanceForm.processing}>
                                Save governance
                            </Button>
                        </CardFooter>
                    </form>
                </Card>

                {/* Danger Zone */}
                <Card className="border-destructive/30">
                    <CardHeader>
                        <CardTitle as="h2" className="text-destructive">
                            Archive Family Workspace
                        </CardTitle>
                        <CardDescription>
                            Soft-archive this family with a 30-day recovery window. All data stays exportable during the
                            grace period.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Alert variant="warning">
                            Archiving pauses new payments, reminders, and member edits until restored.
                        </Alert>
                    </CardContent>
                    <CardFooter className="justify-end">
                        <Button
                            variant="destructive"
                            leftIcon={<Archive className="h-4 w-4" aria-hidden="true" />}
                            onClick={() => setArchiveOpen(true)}
                        >
                            Archive family
                        </Button>
                    </CardFooter>
                </Card>
            </div>

            <Dialog
                open={catModalOpen}
                onClose={() => setCatModalOpen(false)}
                title="Add Contribution Category"
                size="sm"
            >
                <Form
                    action={routes.family.settings.categoriesStore(slug)}
                    method="post"
                    onSuccess={() => setCatModalOpen(false)}
                >
                    {({ errors, processing }) => (
                        <div className="space-y-4">
                            <div className="space-y-1.5">
                                <Label htmlFor="cat-name" required>
                                    Category name
                                </Label>
                                <Input id="cat-name" name="name" required placeholder="e.g. Working Adult" />
                                <InputError message={errors.name} />
                            </div>
                            <div className="space-y-1.5">
                                <Label htmlFor="cat-amount" required>
                                    Monthly amount ({currency})
                                </Label>
                                <Input id="cat-amount" name="monthly_amount" type="number" min={0} required />
                                <InputError message={errors.monthly_amount} />
                            </div>
                            <div className="flex justify-end gap-2 pt-2">
                                <Button variant="outline" onClick={() => setCatModalOpen(false)}>
                                    Cancel
                                </Button>
                                <Button type="submit" loading={processing}>
                                    Add category
                                </Button>
                            </div>
                        </div>
                    )}
                </Form>
            </Dialog>

            <Dialog open={Boolean(editingCat)} onClose={() => setEditingCat(null)} title="Edit Category" size="sm">
                {editingCat && (
                    <Form
                        action={routes.family.settings.categoriesUpdate(slug, editingCat.id)}
                        method="put"
                        onSuccess={() => setEditingCat(null)}
                    >
                        {({ errors, processing }) => (
                            <div className="space-y-4">
                                <div className="space-y-1.5">
                                    <Label htmlFor="edit-cat-name" required>
                                        Category name
                                    </Label>
                                    <Input id="edit-cat-name" name="name" defaultValue={editingCat.name} required />
                                    <InputError message={errors.name} />
                                </div>
                                <div className="space-y-1.5">
                                    <Label htmlFor="edit-cat-amount" required>
                                        Monthly amount ({currency})
                                    </Label>
                                    <Input
                                        id="edit-cat-amount"
                                        name="monthly_amount"
                                        type="number"
                                        min={0}
                                        defaultValue={editingCat.monthly_amount}
                                        required
                                    />
                                    <InputError message={errors.monthly_amount} />
                                </div>
                                <div className="flex justify-end gap-2 pt-2">
                                    <Button variant="outline" onClick={() => setEditingCat(null)}>
                                        Cancel
                                    </Button>
                                    <Button type="submit" loading={processing}>
                                        Save
                                    </Button>
                                </div>
                            </div>
                        )}
                    </Form>
                )}
            </Dialog>

            <ConfirmDialog
                open={Boolean(deletingCat)}
                onClose={() => setDeletingCat(null)}
                onConfirm={handleDeleteCategory}
                title={`Delete "${deletingCat?.name}"?`}
                description="Categories referenced by member or contribution history cannot be deleted."
                confirmLabel="Delete category"
                destructive
                loading={busy}
            />

            <ConfirmDialog
                open={archiveOpen}
                onClose={() => setArchiveOpen(false)}
                onConfirm={handleArchiveFamily}
                title={`Archive ${currentFamily.name}?`}
                description="Enter a reason to record in the archive log."
                confirmLabel="Archive family"
                destructive
                loading={busy}
            >
                <div className="space-y-1.5">
                    <Label htmlFor="fam-archive-reason" required>
                        Reason
                    </Label>
                    <Textarea
                        id="fam-archive-reason"
                        value={archiveReason}
                        onChange={(e) => setArchiveReason(e.target.value)}
                        placeholder="e.g. Consolidating into a new family workspace"
                        required
                    />
                </div>
            </ConfirmDialog>
        </AppLayout>
    );
}
